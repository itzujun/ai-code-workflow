package requirement

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type MarkCaseLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewMarkCaseLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MarkCaseLogic {
	return &MarkCaseLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *MarkCaseLogic) MarkCase(req *types.MarkCaseReq) error {
	note := strings.TrimSpace(req.Note)
	if utf8.RuneCountInString(note) > 2000 || strings.ContainsRune(note, 0) {
		return apperr.BadRequest("invalid_text", "备注最多 2000 个字，且不能包含无效字符")
	}
	if note == "" && req.Result != "passed" {
		return apperr.BadRequest("note_required", "请填写失败或跳过的原因")
	}
	if err := l.svcCtx.Store.MarkCase(l.ctx, req.Id, auth.User(l.ctx).Id, req.Code, req.Result, note); err != nil {
		return mapError(err)
	}
	return nil
}
