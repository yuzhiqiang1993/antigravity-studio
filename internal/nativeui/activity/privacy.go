package activity

import (
	"bytes"
	"cmp"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const redacted = "[REDACTED]"

var (
	secretField = regexp.MustCompile(`(?i)(?:authorization|cookie|access[_-]?token|refresh[_-]?token|auth[_-]?token|id[_-]?token|api[_-]?key|client[_-]?secret|password|passphrase|credential|private[_-]?key|secret|^token$|^key$|^x-.*-(?:token|key|auth|signature)$|^auth$|^bearer$|^session[_-]?cookie$|^passwd$)`)
	safeToken   = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,128}$`)
	geminiPath  = regexp.MustCompile(`^/(v1beta|v1)/models/[^/]+:(generateContent|streamGenerateContent)$`)
)

func clean(raw string) string { return kit.SafeMessage(raw) }

func redact(raw string) string {
	if raw == "" {
		return ""
	}
	trim := strings.TrimSpace(raw)
	if !(strings.HasPrefix(trim, "{") || strings.HasPrefix(trim, "[")) || !json.Valid([]byte(trim)) {
		return clean(raw)
	}
	return string(safeJSON([]byte(trim), 0))
}

// 逐层处理对象、数组和二次编码的 JSON，不将计费数字转为浮点数。
func safeJSON(raw json.RawMessage, depth int) json.RawMessage {
	masked := json.RawMessage(`"[REDACTED]"`)
	if depth > 48 || len(raw) == 0 {
		return masked
	}
	switch raw[0] {
	case '{':
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil {
			return masked
		}
		changed := false
		for k, v := range fields {
			switch {
			case clean(k) == redacted:
				delete(fields, k)
			case secretField.MatchString(k):
				fields[k] = masked
			default:
				fields[k] = safeJSON(v, depth+1)
			}
			changed = changed || !bytes.Equal(fields[k], v)
		}
		if !changed {
			return raw
		}
		out, err := json.Marshal(fields)
		if err != nil {
			return masked
		}
		return out
	case '[':
		var arr []json.RawMessage
		if json.Unmarshal(raw, &arr) != nil {
			return masked
		}
		changed := false
		for i, v := range arr {
			arr[i] = safeJSON(v, depth+1)
			changed = changed || !bytes.Equal(arr[i], v)
		}
		if !changed {
			return raw
		}
		out, err := json.Marshal(arr)
		if err != nil {
			return masked
		}
		return out
	case '"':
		var str string
		if json.Unmarshal(raw, &str) != nil {
			return masked
		}
		original := str
		trim := bytes.TrimSpace([]byte(str))
		if len(trim) > 0 && (trim[0] == '{' || trim[0] == '[' || trim[0] == '"') && json.Valid(trim) {
			safe := safeJSON(trim, depth+1)
			if bytes.Equal(trim, safe) {
				return raw
			}
			str = string(safe)
		} else {
			str = clean(str)
		}
		if str == original {
			return raw
		}
		out, _ := json.Marshal(str)
		return out
	}
	return raw
}

func safePayload(p *model.ActivityPayload) *model.ActivityPayload {
	out := *p
	out.LogID = clean(out.LogID)
	for _, field := range []**string{&out.RequestHeadersJSON, &out.ResponseHeadersJSON, &out.RequestBody, &out.ResponseBody} {
		if *field != nil {
			*field = new(redact(**field))
		}
	}
	return &out
}

func withoutQuery(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

func method(raw string) string {
	switch strings.ToUpper(raw) {
	case "POST", "GET", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
		return strings.ToUpper(raw)
	}
	return "POST"
}

func pathKind(raw string) string {
	path := withoutQuery(raw)
	switch path {
	case "/", "/health", "/healthz", "/v1/chat/completions", "/v1/responses", "/v1/messages", "/v1/models", "/v1beta/models",
		"/v1internal:generateContent", "/v1internal:streamGenerateContent", "/v1internal:fetchAvailableModels",
		"/studio/session-title", "/studio/prompt-optimize", "/studio/prompt-prediction":
		return path
	}
	if sub := geminiPath.FindStringSubmatch(path); sub != nil {
		return "/" + sub[1] + "/models/:model:" + sub[2]
	}
	return "custom"
}

func (a *screen) path(raw string) string {
	if a.Private {
		if kind := pathKind(raw); kind != "custom" {
			return kind
		}
		return "•••"
	}
	return clean(withoutQuery(raw))
}

func enum(raw string) string {
	if !safeToken.MatchString(raw) || clean(raw) != raw {
		return ""
	}
	return raw
}

func safeByok(info *byokInfo) *byokInfo {
	if info == nil || info.Posts <= 0 || info.Rounds < 0 || info.Reports < 0 {
		return nil
	}
	out := *info
	out.Reasons = nil
	for _, reason := range info.Reasons {
		if retryKeys[reason] != "" {
			out.Reasons = append(out.Reasons, reason)
		}
	}
	if info.Prefix != nil {
		prefix := *info.Prefix
		if resetKeys[prefix.Reset] == "" {
			prefix.Reset = ""
		}
		out.Prefix = &prefix
	}
	return &out
}

// 诊断文件用白名单投影。账号、请求/会话 ID、上下文、错误正文、工具目标和自定义路径均不参与序列化。
type diagnostic struct {
	Schema    string `json:"schema"`
	Timestamp string `json:"timestamp,omitempty"`
	Route     struct {
		Method   string `json:"method"`
		Path     string `json:"path_kind"`
		Client   string `json:"client_source"`
		Official bool   `json:"is_official"`
		Relayed  bool   `json:"is_relayed"`
		Subagent bool   `json:"is_subagent"`
		Strategy string `json:"routing_strategy,omitempty"`
	} `json:"protocol_route"`
	Model struct {
		Requested     string `json:"requested,omitempty"`
		Provider      string `json:"provider_model,omitempty"`
		Upstream      string `json:"upstream_model,omitempty"`
		Response      string `json:"response_model,omitempty"`
		RequestedTier string `json:"requested_service_tier,omitempty"`
		ResponseTier  string `json:"response_service_tier,omitempty"`
	} `json:"model"`
	Status struct {
		HTTP    int    `json:"http_status"`
		Retries int    `json:"retry_count"`
		Source  string `json:"error_source,omitempty"`
		Failure string `json:"failure_kind,omitempty"`
	} `json:"status"`
	Timing struct {
		Duration   int64    `json:"duration_ms"`
		First      *int64   `json:"first_token_ms,omitempty"`
		Generation *int64   `json:"generation_duration_ms,omitempty"`
		Speed      *float64 `json:"tokens_per_second,omitempty"`
		Version    *int     `json:"speed_metrics_version,omitempty"`
		Reason     string   `json:"speed_unmeasurable_reason,omitempty"`
		Stalls     int      `json:"stall_count,omitempty"`
	} `json:"timing"`
	Usage struct {
		Input        *int                    `json:"input_tokens,omitempty"`
		Output       *int                    `json:"output_tokens,omitempty"`
		Reasoning    *int                    `json:"reasoning_tokens,omitempty"`
		CacheRead    *int                    `json:"cache_read_tokens,omitempty"`
		CacheWrite   *int                    `json:"cache_write_tokens,omitempty"`
		Unattributed *int                    `json:"unattributed_tokens,omitempty"`
		Total        *int                    `json:"total_tokens,omitempty"`
		CacheRate    *float64                `json:"cache_hit_rate_pct"`
		Complete     *bool                   `json:"usage_complete,omitempty"`
		Generations  []model.GenerationUsage `json:"generations,omitempty"`
	} `json:"usage"`
	BYOK *byokInfo `json:"byok_diagnostics,omitempty"`
}

func diagnostics(r *record) ([]byte, error) {
	d := diagnostic{Schema: "antigravity-studio/sanitized-activity-diagnostic/v1", BYOK: safeByok(r.meta.BYOK)}
	if r.Timestamp > 0 {
		d.Timestamp = time.UnixMilli(r.Timestamp).UTC().Format(time.RFC3339Nano)
	}
	d.Route.Method, d.Route.Path = method(r.Method), pathKind(r.Path)
	d.Route.Client = "other"
	switch host := strings.ToLower(text(r.ClientSource)); host {
	case "ide", "cli", "app", "standalone", "extension", "vscode":
		d.Route.Client = host
	}
	d.Route.Official, d.Route.Relayed, d.Route.Subagent = r.IsOfficialPassthrough, r.IsRelayed, r.IsSubagent
	switch strategy := text(r.RoutingStrategy); strategy {
	case "ROUND_ROBIN", "RESET_FIRST", "FAILOVER_RELAY", "STICKY_SESSION":
		d.Route.Strategy = strategy
	}
	i := r.identity
	d.Model.Requested = enum(cmp.Or(text(i.RequestedModelID), r.meta.Requested, text(r.ModelID)))
	d.Model.Provider = enum(text(i.ProviderModelID))
	d.Model.Upstream = enum(cmp.Or(text(i.UpstreamModelID), r.meta.Upstream))
	d.Model.Response = enum(cmp.Or(text(i.ResponseModelID), r.meta.Response))
	d.Model.RequestedTier, d.Model.ResponseTier = enum(i.RequestedServiceTier), enum(i.ResponseServiceTier)
	d.Status.HTTP, d.Status.Retries = r.StatusCode, max(0, r.RetryCount)
	if sourceKeys[text(r.ErrorSource)] != "" {
		d.Status.Source = text(r.ErrorSource)
	}
	d.Timing.Duration, d.Timing.First, d.Timing.Generation = max(r.DurationMs, 0), r.FirstTokenMs, r.GenerationDurationMs
	d.Timing.Version, d.Timing.Stalls = r.SpeedMetricsVersion, r.StallCount
	if v, _ := r.speed(); v > 0 {
		d.Timing.Speed = &v
	}
	if speedKeys[text(r.SpeedUnmeasurableReason)] != "" {
		d.Timing.Reason = text(r.SpeedUnmeasurableReason)
	}
	d.Usage.Input, d.Usage.Output, d.Usage.Reasoning = r.InputTokens, r.OutputTokens, r.ReasoningTokens
	d.Usage.CacheRead, d.Usage.CacheWrite = r.CacheReadTokens, r.CacheWriteTokens
	d.Usage.Total, d.Usage.Unattributed, d.Usage.Complete = r.TotalTokens, r.UnattributedTokens, r.meta.Complete
	d.Usage.CacheRate = r.cachePercent()
	for _, g := range i.Generations {
		g.ModelID, g.ServiceTier = enum(g.ModelID), enum(g.ServiceTier)
		d.Usage.Generations = append(d.Usage.Generations, g)
	}
	switch kind := r.meta.Failure; kind {
	case model.RelayFailureClientCancelled, model.RelayFailureUpstreamTransport, model.RelayFailureDownstreamError,
		model.RelayFailureAccountUnavailable, model.RelayFailureAuthError, model.RelayFailureInsufficientScope,
		model.RelayFailureLocationUnsupported, model.RelayFailureModelUnsupported, model.RelayFailureContextOverflow,
		model.RelayFailureRateLimited, model.RelayFailureQuotaExhausted, model.RelayFailureServerOverloaded:
		d.Status.Failure = kind
	}
	return json.MarshalIndent(d, "", "  ")
}
