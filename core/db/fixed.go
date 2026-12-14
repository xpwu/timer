package db

import (
	"context"
	"math"
)

// FixedDBer 所有接口都可能并发
// 所有接口出现服务不可运行的异常，直接 panic
type FixedDBer interface {
	LatestVersion(ctx context.Context) uint64
	// Save latestVersion >= version 什么也不改变
	Save(ctx context.Context, cronTimeStrs []string, version uint64) (oldVersion, nowVersion uint64)
	Get(ctx context.Context, version uint64) []string
	DelLessThan(ctx context.Context, version uint64)

	// Exist 最新版本中是否存在 id
	Exist(id string) bool

	// MarkSyncing version = math.MaxUint64: full sync; else: delta sync
	// version 必须要大于 oldSyncingVersion 才能修改，否则不做出修改，full sync 是优先级最高的
	MarkSyncing(ctx context.Context, version uint64)
	// NeedSyncing version = math.MaxUint64: full sync; else: delta sync
	NeedSyncing(ctx context.Context) (version uint64, need bool)
	// ClearSyncingAndMarkSynced 清除所有的同步标记并标记最后同步完的 version
	ClearSyncingAndMarkSynced(ctx context.Context, version uint64)
	// LatestSynced 获取最后同步的版本
	LatestSynced(ctx context.Context) (version uint64)

	// Clear 清除所有存储的fixed 及 标记量
	Clear(ctx context.Context)
}

type FixedDB struct {
	FixedDBer
}

func (f *FixedDB) MarkFullSyncing(ctx context.Context) {
	f.MarkSyncing(ctx, math.MaxUint64)
}

func (f *FixedDB) NeedFullSyncing(ctx context.Context) bool {
	v, need := f.NeedSyncing(ctx)
	return need && v == math.MaxUint64
}

func (f *FixedDB) IsFullSyncing(version uint64, need bool) bool {
	return need && version == math.MaxUint64
}

var fixedDB *FixedDB

func SetFixed(dber FixedDBer) {
	fixedDB = &FixedDB{dber}
}

func Fixed() *FixedDB {
	return fixedDB
}
