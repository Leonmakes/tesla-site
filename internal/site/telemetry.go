package site

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/Leonmakes/tesla-site/internal/siteui"
	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// The request chooses one UTC+08 start-day or start-month. Dates are parsed
// strictly so a malformed filter cannot silently select a different period.
type reportPeriod struct {
	key   string
	date  time.Time
	daily bool
}

func periodFromRequest(r *http.Request, defaultMonth string) (reportPeriod, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return reportPeriod{}, err
	}
	day, month := q["day"], q["month"]
	daily := len(day) > 0
	key := defaultMonth
	layout := "2006-01"
	switch {
	case len(day) > 1 || len(month) > 1 || daily && len(month) > 0:
		return reportPeriod{}, errors.New("ambiguous period")
	case daily:
		key = day[0]
		layout = "2006-01-02"
	case len(month) > 0:
		key = month[0]
	}
	d, err := time.ParseInLocation(layout, key, time.FixedZone("UTC+08", 8*60*60))
	if err != nil || d.Year() < 1 {
		return reportPeriod{}, errors.New("invalid period")
	}
	return reportPeriod{key, d, daily}, nil
}
func (p reportPeriod) end() time.Time {
	if p.daily {
		return p.date.AddDate(0, 0, 1)
	}
	return p.date.AddDate(0, 1, 0)
}
func (p reportPeriod) summary(records vehicle.Records) (vehicle.MonthlySummary, error) {
	if p.daily {
		return records.Day(p.date.Year(), p.date.Month(), p.date.Day())
	}
	return records.Month(p.date.Year(), p.date.Month())
}

type trackSample struct {
	At         time.Time `json:"at"`
	ReceivedAt time.Time `json:"received_at"`
	X          int       `json:"x"`
	Y          int       `json:"y"`
}
type trackGap struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}
type tripDetail struct {
	ID        string          `json:"id"`
	Start     time.Time       `json:"start"`
	End       time.Time       `json:"end"`
	From      string          `json:"from"`
	To        string          `json:"to"`
	DistanceM int64           `json:"distance_m"`
	DriveWh   int64           `json:"drive_wh"`
	Segments  [][]trackSample `json:"segments"`
	Gaps      []trackGap      `json:"gaps"`
}

func tripDetails(trips []vehicle.Trip) ([]tripDetail, error) {
	out := make([]tripDetail, 0, len(trips))
	for _, t := range trips {
		gaps, err := t.TrackGaps()
		if err != nil {
			return nil, err
		}
		v := tripDetail{ID: t.ID, Start: t.Start, End: t.End, From: t.From, To: t.To, DistanceM: t.DistanceM, DriveWh: t.DriveWh, Segments: [][]trackSample{}, Gaps: []trackGap{}}
		for _, segment := range t.Segments {
			points := make([]trackSample, 0, len(segment))
			for _, p := range segment {
				points = append(points, trackSample{p.At, p.ReceivedAt, p.X, p.Y})
			}
			v.Segments = append(v.Segments, points)
		}
		for _, g := range gaps {
			v.Gaps = append(v.Gaps, trackGap{g.Start, g.End})
		}
		out = append(out, v)
	}
	return out, nil
}

type chargeDetail struct {
	ID          string              `json:"id"`
	Start       time.Time           `json:"start"`
	End         time.Time           `json:"end"`
	Place       string              `json:"place"`
	Measurement string              `json:"measurement"`
	EnergyWh    int64               `json:"energy_wh"`
	StartSOC    int                 `json:"start_soc_pct"`
	EndSOC      int                 `json:"end_soc_pct"`
	Rate        *int64              `json:"rate_fen_per_kwh"`
	Paid        *int64              `json:"paid_fen"`
	Cost        vehicle.SessionCost `json:"cost"`
}

func chargesDetail(charges []vehicle.Charge) []chargeDetail {
	out := make([]chargeDetail, 0, len(charges))
	for _, c := range charges {
		out = append(out, chargeDetail{c.ID, c.Start, c.End, c.Place, c.Measurement, c.EnergyWh, c.StartSOCPct, c.EndSOCPct, c.RateFenPerKWh, c.PaidFen, c.Cost()})
	}
	return out
}

type timelineItem struct {
	Start time.Time  `json:"start"`
	End   *time.Time `json:"end"`
	State string     `json:"state"`
	Label string     `json:"label"`
}

func timelineDetail(intervals []vehicle.StateInterval) []timelineItem {
	out := make([]timelineItem, 0, len(intervals))
	for _, s := range intervals {
		item := timelineItem{Start: s.Start, State: s.State, Label: siteui.StateLabel(s.State)}
		if !s.End.IsZero() {
			item.End = &s.End
		}
		out = append(out, item)
	}
	return out
}

func (s *Server) telemetryRead(r *http.Request) (any, error) {
	// Authentication has already run for all private paths.
	if r.URL.Path == "/api/private/summary" {
		period, err := periodFromRequest(r, vehicle.ReportMonthKey(s.now()))
		if err != nil {
			return nil, errPeriod
		}
		records, err := s.db.ReportRecords(r.Context(), period.date, period.end())
		if err != nil {
			return nil, err
		}
		summary, err := period.summary(records)
		if err != nil {
			return nil, err
		}
		return struct {
			Period string `json:"period"`
			vehicle.MonthlySummary
			KnownCostFen int64
		}{period.key, summary, summary.KnownCostFen()}, nil
	}
	records, err := s.db.Telemetry(r.Context())
	if err != nil {
		return nil, err
	}
	switch r.URL.Path {
	case "/api/private/trips":
		return tripDetails(records.Trips)
	case "/api/private/charges":
		return chargesDetail(records.Charges), nil
	case "/api/private/parking":
		if records.Parking == nil {
			return []vehicle.ParkingStay{}, nil
		}
		return records.Parking, nil
	case "/api/private/timeline":
		return timelineDetail(records.Timeline), nil
	default:
		return nil, errors.New("unknown telemetry query")
	}
}

var errPeriod = errors.New("invalid report period")
