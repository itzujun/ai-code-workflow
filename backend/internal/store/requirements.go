package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const (
	StatusClarifying = "clarifying"
	StatusPlanning   = "planning"
	StatusCoding     = "coding"
	StatusChecking   = "checking"
	StatusReviewing  = "reviewing"
	StatusMerging    = "merging"
	StatusDone       = "done"
	StatusCancelled  = "cancelled"

	DocPRD = "prd"
	DocTD  = "td"

	StageCode = "code"
)

var (
	ErrBusy         = errors.New("another job is active")
	ErrStale        = errors.New("document is not the latest version")
	ErrQuestions    = errors.New("document has open questions")
	ErrNoTestCmd    = errors.New("repository has no test command")
	ErrNoScanCmd    = errors.New("repository has no scan command")
	ErrBranchInUse  = errors.New("branch is used by another requirement")
	ErrNothingRetry = errors.New("no failed job")
)

type Requirement struct {
	Id             int64     `db:"id"`
	Title          string    `db:"title"`
	Description    string    `db:"description"`
	TaskType       string    `db:"task_type"`
	RiskLevel      string    `db:"risk_level"`
	RiskReason     string    `db:"risk_reason"`
	Status         string    `db:"status"`
	RepoId         int64     `db:"repo_id"`
	Repo           string    `db:"canonical_url"`
	RepoPath       string    `db:"local_path"`
	TestCmd        string    `db:"test_cmd"`
	ScanCmd        string    `db:"scan_cmd"`
	BaseBranch     string    `db:"base_branch"`
	WorkBranch     string    `db:"branch"`
	TargetBranch   string    `db:"target_branch"` // 合并到的分支，默认是基准分支
	BaseSha        string    `db:"base_sha"`
	HeadSha        string    `db:"head_sha"`
	PushedSha      string    `db:"pushed_sha"`
	PrNumber       int64     `db:"pr_number"`
	PrUrl          string    `db:"pr_url"`
	MergeSha       string    `db:"merge_sha"`
	CodeStep       int64     `db:"code_step"`       // 首次编写代码已完成的步数
	CodeDone       bool      `db:"code_done"`       // 首次编写已全部完成
	SessionId      string    `db:"session_id"`      // 需求使用的 AI 会话，后续任务复用该会话
	SessionTokens  int64     `db:"session_tokens"`  // 该会话最近一次请求的上下文大小（token）
	SessionSummary string    `db:"session_summary"` // 最近一次调用的简短结论，新开会话时带入提示词
	CreatedBy      string    `db:"display_name"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

// Stage 返回当前阶段：prd、td 或 code；终态返回空字符串。
func (r *Requirement) Stage() string {
	switch r.Status {
	case StatusClarifying:
		return DocPRD
	case StatusPlanning:
		return DocTD
	case StatusCoding, StatusChecking, StatusReviewing, StatusMerging:
		return StageCode
	}
	return ""
}

const reqSelect = `SELECT r.id, r.title, r.description, r.task_type, r.risk_level, r.risk_reason, r.status, rr.repo_id,
	p.canonical_url, p.local_path, p.test_cmd, p.scan_cmd, rr.base_branch, rr.branch,
	COALESCE(NULLIF(rr.target_branch, ''), rr.base_branch) AS target_branch, rr.base_sha, rr.head_sha, rr.pushed_sha, rr.pr_number, rr.pr_url, rr.merge_sha, rr.code_step, rr.code_done, rr.session_id, rr.session_tokens, rr.session_summary, u.display_name, r.created_at, r.updated_at
	FROM requirements r
	JOIN requirement_repos rr ON rr.requirement_id = r.id AND rr.is_target
	JOIN repos p ON p.id = rr.repo_id
	JOIN users u ON u.id = r.created_by`

type NewRequirement struct {
	Title, Description, TaskType, RiskLevel string
	RepoId                                  int64
	BaseBranch, WorkBranch                  string
	UserId                                  int64
}

type Message struct {
	Id        int64     `db:"id"`
	Stage     string    `db:"stage"`
	Role      string    `db:"role"`
	Author    string    `db:"author"`
	Auto      bool      `db:"auto"` // 由 AI 复审自动发起的修改意见
	Content   string    `db:"content"`
	CreatedAt time.Time `db:"created_at"`
}

type Document struct {
	Id        int64     `db:"id"`
	Type      string    `db:"type"`
	Version   int64     `db:"version"`
	Content   string    `db:"content"`
	Questions string    `db:"questions"` // JSON 数组
	Source    string    `db:"source"`
	BasedOnId int64     `db:"based_on_id"`
	Confirmed bool      `db:"confirmed"`
	CreatedAt time.Time `db:"created_at"`
}

const docCols = `id, type, version, content, questions, source, COALESCE(based_on_id, 0) AS based_on_id,
	confirmed_at IS NOT NULL AS confirmed, created_at`

type TestCase struct {
	Code          string   `json:"code"`
	AcCodes       []string `json:"ac_codes"`
	Title         string   `json:"title"`
	Priority      string   `json:"priority"`
	Kind          string   `json:"kind"`
	Preconditions string   `json:"preconditions"`
	Steps         []string `json:"steps"`
	Expected      string   `json:"expected"`
	TestRef       string   `json:"test_ref"`
	Result        string   `json:"result"` // 当前代码版本的结果
	Note          string   `json:"note"`
}

// Generated 是一次 AI 生成的结果。
type Generated struct {
	Reply, Content string
	Questions      []string
	TestCases      []TestCase
	BasedOnId      int64 // TD 所依据的 PRD
}

func (s *Store) ListRequirements(ctx context.Context) ([]Requirement, error) {
	var items []Requirement
	err := s.conn.QueryRowsCtx(ctx, &items, reqSelect+` ORDER BY r.id DESC`)
	return items, err
}

func (s *Store) GetRequirement(ctx context.Context, id int64) (*Requirement, error) {
	return getRequirement(ctx, s.conn, id)
}

// CreateRequirement 保存需求，并立即创建生成 PRD 的任务。
func (s *Store) CreateRequirement(ctx context.Context, n NewRequirement) (*Requirement, error) {
	var req *Requirement
	err := s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		var id int64
		if err := tx.QueryRowCtx(ctx, &id, `INSERT INTO requirements (title, description, task_type, risk_level, created_by)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, n.Title, n.Description, n.TaskType, n.RiskLevel, n.UserId); err != nil {
			return err
		}
		if n.WorkBranch == "" {
			n.WorkBranch = fmt.Sprintf("ai/req-%d", id)
		}
		res, err := tx.ExecCtx(ctx, `INSERT INTO requirement_repos (requirement_id, repo_id, base_branch, branch)
			VALUES ($1, $2, $3, $4) ON CONFLICT (repo_id, branch) DO NOTHING`, id, n.RepoId, n.BaseBranch, n.WorkBranch)
		if err != nil {
			return err
		}
		if c, err := res.RowsAffected(); err != nil || c == 0 {
			return errors.Join(err, ErrBranchInUse)
		}
		if _, err := tx.ExecCtx(ctx, `INSERT INTO status_events (requirement_id, status)
			SELECT id, status FROM requirements WHERE id = $1`, id); err != nil {
			return err
		}
		if err := enqueue(ctx, tx, id, JobGeneratePRD); err != nil {
			return err
		}
		req, err = getRequirement(ctx, tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return req, nil
}

