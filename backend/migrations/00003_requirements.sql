-- +goose Up
CREATE TABLE requirements (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title       text        NOT NULL,
    description text        NOT NULL,
    task_type   text        NOT NULL,
    risk_level  text        NOT NULL CHECK (risk_level IN ('L1', 'L2', 'L3')),
    status      text        NOT NULL DEFAULT 'clarifying' CHECK (status IN
        ('clarifying', 'planning', 'coding', 'checking', 'reviewing', 'merging', 'done', 'blocked', 'cancelled')),
    created_by  bigint      NOT NULL REFERENCES users (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE requirement_repos (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id bigint  NOT NULL REFERENCES requirements (id),
    repo_id        bigint  NOT NULL REFERENCES repos (id),
    is_target      boolean NOT NULL DEFAULT true,
    base_branch    text    NOT NULL,
    branch         text    NOT NULL,
    UNIQUE (requirement_id, repo_id),
    UNIQUE (repo_id, branch)
);
-- v1.0 每个需求只修改一个仓库
CREATE UNIQUE INDEX requirement_repos_target_idx ON requirement_repos (requirement_id) WHERE is_target;

CREATE TABLE messages (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id bigint      NOT NULL REFERENCES requirements (id),
    stage          text        NOT NULL CHECK (stage IN ('prd', 'td')),
    role           text        NOT NULL CHECK (role IN ('user', 'assistant')),
    content        text        NOT NULL,
    user_id        bigint REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX messages_requirement_idx ON messages (requirement_id, id);

CREATE TABLE documents (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id bigint      NOT NULL REFERENCES requirements (id),
    type           text        NOT NULL CHECK (type IN ('prd', 'td')),
    version        int         NOT NULL,
    content        text        NOT NULL,
    questions      jsonb       NOT NULL DEFAULT '[]',
    source         text        NOT NULL CHECK (source IN ('ai', 'user')),
    based_on_id    bigint REFERENCES documents (id),
    user_id        bigint REFERENCES users (id),
    confirmed_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (requirement_id, type, version)
);

CREATE TABLE test_cases (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_id   bigint NOT NULL REFERENCES documents (id),
    code          text   NOT NULL,
    ac_codes      jsonb  NOT NULL,
    title         text   NOT NULL,
    priority      text   NOT NULL CHECK (priority IN ('P0', 'P1', 'P2')),
    kind          text   NOT NULL CHECK (kind IN ('auto', 'manual')),
    preconditions text   NOT NULL,
    steps         jsonb  NOT NULL,
    expected      text   NOT NULL,
    UNIQUE (document_id, code)
);

CREATE TABLE approvals (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id bigint      NOT NULL REFERENCES requirements (id),
    gate           text        NOT NULL CHECK (gate IN ('prd', 'td', 'review', 'merge')),
    decision       text        NOT NULL CHECK (decision IN ('approve', 'reject')),
    document_id    bigint REFERENCES documents (id),
    user_id        bigint      NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE jobs ADD COLUMN requirement_id bigint REFERENCES requirements (id);
ALTER TABLE jobs ADD COLUMN progress text NOT NULL DEFAULT '';
-- 每个需求同时只能有一个活动任务
CREATE UNIQUE INDEX jobs_active_requirement_idx ON jobs (requirement_id) WHERE status IN ('queued', 'running');

-- +goose Down
DROP INDEX jobs_active_requirement_idx;
DELETE FROM jobs WHERE requirement_id IS NOT NULL;
ALTER TABLE jobs DROP COLUMN progress, DROP COLUMN requirement_id;
DROP TABLE approvals, test_cases, documents, messages, requirement_repos, requirements;
