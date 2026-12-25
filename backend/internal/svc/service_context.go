package svc

import (
	"context"
	"os"
	"path/filepath"

	"github.com/itzujun/ai-code-workflow/backend/internal/agent"
	"github.com/itzujun/ai-code-workflow/backend/internal/config"
	"github.com/itzujun/ai-code-workflow/backend/internal/forge"
	"github.com/itzujun/ai-code-workflow/backend/internal/middleware"
	"github.com/itzujun/ai-code-workflow/backend/internal/pipeline"
	"github.com/itzujun/ai-code-workflow/backend/internal/proc"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/worker"
	"github.com/itzujun/ai-code-workflow/backend/migrations"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/postgres"
	"github.com/zeromicro/go-zero/rest"
)

type ServiceContext struct {
	Config    config.Config
	Store     *store.Store
	Pipeline  *pipeline.Pipeline
	Worker    *worker.Worker
	ReposDir  string
	Auth      rest.Middleware
	AdminOnly rest.Middleware
}

// NewServiceContext 连接数据库、执行迁移，并处理上次中断的任务。
func NewServiceContext(ctx context.Context, c config.Config) (*ServiceContext, error) {
	dataDir, err := c.ResolveDataDir()
	if err != nil {
		return nil, err
	}
	conn := postgres.New(c.DataSource)
	db, err := conn.RawDB()
	if err != nil {
		return nil, err
	}
	if err := migrations.Up(ctx, db); err != nil {
		return nil, err
	}
	s := store.New(conn)
	if err := s.FailInterrupted(ctx); err != nil {
		return nil, err
	}
	tracker := proc.Tracker{Dir: filepath.Join(dataDir, "run")}
	if n := tracker.KillLeftovers(); n > 0 {
		logx.Infof("已终止上次遗留的 %d 个进程", n)
	}
	runner := &agent.Claude{
		Tracker: tracker,
		Bin:     c.AI.Bin, BaseURL: c.AI.BaseURL, Model: c.AI.Model,
		ConfigDir: filepath.Join(dataDir, "claude"),
		APIKey:    func() string { return os.Getenv("DEEPSEEK_API_KEY") },
	}
	return New(c, s, runner, forge.GitHub{Bin: "gh"}, tracker, dataDir), nil
}

// New 组装依赖，不访问数据库。
func New(c config.Config, s *store.Store, runner agent.Runner, f forge.Forge, tracker proc.Tracker, dataDir string) *ServiceContext {
	p := pipeline.New(s, runner, pipeline.Options{
		WorktreesDir: filepath.Join(dataDir, "worktrees"), AITimeout: c.AI.Timeout, MaxTokens: c.AI.MaxTokens,
		ContextLimit: c.AI.ContextLimit, CheckTimeout: c.Worker.CheckTimeout, PollInterval: c.Worker.PollInterval, Forge: f, Tracker: tracker,
	})
	return &ServiceContext{
		Config:   c,
		Store:    s,
		Pipeline: p,
		Worker: worker.New(s, p, worker.Options{
			Concurrency: c.Worker.Concurrency, CloneTimeout: c.Worker.CloneTimeout,
		}),
		ReposDir:  filepath.Join(dataDir, "repos"),
		Auth:      middleware.NewAuthMiddleware(s).Handle,
		AdminOnly: middleware.NewAdminOnlyMiddleware().Handle,
	}
}
