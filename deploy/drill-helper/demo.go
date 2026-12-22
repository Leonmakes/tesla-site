package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
)

// Check the file actually served by the measured site, including its embedded
// December ledger. The browser receives a plain JS assignment from web/build.mjs.
func checkDemoLedger(data []byte) error {
	data = bytes.TrimSpace(data)
	payload, ok := bytes.CutPrefix(data, []byte("const DATA = "))
	if !ok {
		return errors.New("unexpected demo bundle prefix")
	}
	payload, ok = bytes.CutSuffix(payload, []byte(";"))
	if !ok {
		return errors.New("unexpected demo bundle suffix")
	}
	var bundle struct {
		Months map[string]struct {
			DistanceM, ChargedWh, KnownCostFen int64
			WhPerKm                            float64
		}
	}
	if err := json.Unmarshal(payload, &bundle); err != nil {
		return errors.New("invalid demo data")
	}
	m := bundle.Months["2026-12"]
	if m.DistanceM != 280000 || m.ChargedWh != 54000 || m.KnownCostFen != 4360 || math.Abs(m.WhPerKm-45000.0/280) > 1e-8 {
		return errors.New("published December demo ledger differs from the accepted baseline")
	}
	return nil
}
