package knowledge

import (
	"errors"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
)

func mapError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return apperr.NotFound("not_found", "知识库内容不存在")
	case errors.Is(err, store.ErrBusy):
		return apperr.Conflict("busy", "知识库正在生成，请等它完成")
	case errors.Is(err, store.ErrState):
		return apperr.Conflict("invalid_state", "没有正在执行的任务")
	case errors.Is(err, store.ErrStale):
		return apperr.Conflict("stale_document", "内容已有新版本，请刷新后重新编辑")
	default:
		return apperr.Internal(err)
	}
}
