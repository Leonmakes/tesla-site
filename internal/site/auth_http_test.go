package site

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/auth"
	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/testidp"
)

type flowSite struct {
	t         *testing.T
	site      *Server
	idp       *testidp.Server
	client    *http.Client
	dbPath    string
	timestamp atomic.Int64
}

func flowKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

func flowSetup(t *testing.T) *flowSite {
	t.Helper()
	idp := testidp.New(t)
	h := &flowSite{t: t, idp: idp, dbPath: filepath.Join(t.TempDir(), "owner.sqlite")}
	h.timestamp.Store(time.Now().Unix())
	s := &Server{csrfKey: flowKey(t), clock: func() time.Time { return time.Unix(h.timestamp.Load(), 0) }}
	srv := httptest.NewUnstartedServer(s)
	t.Cleanup(srv.Close)
	s.origin = "https://" + srv.Listener.Addr().String()
	cfg := idp.Config(idp.Subject, s.origin+"/auth/callback")
	var err error
	s.provider, err = auth.New(cfg, idp.Client())
	if err != nil {
		t.Fatal(err)
	}
	s.db, err = store.Open(h.dbPath, flowKey(t), store.Binding{Issuer: idp.URL, Subject: idp.Subject, Vehicle: "fixture-vehicle"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	srv.StartTLS()
	h.site = s
	h.client = &http.Client{Transport: srv.Client().Transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return h
}

type flowResponse struct {
	status         int
	body, location string
	cookies        []*http.Cookie
}

func (h *flowSite) request(method, path string, c *http.Cookie, form url.Values) flowResponse {
	h.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, h.site.origin+path, body)
	if err != nil {
		h.t.Fatal(err)
	}
	if c != nil {
		req.AddCookie(c)
	}
	if form != nil {
		req.Header.Set("Origin", h.site.origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := h.client.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Cache-Control") != "no-store" {
		h.t.Fatal("authentication or private response missing no-store")
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	return flowResponse{status: resp.StatusCode, body: string(b), location: resp.Header.Get("Location"), cookies: resp.Cookies()}
}
func (r flowResponse) cookie(name string) *http.Cookie {
	for _, c := range r.cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}
func (r flowResponse) expect(t *testing.T, code int, words ...string) {
	t.Helper()
	if r.status != code {
		t.Fatalf("HTTP status %d, expected %d", r.status, code)
	}
	for _, w := range words {
		if !strings.Contains(r.body, w) {
			t.Fatalf("response missing %q", w)
		}
	}
}

// The mock serves /authorize over TLS and returns a browser redirect. Only the
// in-process site's own callback can receive the browser binding cookie.
func (h *flowSite) authorize(subject, decline string) flowResponse {
	h.t.Helper()
	first := h.request("GET", "/auth/start", nil, nil)
	first.expect(h.t, 303)
	flow := first.cookie("__Host-vehicle-flow")
	if flow == nil {
		h.t.Fatal("missing login cookie")
	}
	var destination string
	if decline == "" {
		destination = h.idp.Authorization(first.location, subject)
	} else {
		destination = h.idp.Deny(first.location, decline)
	}
	u, err := url.Parse(destination)
	if err != nil || u.Scheme+"://"+u.Host != h.site.origin {
		h.t.Fatal("unexpected callback destination")
	}
	return h.request("GET", u.RequestURI(), flow, nil)
}
func (h *flowSite) login() *http.Cookie {
	h.t.Helper()
	resp := h.authorize(h.idp.Subject, "")
	resp.expect(h.t, 303)
	owner := resp.cookie("__Host-owner")
	if resp.location != "/owner/" || owner == nil {
		h.t.Fatal("owner login did not create a site session")
	}
	if !owner.HttpOnly || !owner.Secure || owner.SameSite != http.SameSiteLaxMode || owner.Domain != "" ||
		owner.Path != "/" || owner.MaxAge != 30*86400 || !owner.Expires.Equal(h.site.now().Add(30*24*time.Hour)) {
		h.t.Fatal("owner session cookie attributes")
	}
	return owner
}
func (h *flowSite) assertEmptyCredentials() {
	h.t.Helper()
	db, err := sql.Open("sqlite", h.dbPath)
	if err != nil {
		h.t.Fatal(err)
	}
	defer db.Close()
	var sessions, credentials int
	err = db.QueryRow("SELECT (SELECT COUNT(*) FROM sessions), (SELECT COUNT(*) FROM owner WHERE refresh IS NOT NULL OR authorization!='unconfigured')").Scan(&sessions, &credentials)
	if err != nil || sessions != 0 || credentials != 0 {
		h.t.Fatalf("denied flow changed persistent login state (sessions=%d grants=%d err=%v)", sessions, credentials, err)
	}
}

func TestHTTPLoginRefusals(t *testing.T) {
	t.Run("normal", func(t *testing.T) {
		flowSetup(t).request("GET", "/login", nil, nil).expect(t, 200, "用特斯拉账号登录")
	})
	for _, tc := range []struct{ state, decline, subject, title string }{
		{"wrong_account", "", "fixture-another-owner", "账号不匹配"},
		{"canceled", "access_denied", "", "已取消授权"},
		{"disabled", "unauthorized_client", "", "开发者应用未启用"},
		{"authorization_expired", "login_required", "", "采集授权失效"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			h := flowSetup(t)
			resp := h.authorize(tc.subject, tc.decline)
			if resp.status != 303 || resp.location != "/login?state="+tc.state || resp.cookie("__Host-owner") != nil {
				t.Fatalf("incorrect login rejection (http=%d)", resp.status)
			}
			h.request("GET", resp.location, nil, nil).expect(t, 200, tc.title)
			h.assertEmptyCredentials()
		})
	}
}

func TestHTTPAuthorizationLossKeepsHistoryUntilSessionExpires(t *testing.T) {
	h := flowSetup(t)
	c := h.login()
	loginTime := h.site.now()
	record := store.Record{ID: "fixture-history", Kind: "trip", Place: "虚构石桥", Start: loginTime.Add(-time.Hour), End: loginTime}
	if err := h.site.db.AddRecord(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	h.request("GET", "/owner/mobile", c, nil).expect(t, 200, "网站会话", "已登录", "特斯拉授权", "有效", "车辆推送", "状态未知", "退出登录", record.Place)
	h.idp.Revoke()
	h.timestamp.Add(2 * 3600)
	if err := h.site.Refresh(context.Background()); !errors.Is(err, store.ErrReauthorize) {
		t.Fatalf("expected authorization loss, got %v", err)
	}
	if h.idp.RefreshCount() != 1 {
		t.Fatal("expected exactly one local refresh request")
	}
	h.request("GET", "/owner/", c, nil).expect(t, 200, "网站会话", "已登录", "特斯拉授权", "已失效", "车辆推送", "状态未知", record.Place)
	h.request("GET", "/api/private/history", c, nil).expect(t, 200, record.Place)
	h.timestamp.Store(loginTime.Add(30*24*time.Hour - time.Second).Unix())
	h.request("GET", "/api/private/history", c, nil).expect(t, 200, record.Place)
	h.timestamp.Add(1)
	// Send the old cookie explicitly to check server-side expiry at day 30.
	h.request("GET", "/api/private/history", c, nil).expect(t, 401)
	expired := h.request("GET", "/owner/", c, nil)
	if expired.status != 303 || expired.location != "/login?state=session_expired" {
		t.Fatal("missing expiry redirect")
	}
	h.request("GET", expired.location, c, nil).expect(t, 200, "网站会话已过期")
}

func TestHTTPLogoutRevokesOnlySiteSession(t *testing.T) {
	h := flowSetup(t)
	owner := h.login()
	h.request("GET", "/api/private/history", owner, nil).expect(t, 200)
	res := h.request("POST", "/logout", owner, url.Values{"csrf": {h.site.csrf(owner.Value)}})
	res.expect(t, 303)
	clear := res.cookie("__Host-owner")
	if clear == nil || clear.MaxAge >= 0 || clear.Value != "" {
		t.Fatal("logout did not clear the browser's cookie")
	}
	h.request("GET", "/api/private/history", owner, nil).expect(t, 401)
	status, err := h.site.db.Status(context.Background())
	if err != nil || status.Authorization != "valid" || status.Push != "unknown" {
		t.Fatalf("logout changed vehicle authorization or push status (%v)", err)
	}
}
