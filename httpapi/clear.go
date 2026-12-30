package httpapi

import (
	"context"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/go-tinyserver/api"
	"github.com/xpwu/timer/core/db"
	"github.com/xpwu/timer/core/task"
)

type clearReq struct {
	Type task.ReqType `json:"type"`
}

func (s *suite) APIClear(ctx context.Context, request *clearReq) *api.EmptyResponse {
	ctx, logger := log.WithCtx(ctx)

	switch request.Type {
	case task.FixedReq:
		logger.PushPrefix("clear fixed")
		db.Fixed().Clear(ctx)
	case task.DelayReq:
		logger.PushPrefix("clear delay")
		db.Delay().Clear(ctx)
	default:
		err := fmt.Errorf("unsupport args---type:%d", request.Type)
		logger.Error(err)
		s.Req.Terminate(err)
	}

	return &api.EmptyResponse{}
}