func (s *Store) Messages(ctx context.Context, reqID int64) ([]Message, error) {
	var items []Message
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT m.id, m.stage, m.role, COALESCE(u.display_name, CASE m.role WHEN 'user' THEN 'AI 复审' ELSE 'AI' END) AS author,
		m.role = 'user' AND m.user_id IS NULL AS auto,
		m.content, m.created_at FROM messages m LEFT JOIN users u ON u.id = m.user_id
		WHERE m.requirement_id = $1 ORDER BY m.id`, reqID)
	return items, err
}

// Documents 返回所有版本，新版本在前。
func (s *Store) Documents(ctx context.Context, reqID int64) ([]Document, error) {
	var items []Document
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT `+docCols+` FROM documents WHERE requirement_id = $1 ORDER BY id DESC`, reqID)
	return items, err
}

func (s *Store) TestCases(ctx context.Context, docID int64) ([]TestCase, error) {
	var raw string
	err := s.conn.QueryRowCtx(ctx, &raw, `SELECT COALESCE(jsonb_agg(to_jsonb(t) ||
			jsonb_build_object('result', COALESCE(x.result, ''), 'note', COALESCE(x.note, '')) ORDER BY t.id), '[]')::text
		FROM test_cases t
		JOIN documents d ON d.id = t.document_id
		JOIN requirement_repos rr ON rr.requirement_id = d.requirement_id AND rr.is_target
		LEFT JOIN LATERAL (SELECT result, note FROM test_case_runs
			WHERE test_case_id = t.id AND commit_sha = rr.head_sha ORDER BY id DESC LIMIT 1) x ON true
		WHERE t.document_id = $1`, docID)
	if err != nil {
		return nil, err
	}
	cases := []TestCase{}
	return cases, json.Unmarshal([]byte(raw), &cases)
}

