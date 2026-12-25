// Package jobview 把任务转换为接口返回的格式。
package jobview

import (
	"database/sql"
	"strings"
	"time"

	"github.com/itzujun/ai-code-workflow/backend/internal/store"
	"github.com/itzujun/ai-code-workflow/backend/internal/types"
)

// From 转换任务，job 为 nil 时返回 nil。
func From(job *store.Job) *types.Job {
	if job == nil {
		return nil
	}
	phases := []string{}
	if job.Phases != "" {
		phases = strings.Split(job.Phases, ",")
	}
	return &types.Job{Id: job.Id, Type: job.Type, Status: job.Status, Error: job.Error, Paused: job.Status == "failed" && job.Error == store.PausedMsg, Progress: job.Progress, Phases: phases,
		Round: job.Round, StartedAt: Time(job.StartedAt), PhaseStartedAt: Time(job.PhaseStartedAt)}
}

// Time 转换时间，没有值时返回空字符串。
func Time(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format(time.RFC3339)
}
