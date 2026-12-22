package vehicle

import (
	"math"
	"testing"
	"time"
)

func ruleTrip(id string, start time.Time, meters, wh int64) Trip {
	end := start.Add(30 * time.Minute)
	return Trip{
		ID: id, Start: start, End: end, DistanceM: meters, DriveWh: wh,
		Segments: [][]TrackPoint{{
			{At: start, ReceivedAt: start, X: 100, Y: 100, SOCPct: 80},
			{At: end, ReceivedAt: end, X: 200, Y: 200, SOCPct: 75},
		}},
	}
}

func ruleCharge(id string, start time.Time, wh int64, gain int) Charge {
	return Charge{
		ID: id, Start: start, End: start.Add(time.Hour),
		Kind: "public", Measurement: "battery_input",
		EnergyWh: wh, StartSOCPct: 20, EndSOCPct: 20 + gain,
	}
}

func decemberForRules(t *testing.T, data Records) MonthlySummary {
	t.Helper()
	summary, err := data.Month(2026, time.December)
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func TestMonthUsesDistanceWeightedConsumption(t *testing.T) {
	start := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	data := Records{Trips: []Trip{
		ruleTrip("short", start, 10_000, 2_000),
		ruleTrip("long", start.Add(time.Hour), 30_000, 3_000),
	}}
	result := decemberForRules(t, data)
	if result.TripCount != 2 || result.DistanceM != 40_000 || result.DriveWh != 5_000 {
		t.Fatalf("trip count/meters/Wh = %d/%d/%d", result.TripCount, result.DistanceM, result.DriveWh)
	}
	if result.WhPerKm == nil || *result.WhPerKm != 125 {
		t.Fatalf("want 5000 Wh / 40 km = 125 Wh/km, got %+v", result)
	}

	empty := decemberForRules(t, Records{})
	if empty.WhPerKm != nil || empty.ChargeCount != 0 || empty.KnownCostFen() != 0 {
		t.Fatalf("empty month should have no consumption rate or charges: %+v", empty)
	}
}

func TestMonthAssignsEntireSessionByLocalStart(t *testing.T) {
	// 16:00 UTC is midnight on the following calendar day at UTC+08.
	begin := time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
	starts := []time.Time{begin.Add(-time.Minute), begin, end.Add(-time.Minute), end}
	ids := []string{"nov-end", "dec-start", "dec-end", "jan-start"}
	data := Records{}
	for i, start := range starts {
		value := int64(1000 << i)
		data.Trips = append(data.Trips, ruleTrip(ids[i], start, value, value/10))
		data.Charges = append(data.Charges, ruleCharge("charge-"+ids[i], start, value, 5))
	}
	for _, tc := range []struct {
		year  int
		month time.Month
		count int
		total int64
	}{
		{2026, time.November, 1, 1000},
		{2026, time.December, 2, 6000},
		{2027, time.January, 1, 8000},
	} {
		result, err := data.Month(tc.year, tc.month)
		if err != nil {
			t.Fatal(err)
		}
		if result.TripCount != tc.count || result.ChargeCount != tc.count ||
			result.DistanceM != tc.total || result.ChargedWh != tc.total {
			t.Errorf("%d-%02d: trips=%d charges=%d distance=%d energy=%d; want %d/%d/%d/%d",
				tc.year, tc.month, result.TripCount, result.ChargeCount, result.DistanceM,
				result.ChargedWh, tc.count, tc.count, tc.total, tc.total)
		}
	}
}

func TestMonthPricesEachChargeOnce(t *testing.T) {
	start := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	rate, paid, zero := int64(1), int64(99), int64(0)
	var charges []Charge
	for i, id := range []string{"receipt", "free", "half-a", "half-b", "unknown"} {
		charge := ruleCharge(id, start.Add(time.Duration(i)*time.Hour), 500, 2)
		charge.RateFenPerKWh = &rate
		charges = append(charges, charge)
	}
	charges[0].PaidFen = &paid
	charges[1].PaidFen = &zero
	charges[4].RateFenPerKWh = nil

	result := decemberForRules(t, Records{Charges: charges})
	if result.ChargeCount != 5 || result.ChargedWh != 2500 || result.UnpricedCharges != 1 {
		t.Fatalf("charges/count, Wh, unpriced = %d, %d, %d", result.ChargeCount, result.ChargedWh, result.UnpricedCharges)
	}
	// Two separate half-fen estimates round up to one fen each.
	if result.PaidFen != 99 || result.EstimatedFen != 2 || result.KnownCostFen() != 101 {
		t.Fatalf("paid/estimated/known total in fen = %d/%d/%d", result.PaidFen, result.EstimatedFen, result.KnownCostFen())
	}
}

func TestCapacityUsesEligibleSOCGainsAndReportsACInput(t *testing.T) {
	start := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	charges := []Charge{
		ruleCharge("twenty", start, 12_000, 20),
		ruleCharge("forty", start.Add(time.Hour), 20_000, 40),
		ruleCharge("third", start.Add(2*time.Hour), 16_000, 20),
		ruleCharge("under", start.Add(3*time.Hour), 15_000, 19),
		ruleCharge("no-energy", start.Add(4*time.Hour), 0, 20),
	}
	charges[3].Measurement = "ac_input"

	capacity := decemberForRules(t, Records{Charges: charges}).Capacity
	if capacity.Samples != 3 || capacity.IncludesACInput || capacity.Status() != "可估算" {
		t.Fatalf("eligible battery-only samples = %+v", capacity)
	}
	if capacity.KWh == nil || math.Abs(*capacity.KWh-60) > 1e-9 {
		t.Fatal("expected 48 kWh / (20% + 40% + 20%) = 60 kWh")
	}
	charges[0].Measurement = "ac_input"
	if !decemberForRules(t, Records{Charges: charges}).Capacity.IncludesACInput {
		t.Error("estimate must flag eligible AC input energy")
	}

	charges[2].EndSOCPct = charges[2].StartSOCPct + 19
	insufficient := decemberForRules(t, Records{Charges: charges}).Capacity
	if insufficient.Samples != 2 || insufficient.KWh != nil || insufficient.Status() != "暂无数据" {
		t.Fatalf("expected two samples and unavailable estimate, got %+v", insufficient)
	}
}

func TestOnlyExplicitTrackBreaksCreateGaps(t *testing.T) {
	start := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	point := func(minutes int) TrackPoint {
		at := start.Add(time.Duration(minutes) * time.Minute)
		return TrackPoint{At: at, ReceivedAt: at.Add(time.Minute), X: 100 + minutes, Y: 200, SOCPct: 60}
	}
	trip := ruleTrip("two-segments", start, 12_000, 2_100)
	trip.Segments = [][]TrackPoint{
		{point(0), point(12)},
		{point(18), point(30)},
	}
	result := decemberForRules(t, Records{Trips: []Trip{trip}})
	if len(result.Gaps) != 1 {
		t.Fatalf("want one explicit gap despite long in-segment intervals, got %d", len(result.Gaps))
	}
	gap := result.Gaps[0]
	if gap.TripID != trip.ID || !gap.Start.Equal(point(12).At) || !gap.End.Equal(point(18).At) {
		t.Fatalf("gap must use the trip ID and bounding event times: %+v", gap)
	}
	if result.DistanceM != trip.DistanceM || result.DriveWh != trip.DriveWh {
		t.Fatal("a gap in the track must not discard the trip's measured totals")
	}
}

func TestMonthRejectsInvalidMonth(t *testing.T) {
	for _, month := range []time.Month{0, 13} {
		if _, err := (Records{}).Month(2026, month); err == nil {
			t.Errorf("accepted invalid month %d", month)
		}
	}
}
