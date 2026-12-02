package masters

type Plant struct {
	ID     int64  `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type Machine struct {
	ID      int64  `json:"id"`
	PlantID int64  `json:"plant_id"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Process string `json:"process"`
	Make    string `json:"make"`
	Active  bool   `json:"active"`
}

type Shift struct {
	ID        int64  `json:"id"`
	PlantID   int64  `json:"plant_id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	StartTime string `json:"start_time"` // HH:MM in the plant time zone
	EndTime   string `json:"end_time"`   // HH:MM; earlier than start = crosses midnight
	SortOrder int    `json:"sort_order"`
	Active    bool   `json:"active"`
}

type Employee struct {
	ID          int64  `json:"id"`
	PlantID     int64  `json:"plant_id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Designation string `json:"designation"`
	Active      bool   `json:"active"`
}

type List struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Active      bool   `json:"active"`
	ItemCount   int    `json:"item_count"`
}

type Item struct {
	ID        int64  `json:"id"`
	PlantID   *int64 `json:"plant_id"`
	Code      string `json:"code"`
	Label     string `json:"label"`
	SortOrder int    `json:"sort_order"`
	Active    bool   `json:"active"`
}

// Filter limits what a list call returns.
type Filter struct {
	PlantID         *int64
	IncludeInactive bool
}
