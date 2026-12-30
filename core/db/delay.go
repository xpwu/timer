package db

import (
	"context"
	"github.com/xpwu/timer/core"
)

type DelayDBer interface {
	// Save id 相同，覆盖旧数据；没有则添加；无论新增还是覆盖都设置 scheCnt = 0。
	// 如果 id 与 timePoint 都相同，不做任何操作，也不重置 scheCnt
	Save(ctx context.Context, id string, timePoint core.UnixTimeSecond)
	// UpdateScheCnt id 存在且 scheCnt>old_scheCnt 才有修改效果
	UpdateScheCnt(ctx context.Context, id string, scheCnt int)
	Get(ctx context.Context, id string) (timePoint core.UnixTimeSecond, scheCnt int, exist bool)
	// Delete 删除所有与 id 相关的数据
	Delete(ctx context.Context, id string)
	// ClearScheCntLQ 清除所有调度次数小于或等于 scheCnt 的数据
	ClearScheCntLQ(ctx context.Context, scheCnt int)
	// Latest 目前库里面最新的一条：timePoint最大且id最大(按照字母序，timePoint相同时)，没有数据就返回 ""
	Latest(ctx context.Context) (id string)
	Clear(ctx context.Context)
}

var delay DelayDBer

func Delay() DelayDBer {
	return delay
}

func SetDelay(db DelayDBer) {
	delay = db
}
