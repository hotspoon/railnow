// Command refresh-kip builds a validated timetable snapshot from kip.kci.id.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hotspoon/railnow/internal/database"
	"github.com/pressly/goose/v3"
)

type kipStation struct {
	ID     string `json:"station_id"`
	Name   string `json:"station_name"`
	Active string `json:"fg_actv"`
	Group  int    `json:"i_group"`
}

type stationResponse struct {
	Data []kipStation `json:"data"`
}

type kipRecord struct {
	TrainID   string `json:"ka_id"`
	Name      string `json:"ka_name"`
	RouteName string `json:"route_name"`
	StationID string `json:"station_id"`
	Station   string `json:"station_name"`
	Arrival   string `json:"waktu_tiba"`
	Departure string `json:"waktu"`
}

type scheduleResponse struct {
	Data []kipRecord `json:"data"`
}

type stop struct {
	Station   string
	Arrival   string
	Departure string
}

type train struct {
	Number string
	Route  string
	Stops  []stop
}

const canonicalSnapshotVersion = "v2"

func main() {
	out := flag.String("out", ".cache/kip", "raw KIP snapshot directory")
	rawDirFlag := flag.String("raw-dir", "", "reuse a previously fetched raw snapshot directory")
	delay := flag.Duration("delay", 200*time.Millisecond, "delay between station requests")
	batchSize := flag.Int("batch-size", 500, "records per Turso staging transaction")
	dryRun := flag.Bool("dry-run", false, "fetch and validate without writing Turso")
	flag.Parse()

	var db *sql.DB
	var err error
	if !*dryRun {
		remoteURL := os.Getenv("TURSO_DATABASE_URL")
		if remoteURL == "" {
			log.Fatal("TURSO_DATABASE_URL is required")
		}
		db, err = database.OpenTurso(remoteURL, os.Getenv("TURSO_AUTH_TOKEN"))
		if err != nil {
			log.Fatal(err)
		}
		defer db.Close()
		if err := goose.SetDialect("sqlite3"); err != nil {
			log.Fatal(err)
		}
		if err := goose.Up(db, "db/migrations"); err != nil {
			log.Fatalf("apply migrations: %v", err)
		}
	}

	ctx := context.Background()
	client := &http.Client{Timeout: 30 * time.Second}
	log.Printf("[1/6] Fetching KIP station catalog")
	stations, err := fetchStations(ctx, client)
	if err != nil {
		log.Fatal(err)
	}
	filtered := filterStations(stations)
	if len(filtered) == 0 {
		log.Fatal("KIP returned no active Jabodetabek stations")
	}
	log.Printf("[2/6] Selected %d active Jabodetabek/Merak stations from %d catalog entries", len(filtered), len(stations))

	stamp := time.Now().UTC()
	rawDir := *rawDirFlag
	if rawDir == "" {
		rawDir = filepath.Join(*out, stamp.Format("20060102T150405Z"))
	}
	if err := os.MkdirAll(rawDir, 0o755); err != nil {
		log.Fatal(err)
	}
	records, err := fetchAll(ctx, client, filtered, rawDir, *delay)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("[3/6] Collected %d station responses", len(records))

	trains := normalize(filtered, records)
	if len(trains) == 0 {
		log.Fatal("KIP snapshot produced no passenger train journeys")
	}
	log.Printf("[4/6] Normalized %d journeys and %d stops", len(trains), stopCount(trains))
	if err := validate(filtered, trains); err != nil {
		log.Fatal(err)
	}
	log.Printf("[5/6] Snapshot validation passed")
	runID := filepath.Base(rawDir) + "-" + canonicalSnapshotVersion
	localPath := filepath.Join(rawDir, "staging.sqlite")
	localDB, err := database.OpenSQLite(localPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := writeLocalSnapshot(ctx, localDB, runID, filtered, trains); err != nil {
		localDB.Close()
		log.Fatalf("write local staging snapshot: %v", err)
	}
	if err := localDB.Close(); err != nil {
		log.Fatal(err)
	}
	if *dryRun {
		log.Printf("[6/6] Dry run complete; Turso was not changed")
		return
	}
	if *batchSize < 1 {
		log.Fatal("batch-size must be positive")
	}
	localDB, err = database.OpenSQLite(localPath)
	if err != nil {
		log.Fatal(err)
	}
	defer localDB.Close()
	if err := uploadSnapshot(ctx, db, localDB, runID, *batchSize); err != nil {
		log.Fatalf("upload Turso staging: %v", err)
	}
	if err := finalizeSnapshot(ctx, db, runID, stamp); err != nil {
		log.Fatalf("finalize Turso timetable: %v", err)
	}
	log.Printf("[6/6] Turso timetable replaced atomically")
}

func fetchStations(ctx context.Context, client *http.Client) ([]kipStation, error) {
	var response stationResponse
	if err := getJSONWithRetry(ctx, client, "https://kip.kci.id/stasiun-get", &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

func filterStations(stations []kipStation) []kipStation {
	out := make([]kipStation, 0)
	seen := make(map[string]bool)
	for _, station := range stations {
		code := strings.TrimSpace(station.ID)
		if strings.EqualFold(station.Active, "Y") && (station.Group == 0 || station.Group == 1) && code != "" && !seen[code] {
			seen[code] = true
			station.ID = code
			station.Name = displayName(station.Name)
			out = append(out, station)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func fetchAll(ctx context.Context, client *http.Client, stations []kipStation, rawDir string, delay time.Duration) (map[string][]kipRecord, error) {
	all := make(map[string][]kipRecord, len(stations))
	for index, station := range stations {
		percent := (index + 1) * 100 / len(stations)
		path := filepath.Join(rawDir, station.ID+".json")
		var response scheduleResponse
		if raw, err := os.ReadFile(path); err == nil {
			if json.Unmarshal(raw, &response) == nil && len(response.Data) > 0 {
				all[station.ID] = response.Data
				log.Printf("[%3d%%] %d/%d %s cached (%d records)", percent, index+1, len(stations), station.ID, len(response.Data))
				continue
			}
		}
		endpoint := "https://kip.kci.id/sidat?sta=" + url.QueryEscape(station.ID) + "&awal=00%3A00&akhir=23%3A59"
		if err := getJSONWithRetry(ctx, client, endpoint, &response); err != nil {
			return nil, fmt.Errorf("station %s: %w", station.ID, err)
		}
		if len(response.Data) == 0 {
			return nil, fmt.Errorf("station %s returned no records", station.ID)
		}
		all[station.ID] = response.Data
		raw, _ := json.MarshalIndent(response, "", "  ")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			return nil, err
		}
		log.Printf("[%3d%%] %d/%d %s fetched (%d records)", percent, index+1, len(stations), station.ID, len(response.Data))
		if index+1 < len(stations) && delay > 0 {
			time.Sleep(delay)
		}
	}
	return all, nil
}

func getJSONWithRetry(ctx context.Context, client *http.Client, endpoint string, destination any) error {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "RailnowScheduleImporter/1.0")
		req.Header.Set("Referer", "https://kip.kci.id/")
		response, err := client.Do(req)
		if err == nil && response.StatusCode == http.StatusOK {
			body, readErr := io.ReadAll(io.LimitReader(response.Body, 20<<20))
			response.Body.Close()
			if readErr == nil {
				if decodeErr := json.Unmarshal(body, destination); decodeErr == nil {
					return nil
				} else {
					lastErr = decodeErr
				}
			} else {
				lastErr = readErr
			}
		} else {
			if response != nil {
				response.Body.Close()
				lastErr = fmt.Errorf("HTTP %s", response.Status)
			} else {
				lastErr = err
			}
		}
		if attempt < 3 {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
		}
	}
	return lastErr
}

func normalize(stations []kipStation, records map[string][]kipRecord) []train {
	byTrain := make(map[string]*train)
	seenStops := make(map[string]bool)
	for _, station := range stations {
		for _, record := range records[station.ID] {
			if !strings.HasPrefix(strings.ToUpper(record.Name), "COMMUTER LINE") || strings.Contains(strings.ToUpper(record.Name), "TIDAK ANGKUT PENUMPANG") || strings.TrimSpace(record.TrainID) == "" || strings.TrimSpace(record.Departure) == "" {
				continue
			}
			route := displayRoute(record.RouteName)
			trainKey := strings.TrimSpace(record.TrainID) + "|" + route
			item := byTrain[trainKey]
			if item == nil {
				item = &train{Number: strings.TrimSpace(record.TrainID), Route: route}
				byTrain[trainKey] = item
			}
			stopKey := trainKey + "|" + record.StationID
			if seenStops[stopKey] {
				continue
			}
			seenStops[stopKey] = true
			departure := clock(record.Departure)
			arrival := clock(record.Arrival)
			if arrival == "" {
				arrival = departure
			}
			item.Stops = append(item.Stops, stop{Station: record.StationID, Arrival: arrival, Departure: departure})
		}
	}
	result := make([]train, 0, len(byTrain))
	for _, item := range byTrain {
		item.Stops = chronologicalStops(item.Stops)
		if len(item.Stops) >= 2 {
			result = append(result, *item)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Number < result[j].Number })
	return result
}

func displayRoute(route string) string {
	parts := strings.Split(route, "-")
	for i := range parts {
		parts[i] = displayName(parts[i])
	}
	return strings.Join(parts, " → ")
}

func displayName(value string) string {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(value)))
	for i, word := range words {
		if word == "ui" {
			words[i] = "UI"
		} else if word != "" {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	name := strings.Join(words, " ")
	replacements := map[string]string{
		"Bandarasoekarnohatta": "Bandara Soekarno-Hatta",
		"Bni City":             "BNI City",
		"Bojonggede":           "Bojong Gede",
		"Gondang Dia":          "Gondangdia",
		"Jakartakota":          "Jakarta Kota",
		"Kampungbandan":        "Kampung Bandan",
		"Parungpanjang":        "Parung Panjang",
		"Rangkasbitung":        "Rangkas Bitung",
		"Tanahabang":           "Tanah Abang",
		"Tanahtinggi":          "Tanah Tinggi",
		"Tanjungbarat":         "Tanjung Barat",
		"Telagamurni":          "Telaga Murni",
		"Tanjungpriuk":         "Tanjung Priok",
		"Universits Pancasila": "Universitas Pancasila",
	}
	if replacement, ok := replacements[name]; ok {
		return replacement
	}
	return name
}

func clock(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 5 {
		return value[:5]
	}
	return value
}

func chronologicalStops(stops []stop) []stop {
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].Departure < stops[j].Departure })
	if len(stops) < 2 {
		return stops
	}
	start, largestGap := 0, -1
	for i := range stops {
		current := clockMinutes(stops[i].Departure)
		next := clockMinutes(stops[(i+1)%len(stops)].Departure)
		if i == len(stops)-1 {
			next += 24 * 60
		}
		if gap := next - current; gap > largestGap {
			largestGap, start = gap, (i+1)%len(stops)
		}
	}
	return append(append([]stop{}, stops[start:]...), stops[:start]...)
}

