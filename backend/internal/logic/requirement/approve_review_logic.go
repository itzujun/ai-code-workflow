package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ApproveReviewLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewApproveReviewLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ApproveReviewLogic {
	return &ApproveReviewLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ApproveReviewLogic) ApproveReview(req *types.ApproveReviewReq) error {
	if err := checkTarget(l.ctx, l.svcCtx.Store, req.Id, req.TargetBranch); err != nil {
		return err
	}
	if err := l.svcCtx.Store.ApproveReview(l.ctx, req.Id, auth.User(l.ctx).Id, req.CommitSha, req.TargetBranch, req.AcceptRisk); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.Notify()
	return nil
}
