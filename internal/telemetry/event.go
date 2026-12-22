// Package telemetry projects offline event envelopes into vehicle records.
package telemetry

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// ID names an immutable observation. A retransmission keeps the ID and event
// time, even if its transport supplies a later received_at. Distance and energy
// are per-observation increments, independent of the available track points.
type Event struct {
	ID            string             `json:"id"`
	VehicleID     string             `json:"vehicle_id"`
	ActivityID    string             `json:"activity_id"`
	Kind          string             `json:"kind"`
	Stage         string             `json:"stage"`
	At            time.Time          `json:"at"`
	ReceivedAt    time.Time          `json:"received_at"`
	Place         string             `json:"place,omitempty"`
	Point         *vehicle.GridPoint `json:"point,omitempty"`
	DistanceM     int64              `json:"distance_m,omitempty"`
	EnergyWh      int64              `json:"energy_wh,omitempty"`
	SOC           *int               `json:"soc_pct,omitempty"`
	Measurement   string             `json:"measurement,omitempty"`
	RateFenPerKWh *int64             `json:"rate_fen_per_kwh,omitempty"`
	PaidFen       *int64             `json:"paid_fen,omitempty"`
}

// Decode coordinates as a pair: (0,0) is valid but a missing ordinate is not.
func (e *Event) UnmarshalJSON(data []byte) error {
	type plain Event
	var wire struct {
		plain
		Point *struct {
			X *int `json:"x"`
			Y *int `json:"y"`
		} `json:"point"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return err
	}
	v := Event(wire.plain)
	if wire.Point != nil {
		if wire.Point.X == nil || wire.Point.Y == nil {
			return errors.New("point requires x and y")
		}
		v.Point = &vehicle.GridPoint{X: *wire.Point.X, Y: *wire.Point.Y}
	}
	*e = v
	return nil
}

func (e Event) Validate() error {
	if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.VehicleID) == "" || strings.TrimSpace(e.ActivityID) == "" {
		return errors.New("missing event, vehicle or activity ID")
	}
	if e.At.IsZero() || e.ReceivedAt.IsZero() || e.ReceivedAt.Before(e.At) {
		return errors.New("invalid event or reception time")
	}
	switch e.Stage {
	case "start", "sample", "end", "disconnect", "reconnect":
	default:
		return errors.New("unknown event stage")
	}
	switch e.Kind {
	case "trip", "charge", "parking":
	default:
		return errors.New("unknown activity kind")
	}
	if e.DistanceM < 0 || e.EnergyWh < 0 || e.SOC != nil && (*e.SOC < 0 || *e.SOC > 100) {
		return errors.New("invalid telemetry measurement")
	}
	if (e.DistanceM != 0 || e.Point != nil) && e.Kind != "trip" || e.EnergyWh != 0 && e.Kind == "parking" {
		return errors.New("measurement does not apply to activity")
	}
	if e.Kind != "trip" && (e.Stage == "start" || e.Stage == "end") && e.SOC == nil {
		return errors.New("charge and parking boundaries require observed SOC")
	}
	if e.Measurement != "" || e.RateFenPerKWh != nil {
		if e.Kind != "charge" || e.Stage != "start" {
			return errors.New("charge metadata belongs to its start")
		}
		if e.RateFenPerKWh != nil && *e.RateFenPerKWh < 0 {
			return errors.New("negative rate")
		}
	}
	if e.Kind == "charge" && e.Stage == "start" && e.Measurement != "ac_input" && e.Measurement != "battery_input" {
		return errors.New("missing or unknown charge measurement source")
	}
	if e.PaidFen != nil && (e.Kind != "charge" || e.Stage != "end" || *e.PaidFen < 0) {
		return errors.New("invalid charge receipt")
	}
	return nil
}
