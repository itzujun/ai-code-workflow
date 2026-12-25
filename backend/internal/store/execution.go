package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type CheckRun struct {
	Id         int64     `db:"id"`
	JobId      int64     `db:"job_id"`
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
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT id, job_id, kind, round, is_baseline, command, commit_sha, passed, output,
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

// Events 返回需求最近一次任务的最后 1000 条日志，按时间顺序。
func (s *Store) Events(ctx context.Context, reqID int64) ([]JobEvent, error) {
	var items []JobEvent
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT id, content, created_at FROM (
		SELECT id, content, created_at FROM job_events
		WHERE job_id = (SELECT max(id) FROM jobs WHERE requirement_id = $1) ORDER BY id DESC LIMIT 1000) e ORDER BY id`, reqID)
	return items, err
}

type JobRun struct {
	Id         int64        `db:"id"`
	Type       string       `db:"type"`
	Status     string       `db:"status"`
	Error      string       `db:"error"`
	StartedAt  sql.NullTime `db:"started_at"`
	FinishedAt sql.NullTime `db:"finished_at"`
	EventCount int64        `db:"event_count"`
}

// JobRuns 返回需求的全部执行记录，新的在前。
func (s *Store) JobRuns(ctx context.Context, reqID int64) ([]JobRun, error) {
	var items []JobRun
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT id, type, status, error, started_at, finished_at,
		(SELECT count(*) FROM job_events WHERE job_id = jobs.id) AS event_count
		FROM jobs WHERE requirement_id = $1 ORDER BY id DESC`, reqID)
	return items, err
}

// JobEvents 返回需求某次执行的完整日志，按时间顺序。
func (s *Store) JobEvents(ctx context.Context, reqID, jobID int64) ([]JobEvent, error) {
	var items []JobEvent
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT e.id, e.content, e.created_at FROM job_events e
		JOIN jobs j ON j.id = e.job_id WHERE j.id = $2 AND j.requirement_id = $1 ORDER BY e.id`, reqID, jobID)
	return items, err
}

type Estimate struct {
	Samples int64 `db:"samples"`
	MinMs   int64 `db:"min_ms"`
	MaxMs   int64 `db:"max_ms"`
}

// Estimate 返回同一仓库最近 10 次同类执行的用时范围。
// 编码没有通过检查也算完整执行；中断、配置错误和没有调用 AI 的执行不计入。
func (s *Store) Estimate(ctx context.Context, reqID int64, jobType string) (*Estimate, error) {
	return queryOne[Estimate](ctx, s.conn, `SELECT count(*) AS samples, COALESCE(min(ms), 0)::bigint AS min_ms,
		COALESCE(max(ms), 0)::bigint AS max_ms FROM (
			SELECT extract(epoch FROM j.finished_at - j.started_at) * 1000 AS ms FROM jobs j
			JOIN requirement_repos rr ON rr.requirement_id = j.requirement_id AND rr.is_target
			WHERE rr.repo_id = (SELECT repo_id FROM requirement_repos WHERE requirement_id = $1 AND is_target)
				AND j.type = $2 AND (j.phases = '' OR j.phases LIKE '%write%')
				AND (j.status = 'succeeded' OR j.status = 'failed' AND EXISTS (SELECT 1 FROM check_runs c
					WHERE c.job_id = j.id AND NOT c.is_baseline AND c.created_at > j.finished_at - interval '5 seconds'))
			ORDER BY j.id DESC LIMIT 10) t`, reqID, jobType)
}

// SetPhase 记录任务进入新的阶段，round 是自动修复轮次。
func (s *Store) SetPhase(ctx context.Context, jobID int64, phase string, round int) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE jobs SET phases = CASE WHEN phases = '' THEN $2 ELSE phases || ',' || $2 END,
		phase_started_at = now(), round = $3 WHERE id = $1 AND status = 'running'`, jobID, phase, round)
	return err
}

// SetCommits 记录工作分支的分叉点和最新提交。
func (s *Store) SetCommits(ctx context.Context, reqID int64, base, head string) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirement_repos SET base_sha = $2, head_sha = $3
		WHERE requirement_id = $1 AND is_target`, reqID, base, head)
	return err
}

// SetCodeStep 记录首次编写代码的进度。
func (s *Store) SetCodeStep(ctx context.Context, reqID int64, step int, done bool) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirement_repos SET code_step = $2, code_done = $3
		WHERE requirement_id = $1 AND is_target`, reqID, step, done)
	return err
}

// SetSession 记录需求使用的 AI 会话，并清空上一个会话的上下文大小。
// 同一个需求尽量复用同一个会话，以复用已读的上下文和缓存。
func (s *Store) SetSession(ctx context.Context, reqID int64, id string) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirement_repos SET session_id = $2, session_tokens = 0
		WHERE requirement_id = $1 AND is_target`, reqID, id)
	return err
}

// SetSessionTokens 记录当前 AI 会话最近一次请求的上下文大小（token）。
func (s *Store) SetSessionTokens(ctx context.Context, reqID, tokens int64) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirement_repos SET session_tokens = $2
		WHERE requirement_id = $1 AND is_target`, reqID, tokens)
	return err
}

