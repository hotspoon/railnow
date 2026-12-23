package models

// TrainPosition is intentionally separate from the published timetable
// snapshot. It can be populated later by a real-time provider without
// changing schedule response models.
type TrainPosition struct {
	TrainID    int64   `json:"train_id"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	ObservedAt string  `json:"observed_at"`
	Source     string  `json:"source"`
}
