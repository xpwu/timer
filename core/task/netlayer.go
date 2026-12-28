package task

import (
	"context"
	"errors"
	"fmt"
	"github.com/xpwu/timer/core"
)

type ReqType int

const (
	FixedReq ReqType = iota
	DelayReq
	RecoverReq
)

// Request 回调接收服务器需要满足幂等
type Request struct {
	// TimePoint 此任务期望的执行时刻，如果 Ty == RecoverReq, TimePoint = the version of the fixed timer
	TimePoint core.UnixTimeSecond `json:"seq"`
	// id 为任务添加时的id，透传
	Id string  `json:"id"`
	Ty ReqType `json:"type"`
}

func (r Request) String() string {
	return fmt.Sprintf("{type:%s;id:%s;timepoint:%d}", r.Ty, r.Id, r.TimePoint)
}

var (
	ErrSendFailed = errors.New("send failed")
)

type NetLayer interface {
	// Send err = context.Canceled or ErrSendFailed
	Send(ctx context.Context, req *Request) (err error)
}
