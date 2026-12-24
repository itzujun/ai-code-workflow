package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var (
	ErrNoReview    = errors.New("current commit has no review")
	ErrManualCases = errors.New("manual cases are not verified")
	ErrConfirmRisk = errors.New("risk must be confirmed")
)

const SeverityBlocker = "blocker"

// MaxReviewFixes 是复审发现严重问题后，连续自动修改的最多轮数。
const MaxReviewFixes = 2

type Finding struct {
	Severity string `json:"severity"` // blocker 或 suggestion
	File     string `json:"file"`
	Line     int64  `json:"line"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

type Review struct {
	Id        int64     `db:"id"`
	CommitSha string    `db:"commit_sha"`
	Summary   string    `db:"summary"`
	Findings  string    `db:"findings"` // JSON 数组
	CreatedAt time.Time `db:"created_at"`
}

// LatestReview 返回最近一次 AI 复审，没有时返回 nil。
func (s *Store) LatestReview(ctx context.Context, reqID int64) (*Review, error) {
	return latestReview(ctx, s.conn, reqID)
}

func latestReview(ctx context.Context, s sqlx.Session, reqID int64) (*Review, error) {
	r, err := queryOne[Review](ctx, s, `SELECT id, commit_sha, summary, findings, created_at FROM reviews
		WHERE requirement_id = $1 ORDER BY id DESC LIMIT 1`, reqID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return r, err
}

// ReviewFixes 返回最近一次人工发言之后，由复审自动发起的修改轮数。
func (s *Store) ReviewFixes(ctx context.Context, reqID int64) (int64, error) {
	return reviewFixes(ctx, s.conn, reqID)
}

// 自动发起的修改意见没有 user_id。
func reviewFixes(ctx context.Context, s sqlx.Session, reqID int64) (n int64, err error) {
	err = s.QueryRowCtx(ctx, &n, `SELECT count(*) FROM messages
		WHERE requirement_id = $1 AND stage = 'code' AND role = 'user' AND user_id IS NULL
			AND id > (SELECT COALESCE(max(id), 0) FROM messages WHERE requirement_id = $1 AND user_id IS NOT NULL)`, reqID)
	return n, err
}

// FinishReview 保存复审结果。fix 是严重问题的修改意见，不为空且没有超过轮数时，自动退回编码让 AI 修改。
func (s *Store) FinishReview(ctx context.Context, job *Job, commit, summary string, findings []Finding, fix string) error {
	raw, err := json.Marshal(findings)
	if err != nil {
		return err
	}
	return s.whileRunning(ctx, job, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `INSERT INTO reviews (requirement_id, job_id, commit_sha, summary, findings)
			VALUES ($1, $2, $3, $4, $5::jsonb)`, job.RequirementId, job.Id, commit, summary, string(raw)); err != nil {
			return err
		}
		if err := succeed(ctx, tx, job.Id); err != nil || fix == "" {
			return err
		}
		if n, err := reviewFixes(ctx, tx, job.RequirementId); err != nil || n >= MaxReviewFixes {
			return err
		}
		if _, err := tx.ExecCtx(ctx, `INSERT INTO messages (requirement_id, stage, role, content)
			VALUES ($1, 'code', 'user', $2)`, job.RequirementId, fix); err != nil {
			return err
		}
		if err := setStatus(ctx, tx, job.RequirementId, StatusCoding); err != nil {
			return err
		}
		return enqueue(ctx, tx, job.RequirementId, JobCode)
	})
}

// ApproveReview 记录人工审核通过，并开始提交 PR。commit 是用户看到的代码版本。
// 有严重问题或高风险时，用户必须明确接受风险。
func (s *Store) ApproveReview(ctx context.Context, reqID, userID int64, commit, target string, acceptRisk bool) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Status != StatusReviewing {
			return ErrState
		}
		if commit == "" || commit != r.HeadSha {
			return ErrStale
		}
		review, err := latestReview(ctx, tx, reqID)
		if err != nil {
			return err
		}
		if review == nil || review.CommitSha != r.HeadSha {
			return ErrNoReview
		}
		var pending int64
		if err := tx.QueryRowCtx(ctx, &pending, `SELECT count(*) FROM test_cases t
			LEFT JOIN LATERAL (SELECT result FROM test_case_runs WHERE test_case_id = t.id AND commit_sha = $2
				ORDER BY id DESC LIMIT 1) x ON true
			WHERE t.document_id = (SELECT id FROM documents WHERE requirement_id = $1 AND type = 'td' ORDER BY version DESC LIMIT 1)
				AND COALESCE(x.result, '') NOT IN ('passed', 'skipped')`, reqID, r.HeadSha); err != nil {
			return err
		}
		if pending > 0 {
			return ErrManualCases
		}
		var findings []Finding
		if err := json.Unmarshal([]byte(review.Findings), &findings); err != nil {
			return err
		}
		risky := r.RiskLevel == "L3"
		for _, f := range findings {
			risky = risky || f.Severity == SeverityBlocker
		}
		if risky && !acceptRisk {
			return ErrConfirmRisk
		}
		if err := approveCommit(ctx, tx, reqID, userID, "review", commit); err != nil {
			return err
		}
		if err := setTarget(ctx, tx, reqID, target); err != nil {
			return err
		}
		return enqueue(ctx, tx, reqID, JobPR)
	})
}

// ApproveMerge 记录同意合并，并开始合并。
func (s *Store) ApproveMerge(ctx context.Context, reqID, userID int64, commit, target string) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Status != StatusMerging {
			return ErrState
		}
		if commit == "" || commit != r.HeadSha || commit != r.PushedSha || target != r.TargetBranch {
			return ErrStale
		}
		// 更换目标分支没有成功时，PR 仍指向原来的分支
		if job, err := latestJob(ctx, tx, reqID); err != nil {
			return err
		} else if job != nil && job.Type == JobPR && job.Status == "failed" {
			return ErrState
		}
		if err := approveCommit(ctx, tx, reqID, userID, "merge", commit); err != nil {
			return err
		}
		return enqueue(ctx, tx, reqID, JobMerge)
	})
}

// SetTarget 更换已提交的 PR 的目标分支。
func (s *Store) SetTarget(ctx context.Context, reqID int64, target string) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Status != StatusMerging {
			return ErrState
		}
		if err := setTarget(ctx, tx, reqID, target); err != nil {
			return err
		}
		return enqueue(ctx, tx, reqID, JobPR)
	})
}

func setTarget(ctx context.Context, tx sqlx.Session, reqID int64, target string) error {
	_, err := tx.ExecCtx(ctx, `UPDATE requirement_repos SET target_branch = $2 WHERE requirement_id = $1 AND is_target`, reqID, target)
	return err
}

func approveCommit(ctx context.Context, tx sqlx.Session, reqID, userID int64, gate, commit string) error {
	_, err := tx.ExecCtx(ctx, `INSERT INTO approvals (requirement_id, gate, decision, user_id, commit_sha)
		VALUES ($1, $2, 'approve', $3, $4)`, reqID, gate, userID, commit)
	return err
}

// WhileIdle 在没有任务执行时调用 fn，期间不能开始新任务。fn 不能修改 requirements 表。
func (s *Store) WhileIdle(ctx context.Context, reqID int64, fn func(context.Context, *Requirement) error) error {
	return s.idle(ctx, reqID, func(ctx context.Context, _ sqlx.Session, r *Requirement) error { return fn(ctx, r) })
}

// SetPushed 记录已推送的提交，用于下次推送前确认远程分支没有被他人修改。
func (s *Store) SetPushed(ctx context.Context, reqID int64, sha string) error {
	_, err := s.conn.ExecCtx(ctx, `UPDATE requirement_repos SET pushed_sha = $2 WHERE requirement_id = $1 AND is_target`, reqID, sha)
	return err
}

func (s *Store) FinishPR(ctx context.Context, job *Job, number int64, url string) error {
	return s.whileRunning(ctx, job, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `UPDATE requirement_repos SET pr_number = $2, pr_url = $3
			WHERE requirement_id = $1 AND is_target`, job.RequirementId, number, url); err != nil {
			return err
		}
		if err := succeed(ctx, tx, job.Id); err != nil {
			return err
		}
		return setStatus(ctx, tx, job.RequirementId, StatusMerging)
	})
}

func (s *Store) FinishMerge(ctx context.Context, job *Job, sha string) error {
	return s.whileRunning(ctx, job, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `UPDATE requirement_repos SET merge_sha = $2
			WHERE requirement_id = $1 AND is_target`, job.RequirementId, sha); err != nil {
			return err
		}
		if err := succeed(ctx, tx, job.Id); err != nil {
			return err
		}
		return setStatus(ctx, tx, job.RequirementId, StatusDone)
	})
}

func succeed(ctx context.Context, tx sqlx.Session, jobID int64) error {
	_, err := tx.ExecCtx(ctx, `UPDATE jobs SET status = 'succeeded', finished_at = now() WHERE id = $1`, jobID)
	return err
}
