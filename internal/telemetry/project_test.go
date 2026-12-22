package telemetry

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// Query the activity using the same two steps as persistence and lookup.
func queryActivity(events []Event) (vehicle.Records, error) {
	r, err := ProjectActivity(events)
	if err == nil {
		r.Timeline = MergeTimeline(r.Timeline)
	}
	return r, err
}

func observation(id, stage string, minute int) Event {
	at := time.Date(2026, time.December, 1, 0, minute, 0, 0, time.UTC)
	return Event{ID: id, VehicleID: "paper", ActivityID: "trip-A", Kind: "trip", Stage: stage, At: at, ReceivedAt: at}
}

func TestOutageAndDelayedObservations(t *testing.T) {
	start := observation("go", "start", 0)
	start.Point = &vehicle.GridPoint{X: 1, Y: 1}
	off := observation("link-down", "disconnect", 2)
	off.Point = &vehicle.GridPoint{X: 2, Y: 2}
	buffered := observation("inside", "sample", 4)
	buffered.ReceivedAt = buffered.At.Add(8 * time.Hour)
	buffered.DistanceM = 300
	on := observation("link-up", "reconnect", 6)
	on.Point = &vehicle.GridPoint{X: 3, Y: 3}
	end := observation("stop", "end", 8)
	end.Point = &vehicle.GridPoint{X: 4, Y: 4}
	end.DistanceM = 500
	pending, err := queryActivity([]Event{off, start, buffered})
	if err != nil || len(pending.Trips) != 0 || len(pending.Timeline) != 2 {
		t.Fatalf("partial projection: %+v, %v", pending, err)
	}
	tail := pending.Timeline[1]
	if tail.State != "unknown" || !tail.Start.Equal(off.At) || !tail.End.IsZero() {
		t.Fatal("open outage must not invent a recovery time")
	}
	r, err := queryActivity([]Event{end, buffered, off, on, start})
	if err != nil || len(r.Trips) != 1 {
		t.Fatalf("completed projection %v", err)
	}
	trip := r.Trips[0]
	gaps, err := trip.TrackGaps()
	if err != nil || len(gaps) != 1 || !gaps[0].Start.Equal(off.At) || !gaps[0].End.Equal(on.At) || trip.DistanceM != 800 {
		t.Fatalf("unexpected trip: %+v", trip)
	}
	if len(r.Timeline) != 3 || r.Timeline[1].State != "unknown" {
		t.Fatalf("wrong timeline: %+v", r.Timeline)
	}

	point := vehicle.GridPoint{X: 7, Y: 7}
	buffered.Point = &point
	r, err = queryActivity([]Event{buffered, start, off, on, end})
	if err != nil {
		t.Fatal(err)
	}
	seg := r.Trips[0].Segments
	if len(seg) != 3 || len(seg[1]) != 1 || !seg[1][0].ReceivedAt.Equal(buffered.ReceivedAt) {
		t.Fatal("buffered offline position must stay isolated and retain both clocks")
	}
}

func TestOnlyBoundariesCompleteActivity(t *testing.T) {
	sample := observation("x", "sample", 1)
	sample.EnergyWh = 10
	end := observation("end", "end", 2)
	r, err := queryActivity([]Event{end, sample})
	if err != nil || len(r.Trips) != 0 || r.Timeline[0].State != "unknown" {
		t.Fatalf("end before start should remain pending: %v", err)
	}
	start := observation("start", "start", 0)
	repeated := sample
	repeated.ReceivedAt = repeated.At.Add(time.Hour)
	r, err = queryActivity([]Event{end, sample, start, repeated})
	if err != nil || len(r.Trips) != 1 || r.Trips[0].DriveWh != 10 {
		t.Fatal("duplicate was counted or late start was missed")
	}
	// Widely separated observations within one activity do not establish a link outage.
	end.At = end.At.Add(48 * time.Hour)
	end.ReceivedAt = end.At
	r, err = queryActivity([]Event{end, sample, start})
	if err != nil || len(r.Timeline) != 1 || r.Timeline[0].State != "driving" {
		t.Fatal("silence alone was interpreted as a disconnect")
	}
	repeated.EnergyWh++
	if _, err := queryActivity([]Event{sample, repeated}); err == nil {
		t.Fatal("conflicting event ID accepted")
	}
	sample.EnergyWh = math.MaxInt64
	end.EnergyWh = 1
	if _, err := queryActivity([]Event{start, end, sample}); err == nil {
		t.Fatal("overflowing meter accepted")
	}
}

