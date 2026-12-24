-- +goose Up
ALTER TABLE repos ADD COLUMN format_cmd text NOT NULL DEFAULT '';
ALTER TABLE requirements ADD COLUMN risk_reason text NOT NULL DEFAULT '';
ALTER TABLE requirement_repos ADD COLUMN base_sha text NOT NULL DEFAULT '';
ALTER TABLE requirement_repos ADD COLUMN head_sha text NOT NULL DEFAULT '';
ALTER TABLE test_cases ADD COLUMN test_ref text NOT NULL DEFAULT '';
ALTER TABLE messages DROP CONSTRAINT messages_stage_check;
ALTER TABLE messages ADD CONSTRAINT messages_stage_check CHECK (stage IN ('prd', 'td', 'code'));

CREATE TABLE check_runs (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id bigint      NOT NULL REFERENCES requirements (id),
    job_id         bigint      NOT NULL REFERENCES jobs (id),
    kind           text        NOT NULL CHECK (kind IN ('format', 'build', 'lint', 'test', 'scan', 'cases')),
    round          int         NOT NULL,
    is_baseline    boolean     NOT NULL,
    command        text        NOT NULL,
    commit_sha     text        NOT NULL,
    passed         boolean     NOT NULL,
    output         text        NOT NULL,
    duration_ms    bigint      NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX check_runs_requirement_idx ON check_runs (requirement_id, id);

CREATE TABLE test_case_runs (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    test_case_id bigint      NOT NULL REFERENCES test_cases (id),
    commit_sha   text        NOT NULL,
    result       text        NOT NULL CHECK (result IN ('passed', 'failed', 'skipped')),
    note         text        NOT NULL DEFAULT '',
    user_id      bigint REFERENCES users (id), -- 为空表示由平台自动判定
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX test_case_runs_case_idx ON test_case_runs (test_case_id, id);

CREATE TABLE job_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    job_id     bigint      NOT NULL REFERENCES jobs (id),
    content    text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX job_events_job_idx ON job_events (job_id, id);

-- +goose Down
DROP TABLE job_events, test_case_runs, check_runs;
DELETE FROM messages WHERE stage = 'code';
ALTER TABLE messages DROP CONSTRAINT messages_stage_check;
ALTER TABLE messages ADD CONSTRAINT messages_stage_check CHECK (stage IN ('prd', 'td'));
ALTER TABLE test_cases DROP COLUMN test_ref;
ALTER TABLE requirement_repos DROP COLUMN base_sha, DROP COLUMN head_sha;
ALTER TABLE requirements DROP COLUMN risk_reason;
ALTER TABLE repos DROP COLUMN format_cmd;
