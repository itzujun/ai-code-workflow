package requirement

import (
	"context"
	"slices"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/auth"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	repologic "github.com/itzujun/ai-code-workflow/backend/internal/logic/repo"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateRequirementLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreateRequirementLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateRequirementLogic {
	return &CreateRequirementLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreateRequirementLogic) CreateRequirement(req *types.CreateRequirementReq) (*types.Requirement, error) {
	title, err := cleanText("标题", req.Title, 200)
	if err != nil {
		return nil, err
	}
	desc, err := cleanText("需求描述", req.Description, maxTextLen)
	if err != nil {
		return nil, err
	}
	repo, err := repologic.ReadyRepo(l.ctx, l.svcCtx.Store, req.RepoId)
	if err != nil {
		return nil, err
	}
	unlock := gitops.Lock(repo.LocalPath)
	branches, err := gitops.Branches(l.ctx, repo.LocalPath)
	unlock()
	if err != nil {
		return nil, apperr.Conflict("git_failed", err.Error())
	}
	if !slices.Contains(branches, req.BaseBranch) {
		return nil, apperr.BadRequest("branch_not_found", "基准分支不存在，请重新选择")
	}
	work := strings.TrimSpace(req.WorkBranch)
	if work != "" {
		if !gitops.ValidBranchName(l.ctx, work) {
			return nil, apperr.BadRequest("invalid_branch", "工作分支名不符合 git 的命名规则")
		}
		if slices.Contains(branches, work) {
			return nil, apperr.Conflict("branch_exists", "工作分支在远程已经存在，请换一个名称")
		}
	}
	r, err := l.svcCtx.Store.CreateRequirement(l.ctx, store.NewRequirement{
		Title: title, Description: desc, TaskType: req.TaskType, RiskLevel: req.RiskLevel,
		RepoId: repo.Id, BaseBranch: req.BaseBranch, WorkBranch: work, UserId: auth.User(l.ctx).Id,
	})
	if err != nil {
		return nil, mapError(err)
	}
	l.svcCtx.Worker.Notify()
	return toRequirement(r), nil
}
