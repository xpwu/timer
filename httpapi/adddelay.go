package httpapi

import (
	"context"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/go-tinyserver/api"
	"github.com/xpwu/timer/core"
	"github.com/xpwu/timer/core/task"
)

type addDelayRequest struct {
	TimePoint core.UnixTimeSecond `json:"time"`
	Id        string              `json:"id"`
}

// APIAddDelay 多次调用同一个 id, 以最后一次调用时的 timePoint 为准
func (s *suite) APIAddDelay(ctx context.Context, request *addDelayRequest) *api.EmptyResponse {
	ctx, logger := log.WithCtx(ctx)
	logger.Debug(fmt.Sprintf("id=%s, timepoint=%d", request.Id, request.TimePoint))

	task.AddDelay(ctx, request.Id, request.TimePoint)
	return &api.EmptyResponse{}
}
