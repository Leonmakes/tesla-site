package site

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Leonmakes/tesla-site/internal/auth"
	"github.com/Leonmakes/tesla-site/internal/siteui"
	"github.com/Leonmakes/tesla-site/internal/store"
)

const sessionCookie = "__Host-owner"

// An identical, non-identifying hint lets the login page explain an expiry
// after the browser has already removed the actual 30-day credential.
const loginHint = "__Host-previous-login"

type Server struct {
	demo       fs.FS
	publicRoot io.Closer
	db         *store.Store
	provider   *auth.Provider
	origin     string
	csrfKey    []byte
	clock      func() time.Time
}

func (s *Server) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

func method(w http.ResponseWriter, r *http.Request, allowed string) bool {
	if r.Method == allowed {
		return true
	}
	w.Header().Set("Allow", allowed)
	http.Error(w, "请求方法不支持", http.StatusMethodNotAllowed)
	return false
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	path := r.URL.Path
	switch {
	case path == "/demo":
		http.Redirect(w, r, "/demo/", http.StatusPermanentRedirect)
	case strings.HasPrefix(path, "/demo/"):
		s.public(w, r)
	case path == "/auth/start" || path == "/auth/callback":
		if method(w, r, "GET") {
			s.authorize(w, r)
		}
	case path == "/" || path == "/login" || path == "/logout" || path == "/owner" || strings.HasPrefix(path, "/owner/") || path == "/api/private" || strings.HasPrefix(path, "/api/private/"):
		s.routeSession(w, r)
	default:
		http.NotFound(w, r)
	}
}

var artName = regexp.MustCompile(`^assets/art-(?:island|cake)-(?:overview|trips|map|charging|battery|stats|alerts|about|login)\.webp$`)

// Allow only names produced by web/build.mjs. This route does not consult the
// session or the database, including when the browser sends an owner cookie.
func (s *Server) public(w http.ResponseWriter, r *http.Request) {
	if r.Method != "HEAD" && !method(w, r, "GET") {
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/demo/")
	if name == "" {
		name = "index.html"
	}
	switch name {
	case "index.html", "trips.html", "map.html", "charging.html", "battery.html", "stats.html", "alerts.html", "about.html", "login.html", "mobile.html",
		"assets/styles.css", "assets/driving.css", "assets/insights.css", "assets/themes.css", "assets/theme.js", "assets/data.js", "assets/app.js", "assets/car3d.js", "assets/car-model-y-2025.js", "assets/car-model-y-2020.js", "assets/car-model-3-2024.js", "assets/car-model-3-2017.js", "assets/mark.svg":
	default:
		if !artName.MatchString(name) {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "public, no-cache")
	// ServeContent also supports a direct request for index.html without issuing
	// the generic file server's index canonicalization redirect.
	f, err := s.demo.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		failed(w)
		return
	}
	http.ServeContent(w, r, name, info.ModTime(), rs)
}

func (s *Server) session(r *http.Request) (string, bool, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return "", false, nil
	}
	if s.db == nil || len(cookie.Value) != 43 {
		return cookie.Value, false, nil
	}
	ok, err := s.db.Session(r.Context(), cookie.Value, s.now())
	return cookie.Value, ok, err
}

func (s *Server) routeSession(w http.ResponseWriter, r *http.Request) {
	session, valid, err := s.session(r)
	if err != nil {
		failed(w)
		return
	}
	path := r.URL.Path
	if path == "/" || path == "/login" {
		if !method(w, r, "GET") {
			return
		}
		state := r.URL.Query().Get("state")
		if path == "/" {
			dest := "/demo/"
			if valid {
				dest = "/owner/"
			}
			http.Redirect(w, r, dest, http.StatusSeeOther)
			return
		}
		if s.provider == nil {
			state = "disabled"
		} else if state == "" && valid {
			http.Redirect(w, r, "/owner/", http.StatusSeeOther)
			return
		} else if state == "" && !valid && previousLogin(r, session) {
			state = "session_expired"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := siteui.RenderLogin(w, state, s.provider != nil); err != nil {
			failed(w)
		}
		return
	}
	if !valid {
		if strings.HasPrefix(path, "/owner") {
			dest := "/login"
			if previousLogin(r, session) {
				dest += "?state=session_expired"
			}
			http.Redirect(w, r, dest, http.StatusSeeOther)
		} else {
			http.Error(w, "需要车主会话", http.StatusUnauthorized)
		}
		return
	}
	switch path {
	case "/owner", "/owner/", "/owner/mobile":
		if method(w, r, "GET") {
			s.owner(w, r, session)
		}
	case "/logout", "/api/private/payment", "/api/private/settings":
		if path == "/api/private/settings" && r.Method == "GET" {
			s.privateRead(w, r)
			return
		}
		if method(w, r, "POST") {
			s.write(w, r, session)
		}
	default:
		if method(w, r, "GET") {
			s.privateRead(w, r)
		}
	}
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	if s.provider == nil {
		http.Redirect(w, r, "/login?state=disabled", http.StatusSeeOther)
		return
	}
	if r.URL.Path == "/auth/start" {
		if err := s.provider.Begin(w, r); err != nil {
			failed(w)
		}
		return
	}
	grant, err := s.provider.Callback(w, r)
	if err != nil {
		state := "invalid"
		switch {
		case errors.Is(err, auth.ErrWrongOwner):
			state = "wrong_account"
		case errors.Is(err, auth.ErrCanceled):
			state = "canceled"
		case errors.Is(err, auth.ErrAppDisabled):
			state = "disabled"
		case errors.Is(err, auth.ErrRevoked):
			state = "authorization_expired"
		}
		http.Redirect(w, r, "/login?state="+state, http.StatusSeeOther)
		return
	}
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		failed(w)
		return
	}
	session := base64.RawURLEncoding.EncodeToString(buf[:])
	now := s.now()
	if err := s.db.Login(r.Context(), session, grant.RefreshToken, grant.ExpiresAt, now); err != nil {
		failed(w)
		return
	}
	cookie := ownerCookie(session, int(store.SessionLifetime/time.Second))
	cookie.Expires = now.Add(store.SessionLifetime)
	http.SetCookie(w, cookie)
	hint := ownerCookie("1", int(2*store.SessionLifetime/time.Second))
	hint.Name = loginHint
	http.SetCookie(w, hint)
	http.Redirect(w, r, "/owner/", http.StatusSeeOther)
}

func previousLogin(r *http.Request, session string) bool {
	hint, err := r.Cookie(loginHint)
	return session != "" || (err == nil && hint.Value == "1")
}

func ownerCookie(value string, age int) *http.Cookie {
	return &http.Cookie{Name: sessionCookie, Value: value, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/", MaxAge: age}
}

func (s *Server) csrf(session string) string {
	mac := hmac.New(sha256.New, s.csrfKey)
	mac.Write([]byte(session))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func failed(w http.ResponseWriter) {
	http.Error(w, "站点暂时不可用", http.StatusServiceUnavailable)
}

func (s *Server) Refresh(ctx context.Context) error {
	if s.provider == nil {
		return nil
	}
	return s.db.RefreshDue(ctx, s.now(), func(ctx context.Context, old string) (string, time.Time, error) {
		grant, err := s.provider.Refresh(ctx, old)
		if errors.Is(err, auth.ErrRevoked) {
			err = store.ErrReauthorize
		}
		return grant.RefreshToken, grant.ExpiresAt, err
	})
}
