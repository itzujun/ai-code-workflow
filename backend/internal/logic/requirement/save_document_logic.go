package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/pipeline"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SaveDocumentLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSaveDocumentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveDocumentLogic {
	return &SaveDocumentLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SaveDocumentLogic) SaveDocument(req *types.SaveDocumentReq) error {
	check := func(docType string) error {
		if err := pipeline.ValidateDocument(docType, req.Content); err != nil {
			return apperr.BadRequest("invalid_document", err.Error())
		}
		return nil
	}
	if err := l.svcCtx.Store.SaveUserEdit(l.ctx, req.Id, auth.User(l.ctx).Id, req.BaseId, req.Content, check); err != nil {
		return mapError(err)
	}
	return nil
}
