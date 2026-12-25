package store

import "context"

const (
	UsageFix       = "fix"
	UsageReview    = "review"
	UsageKnowledge = "knowledge"
)

// Usage 是 AI 的 token 用量，可以是一次调用，也可以是一个步骤的合计。
type Usage struct {
	Stage            string `db:"stage"`
	Calls            int64  `db:"calls"`
	InputTokens      int64  `db:"input_tokens"`
	CacheReadTokens  int64  `db:"cache_read_tokens"`
	CacheWriteTokens int64  `db:"cache_write_tokens"`
	OutputTokens     int64  `db:"output_tokens"`
	DurationMs       int64  `db:"duration_ms"`
	Partial          bool   `db:"partial"`
}

const usageCols = `stage, count(*) AS calls, sum(input_tokens)::bigint AS input_tokens,
	sum(cache_read_tokens)::bigint AS cache_read_tokens, sum(cache_write_tokens)::bigint AS cache_write_tokens,
	sum(output_tokens)::bigint AS output_tokens, sum(duration_ms)::bigint AS duration_ms, bool_or(partial) AS partial`

// SaveUsage 记录一次 AI 调用的用量并返回记录 ID，所属的需求和仓库取自任务。
// id 为 0 时新建，否则更新：调用过程中会多次保存累计用量。
func (s *Store) SaveUsage(ctx context.Context, id, jobID int64, model string, u Usage) (int64, error) {
	if id != 0 {
		_, err := s.conn.ExecCtx(ctx, `UPDATE ai_usage SET input_tokens = $2, cache_read_tokens = $3,
			cache_write_tokens = $4, output_tokens = $5, duration_ms = $6, partial = $7 WHERE id = $1`,
			id, u.InputTokens, u.CacheReadTokens, u.CacheWriteTokens, u.OutputTokens, u.DurationMs, u.Partial)
		return id, err
	}
	err := s.conn.QueryRowCtx(ctx, &id, `INSERT INTO ai_usage (job_id, requirement_id, repo_id, stage, model,
		input_tokens, cache_read_tokens, cache_write_tokens, output_tokens, duration_ms, partial)
		SELECT id, requirement_id, repo_id, $2, $3, $4, $5, $6, $7, $8, $9 FROM jobs WHERE id = $1 RETURNING id`,
		jobID, u.Stage, model, u.InputTokens, u.CacheReadTokens, u.CacheWriteTokens, u.OutputTokens, u.DurationMs, u.Partial)
	return id, err
}

// JobTokens 返回一次执行用于限额的 token 数：只计算非缓存的输入和输出。
// 缓存命中虽然也计入用量统计，但价格很低，而且每次请求都会重复命中，不应算作实际消耗。
func (s *Store) JobTokens(ctx context.Context, jobID int64) (int64, error) {
	var n int64
	err := s.conn.QueryRowCtx(ctx, &n, `SELECT COALESCE(sum(input_tokens + output_tokens), 0)::bigint
		FROM ai_usage WHERE job_id = $1`, jobID)
	return n, err
}

// RequirementUsage 按步骤合计需求的用量。
func (s *Store) RequirementUsage(ctx context.Context, reqID int64) ([]Usage, error) {
	var items []Usage
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT `+usageCols+` FROM ai_usage
		WHERE requirement_id = $1 GROUP BY stage ORDER BY min(id)`, reqID)
	return items, err
}

// KnowledgeUsage 合计仓库知识库的用量，没有记录时为空。
func (s *Store) KnowledgeUsage(ctx context.Context, repoID int64) ([]Usage, error) {
	var items []Usage
	err := s.conn.QueryRowsCtx(ctx, &items, `SELECT `+usageCols+` FROM ai_usage
		WHERE repo_id = $1 AND stage = 'knowledge' GROUP BY stage`, repoID)
	return items, err
}
