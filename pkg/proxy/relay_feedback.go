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

// Only bounded error bodies are inspected. The original bytes and Close semantics
// are preserved for forwarding; successful SSE streams are never buffered here.
func relayFailureKind(resp *http.Response) string {
	if resp.Body == nil || (resp.StatusCode != 429 && resp.StatusCode != 403 && resp.StatusCode != 401) {
		return ""
	}
	body := resp.Body
	prefix, err := io.ReadAll(io.LimitReader(body, 64*1024+1))
	resp.Body = &replayResponseBody{Reader: io.MultiReader(bytes.NewReader(prefix), body), Closer: body}
	if err != nil || len(prefix) > 64*1024 {
		return ""
	}
	var payload struct {
		Error struct {
			Message string `json:"message"`
			Details []struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(prefix, &payload) != nil {
		return ""
	}
	for _, detail := range payload.Error.Details {
		switch strings.ToUpper(detail.Reason) {
		case "ACCOUNT_DISABLED", "ACCOUNT_BANNED", "CREDENTIALS_REVOKED":
			return "account_unavailable"
		case "QUOTA_EXHAUSTED", "WEEKLY_QUOTA_EXHAUSTED":
			if resp.StatusCode == 429 {
				return "quota_exhausted"
			}
		}
	}
	message := strings.ToLower(payload.Error.Message)
	if resp.StatusCode == 429 {
		for _, explicit := range []string{"weekly quota exhausted", "weekly quota has been exhausted", "weekly quota exceeded", "weekly limit reached", "weekly quota limit exceeded"} {
			if strings.Contains(message, explicit) {
				return "quota_exhausted"
			}
		}
	}
	return ""
}
