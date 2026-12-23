// Package transport contains stable response contracts for HTTP clients.
package transport

import "github.com/hotspoon/railnow/internal/models"

const APIVersion = "v1"

// ScheduleSnapshot is the published timetable metadata. It is deliberately
// separate from live train position data, which can have a different cadence
// and source once real-time tracking is introduced.
type ScheduleSnapshot struct {
	SnapshotDate  string `json:"snapshot_date,omitempty"`
	DayType       string `json:"day_type,omitempty"`
	EffectiveDate string `json:"effective_date,omitempty"`
	SourceName    string `json:"source_name,omitempty"`
	SourceURL     string `json:"source_url,omitempty"`
	FetchedAt     string `json:"fetched_at,omitempty"`
	UpdatedLabel  string `json:"updated_label,omitempty"`
	Status        string `json:"status"`
	Stale         bool   `json:"stale"`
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

func NewScheduleSnapshot(info models.ScheduleInfo) ScheduleSnapshot {
	return ScheduleSnapshot{
		SnapshotDate:  info.SnapshotDate,
		DayType:       info.DayType,
		EffectiveDate: info.EffectiveDate,
		SourceName:    info.SourceName,
		SourceURL:     info.SourceURL,
		FetchedAt:     info.FetchedAt,
		UpdatedLabel:  info.UpdatedLabel,
		Status:        info.Status,
		Stale:         info.Stale,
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
