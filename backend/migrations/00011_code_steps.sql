-- +goose Up
-- 首次编写代码的进度：已完成的步数、是否全部写完，以及被中断、可以接着继续的 AI 会话。
ALTER TABLE requirement_repos
    ADD COLUMN code_step  bigint  NOT NULL DEFAULT 0,
    ADD COLUMN code_done  boolean NOT NULL DEFAULT false,
    ADD COLUMN session_id text    NOT NULL DEFAULT '';
UPDATE requirement_repos rr SET code_done = true WHERE EXISTS (
    SELECT 1 FROM test_cases t JOIN documents d ON d.id = t.document_id
    WHERE d.requirement_id = rr.requirement_id AND t.test_ref <> '')
    OR EXISTS (SELECT 1 FROM status_events e WHERE e.requirement_id = rr.requirement_id AND e.status = 'reviewing');

-- +goose Down
ALTER TABLE requirement_repos DROP COLUMN code_step, DROP COLUMN code_done, DROP COLUMN session_id;
