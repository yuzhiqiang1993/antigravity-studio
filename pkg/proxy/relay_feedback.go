package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

type replayResponseBody struct {
	io.Reader
	io.Closer
}

type officialErrorPayload struct {
	Error struct {
		Message string `json:"message"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

func parseOfficialErrorPayload(data []byte) (officialErrorPayload, bool) {
	var payload officialErrorPayload
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var list []officialErrorPayload
		if err := json.Unmarshal(trimmed, &list); err == nil && len(list) > 0 {
			return list[0], true
		}
	}
	if err := json.Unmarshal(trimmed, &payload); err == nil && (payload.Error.Message != "" || len(payload.Error.Details) > 0) {
		return payload, true
	}
	return payload, false
}

// Only bounded error bodies are inspected. The original bytes and Close semantics
// are preserved for forwarding; successful SSE streams are never buffered here.
func relayFailureKind(resp *http.Response) string {
	kind, _ := inspectRelayResponse(resp)
	return kind
}

// inspectRelayResponse 审查错误响应体，返回失败类别及上游错误消息。
func inspectRelayResponse(resp *http.Response) (string, string) {
	if resp.Body == nil || (resp.StatusCode != 429 && resp.StatusCode != 403 && resp.StatusCode != 401 && resp.StatusCode != 400) {
		return "", ""
	}
	body := resp.Body
	prefix, err := io.ReadAll(io.LimitReader(body, 64*1024+1))
	resp.Body = &replayResponseBody{Reader: io.MultiReader(bytes.NewReader(prefix), body), Closer: body}
	if err != nil || len(prefix) > 64*1024 {
		return "", ""
	}
	payload, ok := parseOfficialErrorPayload(prefix)
	if !ok {
		return "", ""
	}
	for _, detail := range payload.Error.Details {
		switch strings.ToUpper(detail.Reason) {
		case "ACCOUNT_DISABLED", "ACCOUNT_BANNED", "CREDENTIALS_REVOKED",
			"TOS_VIOLATION", "PROJECT_SUSPENDED", "CONSUMER_SUSPENDED",
			"SERVICE_DISABLED", "BILLING_DISABLED", "ACCESS_TOKEN_SCOPE_INSUFFICIENT", "USER_PROJECT_DENIED":
			return "account_unavailable", payload.Error.Message
		case "QUOTA_EXHAUSTED", "WEEKLY_QUOTA_EXHAUSTED":
			if resp.StatusCode == 429 {
				return "quota_exhausted", payload.Error.Message
			}
		}
	}
	message := strings.ToLower(payload.Error.Message)
	if resp.StatusCode == 429 {
		for _, explicit := range []string{"weekly quota exhausted", "weekly quota has been exhausted", "weekly quota exceeded", "weekly limit reached", "weekly quota limit exceeded"} {
			if strings.Contains(message, explicit) {
				return "quota_exhausted", payload.Error.Message
			}
		}
	} else if resp.StatusCode == 403 || resp.StatusCode == 400 {
		for _, explicit := range []string{
			"violation of terms of service",
			"service has been disabled in this account",
			"account has been suspended",
			"project has been suspended",
			"project has been deleted",
			"tos_violation",
		} {
			if strings.Contains(message, explicit) {
				return "account_unavailable", payload.Error.Message
			}
		}
	}
	return "", payload.Error.Message
}