// LatestJob 返回需求最近的任务，没有时返回 nil。
func (s *Store) LatestJob(ctx context.Context, reqID int64) (*Job, error) {
	return latestJob(ctx, s.conn, reqID)
}

// AddMessage 保存用户消息，并让 AI 更新当前阶段的文档。
func (s *Store) AddMessage(ctx context.Context, reqID, userID int64, content string) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if _, err := tx.ExecCtx(ctx, `INSERT INTO messages (requirement_id, stage, role, content, user_id)
			VALUES ($1, $2, 'user', $3, $4)`, reqID, r.Stage(), content, userID); err != nil {
			return err
		}
		if r.Stage() == StageCode {
			if err := setStatus(ctx, tx, reqID, StatusCoding); err != nil {
				return err
			}
		}
		return enqueue(ctx, tx, reqID, jobFor(r.Stage()))
	})
}

// SaveUserEdit 把人工编辑保存为新版本。check 用于校验内容，参数为文档类型。
func (s *Store) SaveUserEdit(ctx context.Context, reqID, userID, baseID int64, content string, check func(docType string) error) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Stage() == StageCode {
			return ErrState
		}
		if err := check(r.Stage()); err != nil {
			return err
		}
		base, err := latestDocument(ctx, tx, reqID, r.Stage())
		if err != nil {
			return err
		}
		if base.Id != baseID {
			return ErrStale
		}
		id, err := insertDocument(ctx, tx, reqID, r.Stage(), content, base.Questions, "user", base.BasedOnId, userID)
		if err != nil {
			return err
		}
		_, err = tx.ExecCtx(ctx, `INSERT INTO test_cases
			(document_id, code, ac_codes, title, priority, kind, preconditions, steps, expected)
			SELECT $1, code, ac_codes, title, priority, kind, preconditions, steps, expected
			FROM test_cases WHERE document_id = $2 ORDER BY id`, id, baseID)
		return err
	})
}

// Approve 确认当前阶段的最新文档并进入下一阶段。
func (s *Store) Approve(ctx context.Context, reqID, userID, docID int64) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Stage() == StageCode {
			return ErrState
		}
		doc, err := latestDocument(ctx, tx, reqID, r.Stage())
		if err != nil {
			return err
		}
		if doc.Id != docID {
			return ErrStale
		}
		if doc.Questions != "[]" {
			return ErrQuestions
		}
		next := StatusPlanning
		if doc.Type == DocTD {
			prd, err := latestDocument(ctx, tx, reqID, DocPRD)
			if err != nil {
				return err
			}
			if doc.BasedOnId != prd.Id {
				return ErrStale
			}
			if r.TestCmd == "" {
				return ErrNoTestCmd
			}
			if r.RiskLevel == "L3" && r.ScanCmd == "" {
				return ErrNoScanCmd
			}
			next = StatusCoding
		}
		if _, err := tx.ExecCtx(ctx, `UPDATE documents SET confirmed_at = now() WHERE id = $1`, docID); err != nil {
			return err
		}
		if _, err := tx.ExecCtx(ctx, `INSERT INTO approvals (requirement_id, gate, decision, document_id, user_id)
			VALUES ($1, $2, 'approve', $3, $4)`, reqID, doc.Type, docID, userID); err != nil {
			return err
		}
		if err := setStatus(ctx, tx, reqID, next); err != nil {
			return err
		}
		if next == StatusCoding {
			return enqueue(ctx, tx, reqID, JobCode)
		}
		return enqueue(ctx, tx, reqID, JobGenerateTD)
	})
}

// Reopen 从方案阶段退回，重新修改 PRD。
func (s *Store) Reopen(ctx context.Context, reqID, userID int64) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Status != StatusPlanning {
			return ErrState
		}
		if _, err := tx.ExecCtx(ctx, `INSERT INTO approvals (requirement_id, gate, decision, user_id)
			VALUES ($1, 'td', 'reject', $2)`, reqID, userID); err != nil {
			return err
		}
		return setStatus(ctx, tx, reqID, StatusClarifying)
	})
}

