// Package auth verifies the identity provider's authorization-code flow. It never
// creates a site session or writes credentials; callers can do so after Callback.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var (
	ErrInvalidLogin = errors.New("invalid or expired login")
	ErrWrongOwner   = errors.New("account is not the configured owner")
	ErrCanceled     = errors.New("authorization canceled")
	ErrProvider     = errors.New("identity provider unavailable")
	ErrAppDisabled  = errors.New("developer application unavailable")
	ErrRevoked      = errors.New("authorization requires renewal")
)

type Config struct {
	Issuer, Subject, ClientID, ClientSecret, RedirectURL string
	AuthorizeURL, TokenURL, MetadataURL, Audience        string
}

// ChinaConfig returns public protocol endpoints only. The expected issuer and
// subject must be provisioned by the owner, never learned from a first login.
func ChinaConfig() Config {
	return Config{
		AuthorizeURL: "https://auth.tesla.cn/oauth2/v3/authorize",
		TokenURL:     "https://auth.tesla.cn/oauth2/v3/token",
		MetadataURL:  "https://auth.tesla.cn/oauth2/v3/thirdparty/.well-known/openid-configuration",
		Audience:     "https://fleet-api.prd.cn.vn.cloud.tesla.cn",
	}
}

type Grant struct {
	RefreshToken string
	ExpiresAt    time.Time // Expiry of the access token, used to schedule the next refresh.
}

type Provider struct {
	cfg        Config
	client     *http.Client
	pendingMu  sync.Mutex
	pending    map[string]handshake
	verifierMu sync.Mutex
	verifier   *oidc.IDTokenVerifier
}

type handshake struct {
	state, nonce, pkce string
	expires            time.Time
}

const (
	flowCookie = "__Host-vehicle-flow"
	flowTTL    = 10 * time.Minute
	scopes     = "openid offline_access vehicle_device_data vehicle_location"
)

func New(c Config, client *http.Client) (*Provider, error) {
	if c.Subject == "" || c.ClientID == "" || c.ClientSecret == "" || c.Audience == "" {
		return nil, errors.New("incomplete OAuth configuration")
	}
	for _, endpoint := range []string{c.Issuer, c.AuthorizeURL, c.TokenURL, c.MetadataURL, c.RedirectURL} {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
			return nil, errors.New("expected an absolute HTTPS endpoint")
		}
	}
	var transport http.RoundTripper
	if client != nil {
		transport = client.Transport
	}
	// No redirects: credentials may only be posted to the configured endpoint.
	httpClient := &http.Client{Transport: transport, Timeout: 12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Provider{cfg: c, client: httpClient, pending: make(map[string]handshake)}, nil
}

func flow(value string, age int) *http.Cookie {
	return &http.Cookie{Name: flowCookie, Value: value, Path: "/", Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: age}
}

func (p *Provider) Begin(w http.ResponseWriter, r *http.Request) error {
	browser, state, nonce := rand.Text(), rand.Text(), rand.Text()
	pkce := oauth2.GenerateVerifier()
	now := time.Now()
	p.pendingMu.Lock()
	for id, h := range p.pending {
		if !h.expires.After(now) {
			delete(p.pending, id)
		}
	}
	if old, err := r.Cookie(flowCookie); err == nil {
		delete(p.pending, old.Value)
	}
	if len(p.pending) >= 1024 {
		p.pendingMu.Unlock()
		return ErrProvider
	}
	p.pending[browser] = handshake{state: state, nonce: nonce, pkce: pkce, expires: now.Add(flowTTL)}
	p.pendingMu.Unlock()
	u, _ := url.Parse(p.cfg.AuthorizeURL)
	q := url.Values{
		"client_id": {p.cfg.ClientID}, "redirect_uri": {p.cfg.RedirectURL}, "response_type": {"code"},
		"scope": {scopes}, "state": {state}, "nonce": {nonce},
		"code_challenge": {oauth2.S256ChallengeFromVerifier(pkce)}, "code_challenge_method": {"S256"},
		"require_requested_scopes": {"true"},
	}
	u.RawQuery = q.Encode()
	http.SetCookie(w, flow(browser, int(flowTTL.Seconds())))
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
	return nil
}

func (p *Provider) consume(r *http.Request) (handshake, error) {
	cookie, err := r.Cookie(flowCookie)
	if err != nil {
		return handshake{}, ErrInvalidLogin
	}
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()
	h, ok := p.pending[cookie.Value]
	state := r.URL.Query()["state"]
	if !ok || !h.expires.After(time.Now()) || len(state) != 1 || subtle.ConstantTimeCompare([]byte(h.state), []byte(state[0])) != 1 {
		return handshake{}, ErrInvalidLogin
	}
	delete(p.pending, cookie.Value)
	return h, nil
}

