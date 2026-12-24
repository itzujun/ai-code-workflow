package svc

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/itzujun/ai-code-workflow/backend/internal/config"
	"github.com/itzujun/ai-code-workflow/backend/internal/middleware"
	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/worker"
	"github.com/itzujun/ai-code-workflow/backend/migrations"
	"github.com/zeromicro/go-zero/core/stores/postgres"
	"github.com/zeromicro/go-zero/rest"
)

type ServiceContext struct {
	Config    config.Config
	Store     *store.Store
	Worker    *worker.Worker
	ReposDir  string
	Auth      rest.Middleware
	AdminOnly rest.Middleware

	repoLocks sync.Map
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
	return New(c, s, filepath.Join(dataDir, "repos")), nil
}

// New 组装依赖，不访问数据库。
func New(c config.Config, s *store.Store, reposDir string) *ServiceContext {
	return &ServiceContext{
		Config:    c,
		Store:     s,
		Worker:    worker.New(s, c.Worker.Concurrency, c.Worker.CloneTimeout),
		ReposDir:  reposDir,
		Auth:      middleware.NewAuthMiddleware(s).Handle,
		AdminOnly: middleware.NewAdminOnlyMiddleware().Handle,
	}
}

// LockRepo 避免同一仓库目录同时执行多个 git 操作，返回解锁函数。
func (s *ServiceContext) LockRepo(id int64) func() {
	v, _ := s.repoLocks.LoadOrStore(id, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
