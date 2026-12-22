package telemetry

import (
	"sort"
	"time"

	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

type boundary struct {
	at       time.Time
	state    string
	delta    int
	open     bool
	evidence bool
}

// MergeTimeline combines activity-local evidence into disjoint half-open
// intervals. Unobserved intervals and contradictory states are unknown.
// A zero end represents an outage with no known recovery; subsequent
// evidence of another activity can establish a known state again.
func MergeTimeline(parts []vehicle.StateInterval) []vehicle.StateInterval {
	edges := make([]boundary, 0, 2*len(parts))
	for _, p := range parts {
		start := boundary{at: p.Start, state: p.State, evidence: p.State != "unknown"}
		switch {
		case p.End.IsZero():
			start.open = true
		case p.Start.Before(p.End):
			start.delta = 1
			edges = append(edges, boundary{at: p.End, state: p.State, delta: -1})
		}
		edges = append(edges, start)
	}
	if len(edges) == 0 {
		return nil
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].at.Before(edges[j].at) })
	counts := map[string]int{}
	var result []vehicle.StateInterval
	open := false
	for i := 0; i < len(edges); {
		at := edges[i].at
		j := i
		evidence, outage := false, false
		pointState := ""
		for j < len(edges) && edges[j].at.Equal(at) {
			v := edges[j]
			counts[v.state] += v.delta
			evidence = evidence || v.evidence
			if v.evidence && v.delta == 0 {
				if pointState == "" {
					pointState = v.state
				} else if v.state != pointState {
					pointState = "unknown"
				}
			}
			outage = outage || v.open
			j++
		}
		if evidence {
			open = false
		}
		if outage {
			open = true
		}
		state := "unknown"
		if !open && counts["unknown"] == 0 {
			for name, n := range counts {
				if n <= 0 {
					continue
				}
				if state != "unknown" {
					state = "unknown"
					break
				}
				state = name
			}
		}
		span := vehicle.StateInterval{Start: at, State: state}
		switch {
		case j < len(edges):
			span.End = edges[j].at
		case open: // No recovery observed.
		case pointState != "":
			// The last known observation can terminate an earlier open outage
			// without asserting a positive duration for the new state.
			span.State = pointState
			span.End = at
		case len(result) == 0:
			span.End = at
		default:
			return result
		}
		if n := len(result); n > 0 && result[n-1].State == span.State && result[n-1].End.Equal(span.Start) {
			result[n-1].End = span.End
		} else {
			result = append(result, span)
		}
		i = j
	}
	return result
}
