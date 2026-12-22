// Command demo-data emits the offline site's data bundle to standard output.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/Leonmakes/tesla-site/fixtures/demo"
	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

type monthView struct {
	vehicle.MonthlySummary
	KnownCostFen int64
}

type dataset struct {
	ParkingLossByDay map[string]*int                `json:"parkingLossByDay"`
	Records          vehicle.Records                `json:"records"`
	DefaultMonth     string                         `json:"defaultMonth"`
	Months           map[string]monthView           `json:"months"`
	ChargeCosts      map[string]vehicle.SessionCost `json:"chargeCosts"`
	RangeTrend       []vehicle.RangeSample          `json:"rangeTrend"`
}

func project(records vehicle.Records) (dataset, error) {
	data := dataset{
		ParkingLossByDay: records.ParkingLossByDay(),
		Records:          records, Months: make(map[string]monthView),
		ChargeCosts: make(map[string]vehicle.SessionCost), RangeTrend: records.RangeTrend(),
	}
	months := make(map[string]bool)
	for _, trip := range records.Trips {
		months[vehicle.ReportMonthKey(trip.Start)] = true
	}
	for _, charge := range records.Charges {
		months[vehicle.ReportMonthKey(charge.Start)] = true
		data.ChargeCosts[charge.ID] = charge.Cost()
	}
	for key := range months {
		date, err := time.Parse("2006-01", key)
		if err != nil {
			return dataset{}, err
		}
		summary, err := records.Month(date.Year(), date.Month())
		if err != nil {
			return dataset{}, err
		}
		if summary.Gaps == nil {
			summary.Gaps = []vehicle.TrackGap{}
		}
		data.Months[key] = monthView{MonthlySummary: summary, KnownCostFen: summary.KnownCostFen()}
		if key > data.DefaultMonth {
			data.DefaultMonth = key
		}
	}
	return data, nil
}

func run() error {
	records, err := demo.Load()
	if err != nil {
		return err
	}
	data, err := project(records)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(data)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
