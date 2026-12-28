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

type unSupportRunner struct {
	task    *core.Task
	runtime core.UnixTimeSecond
}

func (u *unSupportRunner) Run(ctx context.Context, net NetLayer) {
	// todo log
}

func (u *unSupportRunner) LogString() string {
	return "unSupportRunner"
}

// Schedule 调度策略：
//
//	1、相同 TaskId + runtime 的 task, 认为是同一个 task，多次加入以最后一次的为准；
//	2、相同 TaskId, 不同的 runtime, 会多次调用，但具体的实际效果由执行器(Runner)决定；
//	3、调度完一批 runtime 的任务后，接着调度等待队列中 runtime 最小的任务；
//	4、同一个任务，可能存在重复调度的情况，执行器(Runner)需要幂等。
func Schedule(tasks []*core.Task, runtime core.UnixTimeSecond) {
	db.Task().Add(runtime, tasks)
	newTask <- runtime
}

func newRunner(task *core.Task, runtime core.UnixTimeSecond) Runner {
	if create, ok := runnerCreators[task.Type]; ok {
		return create(task, runtime)
	}

	return &unSupportRunner{
		task:    task,
		runtime: runtime,
	}
}

var backFillers = make([]func(ctx context.Context), 0)

func AddBackFiller(bf func(ctx context.Context)) {
	backFillers = append(backFillers, bf)
}

func backFill(ctx context.Context) {
	ctx, logger := log.WithCtx(ctx)
	logger.Debug("backFill ... ")
	for _, bf := range backFillers {
		bf(ctx)
	}
	logger.Info("backFill end")
}

type waitingIter struct {
	tasks    db.TaskIterator
	curIndex int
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

var (
	recoverSeqF = func(ctx context.Context) int64 { return 0 }
	recoverId   = func(ctx context.Context) string { return "" }
)

func RegisterRecSeqF(f func(ctx context.Context) int64) {
	recoverSeqF = f
}

func RegisterRecId(f func(ctx context.Context) string) {
	recoverId = f
}

func reqRecover(ctx context.Context, net NetLayer, delay time.Duration, ret chan<- error) {
	go func() {
		time.Sleep(delay)
		ctx, logger := log.WithCtx(ctx)
		logger.PushPrefix("recover")

		id := recoverId(ctx)
		seq := recoverSeqF(ctx)
		err := net.Send(ctx, &Request{
			TimePoint: seq,
			Id:        id,
			Ty:        RecoverReq,
		})

		if err != nil {
			logger.Error(err)
		} else {
			logger.Info("succeed")
		}

		ret <- err
	}()
}

func Start(ctx context.Context) {
	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix("scheduler")
	logger.Info("start")

	backFill(ctx)

	net := &HttpNetLayer{}
	runnerQ := NewRQueue(ctx, net)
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

	reqRecoverRet := make(chan error, 1)
	reqRecover(ctx, net, 0, reqRecoverRet)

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
			}

			asleep = false
			runnerQ.Trigger()

		case <-runnerQ.OK():
			for {
				curTask, runtime := waitingTask.tasks.Current()

				for i := waitingTask.curIndex; i < len(curTask); i++ {
					if runnerQ.Add(newRunner(curTask[i], runtime)) {
						continue
					}

					waitingTask.curIndex = i
					break nextLoop
				}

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

		case err := <-reqRecoverRet:
			if err != nil {
				reqRecover(ctx, net, 5*time.Second, reqRecoverRet)
			}

		case <-ctx.Done():
			return
		}
	}
}
