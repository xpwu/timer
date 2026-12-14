package task

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/robfig/cron/v3"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"github.com/xpwu/timer/core/db"
	"time"
)

type fixedRunner struct {
	task    core.Task
	runtime core.UnixTimeSecond
}

func createFRunner(task core.Task, runtime core.UnixTimeSecond) Runner {
	return &fixedRunner{
		task:    task,
		runtime: runtime,
	}
}

func init() {
	RegisterRunner(core.FixedType, createFRunner)
}

type fixedData struct {
	TryCount  int                 `json:"try"`
	TimePoint core.UnixTimeSecond `json:"tp"`

	cron.SpecSchedule
	// json:"Location" 覆盖嵌套的 Location 域
	LocationStr string `json:"Location"`
	RawString   string `json:"raw"`
}

func (f *fixedData) ToBytes() []byte {
	r, err := json.Marshal(f)
	if err != nil {
		panic(err)
	}

	return r
}

func fixedFromBytes(b []byte) *fixedData {
	f := &fixedData{}
	err := json.Unmarshal(b, f)
	if err != nil {
		panic(err)
	}
	f.Location, err = time.LoadLocation(f.LocationStr)
	if err != nil {
		panic(err)
	}
	return f
}

func (r *fixedRunner) Run(ctx context.Context, net NetLayer) {
	d := fixedFromBytes(r.task.Data)
	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix(fmt.Sprintf("run fixed. id=%s, cron=%s, timepoint=%d", r.task.Id, d.RawString, d.TimePoint))

	logger.Debug("start")

	// 已经删除
	if !db.Fixed().Exist(r.task.Id) {
		logger.Debug("task has been deleted")
		return
	}

	req := &Request{
		TimePoint: d.TimePoint,
		Id:        r.task.Id,
		Ty:        core.FixedType,
	}

	err := net.Send(ctx, req)
	if err == nil {
		logger.Error(err)
	}

	retryTime := ReTryDuration[len(ReTryDuration)-1]
	retryCnt := d.TryCount + 1
	if retryCnt < len(ReTryDuration) {
		retryTime = ReTryDuration[retryCnt]
	}
	nextRetry := time.Now().Add(retryTime)

	// 增加一个小的偏移，预防端点处的可能bug
	nextCron := d.SpecSchedule.Next(time.Unix(d.TimePoint, 1000))
	next := nextCron.Unix()

	if retryCnt >= MaxReTryTimes {
		// 超过最大次数，不再重试
		logger.Warning("discard because of exceeding max retries(~20day)")
		logger.Debug(fmt.Sprintf("add next crontab, timepoint=%d", next))
	} else if nextRetry.Before(nextCron) && err != nil {
		// Send失败 && 下一次重试在下一次cron之前，就再次重试
		next = nextRetry.Unix()
		logger.Debug(fmt.Sprintf("add next retry, timepoint=%d", next))
	} else {
		logger.Debug(fmt.Sprintf("add next crontab, timepoint=%d", next))
	}

	d.TryCount = 0
	d.TimePoint = next
	r.task.Data = d.ToBytes()
	Schedule([]core.Task{r.task}, next)

	logger.Info("end")
	// todo 删除失败情况下，会出现两个同样的任务
}
