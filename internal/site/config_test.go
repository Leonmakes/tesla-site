package site

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testEnvironment(t *testing.T) map[string]string {
	t.Helper()
	dir := t.TempDir()
	public := filepath.Join(dir, "demo")
	if err := os.Mkdir(public, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(public, "index.html"), []byte("fixed demo"), 0600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"DEMO_DIR": public, "PRIVATE_DB_PATH": filepath.Join(dir, "private", "data.sqlite"),
		"SITE_ORIGIN": "https://example.com", "TESLA_OWNER_ISSUER": "https://issuer.example.com",
		"TESLA_OWNER_SUB": "fixture-owner", "TESLA_VEHICLE_ID": "fixture-vehicle",
		"TESLA_CLIENT_ID": "local-app", "TESLA_CLIENT_SECRET": "local-fixture",
		"SESSION_SECRET":       base64.StdEncoding.EncodeToString(flowKey(t)),
		"TOKEN_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(flowKey(t)),
	}
}

func TestIncompleteConfigurationServesOnlyDemo(t *testing.T) {
	for _, missing := range []string{"TESLA_OWNER_ISSUER", "TESLA_OWNER_SUB", "TESLA_VEHICLE_ID", "TESLA_CLIENT_ID", "TESLA_CLIENT_SECRET"} {
		t.Run(missing, func(t *testing.T) {
			env := testEnvironment(t)
			delete(env, missing)
			s, err := Open(func(k string) string { return env[k] })
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.db != nil || s.provider != nil {
				t.Fatal("partial configuration enabled private access")
			}
			for _, tc := range []struct {
				path string
				code int
				text string
			}{
				{"/demo/", 200, "fixed demo"}, {"/login", 200, "开发者应用未启用"},
				{"/auth/start", 303, "/login?state=disabled"}, {"/auth/callback?code=ignored", 303, "/login?state=disabled"},
				{"/api/private/settings", 401, "需要车主会话"}, {"/api/private/export/all.json", 401, "需要车主会话"},
			} {
				rr := httptest.NewRecorder()
				s.ServeHTTP(rr, httptest.NewRequest("GET", tc.path, nil))
				if rr.Code != tc.code || !strings.Contains(rr.Body.String(), tc.text) {
					t.Fatalf("wrong demo-only response %s: %d", tc.path, rr.Code)
				}
				if tc.path != "/demo/" && rr.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("cacheable %s", tc.path)
				}
			}
			if _, err := os.Stat(env["PRIVATE_DB_PATH"]); !os.IsNotExist(err) {
				t.Fatal("demo-only startup touched the database")
			}
		})
	}
}

func TestPrivateConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(map[string]string)
	}{
		{"http", func(e map[string]string) { e["SITE_ORIGIN"] = "http://example.com" }},
		{"weak-key", func(e map[string]string) { e["TOKEN_ENCRYPTION_KEY"] = "short" }},
		{"same-key", func(e map[string]string) { e["SESSION_SECRET"] = e["TOKEN_ENCRYPTION_KEY"] }},
		{"missing-db", func(e map[string]string) { delete(e, "PRIVATE_DB_PATH") }},
		{"db-in-demo", func(e map[string]string) { e["PRIVATE_DB_PATH"] = filepath.Join(e["DEMO_DIR"], "new", "db.sqlite") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := testEnvironment(t)
			tc.change(env)
			s, err := Open(func(k string) string { return env[k] })
			if err == nil {
				s.Close()
				t.Fatal("invalid private configuration accepted")
			}
		})
	}
	env := testEnvironment(t)
	s, err := Open(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Merely constructing an enabled site performs no OAuth exchange.
	if s.db == nil || s.provider == nil {
		t.Fatal("missing owner service")
	}
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/login", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "/auth/start") {
		t.Fatal("enabled login missing")
	}
}

func TestBrowserHasDroppedExpiredCredential(t *testing.T) {
	h := flowSetup(t)
	resp := h.authorize(h.idp.Subject, "")
	hint := resp.cookie(loginHint)
	if hint == nil || hint.Value != "1" || hint.MaxAge <= 30*86400 {
		t.Fatal("missing non-identifying login hint")
	}
	h.request("GET", "/login", hint, nil).expect(t, 200, "网站会话已过期")
	h.request("GET", "/api/private/status", hint, nil).expect(t, 401)
}
