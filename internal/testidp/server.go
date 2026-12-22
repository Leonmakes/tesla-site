// Package testidp is a loopback-only identity provider for integration tests.
// Signing keys, credentials and authorization codes are generated for each test.
package testidp

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/auth"
)

type codeRecord struct {
	subject, nonce, redirect, challenge string
}

type Server struct {
	URL, Subject     string
	t                testing.TB
	server           *httptest.Server
	key              *ecdsa.PrivateKey
	clientID, secret string
	mu               sync.Mutex
	codes            map[string]codeRecord
	refresh          map[string]bool
	changeClaims     func(map[string]any)
	corrupt          bool
	refreshCount     int
}

func New(t testing.TB) *Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{t: t, Subject: "fixture-owner", key: key, clientID: rand.Text(), secret: rand.Text(),
		codes: map[string]codeRecord{}, refresh: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /discovery", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, 200, map[string]any{"issuer": s.URL, "jwks_uri": s.URL + "/keys"})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		key := map[string]string{"kty": "EC", "crv": "P-256", "kid": "fixture", "alg": "ES256", "use": "sig",
			"x": encode(s.key.X.FillBytes(make([]byte, 32))), "y": encode(s.key.Y.FillBytes(make([]byte, 32)))}
		respond(w, 200, map[string]any{"keys": []map[string]string{key}})
	})
	mux.HandleFunc("GET /authorize", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	s.server = httptest.NewTLSServer(mux)
	s.URL = s.server.URL
	t.Cleanup(s.server.Close)
	return s
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
func (s *Server) Config(subject, callbackURL string) auth.Config {
	return auth.Config{Issuer: s.URL, Subject: subject, ClientID: s.clientID, ClientSecret: s.secret,
		RedirectURL: callbackURL, AuthorizeURL: s.URL + "/authorize", TokenURL: s.URL + "/token",
		MetadataURL: s.URL + "/discovery", Audience: s.URL + "/fleet"}
}

type loopbackTransport struct {
	host string
	next http.RoundTripper
}

func (tr loopbackTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != tr.host {
		return nil, errors.New("outbound request outside this mock identity server")
	}
	return tr.next.RoundTrip(r)
}

func (s *Server) Client() *http.Client {
	return &http.Client{Transport: loopbackTransport{s.server.Listener.Addr().String(), s.server.Client().Transport}}
}
func (s *Server) Authorization(redirectURL, subject string) string {
	return s.visit(redirectURL, subject, "")
}
func (s *Server) Cancel(redirectURL string) string     { return s.Deny(redirectURL, "access_denied") }
func (s *Server) Deny(redirectURL, code string) string { return s.visit(redirectURL, s.Subject, code) }
func (s *Server) visit(raw, subject, decline string) string {
	s.t.Helper()
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	root, _ := url.Parse(s.URL)
	if req.URL.Scheme != root.Scheme || req.URL.Host != root.Host || req.URL.Path != "/authorize" {
		s.t.Fatal("unexpected mock authorization endpoint")
	}
	req.Header.Set("X-Test-Subject", subject)
	if decline != "" {
		req.Header.Set("X-Test-Error", decline)
	}
	client := &http.Client{Transport: s.Client().Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		s.t.Fatalf("mock authorization status %d", resp.StatusCode)
	}
	return resp.Header.Get("Location")
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	callback, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || callback.Scheme != "https" || q.Get("response_type") != "code" || q.Get("client_id") != s.clientID ||
		q.Get("state") == "" || q.Get("nonce") == "" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		http.Error(w, "invalid authorization request", 400)
		return
	}
	reply := url.Values{"state": {q.Get("state")}}
	if decline := r.Header.Get("X-Test-Error"); decline != "" {
		reply.Set("error", decline)
	} else {
		subject := r.Header.Get("X-Test-Subject")
		if subject == "" {
			subject = s.Subject
		}
		code := rand.Text()
		s.mu.Lock()
		s.codes[code] = codeRecord{subject: subject, nonce: q.Get("nonce"), redirect: q.Get("redirect_uri"), challenge: q.Get("code_challenge")}
		s.mu.Unlock()
		reply.Set("code", code)
	}
	callback.RawQuery = reply.Encode()
	http.Redirect(w, r, callback.String(), http.StatusSeeOther)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		respond(w, 400, map[string]string{"error": "invalid_request"})
		return
	}
	f := r.PostForm
	if f.Get("client_id") != s.clientID {
		respond(w, 401, map[string]string{"error": "invalid_client"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tokens := map[string]any{}
	switch f.Get("grant_type") {
	case "authorization_code":
		c, ok := s.codes[f.Get("code")]
		delete(s.codes, f.Get("code"))
		digest := sha256.Sum256([]byte(f.Get("code_verifier")))
		if !ok || encode(digest[:]) != c.challenge || c.redirect != f.Get("redirect_uri") ||
			f.Get("audience") != s.URL+"/fleet" || f.Get("client_secret") != s.secret {
			respond(w, 400, map[string]string{"error": "invalid_grant"})
			return
		}
		signed, err := s.sign(c)
		if err != nil {
			respond(w, 500, map[string]string{"error": "server_error"})
			return
		}
		tokens["id_token"] = signed
	case "refresh_token":
		s.refreshCount++
		if !s.refresh[f.Get("refresh_token")] {
			respond(w, 400, map[string]string{"error": "invalid_grant"})
			return
		}
		delete(s.refresh, f.Get("refresh_token"))
	default:
		respond(w, 400, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	refresh := rand.Text()
	s.refresh[refresh] = true
	tokens["refresh_token"] = refresh
	tokens["access_token"] = rand.Text()
	tokens["token_type"] = "Bearer"
	tokens["expires_in"] = 3600
	respond(w, 200, tokens)
}

func (s *Server) sign(c codeRecord) (string, error) {
	now := time.Now()
	claims := map[string]any{"iss": s.URL, "sub": c.subject, "aud": s.clientID, "nonce": c.nonce, "exp": now.Add(time.Hour).Unix(), "iat": now.Unix()}
	if s.changeClaims != nil {
		s.changeClaims(claims)
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": "fixture", "typ": "JWT"})
	payload := encode(header) + "." + encode(body)
	digest := sha256.Sum256([]byte(payload))
	r, v, err := ecdsa.Sign(rand.Reader, s.key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	v.FillBytes(sig[32:])
	if s.corrupt {
		sig[0] ^= 1
	}
	return payload + "." + encode(sig), nil
}
func (s *Server) SetClaims(fn func(map[string]any)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changeClaims = fn
}
func (s *Server) BreakSignature()   { s.mu.Lock(); defer s.mu.Unlock(); s.corrupt = true }
func (s *Server) Revoke()           { s.mu.Lock(); defer s.mu.Unlock(); clear(s.refresh) }
func (s *Server) RefreshCount() int { s.mu.Lock(); defer s.mu.Unlock(); return s.refreshCount }
