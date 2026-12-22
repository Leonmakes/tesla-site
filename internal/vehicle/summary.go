package vehicle

import (
	"fmt"
	"time"
)

var reportingZone = time.FixedZone("UTC+08:00", 8*60*60)

const minCapacitySamples = 3

// ReportMonthKey applies the same local-start rule as Month.
func ReportMonthKey(start time.Time) string {
	return start.In(reportingZone).Format("2006-01")
}

type SessionCost struct {
	Kind string `json:"kind"`
	Fen  *int64 `json:"fen"`
}

// Cost rounds each session to fen and preserves an explicit zero receipt.
func (c Charge) Cost() SessionCost {
	if c.PaidFen != nil {
		return SessionCost{Kind: "paid", Fen: c.PaidFen}
	}
	if c.RateFenPerKWh == nil {
		return SessionCost{Kind: "unknown"}
	}
	rate := *c.RateFenPerKWh
	cost := (c.EnergyWh*rate + 500) / 1000
	return SessionCost{Kind: "estimated", Fen: &cost}
}

func (c Charge) capacitySample() bool {
	return c.EnergyWh > 0 && c.StartSOCPct >= 0 && c.EndSOCPct <= 100 && c.EndSOCPct-c.StartSOCPct >= 20
}

// MonthlySummary is the monthly data contract for both the overview and the report.
// Distance and energy are kept in metres and Wh, currency in integer fen.
type MonthlySummary struct {
	TripCount, ChargeCount        int
	DistanceM, DriveWh, ChargedWh int64
	WhPerKm                       *float64
	ClimateSharePct               *float64
	PaidFen, EstimatedFen         int64
	UnpricedCharges               int
	Capacity                      CapacityEstimate
	Gaps                          []TrackGap
}

// KnownCostFen is a subtotal if UnpricedCharges is nonzero.
func (m MonthlySummary) KnownCostFen() int64 {
	return m.PaidFen + m.EstimatedFen
}

type CapacityEstimate struct {
	Samples         int
	KWh             *float64
	IncludesACInput bool
}

func (c CapacityEstimate) Status() string {
	if c.KWh == nil {
		return "暂无数据"
	}
	return "可估算"
}

type TrackGap struct {
	TripID string
	Start  time.Time
	End    time.Time
}

// TrackGaps prefers observed outages when the receiver has link events.
// Segment boundaries remain the source for records without explicit outages.
func (t Trip) TrackGaps() ([]TrackGap, error) {
	var gaps []TrackGap
	var previousEnd time.Time
	for _, segment := range t.Segments {
		if len(segment) == 0 {
			return nil, fmt.Errorf("trip %s: empty track segment", t.ID)
		}
		if !previousEnd.IsZero() {
			start := segment[0].At
			if !start.After(previousEnd) {
				return nil, fmt.Errorf("trip %s: overlapping track segments", t.ID)
			}
			gaps = append(gaps, TrackGap{TripID: t.ID, Start: previousEnd, End: start})
		}
		previousEnd = segment[len(segment)-1].At
	}
	if len(t.ObservedGaps) > 0 {
		for i, g := range t.ObservedGaps {
			if g.TripID != t.ID || !g.End.After(g.Start) || g.Start.Before(t.Start) || g.End.After(t.End) || (i > 0 && g.Start.Before(t.ObservedGaps[i-1].End)) {
				return nil, fmt.Errorf("trip %s: invalid observed gap", t.ID)
			}
		}
		return t.ObservedGaps, nil
	}
	return gaps, nil
}

// Month assigns an entire trip or charge to the UTC+08 month in which it began.
func (r Records) Month(year int, month time.Month) (MonthlySummary, error) {
	if year < 1 || year > 9999 || month < time.January || month > time.December {
		return MonthlySummary{}, fmt.Errorf("invalid report month: %d-%02d", year, month)
	}
	start := time.Date(year, month, 1, 0, 0, 0, 0, reportingZone)
	return r.summaryBetween(start, start.AddDate(0, 1, 0))
}

// Day uses the same start-time attribution and integer ledger as Month.
func (r Records) Day(year int, month time.Month, day int) (MonthlySummary, error) {
	start := time.Date(year, month, day, 0, 0, 0, 0, reportingZone)
	if year < 1 || year > 9999 || start.Year() != year || start.Month() != month || start.Day() != day {
		return MonthlySummary{}, fmt.Errorf("invalid report day")
	}
	return r.summaryBetween(start, start.AddDate(0, 0, 1))
}

func (r Records) summaryBetween(start, end time.Time) (MonthlySummary, error) {
	inPeriod := func(t time.Time) bool { return !t.Before(start) && t.Before(end) }

	var result MonthlySummary
	var climateWh, comparisonWh int64
	climateComplete := true
	for _, trip := range r.Trips {
		if !inPeriod(trip.Start) {
			continue
		}
		result.TripCount++
		result.DistanceM += trip.DistanceM
		result.DriveWh += trip.DriveWh
		if trip.DistanceM >= 10_000 {
			comparisonWh += trip.DriveWh
			if trip.CabinClimateWh == nil || trip.PackHeatingWh == nil {
				climateComplete = false
			} else {
				climateWh += *trip.CabinClimateWh + *trip.PackHeatingWh
			}
		}
		gaps, err := trip.TrackGaps()
		if err != nil {
			return MonthlySummary{}, err
		}
		result.Gaps = append(result.Gaps, gaps...)
	}
	if climateComplete && comparisonWh > 0 {
		share := 100 * float64(climateWh) / float64(comparisonWh)
		result.ClimateSharePct = &share
	}
	if result.DistanceM > 0 {
		average := float64(result.DriveWh) * 1000 / float64(result.DistanceM)
		result.WhPerKm = &average
	}

	var sampleWh int64
	var sampleSOC int
	for _, charge := range r.Charges {
		if !inPeriod(charge.Start) {
			continue
		}
		result.ChargeCount++
		result.ChargedWh += charge.EnergyWh
		cost := charge.Cost()
		switch cost.Kind {
		case "paid":
			result.PaidFen += *cost.Fen
		case "estimated":
			result.EstimatedFen += *cost.Fen
		default:
			result.UnpricedCharges++
		}

		gain := charge.EndSOCPct - charge.StartSOCPct
		if !charge.capacitySample() {
			continue
		}
		result.Capacity.Samples++
		result.Capacity.IncludesACInput = result.Capacity.IncludesACInput || charge.Measurement == "ac_input"
		sampleWh += charge.EnergyWh
		sampleSOC += gain
	}
	if result.Capacity.Samples >= minCapacitySamples {
		// kWh / SOC fraction = (Wh / 1000) / (percentage points / 100).
		kWh := float64(sampleWh) / (10 * float64(sampleSOC))
		result.Capacity.KWh = &kWh
	}
	return result, nil
}
