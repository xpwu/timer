package task

import (
	"context"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"sync"
)

type Runner interface {
	// Run 不会被并发调用；需要考虑幂等性，相同内容的 Runner 可能会被执行多次；如果意外退出，后续会被再次执行
	Run(ctx context.Context, net NetLayer)
	LogString() string
}

type RunnerQueue struct {
	ctx     context.Context
	cancelF context.CancelFunc
	logger  *log.Logger
	net     NetLayer

	conCnt     int
	concurrent chan Runner
	ok         chan struct{}

	once sync.Once
	wg   sync.WaitGroup
}

func NewRQueue(ctx context.Context, net NetLayer) *RunnerQueue {
	conCnt := core.Config.MaxConcurrent
	if conCnt <= 0 || conCnt > 1000 {
		conCnt = 10
	}
	ctx, cancelF := context.WithCancel(ctx)
	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix("RunnerQueue")

	return &RunnerQueue{
		ctx:     ctx,
		logger:  logger,
		cancelF: cancelF,
		net:     net,

		conCnt:     conCnt,
		concurrent: make(chan Runner, conCnt),
		ok:         make(chan struct{}, 1),
	}
}

func (r *RunnerQueue) OK() <-chan struct{} {
	return r.ok
}

func (r *RunnerQueue) Add(runner Runner) bool {
	select {
	case r.concurrent <- runner:
	default:
		return false
	}
	return true
}

func (r *RunnerQueue) Trigger() {
	select {
	case r.ok <- struct{}{}:
	default:
	}
}

func (r *RunnerQueue) StopAndWait() {
	r.cancelF()
	r.wg.Wait()
}

// Run 启动常驻 worker
func (r *RunnerQueue) Run() {
	r.once.Do(func() {
		for i := 0; i < r.conCnt; i++ {
			r.wg.Add(1)
			go r.worker()
		}
	})
}

func (r *RunnerQueue) worker() {
	defer r.wg.Done()
	for {
		// 优先响应 cancel，确定性退出
		select {
		case <-r.ctx.Done():
			return
		default:
		}

		select {
		case <-r.ctx.Done():
			return
		case runner := <-r.concurrent:
			r.safeRun(runner)
			r.Trigger()
		}
	}
}

func (r *RunnerQueue) safeRun(runner Runner) {
	defer func() {
		if rec := recover(); rec != nil {
			r.logger.Fatal(fmt.Sprintf("Runner(%s) crashed, the Server have to crash. %v", runner.LogString(), rec))
			// runner crashed, 整个服务必须 crash, 保证逻辑的一致性，否则可能会出现执行失败但调度器误认为成功的任务，从而漏任务
			panic(rec)
		}
	}()

	runner.Run(r.ctx, r.net)
}
