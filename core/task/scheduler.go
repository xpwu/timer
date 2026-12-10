package task

import (
	"context"
	"errors"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"github.com/xpwu/timer/core/db"
	"time"
)

var (
	newTask = make(chan core.UnixTimeSecond, 100)
)

type CreateRunner func(task core.Task, runtime core.UnixTimeSecond) Runner

var runnerCreators = map[core.TaskType]CreateRunner{}

func RegisterRunner(flag core.TaskType, creator CreateRunner) {
	runnerCreators[flag] = creator
}

type unSupportTask struct {
	task    core.Task
	runtime core.UnixTimeSecond
}

func (u *unSupportTask) Run(ctx context.Context, net NetLayer) {
	// todo log
}

func Schedule(tasks []core.Task, runtime core.UnixTimeSecond) {
	db.Task().Add(runtime, tasks)
	newTask <- runtime
}

func newRunner(task core.Task, runtime core.UnixTimeSecond) Runner {
	if create, ok := runnerCreators[task.Type]; ok {
		return create(task, runtime)
	}

	return &unSupportTask{
		task:    task,
		runtime: runtime,
	}
}

const CurrentEnd = -1

type waitingIter struct {
	Tasks db.TaskIterator
	// -1: Tasks.Current 已经迭代完成，需要 Tasks.Next 了
	CurIndex int
}

func Start(ctx context.Context) {
	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix("scheduler")
	logger.Info("start")

	runnerQ := NewRQueue(ctx, &HttpNetLayer{})
	runnerQ.Run()

	next := time.Now().Unix()
	wakeup := time.NewTimer(0)

	asleep := true
	wakeupSet := func(d core.UnixTimeSecond) {
		// 停止之前的定时器
		if !wakeup.Stop() {
			// drain the channel
			select {
			case <-wakeup.C:
			default:
			}
		}

		wakeup.Reset(time.Unix(d, 0).Sub(time.Now()))
		asleep = true
	}

	waitingTask := &waitingIter{
		Tasks:    nil,
		CurIndex: CurrentEnd,
	}

	for {
	nextLoop:
		select {
		case <-wakeup.C:
			if waitingTask.Tasks != nil || waitingTask.CurIndex >= 0 {
				asleep = false
				runnerQ.Trigger()
				break
			}

			// [start, end) now+1才能找到now
			end := time.Now().Unix() + 1
			tasks := db.Task().All(ctx, 0, end)
			waitingTask = &waitingIter{
				Tasks:    tasks,
				CurIndex: CurrentEnd,
			}

			asleep = false
			runnerQ.Trigger()

		case <-runnerQ.OK():
			// 先执行完 Current
			if waitingTask.CurIndex >= 0 {
				curTask, runtime := waitingTask.Tasks.Current()

				for i := waitingTask.CurIndex; i < len(curTask); i++ {
					if runnerQ.Add(newRunner(curTask[i], runtime)) {
						continue
					}

					waitingTask.CurIndex = i
					break nextLoop
				}
				waitingTask.CurIndex = CurrentEnd
			}

			if waitingTask.Tasks == nil {
				wakeupSet(db.Task().First(ctx))
				break
			}

			for waitingTask.Tasks.Next(ctx) {
				curTasks, runtime := waitingTask.Tasks.Current()

				for i, task := range curTasks {
					if runnerQ.Add(newRunner(task, runtime)) {
						continue
					}

					waitingTask.CurIndex = i
					break nextLoop
				}

				db.Task().Delete(runtime)
			}

			err := waitingTask.Tasks.Err()
			waitingTask.Tasks.Release()
			waitingTask = &waitingIter{
				Tasks:    nil,
				CurIndex: CurrentEnd,
			}

			if err != nil {
				logger.Error(err)
				switch {
				case errors.Is(err, context.Canceled):
					return
				default:
					panic(err)
				}
			}

			wakeupSet(db.Task().First(ctx))

		case t := <-newTask:
			// drain the channel, find min runtime
			minTs := t
		drainNewTask:
			for {
				logger.Debug(fmt.Sprintf("new task(%ds)", t))
				if t < minTs {
					minTs = t
				}
				select {
				case t = <-newTask:
				default:
					break drainNewTask
				}
			}

			expect := minTs
			// 比上一次求取的next更远或者相等(expect >= next)，则不做任何变动
			if expect >= next {
				break
			}

			next = expect

			// 睡着的情况，才更新唤醒时间
			if asleep {
				wakeupSet(next)
			}

		case <-ctx.Done():
			return
		}
	}
}
