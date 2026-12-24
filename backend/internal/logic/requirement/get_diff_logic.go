package requirement

import (
	"context"
	"strings"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

// 改动过大时只返回前面的部分，避免页面卡顿。
const maxPatchLen = 1 << 20

type GetDiffLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetDiffLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetDiffLogic {
	return &GetDiffLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetDiffLogic) GetDiff(req *types.RequirementIdReq) (*types.DiffResp, error) {
	r, err := l.svcCtx.Store.GetRequirement(l.ctx, req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	resp := &types.DiffResp{Files: []types.DiffFile{}}
	if r.BaseSha == "" || r.BaseSha == r.HeadSha {
		return resp, nil
	}
	// 提交保存在仓库中，不依赖需求的 worktree。
	files, err := gitops.DiffStat(l.ctx, r.RepoPath, r.BaseSha, r.HeadSha)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	for _, f := range files {
		resp.Files = append(resp.Files, types.DiffFile(f))
	}
	patch, err := gitops.Diff(l.ctx, r.RepoPath, r.BaseSha, r.HeadSha)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(patch) > maxPatchLen {
		patch, resp.Truncated = patch[:maxPatchLen], true
	}
	resp.Patch = strings.ToValidUTF8(patch, "\uFFFD")
	return resp, nil
}
