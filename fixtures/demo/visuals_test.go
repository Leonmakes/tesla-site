package demo

import (
	"testing"
	"time"
)

func TestLinkedVisualRecords(t *testing.T) {
	r, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	roads := make(map[string]bool)
	for _, road := range r.Map.Roads {
		if roads[road.ID] || road.LengthM <= 0 || len(road.Points) < 2 {
			t.Fatalf("invalid road %s", road.ID)
		}
		roads[road.ID] = true
	}
	for _, trip := range r.Trips {
		for _, id := range trip.RoadIDs {
			if !roads[id] {
				t.Errorf("trip %s references road %s", trip.ID, id)
			}
		}
	}

	for _, c := range r.Charges {
		if len(c.Samples) < 2 || !c.Samples[0].At.Equal(c.Start) || !c.Samples[len(c.Samples)-1].At.Equal(c.End) {
			t.Fatalf("charge %s lacks samples at the session boundaries", c.ID)
		}
		for i, sample := range c.Samples {
			if sample.SOCPct < c.StartSOCPct || sample.SOCPct > c.EndSOCPct || sample.PowerKW < 0 ||
				(i > 0 && !sample.At.After(c.Samples[i-1].At)) {
				t.Fatalf("charge %s: invalid power reading at %s", c.ID, sample.At)
			}
		}
	}
	if len(r.Timeline) == 0 || r.Timeline[len(r.Timeline)-1].End.Sub(r.Timeline[0].Start) != 7*24*time.Hour {
		t.Fatal("expected a seven-day observation interval")
	}
	for i, span := range r.Timeline {
		if !span.End.After(span.Start) || (i > 0 && !span.Start.Equal(r.Timeline[i-1].End)) {
			t.Errorf("non-contiguous timeline at %s", span.Start)
		}
	}
	status := make(map[string]bool)
	for _, span := range r.Timeline {
		status[span.State] = true
	}
	for _, state := range []string{"driving", "charging", "sentry", "sleep", "awake", "unknown"} {
		if !status[state] {
			t.Errorf("missing example state %q", state)
		}
	}

	rules := make(map[string]bool)
	for _, rule := range r.AlertSettings.Rules {
		rules[rule.Kind] = true
	}
	if len(rules) != 7 {
		t.Fatalf("expected seven distinct alert rules, got %d", len(rules))
	}
	for _, a := range r.Alerts {
		if !rules[a.Kind] {
			t.Errorf("alert %s references an unknown rule", a.ID)
		}
	}
	loss := r.ParkingLossByDay()
	if loss["2026-12-03"] == nil || *loss["2026-12-03"] != 1 || loss["2026-12-07"] != nil {
		t.Fatal("midnight parking readings do not distinguish measured loss from missing data")
	}
}
