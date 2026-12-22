// Command importer loads KAI Commuter schedule CSV data into JadwalKRL's SQLite database.
package main

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hotspoon/railnow/internal/database"
	"github.com/pressly/goose/v3"
)

type station struct{ Code, Name string }
type departure struct {
	StationCode, Time string
	ArrivalEstimated  bool
}
type train struct {
	Number, Route, DestinationCode, DestinationTime string
	Stops                                           []departure
}

type routeSnapshot struct {
	LastUpdated string  `json:"lastUpdated"`
	Routes      []route `json:"routes"`
}

type route struct {
	TrainID   string      `json:"train_id"`
	RouteName string      `json:"route_name"`
	Dest      string      `json:"dest"`
	Stations  []routeStop `json:"stations"`
}

type routeStop struct {
	StationID   string `json:"station_id"`
	StationName string `json:"station_name"`
	Time        string `json:"time"`
}

func main() {
	input := flag.String("input", "", "Path to commuter_line_schedule.csv")
	inputJSON := flag.String("input-json", "", "Path to a route snapshot JSON file")
	stationsPath := flag.String("stations", "", "Path to dim_station.csv (defaults beside --input)")
	dbPath := flag.String("database", "data/railnow.db", "SQLite path or libsql:// Turso URL")
	replace := flag.Bool("replace", false, "Replace the timetable and retain favorites and searches")
	flag.Parse()
	if *input == "" && *inputJSON == "" {
		log.Fatal("--input or --input-json is required")
	}
	if *stationsPath == "" && *input != "" {
		*stationsPath = filepath.Join(filepath.Dir(*input), "dim_station.csv")
	}

	var stations map[string]station
	var trains []train
	var err error
	snapshotAt := time.Now()
	var source = "KAI Commuter schedule scraper"
	var sourceName = "KAI Commuter website"
	var sourceURL = "https://www.commuterline.id/layanan/info-pelanggan/jadwal"
	if *inputJSON != "" {
		stations, trains, snapshotAt, err = readRouteSnapshot(*inputJSON)
		source = "KRL schedule JSON mirror"
		sourceName = "Sobat KRL public data mirror"
		sourceURL = "https://raw.githubusercontent.com/kangfarih/sobat-krl-master-data/main/data/krl/routes.json"
	} else {
		stations, err = readStations(*stationsPath)
		if err == nil {
			trains, err = readSchedules(*input)
		}
	}
	if err != nil {
		log.Fatal(err)
	}
	var db *sql.DB
	if database.IsRemoteURL(*dbPath) {
		db, err = database.OpenTurso(*dbPath, os.Getenv("TURSO_AUTH_TOKEN"))
	} else {
		db, err = database.OpenSQLite(*dbPath)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := goose.SetDialect("sqlite3"); err != nil {
		log.Fatal(err)
	}
	if err := goose.Up(db, "db/migrations"); err != nil {
		log.Fatal(err)
	}
	if err := importData(db, stations, trains, *replace, source, sourceName, sourceURL, snapshotAt); err != nil {
		log.Fatal(err)
	}
	inputPath := *input
	if inputPath == "" {
		inputPath = *inputJSON
	}
	log.Printf("Imported %d stations and %d train journeys from %s", len(stations), len(trains), inputPath)
}

func readRouteSnapshot(path string) (map[string]station, []train, time.Time, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	var snapshot routeSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil, nil, time.Time{}, fmt.Errorf("decode route JSON: %w", err)
	}
	snapshotAt, err := time.Parse(time.RFC3339, snapshot.LastUpdated)
	if err != nil || snapshotAt.IsZero() || snapshotAt.After(time.Now()) {
		return nil, nil, time.Time{}, fmt.Errorf("invalid route snapshot date %q", snapshot.LastUpdated)
	}
	stations := map[string]station{}
	trains := make([]train, 0, len(snapshot.Routes))
	for _, item := range snapshot.Routes {
		if strings.TrimSpace(item.TrainID) == "" || len(item.Stations) < 2 {
			continue
		}
		journey := train{Number: item.TrainID, Route: displayRoute(item.RouteName)}
		journey.DestinationCode = item.Stations[len(item.Stations)-1].StationID
		journey.DestinationTime = strings.TrimSuffix(item.Stations[len(item.Stations)-1].Time, ":00")
		for i, stop := range item.Stations {
			if stop.StationID == "" || stop.Time == "" {
				continue
			}
			stations[stop.StationID] = station{Code: stop.StationID, Name: displayName(stop.StationName)}
			journey.Stops = append(journey.Stops, departure{StationCode: stop.StationID, Time: strings.TrimSuffix(stop.Time, ":00"), ArrivalEstimated: i != len(item.Stations)-1})
		}
		if len(journey.Stops) > 1 {
			trains = append(trains, journey)
		}
	}
	if len(stations) == 0 || len(trains) == 0 {
		return nil, nil, time.Time{}, errors.New("route JSON contains no usable stations or journeys")
	}
	return stations, trains, snapshotAt, nil
}

