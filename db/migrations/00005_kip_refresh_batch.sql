-- +goose Up
CREATE TABLE kip_refresh_runs (
  run_id TEXT PRIMARY KEY,
  status TEXT NOT NULL,
  station_count INTEGER NOT NULL DEFAULT 0,
  train_count INTEGER NOT NULL DEFAULT 0,
  schedule_count INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE kip_staging_stations (
  run_id TEXT NOT NULL REFERENCES kip_refresh_runs(run_id),
  source_key TEXT NOT NULL,
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  line TEXT NOT NULL,
  PRIMARY KEY(run_id, source_key)
);

CREATE TABLE kip_staging_trains (
  run_id TEXT NOT NULL REFERENCES kip_refresh_runs(run_id),
  source_key TEXT NOT NULL,
  train_number TEXT NOT NULL,
  route_name TEXT NOT NULL,
  PRIMARY KEY(run_id, source_key)
);

CREATE TABLE kip_staging_schedules (
  run_id TEXT NOT NULL REFERENCES kip_refresh_runs(run_id),
  source_key TEXT NOT NULL,
  train_key TEXT NOT NULL,
  station_code TEXT NOT NULL,
  arrival TEXT NOT NULL,
  departure TEXT NOT NULL,
  sequence INTEGER NOT NULL,
  PRIMARY KEY(run_id, source_key)
);

CREATE TABLE kip_refresh_checkpoints (
  run_id TEXT NOT NULL REFERENCES kip_refresh_runs(run_id),
  table_name TEXT NOT NULL,
  batch_number INTEGER NOT NULL,
  record_count INTEGER NOT NULL,
  status TEXT NOT NULL,
  completed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY(run_id, table_name, batch_number)
);

CREATE INDEX kip_staging_schedules_lookup_idx
  ON kip_staging_schedules(run_id, train_key, sequence);

-- +goose Down
DROP INDEX kip_staging_schedules_lookup_idx;
DROP TABLE kip_refresh_checkpoints;
DROP TABLE kip_staging_schedules;
DROP TABLE kip_staging_trains;
DROP TABLE kip_staging_stations;
DROP TABLE kip_refresh_runs;
