-- +goose Up
CREATE TABLE ai_usage (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    job_id             bigint      NOT NULL REFERENCES jobs (id),
    requirement_id     bigint REFERENCES requirements (id),
    repo_id            bigint REFERENCES repos (id),
    stage              text        NOT NULL CHECK (stage IN ('prd', 'td', 'code', 'fix', 'knowledge')),
    model              text        NOT NULL,
    input_tokens       bigint      NOT NULL, -- 不含缓存
    cache_read_tokens  bigint      NOT NULL,
    cache_write_tokens bigint      NOT NULL,
    output_tokens      bigint      NOT NULL,
    duration_ms        bigint      NOT NULL,
    partial            boolean     NOT NULL, -- 调用被中断，实际用量可能更多
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_usage_requirement_idx ON ai_usage (requirement_id);
CREATE INDEX ai_usage_repo_idx ON ai_usage (repo_id) WHERE stage = 'knowledge';

-- +goose Down
DROP TABLE ai_usage;
