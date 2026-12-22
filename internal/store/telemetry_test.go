package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/telemetry"
)

func TestEventIdentityReceiptAndAtomicBatch(t *testing.T) {
	s, _, _ := newDB(t)
	at := time.Date(2026, 12, 1, 0, 0, 0, 123456789, time.FixedZone("UTC+8", 8*3600))
	e := telemetry.Event{ID: "sample", VehicleID: owner.Vehicle, ActivityID: "evening", Kind: "trip", Stage: "sample", At: at, ReceivedAt: at.Add(time.Minute), DistanceM: 321}
	if err := s.Ingest(t.Context(), []telemetry.Event{e}); err != nil {
		t.Fatal(err)
	}
	replay := e
	replay.At = e.At.UTC()
	replay.ReceivedAt = e.ReceivedAt.Add(time.Hour)
	if err := s.Ingest(t.Context(), []telemetry.Event{replay, e}); err != nil {
		t.Fatal(err)
	}
	var storedAt, received string
	var raw []byte
	if err := s.db.QueryRow("SELECT event_at,received_at,payload FROM telemetry_events WHERE id=?", e.ID).Scan(&storedAt, &received, &raw); err != nil {
		t.Fatal(err)
	}
	var first telemetry.Event
	if err := json.Unmarshal(raw, &first); err != nil {
		t.Fatal(err)
	}
	if storedAt != at.UTC().Format(eventTimeLayout) || received != e.ReceivedAt.UTC().Format(eventTimeLayout) || !first.At.Equal(at) || !first.ReceivedAt.Equal(e.ReceivedAt) {
		t.Fatal("retransmission changed the first accepted envelope")
	}

	newEvent := e
	newEvent.ID = "should-roll-back"
	conflict := e
	conflict.DistanceM++
	wrong := e
	wrong.VehicleID = "other"
	for _, tc := range []struct {
		event telemetry.Event
		want  error
	}{{conflict, ErrInvalid}, {wrong, ErrBinding}} {
		if err := s.Ingest(t.Context(), []telemetry.Event{newEvent, tc.event}); !errors.Is(err, tc.want) {
			t.Fatalf("invalid batch error %v", err)
		}
		var count int
		if err := s.db.QueryRow("SELECT count(*) FROM telemetry_events").Scan(&count); err != nil || count != 1 {
			t.Fatalf("partial batch persisted: %d, %v", count, err)
		}
	}
}

