-- +goose Up
ALTER TABLE requirement_repos
    ADD COLUMN pushed_sha text   NOT NULL DEFAULT '', -- 最近一次推送到远程工作分支的提交
    ADD COLUMN pr_number  bigint NOT NULL DEFAULT 0,
    ADD COLUMN pr_url     text   NOT NULL DEFAULT '',
    ADD COLUMN merge_sha  text   NOT NULL DEFAULT '';
ALTER TABLE approvals ADD COLUMN commit_sha text NOT NULL DEFAULT '';
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_stage_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_stage_check CHECK (stage IN ('prd', 'td', 'code', 'fix', 'review', 'knowledge'));

CREATE TABLE reviews (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id bigint      NOT NULL REFERENCES requirements (id),
    job_id         bigint      NOT NULL REFERENCES jobs (id),
    commit_sha     text        NOT NULL,
    summary        text        NOT NULL,
    findings       jsonb       NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reviews_requirement_idx ON reviews (requirement_id, id);

-- +goose Down
DROP TABLE reviews;
DELETE FROM ai_usage WHERE stage = 'review';
ALTER TABLE ai_usage DROP CONSTRAINT ai_usage_stage_check;
ALTER TABLE ai_usage ADD CONSTRAINT ai_usage_stage_check CHECK (stage IN ('prd', 'td', 'code', 'fix', 'knowledge'));
ALTER TABLE approvals DROP COLUMN commit_sha;
ALTER TABLE requirement_repos DROP COLUMN pushed_sha, DROP COLUMN pr_number, DROP COLUMN pr_url, DROP COLUMN merge_sha;
