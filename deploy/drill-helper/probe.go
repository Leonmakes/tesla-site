package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Leonmakes/tesla-site/internal/store"
)

// Do not follow redirects or consult proxies. The only HTTP peer is the
// loopback site launched by the drill, even if the ambient shell has a proxy.
var client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func request(path, session string, status int) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, "http://"+siteAddr+path, nil)
	if err != nil {
		return nil, err
	}
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-owner", Value: session})
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		return nil, fmt.Errorf("%s: HTTP %d, expected %d", path, res.StatusCode, status)
	}
	if !strings.HasPrefix(path, "/demo/") && res.Header.Get("Cache-Control") != "no-store" {
		return nil, fmt.Errorf("%s: missing no-store", path)
	}
	const max = 8 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil {
		return nil, err
	}
	if len(body) > max {
		return nil, fmt.Errorf("%s: unexpected body size", path)
	}
	return body, nil
}

type totals struct {
	TripCount    int
	ChargeCount  int
	DistanceM    int64
	DriveWh      int64
	ChargedWh    int64
	KnownCostFen int64
}

var (
	dayOne      = totals{1, 1, 6000, 900, 9000, 585}
	preBackfill = totals{2, 1, 11000, 1650, 9000, 585}
	december    = totals{2, 1, 15000, 2300, 10000, 650}
	january     = totals{0, 1, 0, 0, 12000, 450}
)

func burstTotals(n int) totals {
	count := int64(n)
	return totals{n, n, 6000 * count, 900 * count, 9000 * count, 585 * count}
}

func readSummary(month, cookie string) (totals, []byte, error) {
	body, err := request("/api/private/summary?month="+month, cookie, 200)
	if err != nil {
		return totals{}, nil, err
	}
	var reply struct {
		Period string
		totals
	}
	if json.Unmarshal(body, &reply) != nil || reply.Period != month {
		return totals{}, nil, fmt.Errorf("unusable %s report", month)
	}
	return reply.totals, body, nil
}

func readSession(work string) (string, error) {
	cookie, err := os.ReadFile(filepath.Join(work, "session"))
	if err != nil || len(cookie) != 43 {
		return "", errors.New("missing drill session")
	}
	return string(cookie), nil
}

func probe(work string) error {
	cookie, err := readSession(work)
	if err != nil {
		return err
	}
	demo, err := request("/demo/", "", 200)
	if err != nil {
		return err
	}
	if !bytes.Contains(demo, []byte("示例数据")) {
		return errors.New("unexpected demo page")
	}
	if _, err = request("/api/private/summary?month=2026-12", "", 401); err != nil {
		return err
	}
	dec, _, err := readSummary("2026-12", cookie)
	if err != nil {
		return err
	}
	if dec != (totals{}) && dec != dayOne && dec != preBackfill && dec != december {
		return errors.New("unexpected December report during replay")
	}
	feb, _, err := readSummary("2027-02", cookie)
	if err != nil {
		return err
	}
	if feb.TripCount < 0 || feb.TripCount > copies || feb.TripCount%copiesPerBatch != 0 || feb != burstTotals(feb.TripCount) {
		return errors.New("inconsistent burst report during replay")
	}
	body, err := request("/api/private/export/all.json", cookie, 200)
	if err != nil {
		return err
	}
	var export struct{ Records []store.Record }
	if json.Unmarshal(body, &export) != nil || export.Records == nil {
		return errors.New("invalid business export")
	}
	return nil
}

func hashBytes(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
