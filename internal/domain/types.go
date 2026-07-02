package domain

import "time"

type Route struct {
	ID        string   `json:"id"`
	ShortName string   `json:"short_name,omitempty"`
	LongName  string   `json:"long_name,omitempty"`
	Type      int      `json:"type"`
	Mode      string   `json:"mode"`
	Groups    []string `json:"groups,omitempty"`
}

type Stop struct {
	ID        string  `json:"id"`
	Code      string  `json:"code,omitempty"`
	Name      string  `json:"name,omitempty"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type PersonLocation struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	EntityID       string     `json:"entity_id"`
	SourceEntityID string     `json:"source_entity_id,omitempty"`
	State          string     `json:"state,omitempty"`
	Latitude       float64    `json:"latitude"`
	Longitude      float64    `json:"longitude"`
	AccuracyMeters *float64   `json:"accuracy_meters,omitempty"`
	SourceType     string     `json:"source_type,omitempty"`
	LastUpdated    *time.Time `json:"last_updated,omitempty"`
	ZoneIDs        []string   `json:"zone_ids,omitempty"`
}

type FocusTarget struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Selected   bool            `json:"selected"`
	HelperName string          `json:"helper_name,omitempty"`
	Person     *PersonLocation `json:"person,omitempty"`
}

type Zone struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Category     string      `json:"category,omitempty"`
	CenterLat    float64     `json:"center_latitude"`
	CenterLng    float64     `json:"center_longitude"`
	RadiusMeters float64     `json:"radius_meters"`
	EnterBufferM float64     `json:"enter_buffer_meters,omitempty"`
	ExitBufferM  float64     `json:"exit_buffer_meters,omitempty"`
	MinDwellSecs int         `json:"min_dwell_seconds,omitempty"`
	Polygon      [][]float64 `json:"polygon,omitempty"`
	Tags         []string    `json:"tags,omitempty"`
}

type ZoneMembership struct {
	ZoneID    string     `json:"zone_id"`
	Inside    bool       `json:"inside"`
	State     string     `json:"state"`
	EnteredAt *time.Time `json:"entered_at,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	DwellSecs int        `json:"dwell_seconds,omitempty"`
	DistanceM float64    `json:"distance_meters,omitempty"`
}

type ArrivalSummary struct {
	Arrival
	ETASeconds *int64 `json:"eta_seconds,omitempty"`
	ETAMinutes *int   `json:"eta_minutes,omitempty"`
	StopsAway  *int   `json:"stops_away,omitempty"`
}

type BoardSummary struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	StopID      string           `json:"stop_id"`
	StopName    string           `json:"stop_name,omitempty"`
	RouteIDs    []string         `json:"route_ids,omitempty"`
	Headsign    string           `json:"headsign,omitempty"`
	DirectionID *int             `json:"direction_id,omitempty"`
	ZoneIDs     []string         `json:"zone_ids,omitempty"`
	Upcoming    []ArrivalSummary `json:"upcoming"`
	UpdatedAt   *time.Time       `json:"updated_at,omitempty"`
}

type TriggerState struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	BoardID    string          `json:"board_id,omitempty"`
	PersonID   string          `json:"person_id,omitempty"`
	ZoneID     string          `json:"zone_id,omitempty"`
	Active     bool            `json:"active"`
	Threshold  int             `json:"threshold"`
	Message    string          `json:"message,omitempty"`
	UpdatedAt  *time.Time      `json:"updated_at,omitempty"`
	Board      *BoardSummary   `json:"board,omitempty"`
	Membership *ZoneMembership `json:"membership,omitempty"`
}

type PersonContext struct {
	Person        *PersonLocation  `json:"person,omitempty"`
	Memberships   []ZoneMembership `json:"memberships,omitempty"`
	NearestBoard  *BoardSummary    `json:"nearest_board,omitempty"`
	RelevantStops []BoardSummary   `json:"relevant_stops,omitempty"`
	UpdatedAt     *time.Time       `json:"updated_at,omitempty"`
}

type Trip struct {
	ID          string `json:"id"`
	RouteID     string `json:"route_id"`
	Headsign    string `json:"headsign,omitempty"`
	DirectionID *int   `json:"direction_id,omitempty"`
}

type Vehicle struct {
	VehicleID           string     `json:"vehicle_id"`
	VehicleLabel        string     `json:"vehicle_label,omitempty"`
	TripID              string     `json:"trip_id,omitempty"`
	RouteID             string     `json:"route_id,omitempty"`
	RouteType           *int       `json:"route_type,omitempty"`
	RouteMode           string     `json:"route_mode,omitempty"`
	RouteShortName      string     `json:"route_short_name,omitempty"`
	RouteLongName       string     `json:"route_long_name,omitempty"`
	TripHeadsign        string     `json:"trip_headsign,omitempty"`
	DirectionID         *int       `json:"direction_id,omitempty"`
	Latitude            float64    `json:"latitude"`
	Longitude           float64    `json:"longitude"`
	Bearing             *float64   `json:"bearing,omitempty"`
	Speed               *float64   `json:"speed,omitempty"`
	Timestamp           *time.Time `json:"timestamp,omitempty"`
	CurrentStopID       string     `json:"current_stop_id,omitempty"`
	CurrentStopSequence *uint32    `json:"current_stop_sequence,omitempty"`
	CurrentStatus       string     `json:"current_status,omitempty"`
}