func readStations(path string) (map[string]station, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	if _, err := r.Read(); err != nil {
		return nil, err
	}
	result := map[string]station{}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(row) < 2 {
			continue
		}
		result[row[0]] = station{Code: row[0], Name: displayName(row[1])}
	}
	return result, nil
}

func readSchedules(path string) ([]train, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	index := map[string]int{}
	for i, name := range header {
		index[name] = i
	}
	for _, field := range []string{"train_id", "route_name", "departure_time_utc7", "station_departure_id", "station_destination_id", "destination_time_utc7"} {
		if _, ok := index[field]; !ok {
			return nil, fmt.Errorf("CSV is missing %q", field)
		}
	}
	grouped := map[string]*train{}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(row) != len(header) {
			continue
		}
		number, route := row[index["train_id"]], row[index["route_name"]]
		key := number + "|" + route
		if grouped[key] == nil {
			grouped[key] = &train{Number: number, Route: displayRoute(route), DestinationCode: row[index["station_destination_id"]], DestinationTime: strings.TrimSuffix(row[index["destination_time_utc7"]], ":00")}
		}
		grouped[key].Stops = append(grouped[key].Stops, departure{StationCode: row[index["station_departure_id"]], Time: strings.TrimSuffix(row[index["departure_time_utc7"]], ":00"), ArrivalEstimated: true})
	}
	result := make([]train, 0, len(grouped))
	for _, item := range grouped {
		terminalExists := false
		for _, stop := range item.Stops {
			if stop.StationCode == item.DestinationCode {
				terminalExists = true
				break
			}
		}
		if !terminalExists && item.DestinationCode != "" && item.DestinationTime != "" {
			item.Stops = append(item.Stops, departure{StationCode: item.DestinationCode, Time: item.DestinationTime, ArrivalEstimated: false})
		}
		item.Stops = chronologicalStops(item.Stops)
		result = append(result, *item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Number < result[j].Number })
	return result, nil
}

func chronologicalStops(stops []departure) []departure {
	if len(stops) < 2 {
		return stops
	}
	sort.Slice(stops, func(i, j int) bool { return stops[i].Time < stops[j].Time })
	start, largestGap := 0, -1
	for i := range stops {
		current := clockMinutes(stops[i].Time)
		next := clockMinutes(stops[(i+1)%len(stops)].Time)
		if i == len(stops)-1 {
			next += 24 * 60
		}
		if gap := next - current; gap > largestGap {
			largestGap, start = gap, (i+1)%len(stops)
		}
	}
	return append(append([]departure{}, stops[start:]...), stops[:start]...)
}

func clockMinutes(value string) int {
	var hours, minutes int
	fmt.Sscanf(value, "%d:%d", &hours, &minutes)
	return hours*60 + minutes
}

func displayRoute(route string) string {
	parts := strings.Split(route, "-")
	for i := range parts {
		parts[i] = displayName(parts[i])
	}
	return strings.Join(parts, " → ")
}

