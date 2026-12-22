package site

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/Leonmakes/tesla-site/internal/store"
)

func TestOwnerWritesRequireSessionOriginAndFormToken(t *testing.T) {
	h := flowSetup(t)
	owner := h.login()
	second := h.login()
	csrf := h.site.csrf(owner.Value)
	form := url.Values{"home_fen_per_kwh": {"50"}, "public_fen_per_kwh": {"125"}, "quiet_start": {"22:05"}, "quiet_end": {"06:15"}, "rules": {"tire_pressure", "weekly_summary"}, "csrf": {csrf}}
	ctx := context.Background()
	before, err := h.site.db.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	post := func(path string, c *http.Cookie, origin string, data url.Values) int {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(data.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if c != nil {
			r.AddCookie(c)
		}
		rr := httptest.NewRecorder()
		h.site.ServeHTTP(rr, r)
		if rr.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("write %s was cacheable", path)
		}
		return rr.Code
	}
	path := "/api/private/settings"
	for _, tc := range []struct {
		name, origin string
		c            *http.Cookie
		want         int
	}{
		{"guest", h.site.origin, nil, 401}, {"foreign", "https://other.example.com", owner, 403},
		{"missing-origin", "", owner, 403}, {"other-session", h.site.origin, second, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := post(path, tc.c, tc.origin, form); got != tc.want {
				t.Fatalf("HTTP %d, want %d", got, tc.want)
			}
		})
	}
	form.Del("csrf")
	if got := post(path+"?csrf="+csrf, owner, h.site.origin, form); got != 403 {
		t.Fatalf("query CSRF HTTP %d", got)
	}
	form.Set("csrf", csrf)
	form.Add("rules", "unknown")
	if got := post(path, owner, h.site.origin, form); got != 400 {
		t.Fatalf("unknown rule HTTP %d", got)
	}
	after, err := h.site.db.Settings(ctx)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("rejected requests changed settings")
	}
	form["rules"] = []string{"tire_pressure", "weekly_summary"}
	if got := post(path, owner, h.site.origin, form); got != 303 {
		t.Fatalf("valid save HTTP %d", got)
	}
	saved, err := h.site.db.Settings(ctx)
	if err != nil || saved.HomeFenPerKWh == nil || *saved.HomeFenPerKWh != 50 || saved.PublicFenPerKWh == nil || *saved.PublicFenPerKWh != 125 || saved.QuietStart != "22:05" || saved.QuietEnd != "06:15" || !saved.Rules["weekly_summary"] || saved.Rules["charge_complete"] {
		t.Fatal("incomplete settings save")
	}
	h.request("GET", path, owner, nil).expect(t, 200, "22:05", "06:15")
	now := h.site.now()
	if err := h.site.db.AddRecord(ctx, store.Record{ID: "fixture-charge", Kind: "charge", Start: now, End: now}); err != nil {
		t.Fatal(err)
	}
	payment := url.Values{"id": {"fixture-charge"}, "paid_fen": {"0"}, "csrf": {csrf}}
	path = "/api/private/payment"
	if got := post(path, nil, h.site.origin, payment); got != 401 {
		t.Fatalf("guest payment HTTP %d", got)
	}
	if got := post(path, owner, "https://other.example.com", payment); got != 403 {
		t.Fatalf("foreign payment HTTP %d", got)
	}
	if got := post(path, owner, h.site.origin, payment); got != 303 {
		t.Fatalf("owner payment HTTP %d", got)
	}
	h.request("GET", "/api/private/history", owner, nil).expect(t, 200, `"paidFen":0`)
	payment.Set("paid_fen", "")
	if got := post(path, owner, h.site.origin, payment); got != 303 {
		t.Fatalf("clear payment HTTP %d", got)
	}
	rows, err := h.site.db.History(ctx)
	if err != nil || len(rows) != 1 || rows[0].PaidFen != nil {
		t.Fatal("clearing payment should restore unspecified amount")
	}
}
