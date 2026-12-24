package store

import (
	"context"
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type KnowledgeDoc struct {
	Id        int64     `db:"id"`
	Topic     string    `db:"topic"`
	Version   int64     `db:"version"`
	Content   string    `db:"content"`
	Sources   string    `db:"sources"` // JSON 数组，AI 参考的文件
	Branch    string    `db:"branch"`
	CommitSha string    `db:"commit_sha"`
	Source    string    `db:"source"`
	CreatedAt time.Time `db:"created_at"`
}

// Knowledge 返回仓库每个主题的最新版本。
func (s *Store) Knowledge(ctx context.Context, repoID int64) ([]KnowledgeDoc, error) {
	var items []KnowledgeDoc
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT DISTINCT ON (topic) id, topic, version, content, sources, branch,
		commit_sha, source, created_at FROM knowledge_docs WHERE repo_id = $1 ORDER BY topic, version DESC`, repoID)
	return items, err
}

// KnowledgeJob 返回仓库最近的知识库任务，没有时返回 nil。
func (s *Store) KnowledgeJob(ctx context.Context, repoID int64) (*Job, error) {
	job, err := queryOne[Job](ctx, s.conn, `SELECT `+jobCols+` FROM jobs
		WHERE repo_id = $1 AND type = $2 ORDER BY id DESC LIMIT 1`, repoID, JobKnowledge)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return job, err
}

// StartKnowledge 创建生成知识库的任务，已有活动任务时返回 ErrBusy。
func (s *Store) StartKnowledge(ctx context.Context, repoID int64) error {
	res, err := s.conn.ExecCtx(ctx, `INSERT INTO jobs (repo_id, type) VALUES ($1, $2)
		ON CONFLICT (repo_id) WHERE type = 'generate_knowledge' AND status IN ('queued', 'running') DO NOTHING`, repoID, JobKnowledge)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrBusy)
	}
	return nil
}

// CancelKnowledge 取消活动任务；正在执行的由调用方通知 worker 终止。已生成的主题会保留。
func (s *Store) CancelKnowledge(ctx context.Context, repoID int64) error {
	res, err := s.conn.ExecCtx(ctx, `UPDATE jobs SET status = 'failed', error = '已停止，生成完的主题已保留', finished_at = now()
		WHERE repo_id = $1 AND type = $2 AND status IN ('queued', 'running')`, repoID, JobKnowledge)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrState)
	}
	return nil
}

// SaveKnowledge 保存 AI 生成的主题。任务已不在执行，或生成期间用户编辑过（baseID 不是最新）时，不覆盖并返回错误。
func (s *Store) SaveKnowledge(ctx context.Context, job *Job, baseID int64, d KnowledgeDoc) error {
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		var status string
		if err := tx.QueryRowCtx(ctx, &status, `SELECT status FROM jobs WHERE id = $1 FOR UPDATE`, job.Id); err != nil {
			return err
		}
		if status != "running" {
			return ErrState
		}
		d.Source = "ai"
		return insertKnowledge(ctx, tx, job.RepoId, baseID, 0, d)
	})
}

// EditKnowledge 把人工编辑保存为新版本，沿用原来对应的代码版本。
func (s *Store) EditKnowledge(ctx context.Context, repoID, userID, baseID int64, topic, content string) error {
	return s.conn.TransactCtx(ctx, func(ctx context.Context, tx sqlx.Session) error {
		base, err := queryOne[KnowledgeDoc](ctx, tx, `SELECT id, topic, version, content, sources, branch, commit_sha,
			source, created_at FROM knowledge_docs WHERE id = $1 AND repo_id = $2 AND topic = $3`, baseID, repoID, topic)
		if err != nil {
			return err
		}
		base.Content, base.Source = content, "user"
		return insertKnowledge(ctx, tx, repoID, baseID, userID, *base)
	})
}

// FinishJob 结束仓库任务，errMsg 为空表示成功；任务已被取消时不做修改。
func (s *Store) FinishJob(ctx context.Context, jobID int64, errMsg string) error {
	status := "succeeded"
	if errMsg != "" {
		status = "failed"
	}
	_, err := s.conn.ExecCtx(ctx, `UPDATE jobs SET status = $2, error = $3, finished_at = now()
		WHERE id = $1 AND status = 'running'`, jobID, status, errMsg)
	return err
}

func insertKnowledge(ctx context.Context, tx sqlx.Session, repoID, baseID, userID int64, d KnowledgeDoc) error {
	// 锁定仓库，保证版本检查和写入是原子的
	if _, err := tx.ExecCtx(ctx, `SELECT 1 FROM repos WHERE id = $1 FOR UPDATE`, repoID); err != nil {
		return err
	}
	var latest struct {
		Id      int64 `db:"id"`
		Version int64 `db:"version"`
	}
	err := tx.QueryRowCtx(ctx, &latest, `SELECT id, version FROM knowledge_docs
		WHERE repo_id = $1 AND topic = $2 ORDER BY version DESC LIMIT 1`, repoID, d.Topic)
	if err != nil && !errors.Is(err, sqlx.ErrNotFound) {
		return err
	}
	if latest.Id != baseID {
		return ErrStale
	}
	_, err = tx.ExecCtx(ctx, `INSERT INTO knowledge_docs
		(repo_id, topic, version, content, sources, branch, commit_sha, source, user_id)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8, NULLIF($9::bigint, 0))`, repoID, d.Topic, latest.Version+1,
		d.Content, d.Sources, d.Branch, d.CommitSha, d.Source, userID)
	return err
}
