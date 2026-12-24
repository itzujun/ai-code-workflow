package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/logic/jobview"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListJobsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListJobsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListJobsLogic {
	return &ListJobsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListJobsLogic) ListJobs(req *types.RequirementIdReq) (*types.JobRunsResp, error) {
	runs, err := l.svcCtx.Store.JobRuns(l.ctx, req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	resp := &types.JobRunsResp{Items: make([]types.JobRun, 0, len(runs))}
	for _, r := range runs {
		resp.Items = append(resp.Items, types.JobRun{Id: r.Id, Type: r.Type, Status: r.Status, Error: r.Error,
			StartedAt: jobview.Time(r.StartedAt), FinishedAt: jobview.Time(r.FinishedAt), EventCount: r.EventCount})
	}
	return resp, nil
}
