-- +goose Up
-- 上次成功调用的简短结论，新开会话时带入提示词，避免重复已完成的工作。
ALTER TABLE requirement_repos ADD COLUMN session_summary text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE requirement_repos DROP COLUMN session_summary;
