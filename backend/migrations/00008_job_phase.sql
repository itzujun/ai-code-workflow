-- +goose Up
ALTER TABLE jobs
    ADD COLUMN phases           text   NOT NULL DEFAULT '', -- 依次经过的阶段，逗号分隔，最后一个是当前阶段
    ADD COLUMN phase_started_at timestamptz,
    ADD COLUMN round            bigint NOT NULL DEFAULT 0;  -- 自动修复轮次，0 表示首次

-- +goose Down
ALTER TABLE jobs DROP COLUMN phases, DROP COLUMN phase_started_at, DROP COLUMN round;
