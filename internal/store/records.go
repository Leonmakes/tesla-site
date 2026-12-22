package store

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"
)

type Record struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Place     string    `json:"place"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	DistanceM int64     `json:"distanceM"`
	EnergyWh  int64     `json:"energyWh"`
	PaidFen   *int64    `json:"paidFen,omitempty"`
}

func (s *Store) AddRecord(ctx context.Context, v Record) error {
	if v.ID == "" || (v.Kind != "trip" && v.Kind != "charge") || v.Start.IsZero() || v.End.Before(v.Start) || v.DistanceM < 0 || v.EnergyWh < 0 || !validMoney(v.PaidFen) || (v.Kind == "trip" && v.PaidFen != nil) {
		return ErrInvalid
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO records(id,kind,place,start_ms,end_ms,distance_m,energy_wh,paid_fen) VALUES(?,?,?,?,?,?,?,?)", v.ID, v.Kind, v.Place, v.Start.UnixMilli(), v.End.UnixMilli(), v.DistanceM, v.EnergyWh, v.PaidFen)
	return err
}

type recordReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// visitRecords projects only business fields. JSON and CSV export one row at a
// time and never select session, credential, authorization or binding data.
func visitRecords(ctx context.Context, db recordReader, kind string, visit func(Record) error) error {
	query := "SELECT id,kind,place,start_ms,end_ms,distance_m,energy_wh,paid_fen FROM records"
	var args []any
	if kind != "" {
		query += " WHERE kind=?"
		args = append(args, kind)
	}
	rows, err := db.QueryContext(ctx, query+" ORDER BY start_ms DESC,id", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		record, err := scanRecord(rows)
		if err != nil {
			return err
		}
		if err = visit(record); err != nil {
			return err
		}
	}
	return rows.Err()
}

func scanRecord(rows *sql.Rows) (Record, error) {
	var r Record
	var start, end int64
	err := rows.Scan(&r.ID, &r.Kind, &r.Place, &start, &end, &r.DistanceM, &r.EnergyWh, &r.PaidFen)
	r.Start, r.End = time.UnixMilli(start).UTC(), time.UnixMilli(end).UTC()
	return r, err
}

func (s *Store) History(ctx context.Context) ([]Record, error) {
	return readHistory(ctx, s.db)
}
func readHistory(ctx context.Context, db recordReader) ([]Record, error) {
	records := []Record{}
	err := visitRecords(ctx, db, "", func(r Record) error { records = append(records, r); return nil })
	return records, err
}

func (s *Store) Export(ctx context.Context, w io.Writer, format string) error {
	switch format {
	case "json":
		if _, err := io.WriteString(w, `{"records":[`); err != nil {
			return err
		}
		first := true
		enc := json.NewEncoder(w)
		err := visitRecords(ctx, s.db, "", func(r Record) error {
			if !first {
				if _, err := io.WriteString(w, ","); err != nil {
					return err
				}
			}
			first = false
			return enc.Encode(r)
		})
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, "]}\n")
		return err
	case "trips.csv":
		return s.exportCSV(ctx, w, "trip")
	case "charges.csv":
		return s.exportCSV(ctx, w, "charge")
	default:
		return ErrInvalid
	}
}

// CSV consumers may interpret text cells as formulas even when CSV-quoted.
func csvText(v string) string {
	trimmed := strings.TrimLeft(v, " \t\r\n")
	if strings.HasPrefix(v, "\r") || strings.HasPrefix(v, "\n") || strings.HasPrefix(v, "\t") || (len(trimmed) > 0 && strings.ContainsRune("=@+-", rune(trimmed[0]))) {
		return "'" + v
	}
	return v
}

func (s *Store) exportCSV(ctx context.Context, w io.Writer, kind string) error {
	cw := csv.NewWriter(w)
	header := []string{"id", "place", "start", "end"}
	if kind == "trip" {
		header = append(header, "distance_m", "energy_wh")
	} else {
		header = append(header, "energy_wh", "paid_fen")
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	err := visitRecords(ctx, s.db, kind, func(r Record) error {
		fields := []string{csvText(r.ID), csvText(r.Place), r.Start.Format(time.RFC3339Nano), r.End.Format(time.RFC3339Nano)}
		energy := strconv.FormatInt(r.EnergyWh, 10)
		if kind == "trip" {
			fields = append(fields, strconv.FormatInt(r.DistanceM, 10), energy)
		} else {
			paid := ""
			if r.PaidFen != nil {
				paid = strconv.FormatInt(*r.PaidFen, 10)
			}
			fields = append(fields, energy, paid)
		}
		return cw.Write(fields)
	})
	cw.Flush()
	if err != nil {
		return err
	}
	return cw.Error()
}
