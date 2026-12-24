// Package transport contains stable response contracts for HTTP clients.
package transport

import "github.com/hotspoon/railnow/internal/models"

const APIVersion = "v1"

// ScheduleSnapshot is the published timetable metadata. It is deliberately
// separate from live train position data, which can have a different cadence
// and source once real-time tracking is introduced.
type ScheduleSnapshot struct {
	SnapshotDate     string `json:"snapshot_date,omitempty"`
	DayType          string `json:"day_type,omitempty"`
	EffectiveDate    string `json:"effective_date,omitempty"`
	SourceName       string `json:"source_name,omitempty"`
	SourceURL        string `json:"source_url,omitempty"`
	SourceDisplayURL string `json:"source_display_url,omitempty"`
	FetchedAt        string `json:"fetched_at,omitempty"`
	UpdatedLabel     string `json:"updated_label,omitempty"`
	Status           string `json:"status"`
	Stale            bool   `json:"stale"`
}

// SavedRouteSchedulesResponse is the versioned API contract for saved routes.
// The top-level legacy fields remain for clients that already consume them.
type SavedRouteSchedulesResponse struct {
	Version   string                      `json:"version"`
	UpdatedAt string                      `json:"updated_at,omitempty"`
	DataState string                      `json:"data_status"`
	Snapshot  ScheduleSnapshot            `json:"snapshot"`
	Routes    []models.SavedRouteSchedule `json:"routes"`
}

type Station struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Line string `json:"line"`
}

type Transfer struct {
	First        models.Departure `json:"first"`
	Second       models.Departure `json:"second"`
	Transfer     Station          `json:"transfer"`
	WaitMinutes  int              `json:"wait_minutes"`
	TotalMinutes int              `json:"total_minutes"`
}

type SearchResponse struct {
	Version    string             `json:"version"`
	Snapshot   ScheduleSnapshot   `json:"snapshot"`
	From       Station            `json:"from"`
	To         Station            `json:"to"`
	Departures []models.Departure `json:"departures"`
	Transfers  []Transfer         `json:"transfers"`
	SearchTime string             `json:"search_time,omitempty"`
}

func NewScheduleSnapshot(info models.ScheduleInfo) ScheduleSnapshot {
	return ScheduleSnapshot{
		SnapshotDate:     info.SnapshotDate,
		DayType:          info.DayType,
		EffectiveDate:    info.EffectiveDate,
		SourceName:       info.SourceName,
		SourceURL:        info.SourceURL,
		SourceDisplayURL: info.SourceDisplayURL,
		FetchedAt:        info.FetchedAt,
		UpdatedLabel:     info.UpdatedLabel,
		Status:           info.Status,
		Stale:            info.Stale,
	}
}

func NewSavedRouteSchedulesResponse(info models.ScheduleInfo, routes []models.SavedRouteSchedule) SavedRouteSchedulesResponse {
	return SavedRouteSchedulesResponse{
		Version:   APIVersion,
		UpdatedAt: info.FetchedAt,
		DataState: info.Status,
		Snapshot:  NewScheduleSnapshot(info),
		Routes:    routes,
	}
}

func NewSearchResponse(page models.SearchPage) SearchResponse {
	transfers := make([]Transfer, 0, len(page.Transfers))
	for _, item := range page.Transfers {
		transfers = append(transfers, Transfer{
			First:        item.First,
			Second:       item.Second,
			Transfer:     Station{ID: item.Transfer.ID, Code: item.Transfer.Code, Name: item.Transfer.Name, Line: item.Transfer.Line},
			WaitMinutes:  item.WaitMinutes,
			TotalMinutes: item.TotalMinutes,
		})
	}
	return SearchResponse{
		Version:    APIVersion,
		Snapshot:   NewScheduleSnapshot(page.ScheduleInfo),
		From:       Station{ID: page.From.ID, Code: page.From.Code, Name: page.From.Name, Line: page.From.Line},
		To:         Station{ID: page.To.ID, Code: page.To.Code, Name: page.To.Name, Line: page.To.Line},
		Departures: page.Departures,
		Transfers:  transfers,
		SearchTime: page.SearchTime,
	}
}
