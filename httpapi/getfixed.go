package httpapi

import (
	"context"
	"github.com/xpwu/timer/core/db"
)

type getFixedReq struct {
}

type getFixedRes struct {
	// * * * * *  (linux crontab)
	CronTimes []string `json:"crontimes"`
	Version   uint64   `json:"ver"`
}

func (s *suite) APIGetFixed(ctx context.Context, request *getFixedReq) *getFixedRes {
	res := &getFixedRes{}

	res.Version = db.Fixed().LatestVersion(ctx)
	res.CronTimes = db.Fixed().Get(ctx, res.Version)

	return res
}
