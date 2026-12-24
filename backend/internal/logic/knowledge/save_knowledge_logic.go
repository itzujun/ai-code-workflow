package knowledge

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/pipeline"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SaveKnowledgeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSaveKnowledgeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveKnowledgeLogic {
	return &SaveKnowledgeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SaveKnowledgeLogic) SaveKnowledge(req *types.SaveKnowledgeReq) error {
	if err := pipeline.ValidateKnowledge(req.Content); err != nil {
		return apperr.BadRequest("invalid_document", err.Error())
	}
	err := l.svcCtx.Store.EditKnowledge(l.ctx, req.Id, auth.User(l.ctx).Id, req.BaseId, req.Topic, req.Content)
	if err != nil {
		return mapError(err)
	}
	return nil
}
