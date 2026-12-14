package task

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"time"
)

type delayRunner struct {
	task    core.Task
	runtime core.UnixTimeSecond
}

func createDRunner(task core.Task, runtime core.UnixTimeSecond) Runner {
	return &delayRunner{
		task:    task,
		runtime: runtime,
	}
}

func init() {
	RegisterRunner(core.DelayType, createDRunner)
}

type delayData struct {
	TryCount  int                 `json:"try"`
	TimePoint core.UnixTimeSecond `json:"tp"`
}

func (d *delayData) toBytes() []byte {
	r, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}

	return r
}

func delayFromBytes(b []byte) *delayData {
	d := &delayData{}
	err := json.Unmarshal(b, d)
	if err != nil {
		panic(err)
	}
	return d
}

func (r *delayRunner) Run(ctx context.Context, net NetLayer) {
	d := delayFromBytes(r.task.Data)

	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix(fmt.Sprintf("run delay. id=%s, timepoint=%d", r.task.Id, d.TimePoint))

	req := &Request{
		TimePoint: d.TimePoint,
		Id:        r.task.Id,
		Ty:        core.DelayType,
	}

	err := net.Send(ctx, req)
	if err == nil {
		return
	}

	// retry, 超过最大重试次数，直接放弃
	retryCnt := d.TryCount + 1
	if retryCnt >= MaxReTryTimes {
		logger.Warning("discard because of exceeding max retries(~20day)")
		return
	}

	retryTime := ReTryDuration[len(ReTryDuration)-1]
	if retryCnt < len(ReTryDuration) {
		retryTime = ReTryDuration[retryCnt]
	}

	d.TryCount = retryCnt
	r.task.Data = d.toBytes()

	// 从当前时间计算下次重试的时间
	Schedule([]core.Task{r.task}, time.Now().Add(retryTime).Unix())
	// todo 删除失败情况下，会出现两个同样的任务
}

func AddDelay(ctx context.Context, id string, d time.Duration) {
	timePoint := time.Now().Add(d).Unix()
	data := &delayData{
		TryCount:  0,
		TimePoint: timePoint,
	}

	task := core.Task{
		Type: core.DelayType,
		Id:   id,
		Data: data.toBytes(),
	}

	Schedule([]core.Task{task}, timePoint)
}
