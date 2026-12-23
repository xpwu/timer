package task

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"github.com/xpwu/timer/core/db"
	"sync"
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

// rwLock 为了实现 Run 与 AddDelay 之间逻辑的可靠性
var rwLock = sync.RWMutex{}

func (r *delayRunner) Run(ctx context.Context, net NetLayer) {
	d := delayFromBytes(r.task.Data)

	ctx, logger := log.WithCtx(ctx)
	logger.PushPrefix(fmt.Sprintf("run delay. id=%s, timepoint=%d", r.task.Id, d.TimePoint))

	// DelayDB 还没写入的时候，就被调度了，需要等待写入结束
	rwLock.RLock()
	lastTp := db.Delay().Get(ctx, r.task.Id)
	rwLock.RUnlock()
	// id 对应的 TimePoint 已经被重置或者已删除
	if lastTp != d.TimePoint || lastTp == db.InValidTimePoint {
		logger.Debug(fmt.Sprintf("schedulerId=%s has been deleted from DelayTasksDB", r.task.Id))
		return
	}

	req := &Request{
		TimePoint: d.TimePoint,
		Id:        r.task.Id,
		Ty:        core.DelayType,
	}

	err := net.Send(ctx, req)
	if err == nil {
		db.Delay().Delete(ctx, r.task.Id)
		logger.Info("succeed")
		return
	}

	// retry, 超过最大重试次数，直接放弃
	retryCnt := d.TryCount + 1
	if retryCnt >= MaxReTryTimes {
		logger.Warning("discard because of exceeding max retries(~20day)")
		db.Delay().Delete(ctx, r.task.Id)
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
	}

	task := &core.Task{
		TaskId: core.TaskId{
			Id:   id,
			Type: core.DelayType,
		},
		Data: data.toBytes(),
	}

	// 要求：AddDelay 成功，则必须后续能成功 Run；如果 AddDelay 失败，也允许实际写入成功，后续产生回调，靠回调服务器的幂等保证。
	// 锁住，防止在还没有写入 DelayDB 的情况，就被调度了
	// AddDelay 成功，则后续必须要能正常调度以及回调逻辑服务器；如果不加锁，则可能出现 AddDelay 成功了，但没有正常 Run;
	// 如果先写 DelayDB, 再 Schedule, 可能出现在 DelayDB 多了一条不会被调度的数据，此时 AddDelay 也会失败，所以不影响逻辑，也是一条可选方案
	// 此处选择先使用锁的方式
	rwLock.Lock()
	Schedule([]*core.Task{task}, timePoint)
	db.Delay().Set(ctx, id, timePoint)
	rwLock.Unlock()
}
