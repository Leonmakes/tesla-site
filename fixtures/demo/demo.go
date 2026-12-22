// Package demo provides the one set of fictional records used by the public site.
package demo

import (
	_ "embed"
	"encoding/json"

	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

//go:embed records.json
var source []byte

// Load returns an independent copy so one consumer cannot alter another's data.
func Load() (vehicle.Records, error) {
	var records vehicle.Records
	err := json.Unmarshal(source, &records)
	return records, err
}
