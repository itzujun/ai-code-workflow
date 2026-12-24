package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ApproveLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewApproveLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ApproveLogic {
	return &ApproveLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ApproveLogic) Approve(req *types.ApproveReq) error {
	if err := l.svcCtx.Store.Approve(l.ctx, req.Id, auth.User(l.ctx).Id, req.DocumentId); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.Notify()
	return nil
}
