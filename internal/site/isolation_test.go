package site

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Leonmakes/tesla-site/internal/auth"
	"github.com/Leonmakes/tesla-site/internal/store"
)

var publishedFiles = []string{
	"index.html", "trips.html", "map.html", "charging.html", "battery.html", "stats.html", "alerts.html", "about.html", "login.html", "mobile.html",
	"assets/styles.css", "assets/driving.css", "assets/insights.css", "assets/themes.css", "assets/theme.js", "assets/app.js", "assets/data.js", "assets/mark.svg",
	"assets/car3d.js", "assets/car-model-y-2025.js", "assets/car-model-y-2020.js", "assets/car-model-3-2024.js", "assets/car-model-3-2017.js",
	"assets/art-island-overview.webp", "assets/art-island-trips.webp", "assets/art-island-map.webp", "assets/art-island-charging.webp", "assets/art-island-battery.webp", "assets/art-island-stats.webp", "assets/art-island-alerts.webp", "assets/art-island-about.webp", "assets/art-island-login.webp",
	"assets/art-cake-overview.webp", "assets/art-cake-trips.webp", "assets/art-cake-map.webp", "assets/art-cake-charging.webp", "assets/art-cake-battery.webp", "assets/art-cake-stats.webp", "assets/art-cake-alerts.webp", "assets/art-cake-about.webp", "assets/art-cake-login.webp",
}

// The route and cache tests run in a fresh checkout without Node or dist/.
func TestPublicIsolation(t *testing.T) {
	files := fstest.MapFS{}
	for _, name := range publishedFiles {
		files[name] = &fstest.MapFile{Data: []byte("demo fixture: " + name), ModTime: time.Unix(1700000000, 0)}
	}
	checkIsolation(t, files)
}

// Running the frontend build first also checks the exact bytes shipped to browsers.
func TestBuiltDemoIsolation(t *testing.T) {
	root := filepath.Join("..", "..", "dist", "demo")
	if _, err := os.Stat(root); os.IsNotExist(err) {
		t.Skip("run npm run build --prefix web to check the generated demo files")
	} else if err != nil {
		t.Fatal(err)
	}
	checkIsolation(t, os.DirFS(root))
}

func randomIsolationID(t *testing.T) string {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(key)
}

