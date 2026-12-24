package knowledge

import (
	"context"
	"encoding/json"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/gitops"
	repologic "github.com/itzujun/ai-code-workflow/backend/internal/logic/repo"
	"github.com/itzujun/ai-code-workflow/backend/internal/pipeline"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetKnowledgeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetKnowledgeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetKnowledgeLogic {
	return &GetKnowledgeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetKnowledgeLogic) GetKnowledge(req *types.RepoIdReq) (*types.KnowledgeResp, error) {
	repo, err := repologic.ReadyRepo(l.ctx, l.svcCtx.Store, req.Id)
	if err != nil {
		return nil, err
	}
	// 先读任务再读内容：任务显示完成时，读到的一定是完成后的内容。
	job, err := l.svcCtx.Store.KnowledgeJob(l.ctx, repo.Id)
	if err != nil {
		return nil, mapError(err)
	}
	docs, err := l.svcCtx.Store.Knowledge(l.ctx, repo.Id)
	if err != nil {
		return nil, mapError(err)
	}
	sha, err := gitops.RemoteHead(l.ctx, repo.LocalPath, repo.CurrentBranch)
	if err != nil {
		return nil, apperr.Conflict("git_failed", err.Error())
	}
	resp := &types.KnowledgeResp{Items: []types.KnowledgeDoc{}, Branch: repo.CurrentBranch, CurrentSha: sha, Usage: []types.Usage{}}
	usage, err := l.svcCtx.Store.KnowledgeUsage(l.ctx, repo.Id)
	if err != nil {
		return nil, mapError(err)
	}
	for _, u := range usage {
		resp.Usage = append(resp.Usage, types.Usage(u))
	}
	if job != nil {
		resp.Job = &types.Job{Type: job.Type, Status: job.Status, Error: job.Error, Progress: job.Progress}
	}
	for _, t := range pipeline.Topics {
		item := types.KnowledgeDoc{Topic: t.Key, Title: t.Title, Sources: []string{}}
		for _, d := range docs {
			if d.Topic != t.Key {
				continue
			}
			item.Id, item.Version, item.Content, item.Branch = d.Id, d.Version, d.Content, d.Branch
			item.CommitSha, item.Source, item.CreatedAt = d.CommitSha, d.Source, d.CreatedAt.Format(time.RFC3339)
			if err := json.Unmarshal([]byte(d.Sources), &item.Sources); err != nil {
				return nil, apperr.Internal(err)
			}
		}
		resp.Items = append(resp.Items, item)
	}
	return resp, nil
}