func clockMinutes(value string) int {
	var hours, minutes int
	_, _ = fmt.Sscanf(value, "%d:%d", &hours, &minutes)
	return hours*60 + minutes
}

func validate(stations []kipStation, trains []train) error {
	stationSet := make(map[string]bool, len(stations))
	for _, station := range stations {
		stationSet[station.ID] = true
	}
	for _, item := range trains {
		for _, itemStop := range item.Stops {
			if !stationSet[itemStop.Station] {
				return fmt.Errorf("journey %s contains unknown station %s", item.Number, itemStop.Station)
			}
		}
	}
	if stopCount(trains) < len(stations) {
		return fmt.Errorf("too few stops: %d for %d stations", stopCount(trains), len(stations))
	}
	return nil
}

func stopCount(trains []train) int {
	count := 0
	for _, item := range trains {
		count += len(item.Stops)
	}
	return count
}

func writeLocalSnapshot(ctx context.Context, db *sql.DB, runID string, stations []kipStation, trains []train) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS snapshot_stations (run_id TEXT NOT NULL, source_key TEXT NOT NULL, code TEXT NOT NULL, name TEXT NOT NULL, line TEXT NOT NULL, PRIMARY KEY(run_id, source_key))`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS snapshot_trains (run_id TEXT NOT NULL, source_key TEXT NOT NULL, train_number TEXT NOT NULL, route_name TEXT NOT NULL, PRIMARY KEY(run_id, source_key))`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS snapshot_schedules (run_id TEXT NOT NULL, source_key TEXT NOT NULL, train_key TEXT NOT NULL, station_code TEXT NOT NULL, arrival TEXT NOT NULL, departure TEXT NOT NULL, sequence INTEGER NOT NULL, PRIMARY KEY(run_id, source_key))`); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"snapshot_schedules", "snapshot_trains", "snapshot_stations"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE run_id = ?", runID); err != nil {
			return err
		}
	}
	for _, station := range stations {
		if _, err := tx.ExecContext(ctx, `INSERT INTO snapshot_stations(run_id,source_key,code,name,line) VALUES(?,?,?,?,?)`, runID, station.ID, station.ID, station.Name, "KAI Commuter"); err != nil {
			return err
		}
	}
	for _, item := range trains {
		if _, err := tx.ExecContext(ctx, `INSERT INTO snapshot_trains(run_id,source_key,train_number,route_name) VALUES(?,?,?,?)`, runID, item.Number, item.Number, item.Route); err != nil {
			return err
		}
		for sequence, itemStop := range item.Stops {
			key := fmt.Sprintf("%s:%d:%s", item.Number, sequence, itemStop.Station)
			if _, err := tx.ExecContext(ctx, `INSERT INTO snapshot_schedules(run_id,source_key,train_key,station_code,arrival,departure,sequence) VALUES(?,?,?,?,?,?,?)`, runID, key, item.Number, itemStop.Station, itemStop.Arrival, itemStop.Departure, sequence+1); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

type snapshotRecord struct {
	Key, TrainKey, StationCode, Name, Line, Route, Arrival, Departure string
	Sequence                                                          int
}

func uploadSnapshot(ctx context.Context, remote, local *sql.DB, runID string, batchSize int) error {
	var stationCount, trainCount, scheduleCount int
	if err := local.QueryRowContext(ctx, `SELECT COUNT(*) FROM snapshot_stations WHERE run_id = ?`, runID).Scan(&stationCount); err != nil {
		return err
	}
	if err := local.QueryRowContext(ctx, `SELECT COUNT(*) FROM snapshot_trains WHERE run_id = ?`, runID).Scan(&trainCount); err != nil {
		return err
	}
	if err := local.QueryRowContext(ctx, `SELECT COUNT(*) FROM snapshot_schedules WHERE run_id = ?`, runID).Scan(&scheduleCount); err != nil {
		return err
	}
	if _, err := remote.ExecContext(ctx, `INSERT INTO kip_refresh_runs(run_id,status,station_count,train_count,schedule_count) VALUES(?,?,?,?,?) ON CONFLICT(run_id) DO UPDATE SET station_count=excluded.station_count,train_count=excluded.train_count,schedule_count=excluded.schedule_count,status=CASE WHEN kip_refresh_runs.status='swapped' THEN kip_refresh_runs.status ELSE 'uploading' END,updated_at=CURRENT_TIMESTAMP`, runID, "uploading", stationCount, trainCount, scheduleCount); err != nil {
		return err
	}
	for _, spec := range []struct {
		name, query string
		count       int
	}{
		{"stations", `SELECT source_key,code,name,line FROM snapshot_stations WHERE run_id = ? ORDER BY source_key`, stationCount},
		{"trains", `SELECT source_key,train_number,route_name,'' FROM snapshot_trains WHERE run_id = ? ORDER BY source_key`, trainCount},
		{"schedules", `SELECT source_key,train_key,station_code,arrival,departure,sequence FROM snapshot_schedules WHERE run_id = ? ORDER BY source_key`, scheduleCount},
	} {
		if err := uploadTable(ctx, remote, local, runID, spec.name, spec.query, spec.count, batchSize); err != nil {
			return err
		}
	}
	return validateRemoteStaging(ctx, remote, runID)
}

func uploadTable(ctx context.Context, remote, local *sql.DB, runID, table, query string, count, batchSize int) error {
	rows, err := local.QueryContext(ctx, query, runID)
	if err != nil {
		return err
	}
	defer rows.Close()
	batch := make([]snapshotRecord, 0, batchSize)
	batchNumber := 0
	completedRecords := 0
	started := time.Now()
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		batchStart := completedRecords + 1
		batchEnd := completedRecords + len(batch)
		log.Printf("[write] %s batch %d uploading (%d-%d/%d)", table, batchNumber+1, batchStart, batchEnd, count)
		var done int
		err := remote.QueryRowContext(ctx, `SELECT COUNT(*) FROM kip_refresh_checkpoints WHERE run_id=? AND table_name=? AND batch_number=? AND status='complete'`, runID, table, batchNumber).Scan(&done)
		if err != nil {
			return err
		}
		if done == 0 {
			tx, err := remote.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			for start := 0; start < len(batch); start += 100 {
				end := start + 100
				if end > len(batch) {
					end = len(batch)
				}
				if err := insertStagingRows(ctx, tx, table, runID, batch[start:end]); err != nil {
					return err
				}
				if end < len(batch) {
					log.Printf("[write] %s batch %d progress (%d/%d records)", table, batchNumber+1, end, len(batch))
				}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO kip_refresh_checkpoints(run_id,table_name,batch_number,record_count,status) VALUES(?,?,?,?,?) ON CONFLICT(run_id,table_name,batch_number) DO UPDATE SET record_count=excluded.record_count,status='complete',completed_at=CURRENT_TIMESTAMP`, runID, table, batchNumber, len(batch), "complete"); err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
		}
		completedRecords += len(batch)
		percent := 100
		if count > 0 {
			percent = completedRecords * 100 / count
		}
		elapsed := time.Since(started)
		rate := float64(completedRecords) / elapsed.Seconds()
		remaining := count - completedRecords
		eta := time.Duration(0)
		if rate > 0 && remaining > 0 {
			eta = time.Duration(float64(remaining)/rate) * time.Second
		}
		log.Printf("[write %3d%%] %s (%d/%d) %.1f records/s, ETA %s", percent, table, completedRecords, count, rate, eta.Round(time.Second))
		batch = batch[:0]
		batchNumber++
		return nil
	}
	for rows.Next() {
		var r snapshotRecord
		switch table {
		case "stations":
			if err := rows.Scan(&r.Key, &r.StationCode, &r.Name, &r.Line); err != nil {
				return err
			}
		case "trains":
			if err := rows.Scan(&r.Key, &r.TrainKey, &r.Route, &r.Arrival); err != nil {
				return err
			}
		case "schedules":
			if err := rows.Scan(&r.Key, &r.TrainKey, &r.StationCode, &r.Arrival, &r.Departure, &r.Sequence); err != nil {
				return err
			}
		}
		batch = append(batch, r)
		if len(batch) == batchSize {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	return nil
}

func insertStagingRows(ctx context.Context, tx *sql.Tx, table, runID string, records []snapshotRecord) error {
	if len(records) == 0 {
		return nil
	}
	columns := ""
	update := ""
	width := 0
	args := make([]any, 0)
	values := make([]string, 0, len(records))
	switch table {
	case "stations":
		columns = "run_id,source_key,code,name,line"
		update = "code=excluded.code,name=excluded.name,line=excluded.line"
		width = 5
	case "trains":
		columns = "run_id,source_key,train_number,route_name"
		update = "train_number=excluded.train_number,route_name=excluded.route_name"
		width = 4
	case "schedules":
		columns = "run_id,source_key,train_key,station_code,arrival,departure,sequence"
		update = "train_key=excluded.train_key,station_code=excluded.station_code,arrival=excluded.arrival,departure=excluded.departure,sequence=excluded.sequence"
		width = 7
	default:
		return fmt.Errorf("unknown staging table %q", table)
	}
	for _, record := range records {
		placeholders := make([]string, width)
		for i := range placeholders {
			placeholders[i] = "?"
		}
		values = append(values, "("+strings.Join(placeholders, ",")+")")
		args = append(args, runID, record.Key)
		switch table {
		case "stations":
			args = append(args, record.StationCode, record.Name, record.Line)
		case "trains":
			args = append(args, record.TrainKey, record.Route)
		case "schedules":
			args = append(args, record.TrainKey, record.StationCode, record.Arrival, record.Departure, record.Sequence)
		}
	}
	query := fmt.Sprintf("INSERT INTO kip_staging_%s(%s) VALUES %s ON CONFLICT(run_id,source_key) DO UPDATE SET %s", table, columns, strings.Join(values, ","), update)
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func validateRemoteStaging(ctx context.Context, db *sql.DB, runID string) error {
	var expected, actual int
	if err := db.QueryRowContext(ctx, `SELECT station_count FROM kip_refresh_runs WHERE run_id=?`, runID).Scan(&expected); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM kip_staging_stations WHERE run_id=?`, runID).Scan(&actual); err != nil {
		return err
	}
	if expected != actual {
		return fmt.Errorf("staging station count mismatch: expected %d, got %d", expected, actual)
	}
	if err := db.QueryRowContext(ctx, `SELECT train_count FROM kip_refresh_runs WHERE run_id=?`, runID).Scan(&expected); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM kip_staging_trains WHERE run_id=?`, runID).Scan(&actual); err != nil {
		return err
	}
	if expected != actual {
		return fmt.Errorf("staging train count mismatch: expected %d, got %d", expected, actual)
	}
	if err := db.QueryRowContext(ctx, `SELECT schedule_count FROM kip_refresh_runs WHERE run_id=?`, runID).Scan(&expected); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM kip_staging_schedules WHERE run_id=?`, runID).Scan(&actual); err != nil {
		return err
	}
	if expected != actual {
		return fmt.Errorf("staging schedule count mismatch: expected %d, got %d", expected, actual)
	}
	var orphan int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM kip_staging_schedules s WHERE s.run_id=? AND (NOT EXISTS (SELECT 1 FROM kip_staging_trains t WHERE t.run_id=s.run_id AND t.source_key=s.train_key) OR NOT EXISTS (SELECT 1 FROM kip_staging_stations st WHERE st.run_id=s.run_id AND st.code=s.station_code))`, runID).Scan(&orphan); err != nil {
		return err
	}
	if orphan != 0 {
		return fmt.Errorf("staging contains %d orphan schedules", orphan)
	}
	_, err := db.ExecContext(ctx, `UPDATE kip_refresh_runs SET status='validated',updated_at=CURRENT_TIMESTAMP WHERE run_id=?`, runID)
	return err
}