func TestConcurrentReplayAndOwnerPayment(t *testing.T) {
	s, path, key := newDB(t)
	other := openDB(t, path, key)
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	makeEvent := func(id, stage string, offset time.Duration) telemetry.Event {
		return telemetry.Event{ID: id, VehicleID: owner.Vehicle, ActivityID: "charge-1", Kind: "charge", Stage: stage, At: at.Add(offset), ReceivedAt: at.Add(24 * time.Hour)}
	}
	start := makeEvent("begin", "start", 0)
	end := makeEvent("finish", "end", time.Hour)
	from, to := 40, 70
	initial, zero, rate := int64(280), int64(0), int64(70)
	start.SOC, start.Measurement, start.RateFenPerKWh = &from, "ac_input", &rate
	end.SOC, end.PaidFen, end.EnergyWh = &to, &initial, 1000
	// Receive the terminal reading first. History is published only when a
	// matching start completes the activity.
	if err := s.Ingest(t.Context(), []telemetry.Event{end}); err != nil {
		t.Fatal(err)
	}
	history, err := s.History(t.Context())
	if err != nil || len(history) != 0 {
		t.Fatalf("premature closed history: %+v, %v", history, err)
	}
	batch := []telemetry.Event{end, start}
	result := make(chan error, 2)
	for _, db := range []*Store{s, other} {
		go func() { result <- db.Ingest(t.Context(), batch) }()
	}
	for range 2 {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	initialProjection, err := s.Telemetry(t.Context())
	if err != nil || len(initialProjection.Charges) != 1 || initialProjection.Charges[0].PaidFen == nil || *initialProjection.Charges[0].PaidFen != initial {
		t.Fatalf("concurrent replay failed: %+v, %v", initialProjection.Charges, err)
	}

	// An owner's zero and later clearing it both survive materialization from
	// late packets. Charges, A3 history and exports observe the same edit.
	energy := end.EnergyWh
	for i, payment := range []*int64{&zero, nil} {
		if err := other.SetPayment(t.Context(), start.ActivityID, payment); err != nil {
			t.Fatal(err)
		}
		sample := makeEvent([]string{"sample-a", "sample-b"}[i], "sample", time.Duration(i+1)*time.Minute)
		sample.EnergyWh = 300
		energy += sample.EnergyWh
		if err := s.Ingest(t.Context(), []telemetry.Event{sample}); err != nil {
			t.Fatal(err)
		}
		got, err := other.Telemetry(t.Context())
		if err != nil || len(got.Charges) != 1 {
			t.Fatalf("charges: %v %v", got.Charges, err)
		}
		ch := got.Charges[0]
		if ch.EnergyWh != energy || (payment == nil) != (ch.PaidFen == nil) || payment != nil && *payment != *ch.PaidFen {
			t.Fatal("charge lost energy or payment edit")
		}
		h, err := other.History(t.Context())
		if err != nil || len(h) != 1 || h[0].EnergyWh != energy || (h[0].PaidFen == nil) != (payment == nil) {
			t.Fatalf("legacy history disagrees: %+v, %v", h, err)
		}
		var csv bytes.Buffer
		if err := s.Export(t.Context(), &csv, "charges.csv"); err != nil {
			t.Fatal(err)
		}
		suffix := []string{",1300,0\n", ",1600,\n"}[i]
		if !strings.HasSuffix(csv.String(), suffix) {
			t.Fatalf("export missing corrected energy/payment: %s", csv.String())
		}
	}
}

func TestIngestPreservesPreexistingHistory(t *testing.T) {
	s, _, _ := newDB(t)
	at := time.Now().UTC()
	r := Record{ID: "old", Kind: "trip", Start: at, End: at.Add(time.Hour), Place: "旧记录", DistanceM: 99}
	if err := s.AddRecord(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	a := telemetry.Event{ID: "start", VehicleID: owner.Vehicle, ActivityID: r.ID, Kind: r.Kind, Stage: "start", At: at, ReceivedAt: at}
	b := a
	b.ID, b.Stage, b.At, b.ReceivedAt = "end", "end", r.End, r.End
	if err := s.Ingest(t.Context(), []telemetry.Event{a, b}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("accepted ID collision: %v", err)
	}
	h, err := s.History(t.Context())
	if err != nil || len(h) != 1 || h[0].Place != r.Place || h[0].DistanceM != r.DistanceM {
		t.Fatalf("old history changed: %+v %v", h, err)
	}
}

func TestReportLoadsOnlyItsPeriodAndIncludesLegacyLedger(t *testing.T) {
	s, _, _ := newDB(t)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	end := start.AddDate(0, 1, 0)
	for _, r := range []Record{
		{ID: "legacy-trip", Kind: "trip", Place: "纸桥台", Start: start, End: start.Add(time.Hour), DistanceM: 1200, EnergyWh: 200},
		{ID: "legacy-charge", Kind: "charge", Start: end.Add(-time.Hour), End: end.Add(time.Hour), EnergyWh: 350},
		{ID: "prior", Kind: "trip", Start: start.Add(-time.Hour), End: start.Add(time.Hour), DistanceM: 100},
	} {
		if err := s.AddRecord(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	events := func(prefix string, at time.Time) []telemetry.Event {
		a := telemetry.Event{ID: prefix + "-a", VehicleID: owner.Vehicle, ActivityID: prefix, Kind: "trip", Stage: "start", At: at, ReceivedAt: at}
		b := a
		b.ID, b.Stage = prefix+"-b", "end"
		b.At, b.ReceivedAt = at.Add(time.Hour), at.Add(time.Hour)
		b.DistanceM, b.EnergyWh = 3600, 700
		return []telemetry.Event{a, b}
	}
	if err := s.Ingest(t.Context(), append(events("inside", start.AddDate(0, 0, 7)), events("outside", end)...)); err != nil {
		t.Fatal(err)
	}
	// If an unbounded scan tries to decode the next period, this fails.
	if _, err := s.db.Exec("UPDATE telemetry_activities SET detail=? WHERE id='outside'", []byte("{bad JSON")); err != nil {
		t.Fatal(err)
	}
	report, err := s.ReportRecords(t.Context(), start, end)
	if err != nil {
		t.Fatal(err)
	}
	m, err := report.Month(2026, time.December)
	if err != nil || m.TripCount != 2 || m.DistanceM != 4800 || m.DriveWh != 900 || m.ChargeCount != 1 || m.ChargedWh != 350 || m.UnpricedCharges != 1 || m.Capacity.Samples != 0 {
		t.Fatalf("unexpected report %+v %v", m, err)
	}
	if _, err := s.ReportRecords(t.Context(), start, start); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted empty period")
	}
}

func TestOwnerPageSnapshotDuringBackfill(t *testing.T) {
	s, path, key := newDB(t)
	writer := openDB(t, path, key)
	ctx := t.Context()
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	first := telemetry.Event{ID: "start", VehicleID: owner.Vehicle, ActivityID: "snapshot", Kind: "trip", Stage: "start", At: at, ReceivedAt: at}
	end := first
	end.ID, end.Stage, end.At = "end", "end", at.Add(time.Hour)
	end.ReceivedAt = end.At
	if err := s.Ingest(ctx, []telemetry.Event{first, end}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		for i := 1; i <= 16; i++ {
			v := first
			v.ID, v.Stage, v.At, v.ReceivedAt, v.DistanceM = strconv.Itoa(i), "sample", at.Add(time.Duration(i)*time.Minute), end.At, 100
			if err := writer.Ingest(ctx, []telemetry.Event{v}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	finished := false
	for !finished {
		page, err := s.OwnerRecords(ctx, at, end.At)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.History) != 1 || len(page.Telemetry.Trips) != 1 || len(page.Report.Trips) != 1 {
			t.Fatal("missing record during backfill")
		}
		d := page.History[0].DistanceM
		if d != page.Telemetry.Trips[0].DistanceM || d != page.Report.Trips[0].DistanceM {
			t.Fatal("page read multiple snapshots")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			finished = true
		default:
		}
	}
}
