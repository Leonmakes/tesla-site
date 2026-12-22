package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Leonmakes/tesla-site/internal/telemetry"
	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// A fixed-width UTC representation preserves subsecond event order in SQLite.
const eventTimeLayout = "2006-01-02T15:04:05.000000000Z"

// Ingest commits the raw batch and its projections together. BEGIN IMMEDIATE
// serializes writers (including SetPayment and another ingest process).
func (s *Store) Ingest(ctx context.Context, events []telemetry.Event) error {
	if len(events) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	changed := map[string]bool{}
	for _, event := range events {
		if event.VehicleID != s.vehicleID {
			return ErrBinding
		}
		if err := event.Validate(); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		added, err := insertEvent(ctx, tx, event)
		if err != nil {
			return err
		}
		if added {
			changed[event.ActivityID] = true
		}
	}
	for id := range changed {
		if err := projectActivity(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertEvent(ctx context.Context, tx *sql.Tx, event telemetry.Event) (bool, error) {
	event.At = event.At.UTC()
	event.ReceivedAt = event.ReceivedAt.UTC()
	data, err := json.Marshal(event)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO telemetry_events(id,activity_id,event_at,received_at,payload)
  VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, event.ID, event.ActivityID, event.At.Format(eventTimeLayout), event.ReceivedAt.Format(eventTimeLayout), data)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 1 {
		return n == 1, err
	}

	// A retransmission may have a different receipt time. Retain the first
	// accepted envelope and require the entire event body to match it.
	var previous []byte
	var received string
	if err = tx.QueryRowContext(ctx, "SELECT payload,received_at FROM telemetry_events WHERE id=?", event.ID).Scan(&previous, &received); err != nil {
		return false, err
	}
	event.ReceivedAt, err = time.Parse(eventTimeLayout, received)
	if err != nil {
		return false, err
	}
	data, err = json.Marshal(event)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(previous, data) {
		return false, fmt.Errorf("%w: event ID reused with different content", ErrInvalid)
	}
	return false, nil
}

func projectActivity(ctx context.Context, tx *sql.Tx, id string) error {
	rows, err := tx.QueryContext(ctx, "SELECT payload FROM telemetry_events WHERE activity_id=? ORDER BY event_at,id", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var events []telemetry.Event
	for rows.Next() {
		var data []byte
		var event telemetry.Event
		if err := rows.Scan(&data); err != nil {
			return err
		}
		if err := json.Unmarshal(data, &event); err != nil {
			return err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	projection, err := telemetry.ProjectActivity(events)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	var detail any
	var record *Record
	switch {
	case len(projection.Trips) > 0:
		t := projection.Trips[0]
		detail = t
		record = &Record{ID: t.ID, Kind: "trip", Place: t.To, Start: t.Start, End: t.End, DistanceM: t.DistanceM, EnergyWh: t.DriveWh}
	case len(projection.Charges) > 0:
		c := projection.Charges[0]
		detail = c
		record = &Record{ID: c.ID, Kind: "charge", Place: c.Place, Start: c.Start, End: c.End, EnergyWh: c.EnergyWh, PaidFen: c.PaidFen}
	case len(projection.Parking) > 0:
		detail = projection.Parking[0]
	}
	if record != nil {
		if err := writeHistory(ctx, tx, *record); err != nil {
			return err
		}
	}
	timeline, err := json.Marshal(projection.Timeline)
	if err != nil {
		return err
	}
	var data []byte
	if detail != nil {
		if data, err = json.Marshal(detail); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO telemetry_activities(id,kind,first_at,timeline,detail) VALUES(?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET first_at=excluded.first_at,timeline=excluded.timeline,detail=excluded.detail`,
		id, events[0].Kind, events[0].At.Format(eventTimeLayout), timeline, data)
	return err
}

// Keep the original history and streaming export contract while protecting
// pre-existing records and an owner's edits from subsequent late samples.
func writeHistory(ctx context.Context, tx *sql.Tx, r Record) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO records(id,kind,place,start_ms,end_ms,distance_m,energy_wh,paid_fen)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET place=excluded.place,start_ms=excluded.start_ms,end_ms=excluded.end_ms,
 distance_m=excluded.distance_m,energy_wh=excluded.energy_wh,
 paid_fen=CASE WHEN (SELECT payment_edited FROM telemetry_activities WHERE id=excluded.id)=1 THEN records.paid_fen ELSE excluded.paid_fen END
 WHERE records.kind=excluded.kind AND EXISTS(SELECT 1 FROM telemetry_activities WHERE id=excluded.id AND detail IS NOT NULL)`,
		r.ID, r.Kind, r.Place, r.Start.UnixMilli(), r.End.UnixMilli(), r.DistanceM, r.EnergyWh, r.PaidFen)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return fmt.Errorf("%w: activity conflicts with an existing history record", ErrInvalid)
	}
	return err
}

// Telemetry reads the materialized activity details and current payment values
// in one SQLite snapshot. Reading this endpoint never replays the raw archive.
func (s *Store) Telemetry(ctx context.Context) (vehicle.Records, error) {
	return readTelemetry(ctx, s.db, s.vehicleID)
}

func readTelemetry(ctx context.Context, db recordReader, vehicleID string) (vehicle.Records, error) {
	out := vehicle.Records{}
	rows, err := db.QueryContext(ctx, `SELECT a.kind,a.detail,a.timeline,r.paid_fen FROM telemetry_activities a
 LEFT JOIN records r ON r.id=a.id ORDER BY a.first_at,a.id`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var spans []vehicle.StateInterval
	for rows.Next() {
		out.Vehicle.ID = vehicleID
		var kind string
		var detail, states []byte
		var paid *int64
		if err := rows.Scan(&kind, &detail, &states, &paid); err != nil {
			return out, err
		}
		var intervals []vehicle.StateInterval
		if err := json.Unmarshal(states, &intervals); err != nil {
			return out, err
		}
		spans = append(spans, intervals...)
		if len(detail) == 0 {
			continue
		}
		if err := appendDetail(&out, kind, detail, paid); err != nil {
			return out, err
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.Timeline = telemetry.MergeTimeline(spans)
	return out, nil
}

func appendDetail(out *vehicle.Records, kind string, detail []byte, paid *int64) error {
	switch kind {
	case "trip":
		var v vehicle.Trip
		if err := json.Unmarshal(detail, &v); err != nil {
			return err
		}
		out.Trips = append(out.Trips, v)
	case "charge":
		var v vehicle.Charge
		if err := json.Unmarshal(detail, &v); err != nil {
			return err
		}
		v.PaidFen = paid
		out.Charges = append(out.Charges, v)
	case "parking":
		var v vehicle.ParkingStay
		if err := json.Unmarshal(detail, &v); err != nil {
			return err
		}
		out.Parking = append(out.Parking, v)
	}
	return nil
}

// ReportRecords loads only the trip and charge ledger for [start,end). The
// existing start_ms index bounds both projected and pre-telemetry history.
// Only rows with telemetry can supply track gaps, meter type or SOC samples.
func (s *Store) ReportRecords(ctx context.Context, start, end time.Time) (vehicle.Records, error) {
	return readReport(ctx, s.db, start, end)
}

func readReport(ctx context.Context, db recordReader, start, end time.Time) (vehicle.Records, error) {
	var out vehicle.Records
	if !end.After(start) {
		return out, ErrInvalid
	}
	rows, err := db.QueryContext(ctx, `SELECT r.id,r.kind,r.place,r.start_ms,r.end_ms,r.distance_m,r.energy_wh,r.paid_fen,a.first_at,a.detail
	FROM records r LEFT JOIN telemetry_activities a ON a.id=r.id AND a.kind=r.kind AND a.detail IS NOT NULL
	WHERE r.start_ms BETWEEN ? AND ? ORDER BY r.start_ms,r.id`, start.UnixMilli(), end.Add(-time.Nanosecond).UnixMilli())
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Record
		var startMS, endMS int64
		var firstAt *string
		var detail []byte
		if err := rows.Scan(&r.ID, &r.Kind, &r.Place, &startMS, &endMS, &r.DistanceM, &r.EnergyWh, &r.PaidFen, &firstAt, &detail); err != nil {
			return out, err
		}
		if firstAt != nil {
			at, err := time.Parse(eventTimeLayout, *firstAt)
			if err != nil {
				return out, err
			}
			if at.Before(start) || !at.Before(end) {
				continue
			}
			if err := appendDetail(&out, r.Kind, detail, r.PaidFen); err != nil {
				return out, err
			}
			continue
		}
		r.Start, r.End = time.UnixMilli(startMS).UTC(), time.UnixMilli(endMS).UTC()
		if r.Start.Before(start) || !r.Start.Before(end) {
			continue
		}
		if r.Kind == "trip" {
			out.Trips = append(out.Trips, vehicle.Trip{ID: r.ID, Start: r.Start, End: r.End, To: r.Place, DistanceM: r.DistanceM, DriveWh: r.EnergyWh})
		} else {
			out.Charges = append(out.Charges, vehicle.Charge{ID: r.ID, Start: r.Start, End: r.End, Place: r.Place, EnergyWh: r.EnergyWh, PaidFen: r.PaidFen})
		}
	}
	return out, rows.Err()
}

type OwnerRecords struct {
	History   []Record
	Telemetry vehicle.Records
	Report    vehicle.Records
}

// OwnerRecords pins one WAL snapshot so a concurrently arriving backfill or
// payment edit cannot appear in the history but disappear from the report.
func (s *Store) OwnerRecords(ctx context.Context, start, end time.Time) (OwnerRecords, error) {
	var out OwnerRecords
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if out.History, err = readHistory(ctx, tx); err != nil {
		return OwnerRecords{}, err
	}
	if out.Telemetry, err = readTelemetry(ctx, tx, s.vehicleID); err != nil {
		return OwnerRecords{}, err
	}
	if out.Report, err = readReport(ctx, tx, start, end); err != nil {
		return OwnerRecords{}, err
	}
	return out, tx.Commit()
}
