-- +goose Up
CREATE TABLE users (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 username text NOT NULL UNIQUE, name text NOT NULL, role text NOT NULL CHECK(role IN ('admin','hrd','karyawan')),
 email text NOT NULL UNIQUE, password_hash text NOT NULL, active boolean NOT NULL DEFAULT true,
 can_wfh boolean NOT NULL DEFAULT false, device_required boolean NOT NULL DEFAULT false, device_id text,
 user_code text UNIQUE, phone text NOT NULL DEFAULT '', address text NOT NULL DEFAULT '', description text NOT NULL DEFAULT '', started_work_at date
);
CREATE UNIQUE INDEX users_device ON users(device_id) WHERE device_id IS NOT NULL;
CREATE TABLE sessions (
 digest bytea PRIMARY KEY, user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user ON sessions(user_id);
CREATE TABLE password_resets (
 user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 digest bytea UNIQUE NOT NULL,
 expires_at timestamptz NOT NULL
);
-- +goose Down
DROP TABLE password_resets;
DROP TABLE sessions;
DROP TABLE users;