func TestMergeTimelineFillsUnknownAndPreservesRecovery(t *testing.T) {
	at := func(m int) time.Time { return observation("x", "sample", m).At }
	span := func(a, b int, state string) vehicle.StateInterval {
		return vehicle.StateInterval{Start: at(a), End: at(b), State: state}
	}
	parts := []vehicle.StateInterval{span(0, 5, "driving"), span(2, 4, "charging"), span(9, 11, "parked"), {Start: at(7), State: "unknown"}}
	want := []vehicle.StateInterval{span(0, 2, "driving"), span(2, 4, "unknown"), span(4, 5, "driving"), span(5, 9, "unknown"), span(9, 11, "parked")}
	got := MergeTimeline(parts)
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("unexpected evidence merge: %+v", got)
	}
}

func TestPartialCoordinatesAndUnknownFieldsAreRejected(t *testing.T) {
	for _, wire := range []string{`{"point":{"x":10}}`, `{"point":{"lat":5,"y":0}}`, `{"unknown":1}`} {
		var e Event
		if err := json.Unmarshal([]byte(wire), &e); err == nil {
			t.Fatal("ill-formed wire event accepted")
		}
	}
	var e Event
	if err := json.Unmarshal([]byte(`{"point":{"x":0,"y":0},"id":"abc"}`), &e); err != nil || e.Point == nil || e.ID != "abc" {
		t.Fatal("valid zero coordinate lost")
	}
}

func TestLaterActivityEvidenceEndsOpenOutage(t *testing.T) {
	start := observation("a-start", "start", 0)
	down := observation("a-off", "disconnect", 2)
	other := observation("b-start", "start", 5)
	other.ActivityID = "trip-B"
	rawA, err := ProjectActivity([]Event{start, down})
	if err != nil {
		t.Fatal(err)
	}
	rawB, err := ProjectActivity([]Event{other})
	if err != nil {
		t.Fatal(err)
	}
	merged := MergeTimeline(append(rawA.Timeline, rawB.Timeline...))
	if _, err := ProjectActivity([]Event{other, down, start}); err == nil {
		t.Fatal("mixed activity IDs accepted")
	}
	if len(merged) != 3 || merged[1].State != "unknown" || !merged[1].End.Equal(other.At) ||
		merged[2].State != "driving" || !merged[2].End.Equal(other.At) {
		t.Fatalf("later point did not end the open outage: %+v", merged)
	}
}

func TestExplicitOutageSurvivesMissingPositions(t *testing.T) {
	start := observation("depart", "start", 0)
	down := observation("lost", "disconnect", 2)
	up := observation("back", "reconnect", 6)
	end := observation("arrive", "end", 7)
	check := func(events []Event, finish time.Time) {
		t.Helper()
		r, err := queryActivity(events)
		if err != nil {
			t.Fatal(err)
		}
		gaps, err := r.Trips[0].TrackGaps()
		if err != nil || len(gaps) != 1 || !gaps[0].Start.Equal(down.At) || !gaps[0].End.Equal(finish) {
			t.Fatalf("explicit link evidence missing: %+v, %v", gaps, err)
		}
	}
	check([]Event{end, start, up, down}, up.At) // no points anywhere
	start.Point = &vehicle.GridPoint{X: 1, Y: 2}
	check([]Event{end, start, up, down}, up.At) // only the departing side was drawn
	check([]Event{end, start, down}, end.At)    // an unrecovered gap ends at the trip boundary
}
