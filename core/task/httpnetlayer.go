package task

import (
	"context"
	"errors"
	"fmt"
	"github.com/xpwu/go-httpclient/httpc"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/timer/core"
	"net/url"
	"time"
)

type Response struct {
}

type HttpNetLayer struct {
}

func (h *HttpNetLayer) doOne(ctx context.Context, r *Request, url string) (err error) {
	ctx, logger := log.WithCtx(ctx)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	err = httpc.Send(ctx, url, httpc.WithStructBodyToJson(r))
	if err != nil {
		logger.Warning(err)
		return
	}

	return
}

func (h *HttpNetLayer) Send(ctx context.Context, req *Request) (err error) {
	ctx, logger := log.WithCtx(ctx)

	logger.PushPrefix(fmt.Sprintf("send: %s", req))

	for _, url_ := range core.Config.SendToUrls {
		logger.PushPrefix(fmt.Sprintf("to: %s", url_))
		log.Debug("start")
		err = h.doOne(ctx, req, url_)
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Timeout() {
			time.Sleep(1 * time.Second)
			err = h.doOne(ctx, req, url_)
		}
		if ctx.Err() == context.Canceled {
			logger.Warning("canceled")
			return context.Canceled
		}
		if err == nil {
			logger.Info("succeed")
			return
		}
		logger.PopPrefix()
	}

	logger.Error("failed")

	return ErrSendFailed
}