// RetryJob 重新执行最近失败的任务，或启动尚未开始的编码、复审任务。
func (s *Store) RetryJob(ctx context.Context, reqID int64) error {
	return s.idle(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		job, err := latestJob(ctx, tx, reqID)
		if err != nil {
			return err
		}
		want := jobFor(r.Stage())
		switch r.Status {
		case StatusReviewing:
			want = JobReview
			if job != nil && job.Type == JobPR && job.Status == "failed" {
				want = JobPR
			} else if review, err := latestReview(ctx, tx, reqID); err != nil {
				return err
			} else if review == nil || review.CommitSha != r.HeadSha {
				return enqueue(ctx, tx, reqID, JobReview)
			}
		case StatusMerging:
			want = JobMerge
			if job != nil && job.Type == JobPR {
				want = JobPR // 更换目标分支没有成功
			}
		}
		notStarted := r.Status == StatusCoding && (job == nil || job.Type != JobCode)
		if !notStarted && (job == nil || job.Status != "failed" || job.Type != want) {
			return ErrNothingRetry
		}
		return enqueue(ctx, tx, reqID, want)
	})
}

// PausedMsg 是用户暂停任务时记录的原因。
const PausedMsg = "已暂停，已写的内容会保留"

// PauseQueued 暂停还没有开始执行的任务，返回是否需要由 worker 停止正在执行的任务。
func (s *Store) PauseQueued(ctx context.Context, reqID int64) (running bool, err error) {
	err = s.locked(ctx, reqID, func(ctx context.Context, tx sqlx.Session, _ *Requirement) error {
		job, err := latestJob(ctx, tx, reqID)
		if err != nil {
			return err
		}
		if job == nil || job.Status != "queued" && job.Status != "running" {
			return ErrState
		}
		if job.Type == JobPR || job.Type == JobMerge {
			return ErrBusy // GitHub 上的操作可能已经生效，不能中途停止
		}
		if running = job.Status == "running"; running {
			return nil
		}
		_, err = tx.ExecCtx(ctx, `UPDATE jobs SET status = 'failed', error = $2, finished_at = now() WHERE id = $1`, job.Id, PausedMsg)
		return err
	})
	return running, err
}

// CancelRequirement 取消需求；正在执行的任务由调用方通知 worker 终止。
func (s *Store) CancelRequirement(ctx context.Context, reqID int64) error {
	return s.locked(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Stage() == "" {
			return ErrState
		}
		if job, err := latestJob(ctx, tx, reqID); err != nil {
			return err
		} else if job != nil && job.Status == "running" && (job.Type == JobPR || job.Type == JobMerge) {
			return ErrBusy // GitHub 上的操作可能已经生效，不能中途取消
		}
		if _, err := tx.ExecCtx(ctx, `UPDATE jobs SET status = 'failed', error = '需求已取消', finished_at = now()
			WHERE requirement_id = $1 AND status IN ('queued', 'running')`, reqID); err != nil {
			return err
		}
		return setStatus(ctx, tx, reqID, StatusCancelled)
	})
}

// AddEvent 更新任务进度，并追加一条日志。
func (s *Store) AddEvent(ctx context.Context, jobID int64, text string) error {
	_, err := s.conn.ExecCtx(ctx, `WITH j AS (UPDATE jobs SET progress = $2 WHERE id = $1 AND status = 'running' RETURNING id)
		INSERT INTO job_events (job_id, content) SELECT id, $2 FROM j`, jobID, text)
	return err
}

// FailJob 标记需求任务失败；任务已被取消时不做修改。
func (s *Store) FailJob(ctx context.Context, job *Job, msg string) error {
	return s.locked(ctx, job.RequirementId, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if _, err := tx.ExecCtx(ctx, `UPDATE jobs SET status = 'failed', error = $2, finished_at = now()
			WHERE id = $1 AND status = 'running'`, job.Id, msg); err != nil {
			return err
		}
		if r.Status == StatusChecking {
			return setStatus(ctx, tx, r.Id, StatusCoding)
		}
		return nil
	})
}

// SaveGenerated 保存 AI 结果并完成任务。任务已被取消时返回 ErrState，不保存任何内容。
func (s *Store) SaveGenerated(ctx context.Context, job *Job, g Generated) error {
	return s.locked(ctx, job.RequirementId, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		res, err := tx.ExecCtx(ctx, `UPDATE jobs SET status = 'succeeded', finished_at = now()
			WHERE id = $1 AND status = 'running'`, job.Id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 || jobFor(r.Stage()) != job.Type {
			return errors.Join(err, ErrState)
		}
		questions, err := encodeRules(g.Questions)
		if err != nil {
			return err
		}
		docID, err := insertDocument(ctx, tx, r.Id, r.Stage(), g.Content, questions, "ai", g.BasedOnId, 0)
		if err != nil {
			return err
		}
		for _, c := range g.TestCases {
			ac, _ := json.Marshal(c.AcCodes)
			steps, _ := json.Marshal(c.Steps)
			if _, err := tx.ExecCtx(ctx, `INSERT INTO test_cases
				(document_id, code, ac_codes, title, priority, kind, preconditions, steps, expected)
				VALUES ($1, $2, $3::jsonb, $4, $5, $6, $7, $8::jsonb, $9)`, docID, c.Code, string(ac), c.Title,
				c.Priority, c.Kind, c.Preconditions, string(steps), c.Expected); err != nil {
				return err
			}
		}
		_, err = tx.ExecCtx(ctx, `INSERT INTO messages (requirement_id, stage, role, content)
			VALUES ($1, $2, 'assistant', $3)`, r.Id, r.Stage(), g.Reply)
		return err
	})
}

