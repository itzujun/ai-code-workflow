package store

import (
	"context"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type CheckRun struct {
	Id         int64     `db:"id"`
	Kind       string    `db:"kind"`
	Round      int64     `db:"round"`
	IsBaseline bool      `db:"is_baseline"`
	Command    string    `db:"command"`
	CommitSha  string    `db:"commit_sha"`
	Passed     bool      `db:"passed"`
	Output     string    `db:"output"`
	DurationMs int64     `db:"duration_ms"`
	CreatedAt  time.Time `db:"created_at"`
}

type JobEvent struct {
	Id        int64     `db:"id"`
	Content   string    `db:"content"`
	CreatedAt time.Time `db:"created_at"`
}

type StatusEvent struct {
	Status    string    `db:"status"`
	CreatedAt time.Time `db:"created_at"`
}

// Timeline 返回需求的状态变化，按时间顺序。
func (s *Store) Timeline(ctx context.Context, reqID int64) ([]StatusEvent, error) {
	var items []StatusEvent
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT status, created_at FROM status_events
		WHERE requirement_id = $1 ORDER BY id`, reqID)
	return items, err
}

// CheckRuns 返回最近的检查结果，新的在前。
func (s *Store) CheckRuns(ctx context.Context, reqID int64) ([]CheckRun, error) {
	var items []CheckRun
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT id, kind, round, is_baseline, command, commit_sha, passed, output,
		duration_ms, created_at FROM check_runs WHERE requirement_id = $1 ORDER BY id DESC LIMIT 50`, reqID)
	return items, err
}

func (s *Store) AddCheckRun(ctx context.Context, job *Job, c CheckRun) error {
	_, err := s.conn.ExecCtx(ctx, `INSERT INTO check_runs
		(requirement_id, job_id, kind, round, is_baseline, command, commit_sha, passed, output, duration_ms)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, job.RequirementId, job.Id, c.Kind, c.Round, c.IsBaseline,
		c.Command, c.CommitSha, c.Passed, c.Output, c.DurationMs)
	return err
}

// Events 返回需求最近一次任务的最后 200 条日志，按时间顺序。
func (s *Store) Events(ctx context.Context, reqID int64) ([]JobEvent, error) {
	var items []JobEvent
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT id, content, created_at FROM (
		SELECT id, content, created_at FROM job_events
		WHERE job_id = (SELECT max(id) FROM jobs WHERE requirement_id = $1) ORDER BY id DESC LIMIT 200) e ORDER BY id`, reqID)
	return items, err
}

// SetCommits 记录工作分支的分叉点和最新提交。
func (s *Store) SetCommits(ctx context.Context, reqID int64, base, head string) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirement_repos SET base_sha = $2, head_sha = $3
		WHERE requirement_id = $1 AND is_target`, reqID, base, head)
	return err
}

// EnterStatus 在任务执行过程中切换 coding 和 checking。任务已被取消时返回 ErrState。
func (s *Store) EnterStatus(ctx context.Context, job *Job, status string) error {
	return s.whileRunning(ctx, job, func(ctx context.Context, tx sqlx.Session) error {
		return setStatus(ctx, tx, job.RequirementId, status)
	})
}

// RaiseRisk 把风险等级提高到 L3，并记录原因。
func (s *Store) RaiseRisk(ctx context.Context, reqID int64, reason string) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirements SET risk_level = 'L3', risk_reason = $2, updated_at = now()
		WHERE id = $1 AND risk_level <> 'L3'`, reqID, reason)
	return err
}

// SetTestRefs 保存自动用例对应的测试，key 为用例编号。
func (s *Store) SetTestRefs(ctx context.Context, docID int64, refs map[string]string) error {
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		for code, ref := range refs {
			if _, err := tx.ExecCtx(ctx, `UPDATE test_cases SET test_ref = $3 WHERE document_id = $1 AND code = $2`,
				docID, code, ref); err != nil {
				return err
			}
		}
		return nil
	})
}

// FinishCode 完成编码任务：自动用例标记为通过，需求进入评审。
func (s *Store) FinishCode(ctx context.Context, job *Job, tdID int64, head, reply string) error {
	return s.whileRunning(ctx, job, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `INSERT INTO test_case_runs (test_case_id, commit_sha, result)
			SELECT id, $2, 'passed' FROM test_cases WHERE document_id = $1 AND kind = 'auto'`, tdID, head); err != nil {
			return err
		}
		if _, err := tx.ExecCtx(ctx, `INSERT INTO messages (requirement_id, stage, role, content)
			VALUES ($1, 'code', 'assistant', $2)`, job.RequirementId, reply); err != nil {
			return err
		}
		if _, err := tx.ExecCtx(ctx, `UPDATE jobs SET status = 'succeeded', finished_at = now() WHERE id = $1`, job.Id); err != nil {
			return err
		}
		return setStatus(ctx, tx, job.RequirementId, StatusReviewing)
	})
}

// MarkCase 记录手工用例的验证结果，只对当前代码版本有效。
func (s *Store) MarkCase(ctx context.Context, reqID, userID int64, code, result, note string) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Status != StatusReviewing {
			return ErrState
		}
		td, err := latestDocument(ctx, tx, reqID, DocTD)
		if err != nil {
			return err
		}
		res, err := tx.ExecCtx(ctx, `INSERT INTO test_case_runs (test_case_id, commit_sha, result, note, user_id)
			SELECT id, $3, $4, $5, $6 FROM test_cases WHERE document_id = $1 AND code = $2 AND kind = 'manual'`,
			td.Id, code, r.HeadSha, result, note, userID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, ErrNotFound)
		}
		return nil
	})
}

// whileRunning 锁定需求后执行 fn；任务已不在执行时返回 ErrState。
func (s *Store) whileRunning(ctx context.Context, job *Job, fn func(context.Context, sqlx.Session) error) error {
	return s.locked(ctx, job.RequirementId, func(ctx context.Context, tx sqlx.Session, _ *Requirement) error {
		latest, err := latestJob(ctx, tx, job.RequirementId)
		if err != nil {
			return err
		}
		if latest == nil || latest.Id != job.Id || latest.Status != "running" {
			return ErrState
		}
		return fn(ctx, tx)
	})
}
