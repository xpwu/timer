package db

import (
	"context"
	"github.com/xpwu/timer/core"
)

const InValidTimePoint = -1

type DelayDBer interface {
	// Set 覆盖旧数据
	Set(ctx context.Context, id string, timePoint core.UnixTimeSecond)
	// Get 如果不存在，返回 -1
	Get(ctx context.Context, id string) core.UnixTimeSecond
	Delete(ctx context.Context, id string)
}

var delay DelayDBer

func Delay() DelayDBer {
	return delay
}
