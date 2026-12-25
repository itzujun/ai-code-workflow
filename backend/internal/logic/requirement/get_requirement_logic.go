package requirement

import (
	"context"
	"encoding/json"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/apperr"
	"github.com/itzujun/ai-code-workflow/backend/internal/logic/jobview"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/svc"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetRequirementLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetRequirementLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetRequirementLogic {
	return &GetRequirementLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetRequirementLogic) GetRequirement(req *types.RequirementIdReq) (*types.RequirementDetail, error) {
	s := l.svcCtx.Store
	r, err := s.GetRequirement(l.ctx, req.Id)
	if err != nil {
		return nil, mapError(err)
	}
	// 先读任务再读内容：任务显示完成时，读到的一定是完成后的内容。
	job, err := s.LatestJob(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	msgs, err := s.Messages(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	docs, err := s.Documents(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	resp := &types.RequirementDetail{
		Requirement: *toRequirement(r),
		Messages:    make([]types.Message, 0, len(msgs)),
		Documents:   make([]types.Document, 0, len(docs)),
		TestCases:   []types.TestCase{},
		Timeline:    []types.StatusEvent{},
		Usage:       []types.Usage{},
		CheckRuns:   []types.CheckRun{},
		Events:      []types.JobEvent{},
	}
	resp.Job = jobview.From(job)
	resp.HasCode = r.HeadSha != "" && r.HeadSha != r.BaseSha
	if job != nil && job.Status != "queued" && job.Status != "running" {
		files, err := l.svcCtx.Pipeline.Uncommitted(l.ctx, r)
		if err != nil {
			return nil, apperr.Internal(err)
		}
		resp.Uncommitted = int64(len(files))
	}
	review, err := s.LatestReview(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	if review != nil {
		fixes, err := s.ReviewFixes(l.ctx, r.Id)
		if err != nil {
			return nil, mapError(err)
		}
		resp.Review = &types.Review{CommitSha: review.CommitSha, Summary: review.Summary, AutoFixes: fixes, CreatedAt: review.CreatedAt.Format(time.RFC3339)}
		if err := json.Unmarshal([]byte(review.Findings), &resp.Review.Findings); err != nil {
			return nil, apperr.Internal(err)
		}
	}
	if job != nil && (job.Status == "queued" || job.Status == "running") && job.Type != store.JobPR && job.Type != store.JobMerge {
		e, err := s.Estimate(l.ctx, r.Id, job.Type)
		if err != nil {
			return nil, mapError(err)
		}
		resp.Estimate = &types.Estimate{Samples: e.Samples, MinMs: e.MinMs, MaxMs: e.MaxMs,
			LimitMs: l.svcCtx.Config.AI.Timeout.Milliseconds()}
	}
	for _, m := range msgs {
		resp.Messages = append(resp.Messages, types.Message{Id: m.Id, Stage: m.Stage, Role: m.Role,
			Author: m.Author, Content: m.Content, CreatedAt: m.CreatedAt.Format(time.RFC3339)})
	}
	timeline, err := s.Timeline(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	for _, e := range timeline {
		resp.Timeline = append(resp.Timeline, types.StatusEvent{Status: e.Status, CreatedAt: e.CreatedAt.Format(time.RFC3339)})
	}
	usage, err := s.RequirementUsage(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	for _, u := range usage {
		resp.Usage = append(resp.Usage, types.Usage(u))
	}
	runs, err := s.CheckRuns(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	for _, c := range runs {
		resp.CheckRuns = append(resp.CheckRuns, types.CheckRun{Id: c.Id, JobId: c.JobId, Kind: c.Kind, Round: c.Round,
			IsBaseline: c.IsBaseline, Command: c.Command, CommitSha: c.CommitSha, Passed: c.Passed, Output: c.Output,
			DurationMs: c.DurationMs, CreatedAt: c.CreatedAt.Format(time.RFC3339)})
	}
	events, err := s.Events(l.ctx, r.Id)
	if err != nil {
		return nil, mapError(err)
	}
	for _, e := range events {
		resp.Events = append(resp.Events, types.JobEvent{Id: e.Id, Content: e.Content, CreatedAt: e.CreatedAt.Format(time.RFC3339)})
	}
	var td int64
	for _, d := range docs {
		questions := []string{}
		if err := json.Unmarshal([]byte(d.Questions), &questions); err != nil {
			return nil, apperr.Internal(err)
		}
		resp.Documents = append(resp.Documents, types.Document{Id: d.Id, Type: d.Type, Version: d.Version,
			Content: d.Content, Questions: questions, Source: d.Source, Confirmed: d.Confirmed,
			CreatedAt: d.CreatedAt.Format(time.RFC3339)})
		if td == 0 && d.Type == store.DocTD {
			td = d.Id
		}
	}
	if td != 0 {
		cases, err := s.TestCases(l.ctx, td)
		if err != nil {
			return nil, mapError(err)
		}
		for _, c := range cases {
			resp.TestCases = append(resp.TestCases, types.TestCase(c))
		}
	}
	return resp, nil
}
