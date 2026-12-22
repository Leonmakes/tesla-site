package demo

import (
	"bytes"
	"encoding/json"
	"math"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// Pin the published reconciliation to the actual embedded file.
func TestDecemberLedger(t *testing.T) {
	records, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	month, err := records.Month(2026, time.December)
	if err != nil {
		t.Fatal(err)
	}
	if month.TripCount != 4 || month.DistanceM != 280_000 || month.DriveWh != 45_000 ||
		month.WhPerKm == nil || math.Abs(*month.WhPerKm-45000.0/280) > 1e-9 {
		t.Fatalf("December driving: %+v", month)
	}
	if month.ChargeCount != 4 || month.ChargedWh != 54_000 || month.PaidFen != 2500 ||
		month.EstimatedFen != 1860 || month.KnownCostFen() != 4360 || month.UnpricedCharges != 0 {
		t.Fatalf("December charging: %+v", month)
	}
	if month.Capacity.Samples != 3 || month.Capacity.KWh == nil || *month.Capacity.KWh != 61.25 ||
		!month.Capacity.IncludesACInput {
		t.Fatalf("December capacity: %+v", month.Capacity)
	}
	if len(month.Gaps) != 1 || month.Gaps[0].TripID != "T03" ||
		month.Gaps[0].End.Sub(month.Gaps[0].Start) != 6*time.Minute {
		t.Fatalf("December gaps: %+v", month.Gaps)
	}
}

func TestDemoSchemaAndCoverage(t *testing.T) {
	// An unexpected field, including an identifier or geographic coordinate,
	// must be deliberately reviewed before becoming part of the public fixture.
	var records vehicle.Records
	decoder := json.NewDecoder(bytes.NewReader(source))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&records); err != nil {
		t.Fatal(err)
	}
	if records.Vehicle.ID == "" || len(records.Alerts) == 0 {
		t.Fatal("missing demo vehicle or alert previews")
	}
	for _, alert := range records.Alerts {
		address, err := mail.ParseAddress(alert.Recipient)
		if err != nil || !strings.HasSuffix(address.Address, "@example.com") {
			t.Errorf("alert %s must use an example.com address", alert.ID)
		}
	}

	day := time.Date(2026, 12, 3, 0, 0, 0, 0, time.FixedZone("UTC+08", 8*60*60))
	next := day.AddDate(0, 0, 1)
	var parkedAllDay bool
	for _, stay := range records.Parking {
		if !stay.Start.After(day) && !stay.End.Before(next) && stay.EndSOCPct < stay.StartSOCPct {
			parkedAllDay = true
		}
	}
	if !parkedAllDay {
		t.Error("missing a parking drain record covering December 3")
	}
	for _, trip := range records.Trips {
		if trip.Start.Before(next) && trip.End.After(day) {
			t.Errorf("trip %s overlaps the parked day", trip.ID)
		}
		if len(trip.Segments) == 0 {
			t.Errorf("trip %s has no track", trip.ID)
		}
		var previous time.Time
		for _, segment := range trip.Segments {
			for _, point := range segment {
				if !point.At.After(previous) || point.ReceivedAt.Before(point.At) ||
					point.At.Before(trip.Start) || point.At.After(trip.End) {
					t.Errorf("trip %s: inconsistent point at %v", trip.ID, point.At)
				}
				previous = point.At
			}
		}
	}
}