func checkIsolation(t *testing.T, files fs.FS) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	db, err := store.Open(filepath.Join(t.TempDir(), "owner.sqlite"), []byte(randomIsolationID(t))[:32],
		store.Binding{Issuer: "https://id.example.com", Subject: "owner-test", Vehicle: "vehicle-test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := &Server{demo: files, db: db, origin: "https://site.example.com", provider: &auth.Provider{}, csrfKey: []byte(randomIsolationID(t))[:32]}
	place := "private-place-" + randomIsolationID(t)
	refresh := "private-refresh-" + randomIsolationID(t)
	session := randomIsolationID(t)
	for _, kind := range []string{"trip", "charge"} {
		err := db.AddRecord(ctx, store.Record{ID: kind + "-record", Kind: kind, Place: place, Start: now, End: now.Add(time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Login(ctx, session, refresh, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	checkClean := func(path string, rr *httptest.ResponseRecorder, allowPlace bool) {
		t.Helper()
		headers := fmt.Sprint(rr.Header())
		body := rr.Body.String()
		if strings.Contains(headers, refresh) || strings.Contains(headers, place) || strings.Contains(body, refresh) ||
			(!allowPlace && strings.Contains(body, place)) {
			t.Fatalf("private marker leaked on %s", path)
		}
	}
	request := func(method, path, cookie string, headers http.Header, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, s.origin+path, strings.NewReader(body))
		for k, values := range headers {
			r.Header[k] = values
		}
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		}
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, r)
		return rr
	}
	for _, name := range publishedFiles {
		path := "/demo/" + name
		actual, err := fs.ReadFile(files, name)
		// A build without a packed car model leaves its two files out.
		if os.IsNotExist(err) && strings.HasPrefix(name, "assets/car") {
			if rr := request("GET", path, "", nil, ""); rr.Code != http.StatusNotFound {
				t.Fatalf("%s returned %d without a file", path, rr.Code)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, cookie := range []string{"", session} {
			rr := request("GET", path, cookie, nil, "")
			checkClean(path, rr, false)
			if rr.Code != http.StatusOK || !bytes.Equal(rr.Body.Bytes(), actual) ||
				!strings.Contains(rr.Header().Get("Cache-Control"), "public") || rr.Header().Get("Set-Cookie") != "" {
				t.Fatalf("%s did not return the immutable public file", path)
			}
			lastModified := rr.Header().Get("Last-Modified")
			if lastModified == "" {
				t.Fatalf("%s missing public cache validator", path)
			}
			cached := request("GET", path, cookie, http.Header{"If-Modified-Since": {lastModified}}, "")
			checkClean(path, cached, false)
			if cached.Code != http.StatusNotModified || cached.Body.Len() != 0 {
				t.Fatalf("%s public conditional GET returned %d", path, cached.Code)
			}
		}
	}
	for _, path := range []string{"/", "/demo/", "/login", "/demo/owner.sqlite", "/demo/export/all.json"} {
		checkClean(path, request("GET", path, "", nil, ""), false)
	}

	privatePaths := []string{"/owner/", "/owner/mobile", "/api/private/history", "/api/private/status", "/api/private/settings",
		"/api/private/export/all.json", "/api/private/export/trips.csv", "/api/private/export/charges.csv"}
	var csrf string
	for _, path := range privatePaths {
		owner := request("GET", path, session, nil, "")
		wantPlace := strings.HasPrefix(path, "/owner/") || path == "/api/private/history" || strings.HasPrefix(path, "/api/private/export/")
		checkClean(path, owner, wantPlace)
		if owner.Code != http.StatusOK || owner.Header().Get("Cache-Control") != "no-store" ||
			strings.Contains(owner.Body.String(), place) != wantPlace {
			t.Fatalf("%s owner response failed the private-data positive control, status %d", path, owner.Code)
		}
		if path == "/owner/" {
			// With no-referrer, browsers send Origin: null on this same-site
			// form POST, and the strict Origin check correctly rejects it.
			if owner.Header().Get("Referrer-Policy") != "same-origin" {
				t.Fatal("the owner form must preserve its same-origin POST origin")
			}
			match := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(owner.Body.String())
			if len(match) != 2 {
				t.Fatal("owner logout form missing CSRF token")
			}
			csrf = match[1]
		}
	}
	// A stale browser or shared cache must not revalidate old private content
	// into a 304, including when the logged-out cookie is explicitly replayed.
	validators := http.Header{"If-Modified-Since": {now.Add(24 * time.Hour).UTC().Format(http.TimeFormat)}, "If-None-Match": {"*"}}
	checkDenied := func(cookie string) {
		t.Helper()
		for _, path := range privatePaths {
			rr := request("GET", path, cookie, validators, "")
			checkClean(path, rr, false)
			wantCode := http.StatusUnauthorized
			if strings.HasPrefix(path, "/owner/") {
				wantCode = http.StatusSeeOther
				if !strings.HasPrefix(rr.Header().Get("Location"), "/login") {
					t.Fatalf("%s did not return to login", path)
				}
			}
			if rr.Code != wantCode || rr.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s returned %d after private cache revalidation", path, rr.Code)
			}
		}
	}
	checkDenied("")
	signout := request("POST", "/logout", session,
		http.Header{"Origin": {s.origin}, "Content-Type": {"application/x-www-form-urlencoded"}},
		url.Values{"csrf": {csrf}}.Encode())
	checkClean("/logout", signout, false)
	if signout.Code != http.StatusSeeOther {
		t.Fatalf("logout returned %d", signout.Code)
	}
	checkDenied(session)
	// Public pages remain readable when the private database is unavailable.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	rr := request("GET", "/demo/", session, nil, "")
	checkClean("/demo/", rr, false)
	if rr.Code != http.StatusOK {
		t.Fatal("public index depended on the private database")
	}
}
