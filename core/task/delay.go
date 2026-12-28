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

func (r *delayRunner) LogString() string {
	return fmt.Sprintf("delayRunner[id=%s,runtime=%ds]", r.task.Id, r.runtime)
}

func createDRunner(task *core.Task, runtime core.UnixTimeSecond) Runner {
	return &delayRunner{
		task:    task,
		runtime: runtime,
	}
}

func init() {
	RegisterRunner(core.DelayType, createDRunner)
	AddBackFiller(backFillClearDelay)
	RegisterRecId(func(ctx context.Context) string {
		return db.Delay().Latest(ctx)
	})
}

type delayData struct {
	TryCount  int                 `json:"try"`
	TimePoint core.UnixTimeSecond `json:"tp"`
	RawId     string              `json:"id"`
}

func (d *delayData) toBytes(ctx context.Context) []byte {
	ctx, logger := log.WithCtx(ctx)
	r, err := json.Marshal(d)
	// 这里出错，应该是代码级别的错误，需要提前排除
	if err != nil {
		logger.Error(fmt.Sprintf("delayData.ToBytes error. %v", err))
		panic(err)
	}

	return r
}

func delayFromBytes(b []byte) (*delayData, error) {
	d := &delayData{}
	err := json.Unmarshal(b, d)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (r *delayRunner) Run(ctx context.Context, net NetLayer) {
	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix(fmt.Sprintf("run delay. scheduler-id=%s", r.task.Id))

	d, err := delayFromBytes(r.task.Data)
	if err != nil {
		logger.Error(fmt.Sprintf("parse db's data error, rebuild the delay task. %v", err))
		// 当前 task.Id = rawId, 所以使用 task.Id 重建
		rawId := r.task.Id
		timePoint, scheCnt, exist := db.Delay().Get(ctx, rawId)
		if !exist {
			logger.Debug("task has been deleted")
			return
		}

		d = &delayData{
			TryCount:  scheCnt - 1,
			TimePoint: timePoint,
			RawId:     rawId,
		}
	}

	logger.PushPrefix(fmt.Sprintf("rawId=%s, timepoint=%d, retry=%d", d.RawId, d.TimePoint, d.TryCount))

	timePoint, scheCnt, exist := db.Delay().Get(ctx, d.RawId)

	// TimePoint 与 scheCnt 一起形成任务执行的检查点，只有 TimePoint 相同且 scheCnt 大于数据库存储的已执行点时，才能执行
	// Note that: db.scheCnt = d.TryCount + 1
	if !exist || timePoint != d.TimePoint {
		logger.Debug("task has been deleted")
		return
	}
	if d.TryCount+1 < scheCnt {
		logger.Debug("task has been run")
		return
	}

	req := &Request{
		TimePoint: d.TimePoint,
		Id:        d.RawId,
		Ty:        DelayReq,
	}

	err = net.Send(ctx, req)
	if err == nil {
		db.Delay().Delete(ctx, d.RawId)
		logger.Info("succeed")
		return
	}

	// retry, 超过最大重试次数，直接放弃
	retryCnt := d.TryCount + 1
	if retryCnt >= MaxReTryTimes {
		logger.Warning("discard because of exceeding max retries(~20day)")
		db.Delay().Delete(ctx, d.RawId)
		return
	}

	retryTime := ReTryDuration[len(ReTryDuration)-1]
	if retryCnt < len(ReTryDuration) {
		retryTime = ReTryDuration[retryCnt]
	}

	d.TryCount = retryCnt
	r.task.Data = d.toBytes(ctx)

	// 必须先 Schedule，再 UpdateScheCnt.
	// 从当前时间计算下次重试的时间
	Schedule([]*core.Task{r.task}, time.Now().Add(retryTime).Unix())
	// 调度次数 = 重试次数 + 1
	db.Delay().UpdateScheCnt(ctx, d.RawId, d.TryCount+1)
}

// AddDelay 多次调用同一个 id, 以最后一次调用时的 timePoint 为准
// 调用成功，则后期一定有回调(服务数据库没有出错的情况)；调用失败，行为不确定
// 如果相同的 id，不同的 timePoint 多次调用，如果成功，以最新的为准，如果失败，之前同 id 的任务也可能会被取消了
func AddDelay(ctx context.Context, id string, timePoint core.UnixTimeSecond) {
	data := &delayData{
		TryCount:  0,
		TimePoint: timePoint,
		RawId:     id,
	}

	task := &core.Task{
		TaskId: core.TaskId{
			Id:   id,
			Type: core.DelayType,
		},
		Data: data.toBytes(ctx),
	}

	// 先 Set 再 Schedule. 保证 Run 的时候不漏 task. AddDelay 函数成功，则必须保证后续在重试时间范围内有回调产生
	// 如果在 Set 与 Schedule 之间崩溃，靠 backfill 清除多余的无效数据
	db.Delay().Save(ctx, id, timePoint)
	Schedule([]*core.Task{task}, timePoint)
	db.Delay().UpdateScheCnt(ctx, id, 1)
}

func backFillClearDelay(ctx context.Context) {
	db.Delay().ClearScheCntLQ(ctx, 0)
}