// locked 锁定需求后执行 fn，保证状态检查和修改是原子的。
func (s *Store) locked(ctx context.Context, reqID int64, fn func(context.Context, sqlx.Session, *Requirement) error) error {
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		if _, err := tx.ExecCtx(ctx, `SELECT 1 FROM requirements WHERE id = $1 FOR UPDATE`, reqID); err != nil {
			return err
		}
		r, err := getRequirement(ctx, tx, reqID)
		if err != nil {
			return err
		}
		return fn(ctx, tx, r)
	})
}

// idle 在 locked 的基础上，要求需求未结束且没有活动任务。
func (s *Store) idle(ctx context.Context, reqID int64, fn func(context.Context, sqlx.Session, *Requirement) error) error {
	return s.locked(ctx, reqID, func(ctx context.Context, tx sqlx.Session, r *Requirement) error {
		if r.Stage() == "" {
			return ErrState
		}
		job, err := latestJob(ctx, tx, reqID)
		if err != nil {
			return err
		}
		if job != nil && (job.Status == "queued" || job.Status == "running") {
			return ErrBusy
		}
		return fn(ctx, tx, r)
	})
}

func jobFor(stage string) string {
	switch stage {
	case DocPRD:
		return JobGeneratePRD
	case DocTD:
		return JobGenerateTD
	case StageCode:
		return JobCode
	}
	return ""
}

func enqueue(ctx context.Context, tx sqlx.Session, reqID int64, jobType string) error {
	_, err := tx.ExecCtx(ctx, `INSERT INTO jobs (requirement_id, type) VALUES ($1, $2)`, reqID, jobType)
	return err
}

func setStatus(ctx context.Context, tx sqlx.Session, reqID int64, status string) error {
	_, err := tx.ExecCtx(ctx, `WITH changed AS (UPDATE requirements SET status = $2, updated_at = now()
		WHERE id = $1 AND status <> $2 RETURNING id, status)
		INSERT INTO status_events (requirement_id, status) SELECT id, status FROM changed`, reqID, status)
	return err
}

func getRequirement(ctx context.Context, s sqlx.Session, id int64) (*Requirement, error) {
	return queryOne[Requirement](ctx, s, reqSelect+` WHERE r.id = $1`, id)
}

func latestDocument(ctx context.Context, s sqlx.Session, reqID int64, docType string) (*Document, error) {
	return queryOne[Document](ctx, s, `SELECT `+docCols+` FROM documents
		WHERE requirement_id = $1 AND type = $2 ORDER BY version DESC LIMIT 1`, reqID, docType)
}

func latestJob(ctx context.Context, s sqlx.Session, reqID int64) (*Job, error) {
	job, err := queryOne[Job](ctx, s, `SELECT `+jobCols+` FROM jobs WHERE requirement_id = $1 ORDER BY id DESC LIMIT 1`, reqID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return job, err
}

func insertDocument(ctx context.Context, tx sqlx.Session, reqID int64, docType, content, questions, source string, basedOn, userID int64) (int64, error) {
	var id int64
	err := tx.QueryRowCtx(ctx, &id, `INSERT INTO documents
		(requirement_id, type, version, content, questions, source, based_on_id, user_id)
		VALUES ($1, $2, (SELECT COALESCE(max(version), 0) + 1 FROM documents WHERE requirement_id = $1 AND type = $2),
			$3, $4::jsonb, $5, NULLIF($6::bigint, 0), NULLIF($7::bigint, 0)) RETURNING id`,
		reqID, docType, content, questions, source, basedOn, userID)
	return id, err
}

func queryOne[T any](ctx context.Context, s sqlx.Session, query string, args ...any) (*T, error) {
	var v T
	err := s.QueryRowCtx(ctx, &v, query, args...)
	if errors.Is(err, sqlx.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}
