// Package store 负责仓库和任务的持久化。
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const (
	ClonePending = "pending"
	CloneCloning = "cloning"
	CloneReady   = "ready"
	CloneEmpty   = "empty"
	CloneFailed  = "failed"

	JobCloneRepo   = "clone_repo"
	JobGeneratePRD = "generate_prd"
	JobGenerateTD  = "generate_td"
	JobCode        = "code"
	JobKnowledge   = "generate_knowledge"
	JobReview      = "review"
	JobPR          = "pr"
	JobMerge       = "merge"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
	ErrState    = errors.New("state does not allow this operation")
)

type Repo struct {
	Id            int64     `db:"id"`
	GitUrl        string    `db:"git_url"`
	CanonicalUrl  string    `db:"canonical_url"`
	Kind          string    `db:"kind"`
	DefaultBranch string    `db:"default_branch"`
	CurrentBranch string    `db:"current_branch"`
	LocalPath     string    `db:"local_path"`
	CloneStatus   string    `db:"clone_status"`
	CloneError    string    `db:"clone_error"`
	FormatCmd     string    `db:"format_cmd"`
	BuildCmd      string    `db:"build_cmd"`
	LintCmd       string    `db:"lint_cmd"`
	TestCmd       string    `db:"test_cmd"`
	ScanCmd       string    `db:"scan_cmd"`
	RiskRules     string    `db:"risk_rules"`
	CommitDocs    bool      `db:"commit_docs"`
	CreatedAt     time.Time `db:"created_at"`
	UpdatedAt     time.Time `db:"updated_at"`
}

const repoCols = `id, git_url, canonical_url, kind, default_branch, current_branch, local_path, clone_status,
	clone_error, format_cmd, build_cmd, lint_cmd, test_cmd, scan_cmd, risk_rules, commit_docs, created_at, updated_at`

type Job struct {
	Id             int64        `db:"id"`
	RepoId         int64        `db:"repo_id"`        // 仅克隆任务
	RequirementId  int64        `db:"requirement_id"` // 仅需求任务
	Type           string       `db:"type"`
	Status         string       `db:"status"`
	Error          string       `db:"error"`
	Progress       string       `db:"progress"`
	Phases         string       `db:"phases"` // 依次经过的阶段，逗号分隔
	Round          int64        `db:"round"`
	StartedAt      sql.NullTime `db:"started_at"`
	PhaseStartedAt sql.NullTime `db:"phase_started_at"`
}

const jobCols = `id, COALESCE(repo_id, 0) AS repo_id, COALESCE(requirement_id, 0) AS requirement_id,
	type, status, error, progress, phases, round, started_at, phase_started_at`

type NewRepo struct {
	GitUrl, CanonicalUrl, Kind, LocalPath string
	RiskRules                             []string
}

type RepoSettings struct {
	Kind, FormatCmd, BuildCmd, LintCmd, TestCmd, ScanCmd string
	RiskRules                                            []string
	CommitDocs                                           bool
}

type Store struct{ conn sqlx.SqlConn }

func New(conn sqlx.SqlConn) *Store { return &Store{conn: conn} }

func (s *Store) ListRepos(ctx context.Context) ([]Repo, error) {
	var repos []Repo
	err := s.conn.QueryRowsCtx(ctx, &repos, `SELECT `+repoCols+` FROM repos ORDER BY id DESC`)
	return repos, err
}

func (s *Store) GetRepo(ctx context.Context, id int64) (*Repo, error) {
	return queryRepo(ctx, s.conn, ErrNotFound, `SELECT `+repoCols+` FROM repos WHERE id = $1`, id)
}

// CreateRepo 保存仓库并创建克隆任务。地址重复时返回 ErrExists。
func (s *Store) CreateRepo(ctx context.Context, n NewRepo) (*Repo, error) {
	rules, err := encodeRules(n.RiskRules)
	if err != nil {
		return nil, err
	}
	var repo *Repo
	err = s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		repo, err = queryRepo(ctx, tx, ErrExists, `INSERT INTO repos (git_url, canonical_url, kind, local_path, risk_rules)
			VALUES ($1, $2, $3, $4, $5::jsonb) ON CONFLICT (canonical_url) DO NOTHING RETURNING `+repoCols,
			n.GitUrl, n.CanonicalUrl, n.Kind, n.LocalPath, rules)
		if err != nil {
			return err
		}
		return enqueueClone(ctx, tx, repo.Id)
	})
	if err != nil {
		return nil, err
	}
	return repo, nil
}

