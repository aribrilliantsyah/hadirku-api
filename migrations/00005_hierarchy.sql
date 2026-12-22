-- +goose Up
ALTER TABLE users ADD COLUMN supervisor_id bigint REFERENCES users(id) ON DELETE SET NULL,
 ADD CONSTRAINT users_not_own_supervisor CHECK (supervisor_id <> id);
CREATE INDEX users_supervisor ON users(supervisor_id);
ALTER TABLE submissions ADD COLUMN submitted_by bigint REFERENCES users(id);
UPDATE submissions SET submitted_by = user_id;
ALTER TABLE submissions ALTER COLUMN submitted_by SET NOT NULL;
CREATE TABLE submission_approvals (
 submission_id bigint NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
 step smallint NOT NULL CHECK (step > 0),
 stage text NOT NULL CHECK (stage IN ('supervisor','hrd')),
 approver_id bigint REFERENCES users(id),
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
 decided_by bigint REFERENCES users(id),
 decided_at timestamptz,
 PRIMARY KEY (submission_id, step),
 CHECK ((stage = 'supervisor') = (approver_id IS NOT NULL)),
 CHECK ((status = 'pending') = (decided_at IS NULL))
);
CREATE INDEX submission_approvals_open ON submission_approvals(approver_id) WHERE status = 'pending';
-- Requests still pending before this migration keep their single HRD decision.
INSERT INTO submission_approvals(submission_id, step, stage) SELECT id, 1, 'hrd' FROM submissions WHERE status = 'pending';
-- +goose Down
DROP TABLE submission_approvals;
ALTER TABLE submissions DROP COLUMN submitted_by;
ALTER TABLE users DROP COLUMN supervisor_id;
