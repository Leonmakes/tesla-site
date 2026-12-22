package telemetryfixtures_test

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/telemetry"
	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

func batch(t *testing.T, name string) []telemetry.Event {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var events []telemetry.Event
	if err := json.Unmarshal(b, &events); err != nil {
		t.Fatal(err)
	}
	return events
}

type totals struct {
	trips, charges                                    int
	meters, driveWh, chargedWh, paidFen, estimatedFen int64
}

func checkTotals(t *testing.T, label string, summary vehicle.MonthlySummary, err error, want totals) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	got := totals{summary.TripCount, summary.ChargeCount, summary.DistanceM, summary.DriveWh, summary.ChargedWh, summary.PaidFen, summary.EstimatedFen}
	if got != want || summary.UnpricedCharges != 0 {
		t.Fatalf("%s: got %+v (%d unpriced), want %+v", label, got, summary.UnpricedCharges, want)
	}
	if got.meters > 0 {
		whPerKm := float64(want.driveWh) * 1000 / float64(want.meters)
		if summary.WhPerKm == nil || *summary.WhPerKm != whPerKm {
			t.Errorf("%s: unexpected weighted consumption", label)
		}
	} else if summary.WhPerKm != nil {
		t.Errorf("%s: empty distance should give no average", label)
	}
}

func checkReports(t *testing.T, r vehicle.Records, late bool) {
	t.Helper()
	morning := totals{trips: 1, meters: 6000, driveWh: 900, charges: 1, chargedWh: 9000, estimatedFen: 585}
	midnight := totals{trips: 1, meters: 5000, driveWh: 750}
	december := totals{trips: 2, meters: 11000, driveWh: 1650, charges: 1, chargedWh: 9000, estimatedFen: 585}
	if late {
		morning.chargedWh, morning.estimatedFen = 10000, 650
		midnight.meters, midnight.driveWh = 9000, 1400
		december.meters, december.driveWh, december.chargedWh, december.estimatedFen = 15000, 2300, 10000, 650
	}
	jan := totals{charges: 1, chargedWh: 12000, paidFen: 450}
	s, err := r.Day(2026, time.December, 30)
	checkTotals(t, "Dec 30", s, err, morning)
	// The 23:40 Dec 31 to 03:30 Jan 1 trip belongs entirely to Dec 31,
	// including the increment measured at 01:00 and received hours later.
	s, err = r.Day(2026, time.December, 31)
	checkTotals(t, "Dec 31 (cross-midnight trip)", s, err, midnight)
	s, err = r.Day(2027, time.January, 1)
	checkTotals(t, "Jan 1", s, err, jan)
	s, err = r.Month(2026, time.December)
	checkTotals(t, "December", s, err, december)
	s, err = r.Month(2027, time.January)
	checkTotals(t, "January", s, err, jan)
	if len(r.Parking) != 1 || r.Parking[0].Place != "纸桥台" {
		t.Fatalf("parking: %+v", r.Parking)
	}
	loss := r.ParkingLossByDay()["2026-12-30"]
	if loss == nil || *loss != 1 {
		t.Fatal("expected measured loss of one SOC point at 纸桥台")
	}
}

func checkOutage(t *testing.T, r vehicle.Records, late bool) {
	t.Helper()
	start := time.Date(2026, 12, 31, 15, 50, 0, 0, time.UTC)
	end := time.Date(2026, 12, 31, 19, 10, 0, 0, time.UTC)
	var found bool
	states := map[string]bool{}
	for _, span := range r.Timeline {
		states[span.State] = true
		if span.Start.Equal(start) && span.End.Equal(end) && span.State == "unknown" {
			found = true
		}
		if span.Start.Before(end) && span.End.After(start) && span.State != "unknown" {
			t.Fatalf("outage mislabeled as %q", span.State)
		}
	}
	if !found {
		t.Fatal("missing the 3h20m unknown interval")
	}
	for _, state := range []string{"driving", "charging", "parked", "unknown"} {
		if !states[state] {
			t.Errorf("timeline missing %q", state)
		}
	}
	for _, trip := range r.Trips {
		if trip.ID != "paper-midnight" {
			continue
		}
		gaps, err := trip.TrackGaps()
		if err != nil || len(trip.Segments) != 2 || len(gaps) != 1 || !gaps[0].Start.Equal(start) || !gaps[0].End.Equal(end) {
			t.Fatalf("track gap %v; err %v", gaps, err)
		}
		var sawLatePoint bool
		eventTime := start.Add(-2 * time.Minute)
		reception := time.Date(2026, 12, 31, 22, 1, 2, 0, time.UTC)
		for i, seg := range trip.Segments {
			for _, p := range seg {
				if p.At.Equal(eventTime) {
					sawLatePoint = true
					if p.X != 545 || p.Y != 440 || !p.ReceivedAt.Equal(reception) {
						t.Fatal("buffered grid point lost its position or independent reception time")
					}
				}
				if (i == 0 && p.At.After(start)) || (i == 1 && p.At.Before(end)) {
					t.Fatalf("point %v bridges the recorded outage", p.At)
				}
			}
		}
		if sawLatePoint != late {
			t.Fatalf("buffered point present=%v, want %v", sawLatePoint, late)
		}
		return
	}
	t.Fatal("missing cross-midnight trip")
}

func TestSQLiteReplayAndLateCorrections(t *testing.T) {
	ctx := t.Context()
	binding := store.Binding{Issuer: "https://offline.example.com", Subject: "fixture-driver", Vehicle: "demo-paper-car"}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "paper.sqlite")
	open := func() *store.Store {
		t.Helper()
		s, err := store.Open(path, key, binding)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	ingest := func(events []telemetry.Event) {
		t.Helper()
		if err := s.Ingest(ctx, events); err != nil {
			t.Fatal(err)
		}
	}
	check := func(late bool) {
		t.Helper()
		r, err := s.Telemetry(ctx)
		if err != nil {
			t.Fatal(err)
		}
		checkReports(t, r, late)
		checkOutage(t, r, late)
	}
	initial := batch(t, "01-day.json")
	crossMonth := batch(t, "02-midnight.json")
	backfill := batch(t, "03-backfill.json")
	ingest(initial)
	ingest(crossMonth)
	check(false)
	ingest(initial)
	ingest(crossMonth)
	check(false)
	ingest(backfill)
	check(true)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	check(true)
	ingest(initial)
	ingest(crossMonth)
	ingest(backfill)
	check(true)
}
