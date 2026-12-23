package main

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestNormalizeKeepsPassengerCommuterJourneysOnly(t *testing.T) {
	stations := []kipStation{{ID: "MRI", Name: "MANGGARAI", Active: "Y", Group: 0}, {ID: "BKS", Name: "BEKASI", Active: "Y", Group: 0}}
	records := map[string][]kipRecord{
		"MRI": {
			{TrainID: "100", Name: "COMMUTER LINE BOGOR", RouteName: "BOGOR-JAKARTA KOTA", StationID: "MRI", Departure: "07:00:00", Arrival: "06:59:00"},
			{TrainID: "200", Name: "KA JARAK JAUH (TIDAK ANGKUT PENUMPANG)", RouteName: "GAMBIR-BEKASI", StationID: "MRI", Departure: "07:05:00", Arrival: "07:05:00"},
		},
		"BKS": {
			{TrainID: "100", Name: "COMMUTER LINE BOGOR", RouteName: "BOGOR-JAKARTA KOTA", StationID: "BKS", Departure: "07:30:00", Arrival: "07:29:00"},
		},
	}

	trains := normalize(stations, records)
	if len(trains) != 1 || trains[0].Number != "100" || len(trains[0].Stops) != 2 {
		t.Fatalf("normalized trains = %#v", trains)
	}
}

func TestFilterStationsSelectsActiveJabodetabekGroups(t *testing.T) {
	stations := []kipStation{
		{ID: "MRI", Active: "Y", Group: 0},
		{ID: "RKS", Active: "Y", Group: 1},
		{ID: "BD", Active: "Y", Group: 2},
		{ID: "OLD", Active: "N", Group: 0},
	}

	filtered := filterStations(stations)
	if len(filtered) != 2 || filtered[0].ID != "MRI" || filtered[1].ID != "RKS" {
		t.Fatalf("filtered stations = %#v", filtered)
	}
}

func TestUploadSnapshotResumesCompletedBatchesIdempotently(t *testing.T) {
	ctx := context.Background()
	local, err := sql.Open("sqlite", "file:local-staging-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	remote, err := sql.Open("sqlite", "file:remote-staging-test?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	for _, statement := range []string{
		`CREATE TABLE snapshot_stations (run_id TEXT, source_key TEXT, code TEXT, name TEXT, line TEXT, PRIMARY KEY(run_id,source_key))`,
		`CREATE TABLE snapshot_trains (run_id TEXT, source_key TEXT, train_number TEXT, route_name TEXT, PRIMARY KEY(run_id,source_key))`,
		`CREATE TABLE snapshot_schedules (run_id TEXT, source_key TEXT, train_key TEXT, station_code TEXT, arrival TEXT, departure TEXT, sequence INTEGER, PRIMARY KEY(run_id,source_key))`,
		`CREATE TABLE kip_refresh_runs (run_id TEXT PRIMARY KEY,status TEXT,station_count INTEGER,train_count INTEGER,schedule_count INTEGER,updated_at TEXT)`,
		`CREATE TABLE kip_staging_stations (run_id TEXT,source_key TEXT,code TEXT,name TEXT,line TEXT,PRIMARY KEY(run_id,source_key))`,
		`CREATE TABLE kip_staging_trains (run_id TEXT,source_key TEXT,train_number TEXT,route_name TEXT,PRIMARY KEY(run_id,source_key))`,
		`CREATE TABLE kip_staging_schedules (run_id TEXT,source_key TEXT,train_key TEXT,station_code TEXT,arrival TEXT,departure TEXT,sequence INTEGER,PRIMARY KEY(run_id,source_key))`,
		`CREATE TABLE kip_refresh_checkpoints (run_id TEXT,table_name TEXT,batch_number INTEGER,record_count INTEGER,status TEXT,completed_at TEXT,PRIMARY KEY(run_id,table_name,batch_number))`,
	} {
		if _, err := remote.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeLocalSnapshot(ctx, local, "run-1", []kipStation{{ID: "A", Name: "A"}, {ID: "B", Name: "B"}}, []train{{Number: "T1", Route: "A-B", Stops: []stop{{Station: "A", Departure: "08:00"}, {Station: "B", Departure: "08:30"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := uploadSnapshot(ctx, remote, local, "run-1", 1); err != nil {
		t.Fatal(err)
	}
	if err := uploadSnapshot(ctx, remote, local, "run-1", 1); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := remote.QueryRow(`SELECT COUNT(*) FROM kip_refresh_checkpoints WHERE run_id='run-1'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 5 {
		t.Fatalf("checkpoint count = %d, want 5", count)
	}
	if err := remote.QueryRow(`SELECT COUNT(*) FROM kip_staging_schedules WHERE run_id='run-1'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("schedule count = %d, want 2", count)
	}
}
