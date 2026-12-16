package db

import (
	"context"
	"github.com/xpwu/timer/core"
)

type TaskIterator interface {
	// Next 第一次也必须调用 Next, Current() 才会有值。迭代完数据库中已有的值或者有错，返回 false
	// 如果 ctx.Cancelled, Err() 将返回此错误
	// 迭代顺序：按照 runtime 从小到大的顺序迭代
	Next(ctx context.Context) (ok bool)
	// Current tasks 不会为空，tasks 返回所有应该在 runtime 执行的任务，相同 runtime 的所有任务必须一次返回
	Current() (tasks []*core.Task, runtime core.UnixTimeSecond)
	// Err 如果 context.Canceled, Err() 将返回此错误
	// nil if no error has occurred.
	Err() error
	Release()
}

type TaskDBer interface {
	// Add 多次添加相同的 runtime 如何存储不做要求，但是必须满足 TaskIterator 中 Current 的要求
	// 多次用相同的 runtime + TaskId 添加，以最后一次执行的为准
	Add(runtime core.UnixTimeSecond, tasks []*core.Task)
	// Delete 删除所有 runtime 等于指定值的 task. 迭代的过程中，也可能执行 Delete
	Delete(runtime core.UnixTimeSecond)

	// All [start, end) 并发安全
	All(ctx context.Context, start, end core.UnixTimeSecond) TaskIterator
	First(ctx context.Context) core.UnixTimeSecond
	Exist(ctx context.Context, task core.TaskId, after core.UnixTimeSecond) bool
}

var task TaskDBer

func Task() TaskDBer {
	return task
}
