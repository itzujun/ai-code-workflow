package repo

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/detect"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

// defaultRiskRules 命中的路径会把需求提升到 L3。
var defaultRiskRules = []string{"migration", "auth", "permission", "payment", "deploy", ".github/workflows"}

const (
	maxCommandLen = 2000
	maxRiskRules  = 100
	maxRuleLen    = 200
)

func toRepo(r *store.Repo) (*types.Repo, error) {
	rules := []string{}
	if err := json.Unmarshal([]byte(r.RiskRules), &rules); err != nil {
		return nil, apperr.Internal(err)
	}
	out := &types.Repo{
		Id: r.Id, GitUrl: r.GitUrl, CanonicalUrl: r.CanonicalUrl, Kind: r.Kind,
		DefaultBranch: r.DefaultBranch, LocalPath: r.LocalPath,
		CloneStatus: r.CloneStatus, CloneError: r.CloneError,
		BuildCmd: r.BuildCmd, LintCmd: r.LintCmd, TestCmd: r.TestCmd, ScanCmd: r.ScanCmd,
		RiskRules: rules, CommitDocs: r.CommitDocs,
		CreatedAt: r.CreatedAt.Format(time.RFC3339), UpdatedAt: r.UpdatedAt.Format(time.RFC3339),
	}
	if r.CloneStatus == store.CloneReady {
		s := detect.Suggest(r.LocalPath)
		out.Suggested = types.SuggestedCommands{BuildCmd: s.Build, LintCmd: s.Lint, TestCmd: s.Test, ScanCmd: s.Scan}
	}
	return out, nil
}

func mapStoreError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return apperr.NotFound("repo_not_found", "仓库不存在")
	case errors.Is(err, store.ErrExists):
		return apperr.Conflict("repo_exists", "该仓库已经添加过")
	case errors.Is(err, store.ErrState):
		return apperr.Conflict("clone_not_retryable", "只有克隆失败或空仓库可以重试")
	default:
		return apperr.Internal(err)
	}
}

func cleanCommands(cmds ...*string) error {
	for _, c := range cmds {
		*c = strings.TrimSpace(*c)
		if len(*c) > maxCommandLen || strings.ContainsRune(*c, 0) {
			return apperr.BadRequest("invalid_command", "检查命令过长或包含无效字符")
		}
	}
	return nil
}

func cleanRules(in []string) ([]string, error) {
	out := []string{}
	for _, r := range in {
		r = strings.TrimSpace(r)
		if r == "" || slices.Contains(out, r) {
			continue
		}
		if len(r) > maxRuleLen || strings.ContainsRune(r, 0) {
			return nil, apperr.BadRequest("invalid_risk_rule", "风险路径规则过长或包含无效字符")
		}
		out = append(out, r)
	}
	if len(out) > maxRiskRules {
		return nil, apperr.BadRequest("too_many_risk_rules", "风险路径规则最多 100 条")
	}
	return out, nil
}
