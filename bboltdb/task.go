package bboltdb

import (
	"context"
	"github.com/xpwu/timer/core"
	"github.com/xpwu/timer/core/db"
)

type Task struct {
}

func (t *Task) Add(runtime core.UnixTimeSecond, tasks []*core.Task) {
	//TODO implement me
	panic("implement me")
}

func (t *Task) Delete(runtime core.UnixTimeSecond) {
	//TODO implement me
	panic("implement me")
}

func (t *Task) All(ctx context.Context, start, end core.UnixTimeSecond) db.TaskIterator {
	//TODO implement me
	panic("implement me")
}

func (t *Task) First(ctx context.Context) core.UnixTimeSecond {
	//TODO implement me
	panic("implement me")
}

func NewTask(ctx context.Context, db *DB) (*Task, error) {
	return &Task{}, nil
}
