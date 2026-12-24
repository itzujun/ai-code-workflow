// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package requirement

import (
	"context"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListRepoCasesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListRepoCasesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListRepoCasesLogic {
	return &ListRepoCasesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListRepoCasesLogic) ListRepoCases(req *types.RepoIdReq) (*types.RepoCasesResp, error) {
	items, err := l.svcCtx.Store.RepoCases(l.ctx, req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	resp := &types.RepoCasesResp{Items: make([]types.RepoCase, 0, len(items))}
	for _, c := range items {
		item := types.RepoCase{RequirementId: c.RequirementId, RequirementTitle: c.RequirementTitle,
			RequirementStatus: c.RequirementStatus, Case: types.TestCase(c.TestCase), Runs: []types.CaseRun{}}
		for _, r := range c.Runs {
			item.Runs = append(item.Runs, types.CaseRun{Result: r.Result, Note: r.Note, CommitSha: r.CommitSha,
				Author: r.Author, CreatedAt: r.CreatedAt.Format(time.RFC3339)})
		}
		resp.Items = append(resp.Items, item)
	}
	return resp, nil
}
