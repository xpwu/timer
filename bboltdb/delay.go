package bboltdb

import (
	"context"
	"github.com/xpwu/timer/core"
)

type Delay struct {
}

func (d *Delay) Save(ctx context.Context, id string, timePoint core.UnixTimeSecond) {
	//TODO implement me
	panic("implement me")
}

func (d *Delay) UpdateScheCnt(ctx context.Context, id string, scheCnt int) {
	//TODO implement me
	panic("implement me")
}

func (d *Delay) Get(ctx context.Context, id string) (timePoint core.UnixTimeSecond, scheCnt int, exist bool) {
	//TODO implement me
	panic("implement me")
}

func (d *Delay) Delete(ctx context.Context, id string) {
	//TODO implement me
	panic("implement me")
}

func (d *Delay) ClearScheCntLQ(ctx context.Context, scheCnt int) {
	//TODO implement me
	panic("implement me")
}

func (d *Delay) Latest(ctx context.Context) (id string) {
	//TODO implement me
	panic("implement me")
}

func (d *Delay) Clear(ctx context.Context) {
	//TODO implement me
	panic("implement me")
}

func NewDelay(ctx context.Context, db *DB) (*Delay, error) {
	return &Delay{}, nil
}
