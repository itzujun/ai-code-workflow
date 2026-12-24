package knowledge

import (
	"context"

	repologic "github.com/itzujun/ai-code-workflow/backend/internal/logic/repo"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type GenerateKnowledgeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGenerateKnowledgeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GenerateKnowledgeLogic {
	return &GenerateKnowledgeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GenerateKnowledgeLogic) GenerateKnowledge(req *types.RepoIdReq) error {
	repo, err := repologic.ReadyRepo(l.ctx, l.svcCtx.Store, req.Id)
	if err != nil {
		return err
	}
	if err := l.svcCtx.Store.StartKnowledge(l.ctx, repo.Id); err != nil {
		return mapError(err)
	}
	l.svcCtx.Worker.Notify()
	return nil
}
