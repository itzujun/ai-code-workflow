-- +goose Up
-- 当前 AI 会话最近一次请求的上下文大小（token），达到上限后自动新开会话。
ALTER TABLE requirement_repos ADD COLUMN session_tokens bigint NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE requirement_repos DROP COLUMN session_tokens;
