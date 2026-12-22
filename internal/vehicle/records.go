// Package vehicle holds vehicle records and the calculations shared by the data pages.
package vehicle

import "time"

type Records struct {
	Vehicle       Vehicle         `json:"vehicle"`
	Trips         []Trip          `json:"trips"`
	Charges       []Charge        `json:"charges"`
	Parking       []ParkingStay   `json:"parking"`
	Alerts        []Alert         `json:"alerts"`
	Map           DemoMap         `json:"map"`
	Pricing       Pricing         `json:"pricing"`
	Timeline      []StateInterval `json:"timeline"`
	AlertSettings AlertSettings   `json:"alert_settings"`
}

type Vehicle struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Model           string     `json:"model"`
	SoftwareVersion string     `json:"software_version"`
	SOCPct          int        `json:"soc_pct"`
	RangeKM         int        `json:"range_km"`
	OdometerM       int64      `json:"odometer_m"`
	AsOf            time.Time  `json:"as_of"`
	LastPlace       string     `json:"last_place"`
	Locked          bool       `json:"locked"`
	DoorsClosed     bool       `json:"doors_closed"`
	WindowsClosed   bool       `json:"windows_closed"`
	TireBar         [4]float64 `json:"tire_bar"`
}

type Trip struct {
	ID             string         `json:"id"`
	Start          time.Time      `json:"start"`
	End            time.Time      `json:"end"`
	From           string         `json:"from"`
	To             string         `json:"to"`
	DistanceM      int64          `json:"distance_m"`
	DriveWh        int64          `json:"drive_wh"`
	Segments       [][]TrackPoint `json:"segments"`
	ObservedGaps   []TrackGap     `json:"observed_gaps,omitempty"`
	OutsideC       float64        `json:"outside_c"`
	CabinClimateWh *int64         `json:"cabin_climate_wh"`
	PackHeatingWh  *int64         `json:"pack_heating_wh"`
	RoadIDs        []string       `json:"road_ids"`
}

// X and Y are local diagram coordinates; consecutive segments mark a known outage.
type TrackPoint struct {
	At         time.Time `json:"at"`
	ReceivedAt time.Time `json:"received_at"`
	X          int       `json:"x"`
	Y          int       `json:"y"`
	SpeedKPH   int       `json:"speed_kph"`
	ElevationM int       `json:"elevation_m"`
	SOCPct     int       `json:"soc_pct"`
}

type Charge struct {
	ID            string         `json:"id"`
	Start         time.Time      `json:"start"`
	End           time.Time      `json:"end"`
	Place         string         `json:"place"`
	Kind          string         `json:"kind"`
	Measurement   string         `json:"measurement"`
	EnergyWh      int64          `json:"energy_wh"`
	StartSOCPct   int            `json:"start_soc_pct"`
	EndSOCPct     int            `json:"end_soc_pct"`
	RateFenPerKWh *int64         `json:"rate_fen_per_kwh"`
	PaidFen       *int64         `json:"paid_fen"`
	RatedRangeKM  float64        `json:"rated_range_km"`
	Samples       []ChargeSample `json:"samples"`
}

type ChargeSample struct {
	At      time.Time `json:"at"`
	PowerKW float64   `json:"power_kw"`
	SOCPct  int       `json:"soc_pct"`
}

type Pricing struct {
	HomeFenPerKWh   int64 `json:"home_fen_per_kwh"`
	PublicFenPerKWh int64 `json:"public_fen_per_kwh"`
}

type GridPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type DemoMap struct {
	MetersPerUnit float64 `json:"meters_per_unit"`
	Places        []Place `json:"places"`
	Roads         []Road  `json:"roads"`
}

type Place struct {
	GridPoint
	Name string `json:"name"`
	Role string `json:"role"`
}

type Road struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	LengthM int         `json:"length_m"`
	Points  []GridPoint `json:"points"`
}

type StateInterval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	State string    `json:"state"`
}

type AlertSettings struct {
	Sender     string      `json:"sender"`
	Recipient  string      `json:"recipient"`
	QuietStart string      `json:"quiet_start"`
	QuietEnd   string      `json:"quiet_end"`
	Rules      []AlertRule `json:"rules"`
}

type AlertRule struct {
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Urgent      bool   `json:"urgent"`
}

type ParkingStay struct {
	SOCReadings []SOCReading `json:"soc_readings"`
	ID          string       `json:"id"`
	Start       time.Time    `json:"start"`
	End         time.Time    `json:"end"`
	Place       string       `json:"place"`
	StartSOCPct int          `json:"start_soc_pct"`
	EndSOCPct   int          `json:"end_soc_pct"`
}

type SOCReading struct {
	At     time.Time `json:"at"`
	SOCPct int       `json:"soc_pct"`
}

type Alert struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Recipient string    `json:"recipient"`
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
}
