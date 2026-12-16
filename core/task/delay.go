package task

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"github.com/xpwu/timer/core/db"
	"time"
)

type delayRunner struct {
	task    *core.Task
	runtime core.UnixTimeSecond
}

func createDRunner(task *core.Task, runtime core.UnixTimeSecond) Runner {
	return &delayRunner{
		task:    task,
		runtime: runtime,
	}
}

func init() {
	RegisterRunner(core.DelayType, createDRunner)
}

type delayData struct {
	OriId     string              `json:"id"`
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
	logger.PushPrefix(fmt.Sprintf("run delay. id=%s, timepoint=%d", d.OriId, d.TimePoint))

	lastTp := db.Delay().Get(ctx, d.OriId)
	// id 对应的 TimePoint 已经被重置或者已删除
	if lastTp != d.TimePoint || lastTp == db.InValidTimePoint {
		logger.Debug(fmt.Sprintf("schedulerId=%s has been deleted from DelayTasksDB", r.task.Id))
		return
	}

	req := &Request{
		TimePoint: d.TimePoint,
		Id:        d.OriId,
		Ty:        core.DelayType,
	}

	err := net.Send(ctx, req)
	if err == nil {
		db.Delay().Delete(ctx, d.OriId)
		logger.Info("succeed")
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
	Schedule([]*core.Task{r.task}, time.Now().Add(retryTime).Unix())
}

// AddDelay 多次调用同一个 id, 以最后一次调用时的 timePoint 为准
func AddDelay(ctx context.Context, id string, timePoint core.UnixTimeSecond) {
	data := &delayData{
		TryCount:  0,
		TimePoint: timePoint,
		OriId:     id,
	}

	// 相同id的相同timePoint, 是同一个delay任务
	// schedulerId 不能使用 id, 根据调度策略，相同的 id 会调度runtime 最大的任务，不满足 AddDelay 调度最后一次的要求
	schedulerId := fmt.Sprintf("%s-%d", id, timePoint)
	task := &core.Task{
		TaskId: core.TaskId{
			Id:   schedulerId,
			Type: core.DelayType,
		},
		Data: data.toBytes(),
	}

	// 先添加调度，再设置 DelayDB，根据本 Runner，即使设置 DelayDB 失败，逻辑也是幂等的
	Schedule([]*core.Task{task}, timePoint)
	db.Delay().Set(ctx, id, timePoint)
}
