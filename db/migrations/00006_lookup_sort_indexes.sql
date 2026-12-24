-- +goose Up
-- Keeps station pickers ordered by display name without sorting the full table.
CREATE INDEX stations_name_id_idx ON stations(name, id);

-- Supports the favorites page ordering by most recently saved route.
CREATE INDEX favorites_created_at_idx ON favorites(created_at DESC);

-- +goose Down
DROP INDEX favorites_created_at_idx;
DROP INDEX stations_name_id_idx;
