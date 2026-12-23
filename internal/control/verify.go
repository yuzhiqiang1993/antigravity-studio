package control

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type verifyResponse struct {
	Host      string `json:"host"`
	Since     int64  `json:"since"`
	CheckedAt int64  `json:"checked_at"`
	Verified  bool   `json:"verified"`
	RequestAt int64  `json:"request_at,omitempty"`
	Model     string `json:"model,omitempty"`
	Route     string `json:"route,omitempty"`
	SignedIn  string `json:"signed_in,omitempty"`
	ServedBy  string `json:"served_by,omitempty"`
	Relayed   bool   `json:"relayed,omitempty"`
	Strategy  string `json:"strategy,omitempty"`
}

func (c *cliContext) cmdVerify(args []string) int {
	fs := newQuietFlagSet("verify")
	q := url.Values{}
	for _, k := range []string{"host", "model", "since"} {
		fs.Func(k, "", func(v string) error { q.Add(k, v); return nil })
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || q.Get("host") == "" {
		return c.emitArgError("用法: studioctl verify --host app|ide|vscode|cli [--model ID] [--since 毫秒]")
	}
	return c.callAndEmit(http.MethodGet, pathVerify+"?"+q.Encode(), nil)
}

func maskedLogin(email string) string {
	local, domain, ok := strings.Cut(strings.TrimSpace(email), "@")
	if !ok || !model.IsValidAccountEmail(email) {
		return ""
	}
	return local[:1] + "***@" + domain
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	host := model.HostEmailKey(model.NormalizeCoreHostType(q.Get("host")))
	now := time.Now()
	since := now.Add(-24 * time.Hour).UnixMilli()
	invalid := err != nil || host == ""
	for k, vs := range q {
		if len(vs) != 1 || strings.TrimSpace(vs[0]) == "" || (k != "since" && k != "host" && k != "model") {
			invalid = true
		}
	}
	if q.Has("since") {
		since, err = strconv.ParseInt(q.Get("since"), 10, 64)
		invalid = invalid || err != nil || since < 1_000_000_000_000 || since > now.UnixMilli()
	}
	if invalid {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定客户端，起始时间应为不晚于当前时间的毫秒时间戳")
		return
	}
	out := verifyResponse{Host: host, Since: since, CheckedAt: now.UnixMilli()}
	row, err := service.LookupControlSuccess(s.studioService, host, strings.TrimSpace(q.Get("model")), since)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "ACTIVITY_UNAVAILABLE", "本机日志不可用，无法验证是否收到回复")
		return
	}
	env := Envelope{OK: true}
	if row == nil {
		env.NextActions = []string{"还没有符合条件的成功记录。等待这台客户端的下一条正常消息后，用原时间和模型复查。"}
	} else {
		out.Verified, out.RequestAt = true, row.Timestamp
		if id := model.StringOrEmpty(row.ModelID); failureModelID.MatchString(id) {
			out.Model = id
		}
		switch {
		case row.IsOfficialPassthrough:
			out.Route = "official"
			out.SignedIn = maskedLogin(model.StringOrEmpty(row.HostAccountEmail))
			out.ServedBy = maskedLogin(model.StringOrEmpty(row.RoutedAccountEmail))
			out.Relayed = row.IsRelayed
			switch strategy := model.StringOrEmpty(row.RoutingStrategy); strategy {
			case "FAILOVER_RELAY", "RESET_FIRST", "STICKY_SESSION", "ROUND_ROBIN":
				out.Strategy = strategy
			}
		case model.StringOrEmpty(row.ProviderName) != "":
			out.Route = "byok"
		default:
			out.Route = "unknown"
		}
		env.Warnings = []string{"只证明此时间范围内网关记录过成功请求，无法确认客户端界面、实际扣费或下一次选号。"}
	}
	env.Data = responseData(out)
	writeEnvelope(w, http.StatusOK, env)
}
