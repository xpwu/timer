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

type CreateRunner func(task *core.Task, runtime core.UnixTimeSecond) Runner

var runnerCreators = map[core.TaskType]CreateRunner{}

func RegisterRunner(flag core.TaskType, creator CreateRunner) {
	runnerCreators[flag] = creator
}

type unSupportTask struct {
	task    *core.Task
	runtime core.UnixTimeSecond
}

func (u *unSupportTask) Run(ctx context.Context, net NetLayer) {
	// todo log
}

// Schedule 调度策略：
//
//	1、相同 TaskId 的 task, 在待调度队列中只能有一个，如果出现多个，只执行 runtime 最远的那个；
//
// 如果 runtime 相同，就执行找到的第一个；
//
//	2、调度完一批 runtime 的任务后，接着调度等待队列中 runtime 最小的任务。
func Schedule(tasks []*core.Task, runtime core.UnixTimeSecond) {
	db.Task().Add(runtime, tasks)
	newTask <- runtime
}

func newRunner(task *core.Task, runtime core.UnixTimeSecond) Runner {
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
	tasks db.TaskIterator
	// -1: tasks.Current 已经迭代完成，需要 tasks.Next 了
	curIndex int
	// tasks.Current 中已经执行过的 task
	curHas map[core.TaskId]bool
}

func iterCanceled(logger *log.Logger, tasks db.TaskIterator) bool {
	if err := tasks.Err(); err != nil {
		logger.Error(err)
		switch {
		case errors.Is(err, context.Canceled):
			return true
		default:
			panic(err)
		}
	}

	return false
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

	waitingTask := &waitingIter{}

	for {
	nextLoop:
		select {
		case <-wakeup.C:
			if waitingTask.tasks != nil {
				asleep = false
				runnerQ.Trigger()
				break
			}

			// [start, end) now+1才能找到now
			end := time.Now().Unix() + 1
			tasks := db.Task().All(ctx, 0, end)
			if !tasks.Next(ctx) {
				if iterCanceled(logger, tasks) {
					return
				}

				break
			}

			waitingTask = &waitingIter{
				tasks:    tasks,
				curIndex: 0,
				curHas:   make(map[core.TaskId]bool),
			}

			asleep = false
			runnerQ.Trigger()

		case <-runnerQ.OK():
			for {
				curTask, runtime := waitingTask.tasks.Current()

				for i := waitingTask.curIndex; i < len(curTask); i++ {
					// 已经执行过
					if waitingTask.curHas[curTask[i].TaskId] {
						continue
					}
					// 数据库等待队列中后续还有同一个 task
					if db.Task().Exist(ctx, curTask[i].TaskId, runtime) {
						continue
					}

					if runnerQ.Add(newRunner(curTask[i], runtime)) {
						waitingTask.curHas[curTask[i].TaskId] = true
						continue
					}

					waitingTask.curIndex = i
					break nextLoop
				}

				// 调度策略保证了即使 delete 时 crash, 也不会出现多条同 TaskId 的任务被调度
				db.Task().Delete(runtime)

				if !waitingTask.tasks.Next(ctx) {
					if iterCanceled(logger, waitingTask.tasks) {
						return
					}

					break
				}

				_, nextIterRt := waitingTask.tasks.Current()
				// 等待队列中，有 runtime 更小的 task
				if next < nextIterRt {
					break
				}

				waitingTask.curIndex = 0
				waitingTask.curHas = make(map[core.TaskId]bool)
			}

			waitingTask.tasks.Release()
			waitingTask.tasks = nil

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