// SetSessionSummary 记录最近一次 AI 调用的简短结论，新开会话时带入提示词。
func (s *Store) SetSessionSummary(ctx context.Context, reqID int64, summary string) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirement_repos SET session_summary = $2
		WHERE requirement_id = $1 AND is_target`, reqID, summary)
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

// FinishCode 完成编码任务：自动用例标记为通过，需求进入评审，并开始 AI 复审。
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
		if err := setStatus(ctx, tx, job.RequirementId, StatusReviewing); err != nil {
			return err
		}
		if review, err := latestReview(ctx, tx, job.RequirementId); err != nil {
			return err
		} else if review != nil && review.CommitSha == head {
			return nil // 代码没有变化，之前的复审仍然有效
		}
		return enqueue(ctx, tx, job.RequirementId, JobReview)
	})
}

// AddCaseFailures 记录没有通过测试的自动用例。
func (s *Store) AddCaseFailures(ctx context.Context, tdID int64, commit string, codes []string) error {
	for _, code := range codes {
		if _, err := s.conn.ExecCtx(ctx, `INSERT INTO test_case_runs (test_case_id, commit_sha, result, note)
			SELECT id, $2, 'failed', '测试没有通过，原因见需求的“检查结果”' FROM test_cases
			WHERE document_id = $1 AND code = $3 AND kind = 'auto'`, tdID, commit, code); err != nil {
			return err
		}
	}
	return nil
}

// CaseRun 是用例的一次执行。
type CaseRun struct {
	Result    string    `json:"result"`
	Note      string    `json:"note"`
	CommitSha string    `json:"commit_sha"`
	Author    string    `json:"author"` // 为空表示由平台自动执行
	CreatedAt time.Time `json:"created_at"`
}

// RepoCase 是仓库中某个需求的用例，Runs 是最近 10 次执行，新的在前。
type RepoCase struct {
	TestCase
	RequirementId     int64     `json:"requirement_id"`
	RequirementTitle  string    `json:"requirement_title"`
	RequirementStatus string    `json:"requirement_status"`
	Runs              []CaseRun `json:"runs"`
}

// RepoCases 返回仓库中所有未取消的需求的用例，新需求在前，只包含最新版技术方案中的用例。
func (s *Store) RepoCases(ctx context.Context, repoID int64) ([]RepoCase, error) {
	var raw string
	err := s.conn.QueryRowCtx(ctx, &raw, `SELECT COALESCE(jsonb_agg(to_jsonb(t) || jsonb_build_object(
			'requirement_id', r.id, 'requirement_title', r.title, 'requirement_status', r.status,
			'result', COALESCE(x.result, ''), 'note', COALESCE(x.note, ''), 'runs', h.runs) ORDER BY r.id DESC, t.id), '[]')::text
		FROM requirements r
		JOIN requirement_repos rr ON rr.requirement_id = r.id AND rr.is_target
		JOIN test_cases t ON t.document_id = (SELECT id FROM documents
			WHERE requirement_id = r.id AND type = 'td' ORDER BY version DESC LIMIT 1)
		LEFT JOIN LATERAL (SELECT result, note FROM test_case_runs
			WHERE test_case_id = t.id AND commit_sha = rr.head_sha ORDER BY id DESC LIMIT 1) x ON true
		CROSS JOIN LATERAL (SELECT COALESCE(jsonb_agg(jsonb_build_object('result', c.result, 'note', c.note,
				'commit_sha', c.commit_sha, 'author', COALESCE(u.display_name, ''), 'created_at', c.created_at) ORDER BY c.id DESC), '[]') AS runs
			FROM (SELECT * FROM test_case_runs WHERE test_case_id = t.id ORDER BY id DESC LIMIT 10) c
			LEFT JOIN users u ON u.id = c.user_id) h
		WHERE rr.repo_id = $1 AND r.status <> 'cancelled'`, repoID)
	if err != nil {
		return nil, err
	}
	cases := []RepoCase{}
	return cases, json.Unmarshal([]byte(raw), &cases)
}

// MarkCase 记录手工用例的验证结果，只对当前代码版本有效。
func (s *Store) MarkCase(ctx context.Context, reqID, userID int64, code, result, note string) error {
	return s.locked(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Status != StatusReviewing {
			return ErrState
		}
		// AI 复审不修改代码，期间可以同时验证用例
		if job, err := latestJob(ctx, tx, reqID); err != nil {
			return err
		} else if job != nil && job.Type != JobReview && (job.Status == "queued" || job.Status == "running") {
			return ErrBusy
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