func (p *Provider) Callback(w http.ResponseWriter, r *http.Request) (Grant, error) {
	h, err := p.consume(r)
	if err != nil {
		return Grant{}, err
	}
	http.SetCookie(w, flow("", -1))
	q := r.URL.Query()
	if q.Has("error") {
		if len(q["error"]) == 1 && !q.Has("code") {
			switch q.Get("error") {
			case "access_denied":
				return Grant{}, ErrCanceled
			case "invalid_client", "unauthorized_client":
				return Grant{}, ErrAppDisabled
			case "login_required", "consent_required":
				return Grant{}, ErrRevoked
			}
		}
		return Grant{}, ErrInvalidLogin
	}
	if len(q["code"]) != 1 || q.Get("code") == "" {
		return Grant{}, ErrInvalidLogin
	}
	reply, err := p.exchange(r.Context(), url.Values{"grant_type": {"authorization_code"},
		"code": {q.Get("code")}, "redirect_uri": {p.cfg.RedirectURL}, "code_verifier": {h.pkce},
		"audience": {p.cfg.Audience}, "client_secret": {p.cfg.ClientSecret}})
	if err != nil {
		return Grant{}, err
	}
	if reply.IDToken == "" {
		return Grant{}, ErrInvalidLogin
	}
	checker, err := p.checker(r.Context())
	if err != nil {
		return Grant{}, err
	}
	token, err := checker.Verify(r.Context(), reply.IDToken)
	if err != nil || subtle.ConstantTimeCompare([]byte(token.Nonce), []byte(h.nonce)) != 1 ||
		token.IssuedAt.IsZero() || token.IssuedAt.After(time.Now().Add(time.Minute)) {
		return Grant{}, ErrInvalidLogin
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
	}
	if err := token.Claims(&claims); err != nil ||
		((len(token.Audience) > 1 || claims.AuthorizedParty != "") && claims.AuthorizedParty != p.cfg.ClientID) {
		return Grant{}, ErrInvalidLogin
	}
	if token.Subject != p.cfg.Subject {
		return Grant{}, ErrWrongOwner
	}
	return reply.grant(), nil
}

type tokenReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ExpiresIn    int64  `json:"expires_in"`
	ErrorCode    string `json:"error"`
}

func (t tokenReply) grant() Grant {
	return Grant{RefreshToken: t.RefreshToken, ExpiresAt: time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)}
}

func (p *Provider) Refresh(ctx context.Context, old string) (Grant, error) {
	if old == "" {
		return Grant{}, ErrRevoked
	}
	reply, err := p.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {old}})
	if err != nil {
		return Grant{}, err
	}
	return reply.grant(), nil
}

func (p *Provider) exchange(ctx context.Context, params url.Values) (tokenReply, error) {
	params.Set("client_id", p.cfg.ClientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.TokenURL, strings.NewReader(params.Encode()))
	if err != nil {
		return tokenReply{}, ErrProvider
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return tokenReply{}, ErrProvider
	}
	defer resp.Body.Close()
	var tokens tokenReply
	if err := json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&tokens); err != nil {
		return tokenReply{}, ErrProvider
	}
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
			switch tokens.ErrorCode {
			case "invalid_client", "unauthorized_client":
				return tokenReply{}, ErrAppDisabled
			case "invalid_grant", "login_required", "consent_required":
				if params.Get("grant_type") == "refresh_token" {
					return tokenReply{}, ErrRevoked
				}
				return tokenReply{}, ErrInvalidLogin
			}
		}
		return tokenReply{}, ErrProvider
	}
	if tokens.RefreshToken == "" || tokens.AccessToken == "" || tokens.ExpiresIn <= 0 || tokens.ExpiresIn > 365*86400 {
		return tokenReply{}, ErrProvider
	}
	return tokens, nil
}

// Resolve only the configured discovery document. Neither an unverified token
// nor an inbound request can select the issuer or the key-set destination.
func (p *Provider) checker(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	p.verifierMu.Lock()
	defer p.verifierMu.Unlock()
	if p.verifier != nil {
		return p.verifier, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.MetadataURL, nil)
	if err != nil {
		return nil, ErrProvider
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, ErrProvider
	}
	defer resp.Body.Close()
	var discovery struct {
		Issuer string `json:"issuer"`
		JWKS   string `json:"jwks_uri"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&discovery) != nil ||
		discovery.Issuer != p.cfg.Issuer {
		return nil, ErrProvider
	}
	keys, err := url.Parse(discovery.JWKS)
	if err != nil || keys.Scheme != "https" || keys.Host != req.URL.Host || keys.User != nil || keys.Fragment != "" {
		return nil, ErrProvider
	}
	keysCtx := oidc.ClientContext(context.Background(), p.client)
	p.verifier = oidc.NewVerifier(p.cfg.Issuer, oidc.NewRemoteKeySet(keysCtx, keys.String()), &oidc.Config{
		ClientID: p.cfg.ClientID, SupportedSigningAlgs: []string{oidc.RS256, oidc.ES256},
	})
	return p.verifier, nil
}
