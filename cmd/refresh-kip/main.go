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

func main() {
	out := flag.String("out", ".cache/kip", "raw KIP snapshot directory")
	delay := flag.Duration("delay", 200*time.Millisecond, "delay between station requests")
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
	rawDir := filepath.Join(*out, stamp.Format("20060102T150405Z"))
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
	if *dryRun {
		log.Printf("[6/6] Dry run complete; Turso was not changed")
		return
	}
	if err := replaceTimetable(ctx, db, filtered, trains, stamp); err != nil {
		log.Fatalf("replace Turso timetable: %v", err)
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
			station.Name = strings.TrimSpace(station.Name)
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
	for _, station := range stations {
		for _, record := range records[station.ID] {
			if !strings.HasPrefix(strings.ToUpper(record.Name), "COMMUTER LINE") || strings.Contains(strings.ToUpper(record.Name), "TIDAK ANGKUT PENUMPANG") || strings.TrimSpace(record.TrainID) == "" || strings.TrimSpace(record.Departure) == "" {
				continue
			}
			item := byTrain[record.TrainID]
			if item == nil {
				item = &train{Number: record.TrainID, Route: record.RouteName}
				byTrain[record.TrainID] = item
			}
			item.Stops = append(item.Stops, stop{Station: record.StationID, Arrival: record.Arrival, Departure: record.Departure})
		}
	}
	result := make([]train, 0, len(byTrain))
	for _, item := range byTrain {
		sort.SliceStable(item.Stops, func(i, j int) bool { return item.Stops[i].Departure < item.Stops[j].Departure })
		if len(item.Stops) >= 2 {
			result = append(result, *item)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Number < result[j].Number })
	return result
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

func replaceTimetable(ctx context.Context, db *sql.DB, stations []kipStation, trains []train, fetchedAt time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	log.Printf("Writing %d stations and %d journeys in one transaction", len(stations), len(trains))
	for _, station := range stations {
		if _, err := tx.ExecContext(ctx, `INSERT INTO stations(code,name,line) VALUES(?,?,?) ON CONFLICT(code) DO UPDATE SET name=excluded.name,line=excluded.line`, station.ID, station.Name, "KAI Commuter"); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM schedules"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM trains"); err != nil {
		return err
	}
	stationIDs := map[string]int64{}
	rows, err := tx.QueryContext(ctx, "SELECT id, code FROM stations")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			rows.Close()
			return err
		}
		stationIDs[code] = id
	}
	rows.Close()
	trainIDs := map[string]int64{}
	for _, item := range trains {
		var id int64
		if err := tx.QueryRowContext(ctx, "INSERT INTO trains(train_number,route_name) VALUES(?,?) RETURNING id", item.Number, item.Route).Scan(&id); err != nil {
			return err
		}
		trainIDs[item.Number] = id
	}
	for _, item := range trains {
		for sequence, itemStop := range item.Stops {
			stationID, ok := stationIDs[itemStop.Station]
			if !ok {
				return fmt.Errorf("missing station %s", itemStop.Station)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO schedules(train_id,station_id,arrival,departure,sequence,arrival_estimated) VALUES(?,?,?,?,?,?)`, trainIDs[item.Number], stationID, itemStop.Arrival, itemStop.Departure, sequence+1, itemStop.Arrival == ""); err != nil {
				return err
			}
		}
	}
	metadata := map[string]string{"source": "KIP KAI Commuter public schedule", "source_name": "KIP KAI Commuter", "source_url": "https://kip.kci.id/", "snapshot_date": fetchedAt.Format("02 Jan 2006"), "effective_date": "Published schedule snapshot", "fetched_at": fetchedAt.Format(time.RFC3339), "day_type": "KIP schedule snapshot", "limitations": "Scheduled timetable snapshot only; non-passenger services are excluded."}
	for key, value := range metadata {
		if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_metadata(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value); err != nil {
			return err
		}
	}
	return tx.Commit()
}
