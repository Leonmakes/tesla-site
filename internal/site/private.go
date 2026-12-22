package site

import (
	"crypto/hmac"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Leonmakes/tesla-site/internal/siteui"
	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

func (s *Server) owner(w http.ResponseWriter, r *http.Request, session string) {
	ctx := r.Context()
	st, err := s.db.Status(ctx)
	if err != nil {
		failed(w)
		return
	}
	settings, err := s.db.Settings(ctx)
	if err != nil {
		failed(w)
		return
	}
	period, err := periodFromRequest(r, vehicle.ReportMonthKey(s.now()))
	if err != nil {
		http.Error(w, "请选择有效的日期或月份", http.StatusBadRequest)
		return
	}
	page, err := s.db.OwnerRecords(ctx, period.date, period.end())
	if err != nil {
		failed(w)
		return
	}
	summary, err := period.summary(page.Report)
	if err != nil {
		failed(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "same-origin")
	err = siteui.RenderOwner(w, siteui.Owner{
		Status: st, Settings: settings, CSRF: s.csrf(session), Mobile: r.URL.Path == "/owner/mobile",
		History: page.History, Telemetry: page.Telemetry, Summary: summary, Period: period.key,
	})
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
func (s *Server) privateRead(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var val any
	var err error
	switch path := r.URL.Path; path {
	case "/api/private/status":
		var st store.Status
		st, err = s.db.Status(ctx)
		val = struct {
			Session string `json:"session"`
			store.Status
		}{"valid", st}
	case "/api/private/history":
		val, err = s.db.History(ctx)
	case "/api/private/trips", "/api/private/charges", "/api/private/parking", "/api/private/timeline", "/api/private/summary":
		val, err = s.telemetryRead(r)
		if errors.Is(err, errPeriod) {
			http.Error(w, "请选择有效的日期或月份", http.StatusBadRequest)
			return
		}
	case "/api/private/settings":
		val, err = s.db.Settings(ctx)
	case "/api/private/export/all.json", "/api/private/export/trips.csv", "/api/private/export/charges.csv":
		name := strings.TrimPrefix(path, "/api/private/export/")
		format := name
		if name == "all.json" {
			format = "json"
			w.Header().Set("Content-Type", "application/json")
		} else {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		if err := s.db.Export(ctx, w, format); err != nil {
			panic(http.ErrAbortHandler)
		}
		return
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		failed(w)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(val); err != nil {
		panic(http.ErrAbortHandler)
	}
}

func money(form url.Values, key string) (*int64, error) {
	if len(form[key]) != 1 {
		return nil, store.ErrInvalid
	}
	raw := form.Get(key)
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return nil, store.ErrInvalid
	}
	return &n, nil
}

func settings(form url.Values) (store.Settings, error) {
	var v store.Settings
	var err error
	if v.HomeFenPerKWh, err = money(form, "home_fen_per_kwh"); err != nil {
		return v, err
	}
	if v.PublicFenPerKWh, err = money(form, "public_fen_per_kwh"); err != nil {
		return v, err
	}
	if len(form["quiet_start"]) != 1 || len(form["quiet_end"]) != 1 {
		return v, store.ErrInvalid
	}
	v.QuietStart = form.Get("quiet_start")
	v.QuietEnd = form.Get("quiet_end")
	v.Rules = map[string]bool{}
	for _, rule := range form["rules"] {
		v.Rules[rule] = true
	}
	return v, nil
}

func (s *Server) write(w http.ResponseWriter, r *http.Request, session string) {
	// The per-session CSRF token must come from the body of a same-origin form.
	if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin {
		http.Error(w, "请求来源无效", http.StatusForbidden)
		return
	}
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || content != "application/x-www-form-urlencoded" {
		http.Error(w, "表单格式无效", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单格式无效", http.StatusBadRequest)
		return
	}
	form := r.PostForm
	if len(form["csrf"]) != 1 || !hmac.Equal([]byte(form.Get("csrf")), []byte(s.csrf(session))) {
		http.Error(w, "表单验证失败", http.StatusForbidden)
		return
	}
	dest := "/owner/"
	switch r.URL.Path {
	case "/logout":
		err = s.db.Logout(r.Context(), session)
		if err == nil {
			c := ownerCookie("", -1)
			http.SetCookie(w, c)
			c.Name = loginHint
			http.SetCookie(w, c)
			dest = "/demo/"
		}
	case "/api/private/settings":
		var v store.Settings
		v, err = settings(form)
		if err == nil {
			err = s.db.SaveSettings(r.Context(), v)
		}
	case "/api/private/payment":
		var paid *int64
		paid, err = money(form, "paid_fen")
		if len(form["id"]) != 1 || form.Get("id") == "" {
			err = store.ErrInvalid
		}
		if err == nil {
			err = s.db.SetPayment(r.Context(), form.Get("id"), paid)
		}
	}
	switch {
	case errors.Is(err, store.ErrInvalid):
		http.Error(w, "设置值无效", http.StatusBadRequest)
	case errors.Is(err, store.ErrNotFound):
		http.NotFound(w, r)
	case err != nil:
		failed(w)
	default:
		http.Redirect(w, r, dest, http.StatusSeeOther)
	}
}