func finalizeSnapshot(ctx context.Context, db *sql.DB, runID string, fetchedAt time.Time) error {
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM kip_refresh_runs WHERE run_id=?`, runID).Scan(&status); err != nil {
		return err
	}
	if status != "validated" && status != "swapped" {
		return fmt.Errorf("run %s is not validated", runID)
	}
	if status == "swapped" {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO stations(code,name,line) SELECT code,name,line FROM kip_staging_stations WHERE run_id=? ON CONFLICT(code) DO UPDATE SET name=excluded.name,line=excluded.line`, runID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schedules`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM trains`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO trains(train_number,route_name) SELECT train_number,route_name FROM kip_staging_trains WHERE run_id=?`, runID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schedules(train_id,station_id,arrival,departure,sequence,arrival_estimated) SELECT t.id,s.id,ks.arrival,ks.departure,ks.sequence,CASE WHEN ks.arrival='' THEN 1 ELSE 0 END FROM kip_staging_schedules ks JOIN kip_staging_trains kt ON kt.run_id=ks.run_id AND kt.source_key=ks.train_key JOIN trains t ON t.train_number=kt.train_number JOIN stations s ON s.code=ks.station_code WHERE ks.run_id=?`, runID); err != nil {
		return err
	}
	metadata := map[string]string{"source": "KIP KAI Commuter public schedule", "source_name": "KIP KAI Commuter", "source_url": "https://kip.kci.id/", "snapshot_date": fetchedAt.Format("02 Jan 2006"), "effective_date": "Published schedule snapshot", "fetched_at": fetchedAt.Format(time.RFC3339), "day_type": "KIP schedule snapshot", "limitations": "Scheduled timetable snapshot only; non-passenger services are excluded."}
	for key, value := range metadata {
		if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_metadata(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE kip_refresh_runs SET status='swapped',updated_at=CURRENT_TIMESTAMP WHERE run_id=?`, runID); err != nil {
		return err
	}
	return tx.Commit()
}
