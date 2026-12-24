-- +goose Up
CREATE TABLE status_events (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id bigint      NOT NULL REFERENCES requirements (id),
    status         text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX status_events_requirement_idx ON status_events (requirement_id, id);

-- 用已有的创建和确认记录补全历史；评审时间取最近一次成功的编码任务
INSERT INTO status_events (requirement_id, status, created_at)
SELECT requirement_id, status, at FROM (
    SELECT id AS requirement_id, 'clarifying' AS status, created_at AS at FROM requirements
    UNION ALL
    SELECT requirement_id, CASE WHEN decision = 'reject' THEN 'clarifying' WHEN gate = 'prd' THEN 'planning' ELSE 'coding' END,
        created_at FROM approvals WHERE gate IN ('prd', 'td')
    UNION ALL
    SELECT r.id, r.status, COALESCE((SELECT max(finished_at) FROM jobs
        WHERE requirement_id = r.id AND type = 'code' AND status = 'succeeded'), r.updated_at)
        FROM requirements r WHERE r.status NOT IN ('clarifying', 'planning', 'coding', 'checking')
) h ORDER BY at;

-- +goose Down
DROP TABLE status_events;
