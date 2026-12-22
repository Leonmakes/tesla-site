package store

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSettingsAndPayment(t *testing.T) {
	s, path, key := newDB(t)
	ctx := t.Context()
	opts, err := s.Settings(ctx)
	if err != nil || len(opts.Rules) != 7 || opts.HomeFenPerKWh != nil || opts.PublicFenPerKWh != nil {
		t.Fatalf("initial settings %+v %v", opts, err)
	}
	home, public, negative := int64(55), int64(128), int64(-1)
	draft := Settings{HomeFenPerKWh: &home, PublicFenPerKWh: &public, QuietStart: "22:30", QuietEnd: "06:50",
		Rules: map[string]bool{"charge_complete": true, "tire_pressure": true}}
	if err := s.SaveSettings(ctx, draft); err != nil {
		t.Fatal(err)
	}
	s2 := openDB(t, path, key)
	opts, err = s2.Settings(ctx)
	if err != nil || opts.HomeFenPerKWh == nil || *opts.HomeFenPerKWh != home || opts.PublicFenPerKWh == nil || *opts.PublicFenPerKWh != public || opts.QuietStart != "22:30" || opts.QuietEnd != "06:50" || !opts.Rules["charge_complete"] || !opts.Rules["tire_pressure"] {
		t.Fatalf("saved settings %+v %v", opts, err)
	}
	invalid := draft
	invalid.HomeFenPerKWh = &negative
	if err := s.SaveSettings(ctx, invalid); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted negative pricing")
	}
	invalid = draft
	invalid.QuietStart = "44:88"
	if err := s.SaveSettings(ctx, invalid); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted malformed quiet time")
	}
	invalid = draft
	invalid.Rules = map[string]bool{"unsupported": true}
	if err := s.SaveSettings(ctx, invalid); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted unknown rule")
	}
	current, err := s.Settings(ctx)
	if err != nil || !reflect.DeepEqual(current, opts) {
		t.Fatal("invalid fields changed settings", err)
	}
	opts.HomeFenPerKWh = nil
	opts.Rules["charge_complete"] = false
	if err := s.SaveSettings(ctx, opts); err != nil {
		t.Fatal(err)
	}
	updated, err := s.Settings(ctx)
	if err != nil || !reflect.DeepEqual(updated, opts) {
		t.Fatalf("clear price and disable rule: %+v %v", updated, err)
	}

	now := time.Now().UTC()
	for _, kind := range []string{"charge", "trip"} {
		if err := s.AddRecord(ctx, Record{ID: kind, Kind: kind, Place: "test-place", Start: now, End: now}); err != nil {
			t.Fatal(err)
		}
	}
	zero := int64(0)
	for _, id := range []string{"missing", "trip"} {
		if err := s.SetPayment(ctx, id, &zero); !errors.Is(err, ErrNotFound) {
			t.Fatal("created payment for a nonexistent charge")
		}
	}
	if err := s.SetPayment(ctx, "charge", &negative); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted negative payment")
	}
	for _, amount := range []*int64{&public, &zero, nil} {
		if err := s2.SetPayment(ctx, "charge", amount); err != nil {
			t.Fatal(err)
		}
		got, err := s.History(ctx)
		if err != nil || len(got) != 2 || got[0].Kind != "charge" || !reflect.DeepEqual(got[0].PaidFen, amount) {
			t.Fatalf("payment readback %+v %v", got, err)
		}
	}
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestExportsProjectOnlyBusinessFields(t *testing.T) {
	s, _, _ := newDB(t)
	ctx := t.Context()
	now := time.Now().UTC()
	place := "=private-" + marker(t)
	session, refresh := marker(t), marker(t)
	if err := s.Login(ctx, session, refresh, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"trip", "charge"} {
		if err := s.AddRecord(ctx, Record{ID: kind, Kind: kind, Start: now, End: now, Place: place}); err != nil {
			t.Fatal(err)
		}
	}
	for _, format := range []string{"json", "trips.csv", "charges.csv"} {
		var output bytes.Buffer
		if err := s.Export(ctx, &output, format); err != nil {
			t.Fatal(err)
		}
		result := output.String()
		for _, private := range []string{session, refresh, owner.Subject, owner.Vehicle, "key_check", "authorization", "refresh_at", "digest"} {
			if strings.Contains(result, private) {
				t.Fatalf("%s leaked credential or identity", format)
			}
		}
		if format == "json" {
			var data struct {
				Records []Record `json:"records"`
			}
			if err := json.Unmarshal(output.Bytes(), &data); err != nil || len(data.Records) != 2 || data.Records[0].Place != place {
				t.Fatalf("exported JSON missing business data: %v", err)
			}
		} else {
			rows, err := csv.NewReader(&output).ReadAll()
			wantKind := strings.TrimSuffix(format, "s.csv")
			if err != nil || len(rows) != 2 || rows[1][0] != wantKind || rows[1][1] != "'"+place {
				t.Fatalf("CSV business rows: %v, error %v", rows, err)
			}
		}
		if err := s.Export(ctx, failedWriter{}, format); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("%s did not propagate disconnected writer: %v", format, err)
		}
	}
	if err := s.Export(ctx, io.Discard, "database"); !errors.Is(err, ErrInvalid) {
		t.Fatal("unsupported format accepted")
	}
}
