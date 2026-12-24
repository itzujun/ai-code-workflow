package knowledge

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CancelKnowledgeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCancelKnowledgeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelKnowledgeLogic {
	return &CancelKnowledgeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CancelKnowledgeLogic) CancelKnowledge(req *types.RepoIdReq) error {
	if err := l.svcCtx.Store.CancelKnowledge(l.ctx, req.Id); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.CancelKnowledge(req.Id)
	return nil
}
