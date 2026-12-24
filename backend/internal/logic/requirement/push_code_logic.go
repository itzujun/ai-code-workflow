package requirement

import (
	"context"
	"errors"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type PushCodeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewPushCodeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PushCodeLogic {
	return &PushCodeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// PushCode 提交并推送当前代码。
func (l *PushCodeLogic) PushCode(req *types.RequirementIdReq) error {
	var pushErr error
	// 推送失败不回滚已保存的提交记录，因此错误单独返回
	err := l.svcCtx.Store.WhileIdle(l.ctx, req.Id, func(ctx context.Context, r *store.Requirement) error {
		if r.Stage() != store.StageCode {
			return store.ErrState
		}
		pushErr = l.svcCtx.Pipeline.Publish(ctx, r)
		return nil
	})
	if err != nil {
		return mapError(err)
	}
	if errors.Is(pushErr, context.Canceled) {
		return apperr.Internal(pushErr)
	}
	if pushErr != nil {
		return apperr.Conflict("push_failed", pushErr.Error())
	}
	return nil
}