func (s *Store) UpdateRepo(ctx context.Context, id int64, v RepoSettings) (*Repo, error) {
	rules, err := encodeRules(v.RiskRules)
	if err != nil {
		return nil, err
	}
	return queryRepo(ctx, s.conn, ErrNotFound, `UPDATE repos SET kind = $2, build_cmd = $3, lint_cmd = $4,
		test_cmd = $5, scan_cmd = $6, risk_rules = $7::jsonb, commit_docs = $8, format_cmd = $9, updated_at = now()
		WHERE id = $1 RETURNING `+repoCols,
		id, v.Kind, v.BuildCmd, v.LintCmd, v.TestCmd, v.ScanCmd, rules, v.CommitDocs, v.FormatCmd)
}

func (s *Store) SetCurrentBranch(ctx context.Context, id int64, branch string) (*Repo, error) {
	return queryRepo(ctx, s.conn, ErrNotFound, `UPDATE repos SET current_branch = $2, updated_at = now()
		WHERE id = $1 RETURNING `+repoCols, id, branch)
}

// RetryClone 只允许重试失败或空的仓库，其他状态返回 ErrState。
func (s *Store) RetryClone(ctx context.Context, id int64) (*Repo, error) {
	if _, err := s.GetRepo(ctx, id); err != nil {
		return nil, err
	}
	var repo *Repo
	err := s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		var err error
		repo, err = queryRepo(ctx, tx, ErrState, `UPDATE repos SET clone_status = 'pending', clone_error = '',
			updated_at = now() WHERE id = $1 AND clone_status IN ('failed', 'empty') RETURNING `+repoCols, id)
		if err != nil {
			return err
		}
		return enqueueClone(ctx, tx, id)
	})
	if err != nil {
		return nil, err
	}
	return repo, nil
}

// ClaimJob 领取最早的排队任务；没有任务时返回 nil。
func (s *Store) ClaimJob(ctx context.Context) (*Job, error) {
	var job *Job
	err := s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		var rows []Job
		if err := tx.QueryRowsCtx(ctx, &rows, `UPDATE jobs SET status = 'running', started_at = now()
			WHERE id = (SELECT id FROM jobs WHERE status = 'queued' ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
			RETURNING `+jobCols); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		job = &rows[0]
		if job.Type != JobCloneRepo {
			return nil
		}
		_, err := tx.ExecCtx(ctx, `UPDATE repos SET clone_status = 'cloning', updated_at = now() WHERE id = $1`, job.RepoId)
		return err
	})
	if err != nil {
		return nil, err
	}
	return job, nil
}

// FinishClone 同时更新任务和仓库。status 为 ready、empty 或 failed。
func (s *Store) FinishClone(ctx context.Context, job *Job, status, branch, errMsg string) error {
	jobStatus := "failed"
	if status == CloneReady {
		jobStatus = "succeeded"
	}
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `UPDATE jobs SET status = $2, error = $3, finished_at = now() WHERE id = $1`,
			job.Id, jobStatus, errMsg); err != nil {
			return err
		}
		_, err := tx.ExecCtx(ctx, `UPDATE repos SET clone_status = $2, default_branch = $3,
			current_branch = $3, clone_error = $4,
			updated_at = now() WHERE id = $1`, job.RepoId, status, branch, errMsg)
		return err
	})
}

// FailInterrupted 把上次运行中断的任务标记为失败，由用户决定是否重试。
func (s *Store) FailInterrupted(ctx context.Context) error {
	const msg = "服务重启，任务已中断，请重试"
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `UPDATE repos SET clone_status = 'failed', clone_error = $1, updated_at = now()
			WHERE clone_status = 'cloning'`, msg); err != nil {
			return err
		}
		if _, err := tx.ExecCtx(ctx, `WITH changed AS (UPDATE requirements SET status = 'coding', updated_at = now()
			WHERE status = 'checking' RETURNING id, status)
			INSERT INTO status_events (requirement_id, status) SELECT id, status FROM changed`); err != nil {
			return err
		}
		_, err := tx.ExecCtx(ctx, `UPDATE jobs SET status = 'failed', error = $1, finished_at = now()
			WHERE status = 'running'`, msg)
		return err
	})
}

func enqueueClone(ctx context.Context, tx sqlx.Session, repoID int64) error {
	_, err := tx.ExecCtx(ctx, `INSERT INTO jobs (repo_id, type) VALUES ($1, $2)`, repoID, JobCloneRepo)
	return err
}

func queryRepo(ctx context.Context, s sqlx.Session, none error, query string, args ...any) (*Repo, error) {
	var r Repo
	err := s.QueryRowCtx(ctx, &r, query, args...)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, none
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func encodeRules(rules []string) (string, error) {
	if rules == nil {
		rules = []string{}
	}
	b, err := json.Marshal(rules)
	return string(b), err
}
