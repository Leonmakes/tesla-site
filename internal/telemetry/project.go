package telemetry

import (
	"errors"
	"math"
	"reflect"
	"sort"

	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// ProjectActivity orders one activity by event time. Both boundaries are
// required for the ledger. Intermediate state observations are retained so
// MergeTimeline can combine them with other activities at query time.
func ProjectActivity(events []Event) (vehicle.Records, error) {
	var out vehicle.Records
	if len(events) == 0 {
		return out, nil
	}
	first := events[0]
	unique := make([]Event, 0, len(events))
	seen := make(map[string]int, len(events))
	for _, e := range events {
		if err := e.Validate(); err != nil {
			return out, err
		}
		if e.VehicleID != first.VehicleID || e.ActivityID != first.ActivityID {
			return out, errors.New("expected one vehicle and activity")
		}
		if i, ok := seen[e.ID]; ok {
			// Compare the immutable observation, allowing redelivery to carry
			// a different reception time and an equivalent timezone offset.
			prev := unique[i]
			e.ReceivedAt = prev.ReceivedAt
			e.At = e.At.UTC()
			prev.At = prev.At.UTC()
			if !reflect.DeepEqual(prev, e) {
				return out, errors.New("event ID reused for a different observation")
			}
			continue
		}
		seen[e.ID] = len(unique)
		unique = append(unique, e)
	}
	sort.Slice(unique, func(i, j int) bool {
		a, b := unique[i], unique[j]
		if !a.At.Equal(b.At) {
			return a.At.Before(b.At)
		}
		if a.Stage != b.Stage {
			return stageOrder(a.Stage) < stageOrder(b.Stage)
		}
		return a.ID < b.ID
	})
	out.Vehicle.ID = first.VehicleID
	if err := projectActivity(unique, &out); err != nil {
		return vehicle.Records{}, err
	}
	return out, nil
}

// At the same instant a recovered link may yield a point, then disconnect.
// Start and end bookend all meter observations at their respective timestamp.
func stageOrder(s string) int {
	switch s {
	case "start":
		return 0
	case "reconnect":
		return 1
	case "sample":
		return 2
	case "disconnect":
		return 3
	default:
		return 4
	}
}

func projectActivity(events []Event, out *vehicle.Records) error {
	first, last := events[0], events[len(events)-1]
	var distance, energy int64
	for i, e := range events {
		if e.Kind != first.Kind {
			return errors.New("activity ID reused for a different kind")
		}
		if e.Stage == "start" && i != 0 || e.Stage == "end" && i != len(events)-1 {
			return errors.New("conflicting activity boundaries")
		}
		if distance > math.MaxInt64-e.DistanceM || energy > math.MaxInt64-e.EnergyWh {
			return errors.New("activity meter overflow")
		}
		distance += e.DistanceM
		energy += e.EnergyWh
	}
	spans := activityTimeline(events)
	out.Timeline = spans
	if first.Stage != "start" || last.Stage != "end" {
		return nil
	}
	if !last.At.After(first.At) {
		return errors.New("activity end must follow its start")
	}
	switch first.Kind {
	case "trip":
		segments, err := track(events)
		if err != nil {
			return err
		}
		out.Trips = append(out.Trips, vehicle.Trip{ID: first.ActivityID, Start: first.At, End: last.At,
			From: first.Place, To: last.Place, DistanceM: distance, DriveWh: energy, Segments: segments, ObservedGaps: observedGaps(first.ActivityID, spans)})
	case "charge":
		if rate := first.RateFenPerKWh; rate != nil && *rate != 0 && energy > (math.MaxInt64-500) / *rate {
			return errors.New("charge estimate overflow")
		}
		out.Charges = append(out.Charges, vehicle.Charge{ID: first.ActivityID, Start: first.At, End: last.At,
			Place: first.Place, Measurement: first.Measurement, EnergyWh: energy,
			StartSOCPct: *first.SOC, EndSOCPct: *last.SOC, RateFenPerKWh: first.RateFenPerKWh, PaidFen: last.PaidFen})
	case "parking":
		stay := vehicle.ParkingStay{ID: first.ActivityID, Start: first.At, End: last.At, Place: first.Place, StartSOCPct: *first.SOC, EndSOCPct: *last.SOC}
		for _, e := range events[1 : len(events)-1] {
			if e.SOC != nil {
				stay.SOCReadings = append(stay.SOCReadings, vehicle.SOCReading{At: e.At, SOCPct: *e.SOC})
			}
		}
		out.Parking = append(out.Parking, stay)
	}
	return nil
}

// Completed trips have a finite event-time extent. In particular, an outage
// that lasted until the trip finished need not have a recovery or a last fix.
func observedGaps(id string, spans []vehicle.StateInterval) []vehicle.TrackGap {
	var out []vehicle.TrackGap
	for _, s := range spans {
		if s.State != "unknown" || !s.End.After(s.Start) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].End.Equal(s.Start) {
			out[n-1].End = s.End
			continue
		}
		out = append(out, vehicle.TrackGap{TripID: id, Start: s.Start, End: s.End})
	}
	return out
}

func track(events []Event) ([][]vehicle.TrackPoint, error) {
	segments := [][]vehicle.TrackPoint{}
	offline, split := false, false
	var previous *vehicle.TrackPoint
	for _, e := range events {
		if e.Stage == "reconnect" {
			offline = false
			split = true
		}
		if e.Point != nil {
			p := vehicle.TrackPoint{At: e.At, ReceivedAt: e.ReceivedAt, X: e.Point.X, Y: e.Point.Y}
			if e.SOC != nil {
				p.SOCPct = *e.SOC
			}
			if previous != nil && e.At.Equal(previous.At) {
				if previous.X != p.X || previous.Y != p.Y {
					return nil, errors.New("conflicting points at the same instant")
				}
			} else {
				if len(segments) == 0 || split || offline {
					segments = append(segments, []vehicle.TrackPoint{})
				}
				i := len(segments) - 1
				segments[i] = append(segments[i], p)
				previous = &segments[i][len(segments[i])-1]
				split = false
			}
		}
		// A disconnect point is the final point on the preceding segment. A
		// buffered point strictly inside the outage can only stand on its own.
		if e.Stage == "disconnect" {
			offline = true
			split = true
		}
	}
	return segments, nil
}

func activityTimeline(events []Event) []vehicle.StateInterval {
	var result []vehicle.StateInterval
	first := events[0]
	mode := map[string]string{"trip": "driving", "charge": "charging", "parking": "parked"}[first.Kind]
	active, offline := false, false
	cursor, state := first.At, "unknown"
	for _, e := range events {
		if e.At.After(cursor) {
			intervalState := state
			// A recovery can arrive before its disconnect event is backfilled.
			// The state since the previous observation is uncertain.
			if e.Stage == "reconnect" {
				intervalState = "unknown"
			}
			result = append(result, vehicle.StateInterval{Start: cursor, End: e.At, State: intervalState})
		}
		switch e.Stage {
		case "start":
			active = true
		case "end":
			active = false
			offline = false
		case "disconnect":
			offline = true
		case "reconnect":
			offline = false
		}
		state = "unknown"
		if active && !offline {
			state = mode
		}
		cursor = e.At
	}
	if offline {
		// An explicit outage has no invented recovery timestamp.
		result = append(result, vehicle.StateInterval{Start: cursor, State: "unknown"})
	} else if active || len(result) == 0 {
		result = append(result, vehicle.StateInterval{Start: cursor, End: cursor, State: state})
	}
	return result
}
