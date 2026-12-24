-- +goose Up
CREATE TABLE repos (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    git_url        text        NOT NULL,
    canonical_url  text        NOT NULL UNIQUE,
    kind           text        NOT NULL CHECK (kind IN ('frontend', 'backend', 'fullstack')),
    default_branch text        NOT NULL DEFAULT '',
    local_path     text        NOT NULL,
    clone_status   text        NOT NULL DEFAULT 'pending'
        CHECK (clone_status IN ('pending', 'cloning', 'ready', 'empty', 'failed')),
    clone_error    text        NOT NULL DEFAULT '',
    build_cmd      text        NOT NULL DEFAULT '',
    lint_cmd       text        NOT NULL DEFAULT '',
    test_cmd       text        NOT NULL DEFAULT '',
    scan_cmd       text        NOT NULL DEFAULT '',
    risk_rules     jsonb       NOT NULL DEFAULT '[]',
    commit_docs    boolean     NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE jobs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    repo_id     bigint REFERENCES repos (id),
    type        text        NOT NULL,
    status      text        NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    error       text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    started_at  timestamptz,
    finished_at timestamptz
);

CREATE INDEX jobs_queued_idx ON jobs (id) WHERE status = 'queued';
-- 同一仓库同时只能有一个活动的克隆任务
CREATE UNIQUE INDEX jobs_active_clone_idx ON jobs (repo_id)
    WHERE type = 'clone_repo' AND status IN ('queued', 'running');

-- +goose Down
DROP TABLE jobs;
DROP TABLE repos;
