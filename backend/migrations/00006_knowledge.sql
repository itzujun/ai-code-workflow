-- +goose Up
CREATE TABLE knowledge_docs (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    repo_id    bigint      NOT NULL REFERENCES repos (id),
    topic      text        NOT NULL,
    version    int         NOT NULL,
    content    text        NOT NULL,
    sources    jsonb       NOT NULL DEFAULT '[]',
    branch     text        NOT NULL,
    commit_sha text        NOT NULL,
    source     text        NOT NULL CHECK (source IN ('ai', 'user')),
    user_id    bigint REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (repo_id, topic, version)
);
CREATE UNIQUE INDEX jobs_active_knowledge_idx ON jobs (repo_id)
    WHERE type = 'generate_knowledge' AND status IN ('queued', 'running');

-- +goose Down
DROP INDEX jobs_active_knowledge_idx;
DROP TABLE knowledge_docs;
