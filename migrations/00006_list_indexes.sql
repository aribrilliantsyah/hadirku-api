-- +goose Up
-- Lists filter by person, status and date, newest first.
CREATE INDEX submissions_user_date ON submissions(user_id, work_date DESC, id DESC);
CREATE INDEX submissions_submitter_date ON submissions(submitted_by, work_date DESC, id DESC);
CREATE INDEX submissions_status_date ON submissions(status, work_date DESC, id DESC);
CREATE INDEX submission_approvals_decided ON submission_approvals(decided_by, decided_at DESC) WHERE decided_by IS NOT NULL;
CREATE INDEX submission_approvals_open_hrd ON submission_approvals(submission_id) WHERE status = 'pending' AND stage = 'hrd';
CREATE INDEX attendance_date ON attendance(work_date);
CREATE INDEX users_name ON users(lower(name), id);
-- +goose Down
DROP INDEX users_name;
DROP INDEX attendance_date;
DROP INDEX submission_approvals_open_hrd;
DROP INDEX submission_approvals_decided;
DROP INDEX submissions_status_date;
DROP INDEX submissions_submitter_date;
DROP INDEX submissions_user_date;
