package requirement

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

const maxTextLen = 20_000

func toRequirement(r *store.Requirement) *types.Requirement {
	return &types.Requirement{
		Id: r.Id, Title: r.Title, Description: r.Description, TaskType: r.TaskType, RiskLevel: r.RiskLevel, RiskReason: r.RiskReason,
		Status: r.Status, RepoId: r.RepoId, Repo: strings.TrimPrefix(r.Repo, "github.com/"),
		BaseBranch: r.BaseBranch, WorkBranch: r.WorkBranch, TargetBranch: r.TargetBranch, HeadSha: r.HeadSha, PushedSha: r.PushedSha, PrNumber: r.PrNumber, PrUrl: r.PrUrl, MergeSha: r.MergeSha, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt.Format(time.RFC3339), UpdatedAt: r.UpdatedAt.Format(time.RFC3339),
	}
}

func cleanText(name, s string, limit int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", apperr.BadRequest("empty_text", name+"不能为空")
	}
	if utf8.RuneCountInString(s) > limit || strings.ContainsRune(s, 0) {
		return "", apperr.BadRequest("invalid_text", fmt.Sprintf("%s最多 %d 个字，且不能包含无效字符", name, limit))
	}
	return s, nil
}

func mapError(err error) error {
	var ae *apperr.Error
	switch {
	case errors.As(err, &ae):
		return err
	case errors.Is(err, store.ErrNotFound):
		return apperr.NotFound("not_found", "需求或文档不存在")
	case errors.Is(err, store.ErrBusy):
		return apperr.Conflict("busy", "AI 正在处理，请等它完成")
	case errors.Is(err, store.ErrState):
		return apperr.Conflict("invalid_state", "当前阶段不能执行此操作，请刷新页面")
	case errors.Is(err, store.ErrStale):
		return apperr.Conflict("stale_document", "文档已有新版本，请刷新后重新查看")
	case errors.Is(err, store.ErrQuestions):
		return apperr.Conflict("open_questions", "还有待确认的问题，请先在对话中回答")
	case errors.Is(err, store.ErrNoTestCmd):
		return apperr.Conflict("test_cmd_required", "请先在仓库管理中填写测试命令，再确认技术方案")
	case errors.Is(err, store.ErrNoScanCmd):
		return apperr.Conflict("scan_cmd_required", "L3 需求要求安全扫描，请先在仓库管理中填写安全扫描命令")
	case errors.Is(err, store.ErrBranchInUse):
		return apperr.Conflict("branch_in_use", "工作分支已被其他需求使用，请换一个名称")
	case errors.Is(err, store.ErrNoReview):
		return apperr.Conflict("review_required", "请先完成当前代码的 AI 复审")
	case errors.Is(err, store.ErrManualCases):
		return apperr.Conflict("manual_cases", "还有自测用例没有通过，请先在“自测用例”中验证并标记")
	case errors.Is(err, store.ErrConfirmRisk):
		return apperr.Conflict("confirm_risk", "高风险改动或存在严重问题，请先确认已了解风险")
	case errors.Is(err, store.ErrNothingRetry):
		return apperr.Conflict("nothing_to_retry", "没有可以重试的任务")
	default:
		return apperr.Internal(err)
	}
}
