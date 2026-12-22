package vehicle

import (
	"testing"
	"time"
)

func TestRangeTrendFiltersAndSmoothsByTime(t *testing.T) {
	day := time.Date(2026, time.November, 1, 8, 0, 0, 0, reportingZone)
	sample := func(days, start int, rated float64) Charge {
		return Charge{End: day.AddDate(0, 0, days), EnergyWh: 10000, StartSOCPct: start, EndSOCPct: 50, RatedRangeKM: rated}
	}
	records := Records{Charges: []Charge{sample(31, 25, 170), sample(0, 25, 190), sample(8, 35, 160), sample(12, 30, 185)}}
	got := records.RangeTrend()
	if len(got) != 3 || got[0].FullKM != 380 || got[1].FullKM != 370 || got[1].Mean30KM != 375 ||
		got[2].FullKM != 340 || got[2].Mean30KM != 355 {
		t.Fatalf("end-of-charge estimates and trailing means: %+v", got)
	}
}
