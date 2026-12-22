package auth_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/auth"
	"github.com/Leonmakes/tesla-site/internal/testidp"
)

const callbackURL = "https://site.example.com/auth/callback"

func provider(t *testing.T) (*auth.Provider, *testidp.Server) {
	t.Helper()
	idp := testidp.New(t)
	p, err := auth.New(idp.Config(idp.Subject, callbackURL), idp.Client())
	if err != nil {
		t.Fatal(err)
	}
	return p, idp
}

func begin(t *testing.T, p *auth.Provider) (string, *http.Cookie) {
	t.Helper()
	rw := httptest.NewRecorder()
	if err := p.Begin(rw, httptest.NewRequest(http.MethodGet, "https://site.example.com/auth/start", nil)); err != nil {
		t.Fatal(err)
	}
	resp := rw.Result()
	defer resp.Body.Close()
	if resp.StatusCode != 303 {
		t.Fatalf("login start status %d", resp.StatusCode)
	}
	cookies := resp.Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected one browser binding cookie")
	}
	c := cookies[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 600 || c.Domain != "" {
		t.Fatal("unexpected flow cookie attributes")
	}
	return resp.Header.Get("Location"), c
}

func callback(p *auth.Provider, raw string, cookie *http.Cookie) (auth.Grant, error) {
	req := httptest.NewRequest(http.MethodGet, raw, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	return p.Callback(httptest.NewRecorder(), req)
}

func TestAuthorizationAndRotation(t *testing.T) {
	p, idp := provider(t)
	start, cookie := begin(t, p)
	parsed, err := url.Parse(start)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	if q.Get("scope") != "openid offline_access vehicle_device_data vehicle_location" || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("nonce") == q.Get("state") || q.Get("nonce") == "" || q.Get("state") == "" {
		t.Fatal("unexpected scopes, PKCE or browser challenges")
	}
	target := idp.Authorization(start, idp.Subject)
	grant, err := callback(p, target, cookie)
	if err != nil || grant.RefreshToken == "" || !grant.ExpiresAt.After(time.Now()) {
		t.Fatalf("owner grant failed (%v)", err)
	}
	if _, err := callback(p, target, cookie); !errors.Is(err, auth.ErrInvalidLogin) {
		t.Fatalf("consumed flow accepted (%v)", err)
	}
	next, err := p.Refresh(context.Background(), grant.RefreshToken)
	if err != nil || next.RefreshToken == "" || grant.RefreshToken == next.RefreshToken {
		t.Fatalf("rotation failed (%v)", err)
	}
	if _, err := p.Refresh(context.Background(), grant.RefreshToken); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("spent token accepted (%v)", err)
	}
	idp.Revoke()
	if _, err := p.Refresh(context.Background(), next.RefreshToken); !errors.Is(err, auth.ErrRevoked) {
		t.Fatalf("revocation not detected (%v)", err)
	}
}

func TestOIDCValidation(t *testing.T) {
	cases := []struct {
		name    string
		alter   func(*testidp.Server)
		subject string
		want    error
	}{
		{"wrong subject", nil, "fixture-other", auth.ErrWrongOwner},
		{"wrong issuer", func(s *testidp.Server) {
			s.SetClaims(func(c map[string]any) { c["iss"] = "https://other.example.com" })
		}, "", auth.ErrInvalidLogin},
		{"wrong audience", func(s *testidp.Server) { s.SetClaims(func(c map[string]any) { c["aud"] = "unrelated-client" }) }, "", auth.ErrInvalidLogin},
		{"multiple audiences missing authorized party", func(s *testidp.Server) { s.SetClaims(func(c map[string]any) { c["aud"] = []any{c["aud"], "other"} }) }, "", auth.ErrInvalidLogin},
		{"wrong nonce", func(s *testidp.Server) { s.SetClaims(func(c map[string]any) { c["nonce"] = "unrelated-nonce" }) }, "", auth.ErrInvalidLogin},
		{"expired", func(s *testidp.Server) {
			s.SetClaims(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() })
		}, "", auth.ErrInvalidLogin},
		{"issued in future", func(s *testidp.Server) {
			s.SetClaims(func(c map[string]any) { c["iat"] = time.Now().Add(time.Hour).Unix() })
		}, "", auth.ErrInvalidLogin},
		{"bad signature", func(s *testidp.Server) { s.BreakSignature() }, "", auth.ErrInvalidLogin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, idp := provider(t)
			if tc.alter != nil {
				tc.alter(idp)
			}
			start, cookie := begin(t, p)
			grant, err := callback(p, idp.Authorization(start, tc.subject), cookie)
			if !errors.Is(err, tc.want) || grant != (auth.Grant{}) {
				t.Fatalf("expected rejection without a grant, got %v", err)
			}
		})
	}
}
func TestStateCookieBindingAndCancel(t *testing.T) {
	p, idp := provider(t)
	start, cookie := begin(t, p)
	_, otherBrowser := begin(t, p)
	canceled := idp.Cancel(start)
	for _, unbound := range []*http.Cookie{nil, otherBrowser} {
		if _, err := callback(p, canceled, unbound); !errors.Is(err, auth.ErrInvalidLogin) {
			t.Fatalf("unbound callback (%v)", err)
		}
	}
	u, _ := url.Parse(canceled)
	q := u.Query()
	q.Set("state", "unrelated-state")
	u.RawQuery = q.Encode()
	if _, err := callback(p, u.String(), cookie); !errors.Is(err, auth.ErrInvalidLogin) {
		t.Fatalf("incorrect state (%v)", err)
	}
	if _, err := callback(p, canceled, cookie); !errors.Is(err, auth.ErrCanceled) {
		t.Fatalf("cancel was not recognized (%v)", err)
	}
	if _, err := callback(p, canceled, cookie); !errors.Is(err, auth.ErrInvalidLogin) {
		t.Fatalf("replayed cancel accepted (%v)", err)
	}
}

func TestChinaEndpointsAreStaticAndRequirePresetOwner(t *testing.T) {
	c := auth.ChinaConfig()
	if c.AuthorizeURL != "https://auth.tesla.cn/oauth2/v3/authorize" || c.TokenURL != "https://auth.tesla.cn/oauth2/v3/token" ||
		c.Audience != "https://fleet-api.prd.cn.vn.cloud.tesla.cn" {
		t.Fatal("unexpected China OAuth endpoints")
	}
	if _, err := auth.New(c, nil); err == nil {
		t.Fatal("accepted missing owner or credentials")
	}
	c.Issuer = "https://auth.example.com"
	c.Subject = "example-owner"
	c.ClientID = "example-client"
	c.ClientSecret = rand.Text()
	c.RedirectURL = callbackURL
	// Construction performs no discovery or JWKS requests.
	if _, err := auth.New(c, &http.Client{Transport: offlineTransport{t}}); err != nil {
		t.Fatal(err)
	}
}

type offlineTransport struct{ t *testing.T }

func (c offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.t.Fatal("unexpected outbound request at startup")
	return nil, errors.New("offline")
}
