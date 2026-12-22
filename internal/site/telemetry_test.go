package site

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/telemetry"
	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// Exercise the same private handlers used by the Go server without an IdP,
// frontend build, or any network connection.
func TestTelemetryOwnerQueries(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(filepath.Join(t.TempDir(), "private.sqlite"), flowKey(t), store.Binding{
		Issuer: "https://offline.example.com", Subject: "fixture-driver", Vehicle: "demo-paper-car",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	s := &Server{db: db, origin: "https://site.example.com", csrfKey: flowKey(t)}
	session := randomIsolationID(t)
	now := time.Now()
	if err := db.Login(ctx, session, randomIsolationID(t), now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	const rawPlace = "纸桥台<纸&墨>"
	const escapedPlace = "纸桥台&lt;纸&amp;墨&gt;"
	load := func(name string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "telemetry", name))
		if err != nil {
			t.Fatal(err)
		}
		var batch []telemetry.Event
		if err := json.Unmarshal(data, &batch); err != nil {
			t.Fatal(err)
		}
		// Put markup-significant characters in the actual telemetry record that
		// both the figcaption and the accessible SVG label will render.
		for i := range batch {
			if batch[i].ID == "night-start" {
				batch[i].Place = rawPlace
			}
		}
		if err := db.Ingest(ctx, batch); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path, cookie string, expected int) []byte {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		}
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, r)
		if rr.Code != expected || rr.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s returned %d, Cache-Control %q", path, rr.Code, rr.Header().Get("Cache-Control"))
		}
		if expected == 401 && (strings.Contains(rr.Body.String(), "纸桥台") || strings.Contains(rr.Body.String(), "paper-midnight")) {
			t.Fatalf("%s leaked private data", path)
		}
		return rr.Body.Bytes()
	}
	jsonGet := func(path string, dst any) {
		t.Helper()
		if err := json.Unmarshal(get(path, session, 200), dst); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	checkDenied := func(cookie string) {
		t.Helper()
		for _, name := range []string{"trips", "charges", "parking", "timeline", "summary"} {
			get("/api/private/"+name, cookie, 401)
		}
	}
	load("01-day.json")
	load("02-midnight.json")
	checkDenied("")
	type metrics struct {
		TripCount                                   int
		DistanceM, DriveWh, ChargedWh, KnownCostFen int64
	}
	checkReport := func(filter string, want metrics) {
		t.Helper()
		var got metrics
		jsonGet("/api/private/summary?"+filter, &got)
		if got != want {
			t.Fatalf("summary?%s: got %+v, want %+v", filter, got, want)
		}
	}
	checkReport("day=2026-12-31", metrics{1, 5000, 750, 0, 0})
	checkReport("month=2026-12", metrics{2, 11000, 1650, 9000, 585})
	load("03-backfill.json")
	checkReport("day=2026-12-30", metrics{1, 6000, 900, 10000, 650})
	checkReport("day=2026-12-31", metrics{1, 9000, 1400, 0, 0})
	checkReport("day=2027-01-01", metrics{0, 0, 0, 12000, 450})
	checkReport("month=2026-12", metrics{2, 15000, 2300, 10000, 650})
	get("/api/private/summary?day=2026-02-30", session, 400)
	get("/api/private/summary?day=2026-12-31&month=2026-12", session, 400)

	start := time.Date(2026, 12, 31, 15, 50, 0, 0, time.UTC)
	end := time.Date(2026, 12, 31, 19, 10, 0, 0, time.UTC)
	var trips []tripDetail
	jsonGet("/api/private/trips", &trips)
	if len(trips) != 2 {
		t.Fatalf("got %d trips", len(trips))
	}
	found := false
	for _, v := range trips {
		if v.ID != "paper-midnight" {
			continue
		}
		found = true
		if v.From != rawPlace || len(v.Gaps) != 1 || !v.Gaps[0].Start.Equal(start) || !v.Gaps[0].End.Equal(end) ||
			len(v.Segments) != 2 || len(v.Segments[0]) != 4 || len(v.Segments[1]) != 4 ||
			!v.Segments[0][3].At.Equal(start) || !v.Segments[1][0].At.Equal(end) {
			t.Fatalf("cross-midnight trip is missing its independent segments: %+v", v)
		}
	}
	if !found {
		t.Fatal("missing cross-midnight trip")
	}
	var timeline []timelineItem
	jsonGet("/api/private/timeline", &timeline)
	found = false
	for _, span := range timeline {
		if span.Start.Equal(start) && span.End != nil && span.End.Equal(end) && span.State == "unknown" && span.Label == "状态未知" {
			found = true
		}
	}
	if !found {
		t.Fatal("timeline lost the unknown interval")
	}
	var charges []chargeDetail
	jsonGet("/api/private/charges", &charges)
	amounts := map[string]int64{}
	for _, c := range charges {
		if c.Cost.Fen != nil {
			amounts[c.Cost.Kind] = *c.Cost.Fen
		}
	}
	if len(charges) != 2 || amounts["estimated"] != 650 || amounts["paid"] != 450 {
		t.Fatalf("unexpected charge details %+v", charges)
	}
	var parking []vehicle.ParkingStay
	jsonGet("/api/private/parking", &parking)
	if len(parking) != 1 || parking[0].Place != "纸桥台" || parking[0].StartSOCPct != 75 || parking[0].EndSOCPct != 74 {
		t.Fatal("wrong parking detail")
	}
	for _, path := range []string{"/owner/", "/owner/mobile"} {
		body := string(get(path+"?day=2026-12-31", session, 200))
		if strings.Contains(body, rawPlace) || !strings.Contains(body, escapedPlace) {
			t.Fatalf("%s: unescaped or missing private place", path)
		}
		verifyTrackFigure(t, body)
	}
	form := url.Values{"csrf": {s.csrf(session)}}
	req := httptest.NewRequest(http.MethodPost, "/logout", strings.NewReader(form.Encode()))
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
	req.Header.Set("Origin", s.origin)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	result := httptest.NewRecorder()
	s.ServeHTTP(result, req)
	if result.Code != 303 {
		t.Fatalf("logout: %d", result.Code)
	}
	checkDenied(session)
}

func verifyTrackFigure(t *testing.T, body string) {
	t.Helper()
	for _, figure := range regexp.MustCompile(`(?s)<figure\b.*?</figure>`).FindAllString(body, -1) {
		if !strings.Contains(figure, "2026-12-31 23:40") {
			continue
		}
		if !strings.Contains(figure, "轨迹缺段 · 2026-12-31 23:50 至 2027-01-01 03:10") {
			t.Fatal("missing visible gap boundaries")
		}
		svg := regexp.MustCompile(`(?s)<svg\b.*?</svg>`).FindString(figure)
		var plot struct {
			Lines []struct {
				Points string `xml:"points,attr"`
			} `xml:"polyline"`
		}
		if err := xml.Unmarshal([]byte(svg), &plot); err != nil {
			t.Fatal(err)
		}
		// The end of line 1 and the beginning of line 2 may never be connected.
		if len(plot.Lines) != 2 || plot.Lines[0].Points != "465,390 507,414 545,440 566,458" ||
			plot.Lines[1].Points != "840,593 880,612 932,640 985,675" {
			t.Fatalf("bad SVG polylines %+v", plot.Lines)
		}
		return
	}
	t.Fatal("missing cross-midnight track figure")
}
