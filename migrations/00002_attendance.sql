-- +goose Up
CREATE TABLE office_config (
 id integer PRIMARY KEY CHECK(id=1), name text NOT NULL,
 latitude double precision NOT NULL CHECK(latitude BETWEEN -90 AND 90), longitude double precision NOT NULL CHECK(longitude BETWEEN -180 AND 180),
 radius_m integer NOT NULL CHECK(radius_m>0), annual_leave integer NOT NULL CHECK(annual_leave>=0), cutoff_day integer NOT NULL CHECK(cutoff_day BETWEEN 1 AND 31),
 start_time time NOT NULL, end_time time NOT NULL CHECK(end_time>start_time)
);
CREATE TABLE absence_types(id bigserial PRIMARY KEY, seed_key text UNIQUE, name text UNIQUE NOT NULL, cut_annual_leave boolean NOT NULL, active boolean NOT NULL DEFAULT true);
CREATE TABLE office_holidays(work_date date PRIMARY KEY, name text NOT NULL);
CREATE TABLE attendance(
 user_id bigint NOT NULL REFERENCES users(id),work_date date NOT NULL, mode text NOT NULL CHECK(mode IN ('wfo','wfh')),
 check_in timestamptz NOT NULL DEFAULT now(),check_out timestamptz,
 latitude double precision NOT NULL,longitude double precision NOT NULL,checkout_latitude double precision,checkout_longitude double precision,
 late_minutes integer NOT NULL, required_minutes integer NOT NULL,PRIMARY KEY(user_id,work_date)
);
CREATE TABLE submissions(
 id bigserial PRIMARY KEY,user_id bigint NOT NULL REFERENCES users(id),kind text NOT NULL CHECK(kind IN ('absence','overtime')),work_date date NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected','cancelled')),absence_type_id bigint REFERENCES absence_types(id),reason text NOT NULL,attachment text NOT NULL DEFAULT '',
 cut_leave boolean NOT NULL, reviewed_by bigint REFERENCES users(id),reviewed_at timestamptz,overtime_start timestamptz,overtime_end timestamptz,created_at timestamptz NOT NULL DEFAULT now(),
 CHECK((kind='absence')=(absence_type_id IS NOT NULL))
);
CREATE UNIQUE INDEX submission_open ON submissions(user_id,work_date,kind) WHERE status IN ('pending','approved');
-- +goose Down
DROP TABLE office_holidays,submissions,attendance,absence_types,office_config;
