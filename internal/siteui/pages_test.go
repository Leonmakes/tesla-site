package siteui

import (
	"html"
	"strings"
	"testing"
	"time"

	"github.com/Leonmakes/tesla-site/internal/store"
)

func TestLoginStates(t *testing.T) {
	cases := []struct {
		state, want     string
		enabled, action bool
	}{
		{"normal", "用特斯拉账号登录", true, true},
		{"wrong_account", "账号不匹配", true, true},
		{"authorization_expired", "采集授权失效", true, true},
		{"disabled", "开发者应用未启用", false, false},
		{"canceled", "已取消授权", true, true},
		{"session_expired", "网站会话已过期", true, true},
		{"", "开发者应用未启用", false, false},
		{"<unrecognized-state>", "登录验证未通过", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.state, func(t *testing.T) {
			var w strings.Builder
			if err := RenderLogin(&w, tc.state, tc.enabled); err != nil {
				t.Fatal(err)
			}
			body := w.String()
			if !strings.Contains(body, tc.want) || strings.Contains(body, "/api/private/") || strings.Contains(body, "<unrecognized-state>") {
				t.Error("unexpected login state or private controls")
			}
			if strings.Contains(body, `href="/auth/start"`) != tc.action {
				t.Error("unexpected login action")
			}
		})
	}
}

func TestOwnerEscapedHistoryAndForms(t *testing.T) {
	place := `桥亭 <一> & "东"`
	chargeID := `充电"&<一>`
	stamp := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	zero := int64(0)
	model := Owner{
		CSRF: "csrf-for-this-form", Mobile: true,
		Status:   store.Status{Authorization: "reauthorize", Push: "unknown"},
		Settings: store.Settings{HomeFenPerKWh: &zero, Rules: map[string]bool{"tire_pressure": true}, QuietStart: "23:00", QuietEnd: "07:00"},
		History:  []store.Record{{ID: chargeID, Place: place, Kind: "charge", EnergyWh: 15670, Start: stamp, End: stamp.Add(time.Hour)}},
	}
	var w strings.Builder
	if err := RenderOwner(&w, model); err != nil {
		t.Fatal(err)
	}
	body := w.String()
	for _, want := range []string{
		"<h1>手机概览</h1>", "网站会话", "已登录", "特斯拉授权", "已失效", "车辆推送", "状态未知", "你仍可查看和导出已有历史",
		html.EscapeString(place), `name="id" value="` + html.EscapeString(chargeID) + `"`,
		"2026-12-11 00:00", "15.67 kWh", `name="home_fen_per_kwh" value="0"`,
		`name="public_fen_per_kwh" value=""`, `value="tire_pressure" checked`, `action="/logout"`,
		`action="/api/private/settings"`, `action="/api/private/payment"`,
		`href="/api/private/export/all.json"`, `href="/api/private/export/trips.csv"`, `href="/api/private/export/charges.csv"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, key := range store.RuleIDs() {
		if ruleLabels[key] == "" || !strings.Contains(body, `name="rules" value="`+key+`"`) {
			t.Errorf("missing labeled checkbox for %s", key)
		}
	}
	if strings.Contains(body, place) || strings.Contains(body, chargeID) {
		t.Error("raw private text appeared in HTML")
	}
	if strings.Count(body, `method="post"`) != 3 || strings.Count(body, `name="csrf" value="csrf-for-this-form"`) != 3 {
		t.Error("each action must use a POST form with a session CSRF token")
	}
}

func TestOwnerWithNoHistory(t *testing.T) {
	var w strings.Builder
	if err := RenderOwner(&w, Owner{}); err != nil {
		t.Fatal(err)
	}
	body := w.String()
	if !strings.Contains(body, "暂无车主历史记录") || strings.Contains(body, `name="paid_fen"`) {
		t.Error("empty private history should not offer a payment edit")
	}
}
