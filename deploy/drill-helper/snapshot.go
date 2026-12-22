package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type snapshotReport struct {
	RawEvents       int               `json:"raw_events"`
	Activities      int               `json:"activities"`
	ExportedRecords int               `json:"exported_records"`
	December        totals            `json:"december"`
	January         totals            `json:"january"`
	Burst           totals            `json:"february_burst"`
	Digests         map[string]string `json:"sha256"`
}

func snapshot(work string, out io.Writer) error {
	cookie, err := readSession(work)
	if err != nil {
		return err
	}
	report := snapshotReport{Digests: map[string]string{}}
	demo, err := request("/demo/assets/data.js", "", 200)
	if err != nil {
		return err
	}
	if err = checkDemoLedger(demo); err != nil {
		return err
	}
	report.Digests["http/demo/assets/data.js"] = hashBytes(demo)
	for _, m := range []struct {
		month    string
		dest     *totals
		expected totals
	}{
		{"2026-12", &report.December, december}, {"2027-01", &report.January, january}, {"2027-02", &report.Burst, burstTotals(copies)},
	} {
		actual, b, err := readSummary(m.month, cookie)
		if err != nil {
			return err
		}
		if actual != m.expected {
			return fmt.Errorf("%s report mismatch: %+v", m.month, actual)
		}
		*m.dest = actual
		report.Digests["http/summary/"+m.month] = hashBytes(b)
	}
	for _, route := range []string{"trips", "charges", "parking", "timeline", "export/all.json"} {
		b, err := request("/api/private/"+route, cookie, 200)
		if err != nil {
			return err
		}
		if !json.Valid(b) {
			return fmt.Errorf("invalid JSON on %s", route)
		}
		report.Digests["http/"+route] = hashBytes(b)
		if route == "export/all.json" {
			var reply struct{ Records []json.RawMessage }
			if err = json.Unmarshal(b, &reply); err != nil {
				return err
			}
			report.ExportedRecords = len(reply.Records)
		}
	}
	if report.ExportedRecords != 1254 {
		return fmt.Errorf("unexpected export count %d", report.ExportedRecords)
	}
	if err := report.checkDatabase(os.Getenv("PRIVATE_DB_PATH")); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(report)
}

// Read only a pre-existing database. Explicit projections and stable row order
// compare business content across backup/restore, independently of page layout.
func (s *snapshotReport) checkDatabase(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("PRIVATE_DB_PATH must be absolute")
	}
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=busy_timeout(10000)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var check string
	if err := tx.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return errors.New("database failed quick_check")
	}
	var grants int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM owner WHERE refresh IS NOT NULL OR authorization!='unconfigured'").Scan(&grants); err != nil {
		return err
	}
	if grants != 0 {
		return errors.New("unexpected identity grant in synthetic database")
	}
	// The JSON encoder frames values and rows without ambiguous separators. Raw
	// blobs are encoded as Base64 solely for hashing and never printed.
	for _, part := range []struct {
		name, query string
		count       *int
		expected    int
	}{
		{"raw", "SELECT id,activity_id,event_at,received_at,payload FROM telemetry_events ORDER BY id", &s.RawEvents, 5020},
		{"activities", "SELECT id,kind,first_at,timeline,detail,payment_edited FROM telemetry_activities ORDER BY id", &s.Activities, 1880},
		{"records", "SELECT id,kind,place,start_ms,end_ms,distance_m,energy_wh,paid_fen FROM records ORDER BY id", nil, 1254},
	} {
		count, digest, err := hashQuery(ctx, tx, part.query)
		if err != nil {
			return err
		}
		if count != part.expected {
			return fmt.Errorf("unexpected %s row count %d", part.name, count)
		}
		if part.count != nil {
			*part.count = count
		}
		s.Digests["db/"+part.name] = digest
	}
	return tx.Commit()
}

func hashQuery(ctx context.Context, tx *sql.Tx, query string) (int, string, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return 0, "", err
	}
	defer rows.Close()
	fields, err := rows.Columns()
	if err != nil {
		return 0, "", err
	}
	values := make([]any, len(fields))
	targets := make([]any, len(fields))
	for i := range values {
		targets[i] = &values[i]
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	count := 0
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return 0, "", err
		}
		if err := enc.Encode(values); err != nil {
			return 0, "", err
		}
		count++
	}
	return count, hex.EncodeToString(h.Sum(nil)), rows.Err()
}
