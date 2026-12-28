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
	task    *core.Task
	runtime core.UnixTimeSecond
}

func (r *fixedRunner) LogString() string {
	return fmt.Sprintf("fixedRunner[id=%s,runtime=%ds]", r.task.Id, r.runtime)
}

func createFRunner(task *core.Task, runtime core.UnixTimeSecond) Runner {
	return &fixedRunner{
		task:    task,
		runtime: runtime,
	}
}

func init() {
	RegisterRunner(core.FixedType, createFRunner)
	AddBackFiller(backFillSchedulerFixed)
	RegisterRecSeqF(func(ctx context.Context) int64 {
		return int64(db.Fixed().LatestVersion(ctx))
	})
}

type fixedData struct {
	TryCount  int                 `json:"try"`
	TimePoint core.UnixTimeSecond `json:"tp"`

	*cron.SpecSchedule
	// json:"Location" 覆盖嵌套的 Location 域
	LocationStr string `json:"Location"`
	RawString   string `json:"raw"`
}

func (f *fixedData) ToBytes(ctx context.Context) []byte {
	ctx, logger := log.WithCtx(ctx)
	r, err := json.Marshal(f)
	// 这里出错，应该是代码级别的错误，需要提前排除
	if err != nil {
		logger.Error(fmt.Sprintf("fixedData.ToBytes error. %v", err))
		panic(err)
	}

	return r
}

