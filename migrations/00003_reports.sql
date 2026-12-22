-- +goose Up
CREATE TABLE reports (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 title text NOT NULL, start_date date NOT NULL, end_date date NOT NULL CHECK (end_date >= start_date),
 generated_by bigint NOT NULL REFERENCES users(id), generated_at timestamptz NOT NULL DEFAULT now(), details jsonb NOT NULL
);
CREATE TABLE uploads (
 id text PRIMARY KEY, owner_id bigint NOT NULL REFERENCES users(id), media_type text NOT NULL, size_bytes bigint NOT NULL CHECK(size_bytes > 0)
);
-- +goose Down
DROP TABLE uploads;
DROP TABLE reports;
