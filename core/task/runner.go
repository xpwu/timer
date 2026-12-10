package task

import (
	"context"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"sync"
)

type Runner interface {
	Run(ctx context.Context, net NetLayer)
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
			r.logger.Error(rec)
		}
	}()

	runner.Run(r.ctx, r.net)
}
