package bboltdb

import (
	"context"
	"github.com/xpwu/timer/core"
)

type Fixed struct {
}

func (f *Fixed) LatestVersion(ctx context.Context) uint64 {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) Save(ctx context.Context, cronTimeStrs []string, version uint64) (oldVersion, nowVersion uint64) {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) Get(ctx context.Context, version uint64) []string {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) SetRunInfo(ctx context.Context, cronTimeStr string, runPoint core.UnixTimeSecond, retry int) {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) GetRunInfo(ctx context.Context, cronTimeStr string) (runPoint core.UnixTimeSecond, retry int, exist bool) {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) DelLessThan(ctx context.Context, version uint64) {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) MarkScheduled(ctx context.Context, version uint64) {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) LatestScheduled(ctx context.Context) (version uint64) {
	//TODO implement me
	panic("implement me")
}

func (f *Fixed) Clear(ctx context.Context) {
	//TODO implement me
	panic("implement me")
}

func NewFixed(ctx context.Context, db *DB) (*Fixed, error) {
	return &Fixed{}, nil
}
