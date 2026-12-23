-- +goose Up
-- Covers the destination-side join used by direct departures and transfers.
CREATE INDEX schedules_station_train_sequence_idx
  ON schedules(station_id, train_id, sequence);

-- +goose Down
DROP INDEX schedules_station_train_sequence_idx;
