-- +goose Up
-- 合并到哪个分支，为空时使用基准分支。
ALTER TABLE requirement_repos ADD COLUMN target_branch text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE requirement_repos DROP COLUMN target_branch;
