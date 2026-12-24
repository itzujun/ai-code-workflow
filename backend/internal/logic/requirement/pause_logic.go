package requirement

import (
	"context"

	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type PauseLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewPauseLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PauseLogic {
	return &PauseLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// Pause 停止正在执行的 AI 任务并保留进度，之后可以继续。
func (l *PauseLogic) Pause(req *types.RequirementIdReq) error {
	running, err := l.svcCtx.Store.PauseQueued(l.ctx, req.Id)
	if err != nil {
		return mapError(err)
	}
	if running {
		l.svcCtx.Worker.PauseRequirement(req.Id)
	}
	return nil
}
