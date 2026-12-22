// Package siteui renders the login and authenticated pages on the server.
package siteui

import (
	"embed"
	"html/template"
	"io"
	"strconv"
	"time"

	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

// Owner is populated only after the HTTP handler has validated a site session.
type Owner struct {
	Status    store.Status
	Settings  store.Settings
	History   []store.Record
	CSRF      string
	Mobile    bool
	Telemetry vehicle.Records
	Summary   vehicle.MonthlySummary
	Period    string
}

type loginMessage struct {
	Title, Detail, Action string
}

var loginStates = map[string]loginMessage{
	"normal":                {"用特斯拉账号登录", "只有预设车主可以查看这辆车的私有记录。", "用特斯拉账号登录"},
	"wrong_account":         {"账号不匹配", "请使用站点预设的车主账号重新授权。", "更换账号"},
	"authorization_expired": {"采集授权失效", "网站会话有效时仍可查看已有历史。要恢复采集，请重新授权。", "重新授权"},
	"disabled":              {"开发者应用未启用", "目前开放示例数据。车主配置完成后，本站将开放登录。", ""},
	"canceled":              {"已取消授权", "你在特斯拉页面取消了授权，可以重新登录或浏览示例。", "重新登录"},
	"session_expired":       {"网站会话已过期", "请重新登录以查看私有历史和站内设置。", "重新登录"},
	"invalid":               {"登录验证未通过", "请从本站重新发起登录。", "重新登录"},
}

var ruleLabels = map[string]string{
	"charge_complete": "充电完成", "tire_pressure": "胎压偏低", "unsecured": "停车未锁或未关好",
	"software_update": "有新软件版本", "parking_drain": "停车掉电偏多",
	"authorization": "授权快到期", "weekly_summary": "每周小结",
}

//go:embed *.html
var source embed.FS

var chinaTime = time.FixedZone("UTC+8", 8*60*60)

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"fen": func(v *int64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatInt(*v, 10)
	},
	"kilo":          func(v int64) string { return strconv.FormatFloat(float64(v)/1000, 'f', -1, 64) },
	"date":          func(v time.Time) string { return v.In(chinaTime).Format("2006-01-02 15:04") },
	"rules":         store.RuleIDs,
	"trackBounds":   trackBounds,
	"segmentPoints": segmentPoints,
	"stateLabel":    StateLabel,
	"yuan":          func(fen int64) string { return strconv.FormatFloat(float64(fen)/100, 'f', 2, 64) },
	"whPerKm": func(value *float64) string {
		if value == nil {
			return "暂无数据"
		}
		return strconv.FormatFloat(*value, 'f', 2, 64) + " Wh/km"
	},
	"ruleLabel": func(key string) string { return ruleLabels[key] },
}).ParseFS(source, "*.html"))

func RenderLogin(w io.Writer, state string, enabled bool) error {
	if state == "" || state == "normal" {
		state = "normal"
		if !enabled {
			state = "disabled"
		}
	}
	message, ok := loginStates[state]
	if !ok {
		message = loginStates["invalid"]
	}
	if !enabled {
		message.Action = ""
	}
	return pages.ExecuteTemplate(w, "login.html", message)
}

func RenderOwner(w io.Writer, model Owner) error {
	return pages.ExecuteTemplate(w, "owner.html", model)
}