func fixedFromBytes(b []byte) (*fixedData, error) {
	f := &fixedData{}
	err := json.Unmarshal(b, f)
	if err != nil {
		return nil, err
	}
	f.Location, err = time.LoadLocation(f.LocationStr)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func sendFixedTask(ctx context.Context, d *fixedData,
	net NetLayer) (next core.UnixTimeSecond, newTryCnt int, addNext bool) {
	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix(fmt.Sprintf("cron=%s, timepoint=%d", d.RawString, d.TimePoint))

	runPoint, retry, exist := db.Fixed().GetRunInfo(ctx, d.RawString)

	// TimePoint 与 TryCount 一起形成任务执行的检查点，只有 TimePoint.TryCount 大于数据库存储的已执行点时，才能执行
	if !exist {
		logger.Debug("task has been deleted")
		return 0, 0, false
	}
	if d.TimePoint < runPoint || (d.TimePoint == runPoint && d.TryCount < retry) {
		logger.Debug("task has been run")
		return 0, 0, false
	}

	req := &Request{
		TimePoint: d.TimePoint,
		Id:        d.RawString,
		Ty:        FixedReq,
	}

	err := net.Send(ctx, req)
	if err != nil {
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
	next = nextCron.Unix()

	if retryCnt >= MaxReTryTimes {
		// 超过最大次数，不再重试
		logger.Warning("discard because of exceeding max retries(~20day)")
		logger.Debug(fmt.Sprintf("add next crontab, timepoint=%d", next))
		retryCnt = 0
	} else if nextRetry.Before(nextCron) && err != nil {
		// Send失败 && 下一次重试在下一次cron之前，就再次重试
		next = nextRetry.Unix()
		logger.Debug(fmt.Sprintf("add next retry, timepoint=%d", next))
	} else {
		logger.Debug(fmt.Sprintf("add next crontab, timepoint=%d", next))
		retryCnt = 0
	}

	return next, retryCnt, true
}

func reBuildFixedTask(ctx context.Context, cronTimeStr string) (d *fixedData, addNext bool) {
	ctx, logger := log.WithCtx(ctx)
	sche, err := cron.ParseStandard(cronTimeStr)
	if err != nil {
		logger.Error(fmt.Sprintf("cron.ParseStandard error. the fixed task will be deleted. %v", err))
		return nil, false
	}
	spec, ok := sche.(*cron.SpecSchedule)
	if !ok {
		logger.Error("cron.ParseStandard().(*cron.SpecSchedule) error. the fixed task will be deleted.")
		return nil, false
	}

	// 取下一次的时间
	next := spec.Next(time.Now()).Unix()
	d = &fixedData{
		TryCount:     0,
		TimePoint:    next,
		SpecSchedule: spec,
		LocationStr:  spec.Location.String(),
		RawString:    cronTimeStr,
	}

	return d, true
}

func (r *fixedRunner) Run(ctx context.Context, net NetLayer) {
	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix(fmt.Sprintf("run fixed. id=%s", r.task.Id))
	logger.Debug("start")

	addNext := false

	d, err := fixedFromBytes(r.task.Data)
	if err != nil {
		logger.Error(fmt.Sprintf("parse db's data error, rebuild the fixed task. %v", err))
		// 当前 r.task.Id 就是 cronTimeStr, 直接使用 r.task.Id 重建
		d, addNext = reBuildFixedTask(ctx, r.task.Id)
	} else {
		d.TimePoint, d.TryCount, addNext = sendFixedTask(ctx, d, net)
	}

	if !addNext {
		return
	}

	r.task.Data = d.ToBytes(ctx)

	// 必须先 Schedule，再 SetRunInfo.
	// 如果 Schedule 成功前异常退出，按照 Runner 的约定，后续会再次执行同一个任务，任务不会漏执行，(但会重复执行，所以本函数需要幂等)
	// 如果 Schedule 成功后异常退出，新的 Task 的执行点是大于数据库的执行点，所以任务任然会接续下去，(但可能会被执行多次)
	// 如果 SetRunInfo 成功，则所有小于最新执行点的重复 Task 都不会被执行，会逐步收敛到一个 cronTimeStr 只有一个 Task 的情况。
	// 如果是先 SetRunInfo 再 Schedule，那么 SetRunInfo 与 Schedule 之间的崩溃将造成此 cronTimeStr 无法接续下去。
	Schedule([]*core.Task{r.task}, d.TimePoint)
	db.Fixed().SetRunInfo(ctx, d.RawString, d.TimePoint, d.TryCount)

	logger.Info("end")
}

type FixedParseErr struct {
	cronTimeStr string
}

func (f *FixedParseErr) Error() string {
	return fmt.Sprintf("%s parse error", f.cronTimeStr)
}

// SetFixed 支持并发
func SetFixed(ctx context.Context, cronTimeStrs []string,
	version uint64) (oldVersion, nowVersion uint64, e *FixedParseErr) {

	ctx, logger := log.WithCtx(ctx)

	// 预解析，检查 cronTimeStrs
	cronStrs := make([]string, 0, len(cronTimeStrs))
	cronStrSet := make(map[string]bool)
	for _, cronTimeStr := range cronTimeStrs {
		if cronStrSet[cronTimeStr] {
			continue
		}

		sche, err := cron.ParseStandard(cronTimeStr)
		if err != nil {
			logger.Error(fmt.Sprintf("parse error:%s, %v", cronTimeStr, err))
			return 0, 0, &FixedParseErr{cronTimeStr: cronTimeStr}
		}
		_, ok := sche.(*cron.SpecSchedule)
		if !ok {
			logger.Error(fmt.Sprintf("cron.ParseStandard().(*cron.SpecSchedule) error:%s, %v", cronTimeStr, err))
			return 0, 0, &FixedParseErr{cronTimeStr: cronTimeStr}
		}

		cronStrSet[cronTimeStr] = true
		cronStrs = append(cronStrs, cronTimeStr)
	}

	cronTimeStrs = cronStrs
	old, now := db.Fixed().Save(ctx, cronTimeStrs, version)

	// old == version: 已经设置过了； now != version：不是本次设置
	if old != version && now == version {
		backFillSchedulerFixed(ctx)
	}

	return old, now, nil
}

// backFillSchedulerFixed 支持并发
func backFillSchedulerFixed(ctx context.Context) {
	ctx, logger := log.WithCtx(ctx)

	latestSynced := db.Fixed().LatestScheduled(ctx)
	latestVer := db.Fixed().LatestVersion(ctx)
	if latestSynced == latestVer {
		return
	}

	oldStrs := db.Fixed().Get(ctx, latestSynced)
	oldStrSet := make(map[string]bool)
	for _, str := range oldStrs {
		oldStrSet[str] = true
	}

	cronTimeStrs := db.Fixed().Get(ctx, latestVer)

	for _, cronTimeStr := range cronTimeStrs {
		if oldStrSet[cronTimeStr] {
			continue
		}

		logger.PushPrefix("cronTimeStr=" + cronTimeStr)

		// 因为已经预检，这里仅是防御性代码
		sche, err := cron.ParseStandard(cronTimeStr)
		if err != nil {
			logger.Error(err)
			logger.PopPrefix()
			continue
		}
		spec, ok := sche.(*cron.SpecSchedule)
		if !ok {
			logger.Error("cron.ParseStandard().(*cron.SpecSchedule) error")
			logger.PopPrefix()
			continue
		}

		last := findLast(ctx, spec).Unix()
		d := &fixedData{
			TryCount:     0,
			TimePoint:    last,
			SpecSchedule: spec,
			LocationStr:  spec.Location.String(),
			RawString:    cronTimeStr,
		}
		task := &core.Task{
			TaskId: core.TaskId{
				Type: core.FixedType,
				Id:   cronTimeStr,
			},
			Data: d.ToBytes(ctx),
		}

		// 这里需要先 SetRunInfo 再 Schedule.
		// 必须要数据库先有这个 cronTimeStr 的信息，Runner 才能执行。一但 Schedule 就可能先于 Schedule 后续的逻辑被 Run，
		// 此时如果还没有 RunInfo, 那就漏任务了。但是目前 Save 后，有默认的初始 RunInfo，所以也可以不调用 SetRunInfo。
		// 但如果要调用 SetRunInfo，则必须在 Schedule 之前，保持初始化逻辑的一致性。
		// 如有任何崩溃，后续都会补偿执行 backFillSchedulerFixed
		db.Fixed().SetRunInfo(ctx, cronTimeStr, d.TimePoint, d.TryCount)
		Schedule([]*core.Task{task}, last)

		logger.PopPrefix()
	}

	db.Fixed().MarkScheduled(ctx, latestVer)
	db.Fixed().DelLessThan(ctx, latestVer)
}

func findLast(ctx context.Context, spec *cron.SpecSchedule) time.Time {
	ctx, logger := log.WithCtx(ctx)

	now := time.Now()
	next := spec.Next(now)
	next2 := spec.Next(next)
	// 等间隔推测
	// last0 = now + (- (next2 - next))
	last0 := now.Add(next.Sub(next2))
	last := spec.Next(last0)

	// 最多迭代 10 次
	for i := 0; i < 10; i++ {
		mayBeNext := spec.Next(last)
		if mayBeNext.Equal(next) {
			return last
		}
		if mayBeNext.Before(next) {
			last = mayBeNext
		}
		if mayBeNext.After(next) {
			// 增加查找范围
			last = last.Add(last.Sub(next2))
		}
	}

	logger.Warning("not find the fitting LastTime")
	// 没有找到合适的，就用等间隔方式计算上一次 time
	return spec.Next(last0)
}
