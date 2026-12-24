package svc

import (
	"context"
	"path/filepath"

	"github.com/itzujun/ai-code-workflow/backend/internal/config"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/worker"
	"github.com/itzujun/ai-code-workflow/backend/migrations"
	"github.com/zeromicro/go-zero/core/stores/postgres"
)

type ServiceContext struct {
	Config   config.Config
	Store    *store.Store
	Worker   *worker.Worker
	ReposDir string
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
	return &ServiceContext{
		Config:   c,
		Store:    s,
		Worker:   worker.New(s, c.Worker.Concurrency, c.Worker.CloneTimeout),
		ReposDir: filepath.Join(dataDir, "repos"),
	}, nil
}
