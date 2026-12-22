-- +goose Up
ALTER TABLE users ADD COLUMN profile_picture text REFERENCES uploads(id) ON DELETE SET NULL;
-- +goose Down
ALTER TABLE users DROP COLUMN profile_picture;
