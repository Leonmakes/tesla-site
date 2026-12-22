package main

import (
	"testing"

	"github.com/Leonmakes/tesla-site/fixtures/demo"
)

func TestPublicProjection(t *testing.T) {
	records, err := demo.Load()
	if err != nil {
		t.Fatal(err)
	}
	data, err := project(records)
	if err != nil {
		t.Fatal(err)
	}
	m := data.Months[data.DefaultMonth]
	if data.DefaultMonth != "2026-12" || m.DistanceM != 280000 || m.ChargedWh != 54000 || m.KnownCostFen != 4360 ||
		m.WhPerKm == nil || *m.WhPerKm != 45000.0/280 || !m.Capacity.IncludesACInput {
		t.Fatalf("demo default month %s: %+v", data.DefaultMonth, m)
	}
	var paid, estimated int64
	for _, c := range records.Charges {
		if c.Start.Format("2006-01") != data.DefaultMonth {
			continue
		}
		cost := data.ChargeCosts[c.ID]
		switch cost.Kind {
		case "paid":
			paid += *cost.Fen
		case "estimated":
			estimated += *cost.Fen
		default:
			t.Errorf("unexpected cost: %+v", cost)
		}
	}
	if paid != m.PaidFen || estimated != m.EstimatedFen {
		t.Fatalf("session detail disagrees with summary: %d + %d", paid, estimated)
	}
}
