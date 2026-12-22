package vehicle

import (
	"sort"
	"time"
)

type RangeSample struct {
	At       time.Time `json:"at"`
	FullKM   float64   `json:"full_km"`
	Mean30KM float64   `json:"average_30d_km"`
}

// RangeTrend estimates full rated range at the end of qualifying charges.
// The moving mean only includes samples in the trailing 30 days, not future ones.
func (r Records) RangeTrend() []RangeSample {
	points := make([]RangeSample, 0, len(r.Charges))
	for _, c := range r.Charges {
		if !c.capacitySample() || c.RatedRangeKM <= 0 {
			continue
		}
		points = append(points, RangeSample{At: c.End, FullKM: c.RatedRangeKM * 100 / float64(c.EndSOCPct)})
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].At.Before(points[j].At) })
	first := 0
	var sum float64
	for i, p := range points {
		cutoff := p.At.AddDate(0, 0, -30)
		for !points[first].At.After(cutoff) {
			sum -= points[first].FullKM
			first++
		}
		sum += p.FullKM
		points[i].Mean30KM = sum / float64(i-first+1)
	}
	return points
}