func importData(db *sql.DB, stations map[string]station, trains []train, replace bool, source, sourceName, sourceURL string, snapshotAt time.Time) error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM stations").Scan(&count); err != nil {
		return err
	}
	if count > 0 && !replace {
		return errors.New("database already has data; rerun with --replace to overwrite it")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return err
	}
	if replace {
		for _, table := range []string{"schedules", "trains"} {
			if _, err := tx.Exec("DELETE FROM " + table); err != nil {
				return fmt.Errorf("clear %s: %w", table, err)
			}
		}
	}
	for key, value := range map[string]string{"source": source, "source_name": sourceName, "source_url": sourceURL, "snapshot_date": snapshotAt.In(time.FixedZone("WIB", 7*60*60)).Format("02 Jan 2006"), "effective_date": "Published schedule snapshot", "fetched_at": snapshotAt.UTC().Format(time.RFC3339), "day_type": "Jenis hari tidak diketahui", "limitations": "Scheduled timetable only; intermediate arrival times may be estimated."} {
		if _, err = tx.Exec(`INSERT INTO schedule_metadata(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value); err != nil {
			return err
		}
	}
	stationIDs := make(map[string]int64, len(stations))
	for _, item := range stations {
		var id int64
		err := tx.QueryRow(`INSERT INTO stations(code,name,line) VALUES(?,?,?)
			ON CONFLICT(code) DO UPDATE SET name=excluded.name,line=excluded.line RETURNING id`,
			item.Code, item.Name, "KAI Commuter").Scan(&id)
		if err != nil {
			return fmt.Errorf("upsert station %s: %w", item.Code, err)
		}
		stationIDs[item.Code] = id
	}
	const batchSize = 100
	for start := 0; start < len(trains); start += batchSize {
		batch := trains[start:min(start+batchSize, len(trains))]
		values := make([]string, 0, len(batch))
		args := make([]any, 0, len(batch)*2)
		for _, item := range batch {
			if len(item.Stops) < 2 {
				continue
			}
			values = append(values, "(?,?)")
			args = append(args, item.Number, item.Route)
		}
		if len(values) == 0 {
			continue
		}
		if err := insertScheduleBatch(tx, batch, stationIDs, values, args); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertScheduleBatch(tx *sql.Tx, trains []train, stationIDs map[string]int64, values []string, args []any) error {
	rows, err := tx.Query("INSERT INTO trains(train_number,route_name) VALUES "+strings.Join(values, ",")+" RETURNING id, train_number", args...)
	if err != nil {
		return fmt.Errorf("insert trains: %w", err)
	}
	defer rows.Close()
	trainIDs := make(map[string]int64, len(trains))
	for rows.Next() {
		var id int64
		var number string
		if err := rows.Scan(&id, &number); err != nil {
			return err
		}
		trainIDs[number] = id
	}
	if err := rows.Err(); err != nil {
		return err
	}
	const batchSize = 100
	values = make([]string, 0, batchSize)
	args = make([]any, 0, batchSize*6)
	flush := func() error {
		if len(values) == 0 {
			return nil
		}
		_, err := tx.Exec("INSERT INTO schedules(train_id,station_id,arrival,departure,sequence,arrival_estimated) VALUES "+strings.Join(values, ","), args...)
		values, args = values[:0], args[:0]
		return err
	}
	for _, item := range trains {
		if len(item.Stops) < 2 {
			continue
		}
		trainID := trainIDs[item.Number]
		for sequence, stop := range item.Stops {
			stationID, ok := stationIDs[stop.StationCode]
			if !ok {
				return fmt.Errorf("unknown station code %q in train %s", stop.StationCode, item.Number)
			}
			values = append(values, "(?,?,?,?,?,?)")
			args = append(args, trainID, stationID, stop.Time, stop.Time, sequence+1, stop.ArrivalEstimated)
			if len(values) == batchSize {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	return flush()
}
func displayName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	words := strings.Fields(value)
	for i, word := range words {
		if word == "ui" {
			words[i] = "UI"
		} else {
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
