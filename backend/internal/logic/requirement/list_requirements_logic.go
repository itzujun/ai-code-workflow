package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListRequirementsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListRequirementsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListRequirementsLogic {
	return &ListRequirementsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListRequirementsLogic) ListRequirements() (*types.ListRequirementsResp, error) {
	items, err := l.svcCtx.Store.ListRequirements(l.ctx)
	if err != nil {
		return nil, mapError(err)
	}
	resp := &types.ListRequirementsResp{Items: make([]types.Requirement, 0, len(items))}
	for i := range items {
		resp.Items = append(resp.Items, *toRequirement(&items[i]))
	}
	return resp, nil
}
