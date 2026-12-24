package db

import (
	"context"
	"github.com/xpwu/timer/core"
)

// FixedDBer 所有接口都可能并发
// 所有接口出现服务不可运行的异常，直接 panic
type FixedDBer interface {
	// LatestVersion 如果没有数据，返回0
	LatestVersion(ctx context.Context) uint64
	// Save latestVersion >= version 什么也不改变
	// 新加入的 cronTimeStr 默认 RunInfo 为 (0, 0)
	Save(ctx context.Context, cronTimeStrs []string, version uint64) (oldVersion, nowVersion uint64)
	// Get 如果没有此版本的数据，返回 []
	Get(ctx context.Context, version uint64) []string

	// SetRunInfo runPoint>old_runPoint || (runPoint==old_runPoint && retry>old_retry) 才能真正修改数据
	// 如果最新 version 的 cronTimeStrs 中不存在 cronTimeStr，无任何效果
	SetRunInfo(ctx context.Context, cronTimeStr string, runPoint core.UnixTimeSecond, retry int)
	// GetRunInfo 如果最新 version 的 cronTimeStrs 中不存在 cronTimeStr，exist = false
	GetRunInfo(ctx context.Context, cronTimeStr string) (runPoint core.UnixTimeSecond, retry int, exist bool)

	// DelLessThan 删除所有仅存在于小于 version 版本中的 cronTimeStrs 条目以及其每一条 cronTimeStr 相关的数据
	DelLessThan(ctx context.Context, version uint64)

	// MarkScheduled 标记最后调度完的 version, version 存在且大于库中的 scheduledVersion 才有效果
	MarkScheduled(ctx context.Context, version uint64)
	// LatestScheduled 获取最后已调度的版本，如果没有数据，返回0
	LatestScheduled(ctx context.Context) (version uint64)

	// Clear 清除所有存储的fixed 及 标记量
	Clear(ctx context.Context)
}

var fixedDB FixedDBer

func SetFixed(dber FixedDBer) {
	fixedDB = dber
}

func Fixed() FixedDBer {
	return fixedDB
}
