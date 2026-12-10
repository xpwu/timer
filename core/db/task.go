package db

import (
	"context"
	"github.com/xpwu/timer/core"
)

type TaskIterator interface {
	// Next 第一次也必须调用 Next, Current() 才会有值。迭代完数据库中已有的值或者有错，返回 false
	// 如果 ctx.Cancelled, Err() 将返回此错误
	Next(ctx context.Context) (ok bool)
	// Current tasks 不会为空，runtime tasks需要被调度的时刻
	Current() (tasks []core.Task, runtime core.UnixTimeSecond)
	// Err 如果 context.Canceled, Err() 将返回此错误
	// nil if no error has occurred.
	Err() error
	Release()
}

type TaskDBer interface {
	// All [start, end) 并发安全
	All(ctx context.Context, start, end core.UnixTimeSecond) TaskIterator
	// Add runtime tasks需要被调度的时刻，runtime + task.Id 是一个任务的唯一标识，相同标识的任务需要去重
	Add(runtime core.UnixTimeSecond, tasks []core.Task)
	// Delete 迭代的过程中，也可能执行 Delete
	Delete(runtime core.UnixTimeSecond)
	First(ctx context.Context) core.UnixTimeSecond
}

var task TaskDBer

func Task() TaskDBer {
	return task
}
