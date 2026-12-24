package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SendMessageLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSendMessageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendMessageLogic {
	return &SendMessageLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SendMessageLogic) SendMessage(req *types.SendMessageReq) error {
	content, err := cleanText("消息", req.Content, maxTextLen)
	if err != nil {
		return err
	}
	if err := l.svcCtx.Store.AddMessage(l.ctx, req.Id, auth.User(l.ctx).Id, content); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.Notify()
	return nil
}