type Arrival struct {
	StopID               string     `json:"stop_id"`
	StopName             string     `json:"stop_name,omitempty"`
	RouteID              string     `json:"route_id,omitempty"`
	RouteShortName       string     `json:"route_short_name,omitempty"`
	RouteLongName        string     `json:"route_long_name,omitempty"`
	RouteType            *int       `json:"route_type,omitempty"`
	RouteMode            string     `json:"route_mode,omitempty"`
	TripID               string     `json:"trip_id,omitempty"`
	Headsign             string     `json:"headsign,omitempty"`
	DirectionID          *int       `json:"direction_id,omitempty"`
	VehicleID            string     `json:"vehicle_id,omitempty"`
	VehicleLabel         string     `json:"vehicle_label,omitempty"`
	ScheduledArrivalTime *time.Time `json:"scheduled_arrival_time,omitempty"`
	UpdatedArrivalTime   *time.Time `json:"updated_arrival_time,omitempty"`
	DelaySeconds         *int32     `json:"delay_seconds,omitempty"`
	Status               string     `json:"status,omitempty"`
	StopSequence         *uint32    `json:"stop_sequence,omitempty"`
	TripUpdateTimestamp  *time.Time `json:"trip_update_timestamp,omitempty"`
}

type Group struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	RouteIDs []string `json:"route_ids"`
	Modes    []string `json:"modes,omitempty"`
}

type StopMatch struct {
	ID        string   `json:"id"`
	Code      string   `json:"code,omitempty"`
	Name      string   `json:"name,omitempty"`
	Latitude  float64  `json:"latitude"`
	Longitude float64  `json:"longitude"`
	RouteIDs  []string `json:"route_ids"`
	Modes     []string `json:"modes,omitempty"`
}

type Metadata struct {
	ServiceAlertsEnabled bool       `json:"service_alerts_enabled"`
	LastRefreshAt        *time.Time `json:"last_refresh_at,omitempty"`
	LastStaticRefreshAt  *time.Time `json:"last_static_refresh_at,omitempty"`
	LastHARefreshAt      *time.Time `json:"last_ha_refresh_at,omitempty"`
	LastError            string     `json:"last_error,omitempty"`
}

type Snapshot struct {
	Vehicles              []Vehicle                 `json:"vehicles"`
	Routes                map[string]Route          `json:"-"`
	Stops                 map[string]Stop           `json:"-"`
	Trips                 map[string]Trip           `json:"-"`
	StopRoutes            map[string][]string       `json:"-"`
	Arrivals              map[string][]Arrival      `json:"-"`
	People                map[string]PersonLocation `json:"people,omitempty"`
	FocusTargets          []FocusTarget             `json:"focus_targets,omitempty"`
	SelectedFocusTargetID string                    `json:"selected_focus_target_id,omitempty"`
	Zones                 []Zone                    `json:"zones,omitempty"`
	Boards                map[string]BoardSummary   `json:"boards,omitempty"`
	Triggers              map[string]TriggerState   `json:"triggers,omitempty"`
	PersonContexts        map[string]PersonContext  `json:"person_contexts,omitempty"`
	Metadata              Metadata                  `json:"metadata"`
}

var Groups = []Group{
	{
		ID:   "north-south",
		Name: "North South",
		RouteIDs: []string{
			"100", "101", "110", "112", "115",
			"117", "118", "150", "155", "157",
			"163", "167", "168", "190", "230",
			"232", "286", "287", "288", "333",
			"350", "371", "372", "376", "H20",
			"H22", "H30", "H32", "H33", "J1",
			"J1X", "J2", "J7", "J8", "N30", "W90",
			"W91", "X30",
		},
	},
	{
		ID:   "east-west",
		Name: "East West",
		RouteIDs: []string{
			"106", "140", "141", "142", "144", "147", "170",
			"171", "172", "173", "174", "176", "178", "195",
			"196", "197X", "281", "579", "580", "H20", "H21",
			"H23", "H24", "H30", "H33", "N22", "N178",
			"W90", "W91", "X30",
		},
	},
	{
		ID:   "outer-north",
		Name: "Outer North",
		RouteIDs: []string{
			"222", "224", "225", "228", "229",
			"400", "401", "403", "404", "405",
			"411", "415", "421", "430", "440",
			"441", "442", "443", "451", "452",
			"461", "462", "491", "492A",
			"492C", "493", "494", "560",
			"565", "900", "N224",
		},
	},
	{
		ID:   "outer-north-east",
		Name: "Outer North East",
		RouteIDs: []string{
			"500", "501", "502", "503", "506", "507", "528",
			"530", "540", "541", "542", "543", "544", "545",
			"546", "548", "556", "557", "559", "578", "591A",
			"591C", "C1", "C2", "G40", "J1", "J2", "M44", "N1",
			"N502", "N541", "N542",
		},
	},
	{
		ID:   "outer-south",
		Name: "Outer South",
		RouteIDs: []string{
			"640", "681", "682", "683", "719",
			"720", "721", "722", "723", "724",
			"725", "733", "734", "737",
			"741", "743", "744", "745", "747",
			"750", "751", "752", "755", "756",
			"N721",
		},
	},
	{
		ID:   "hills",
		Name: "Hills",
		RouteIDs: []string{
			"820", "821", "822", "823",
			"830F", "834", "835", "837",
			"838", "839", "840X", "841F",
			"842X", "850", "852", "860F",
			"861", "863", "864", "865", "866",
			"892", "893", "894", "N864",
			"T840", "T842", "T843",
		},
	},
	{
		ID:    "trains",
		Name:  "Trains",
		Modes: []string{"train"},
	},
	{
		ID:    "trams",
		Name:  "Trams",
		Modes: []string{"tram"},
	},
}
