package httpapi

import (
	"context"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core/task"
)

type setFixedReq struct {
	// * * * * *  (linux crontab)
	CronTimes []string `json:"crontimes"`
	Version   uint64   `json:"ver"`
}

type setFixedRes struct {
	OldVersion uint64 `json:"oldver"`
	NowVersion uint64 `json:"nowver"`
	OK         bool   `json:"ok"`
	ErrString  string `json:"errstring"`
}

func (s *suite) APISetFixed(ctx context.Context, request *setFixedReq) *setFixedRes {
	ctx, logger := log.WithCtx(ctx)

	res := &setFixedRes{}

	old, now, err := task.SetFixed(ctx, request.CronTimes, request.Version)
	if err == nil {
		res.OK = true
		res.NowVersion = now
		res.OldVersion = old
		logger.Info("succeed")
	} else {
		res.OK = false
		res.ErrString = err.CronTimeStr
		logger.Error("failed. err: " + res.ErrString)
	}

	return res
}
