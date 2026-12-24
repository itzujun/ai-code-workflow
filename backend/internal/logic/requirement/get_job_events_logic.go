package requirement

import (
	"context"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetJobEventsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetJobEventsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetJobEventsLogic {
	return &GetJobEventsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetJobEventsLogic) GetJobEvents(req *types.JobEventsReq) (*types.JobEventsResp, error) {
	events, err := l.svcCtx.Store.JobEvents(l.ctx, req.Id, req.JobId)
	if err != nil {
		return nil, mapError(err)
	}
	resp := &types.JobEventsResp{Items: make([]types.JobEvent, 0, len(events))}
	for _, e := range events {
		resp.Items = append(resp.Items, types.JobEvent{Id: e.Id, Content: e.Content, CreatedAt: e.CreatedAt.Format(time.RFC3339)})
	}
	return resp, nil
}
