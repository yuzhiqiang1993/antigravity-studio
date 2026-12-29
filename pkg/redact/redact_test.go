package redact

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactCredentialVectors(t *testing.T) {
	sensitiveCases := []struct {
		name string
		in   string
	}{
		{"bearer_token", "Authorization: Bearer ya29.a0AfH6SMB_secret_token_value"},
		{"basic_auth", "header Basic dXNlcjpwYXNzd29yZA=="},
		{"google_refresh", "token failed: 1//0gABCDEF1234567890_secret"},
		{"openai_sk", "upstream rejected sk-proj-AbCdEfGhIjKlMnOpQrSt12345"},
		{"gemini_aiza", "key AIzaSyD1234567890abcdefGHIJKLMN invalid"},
		{"github_pat", "token ghp_1234567890abcdefABCDEF123456"},
		{"jwt_token", "jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTYifQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"},
		{"url_userinfo", "proxy socks5://admin:s3cr3tPass@127.0.0.1:1080 unreachable"},
		{"query_key", "GET https://api.example.com/v1/models?key=AIzaSySecret12345&alt=sse"},
		{"kv_assignment", `config {"api_key": "super-secret-value", "ok": true}`},
		{"cli_flag", "cmd --access-token my_secret_token_123"},
		{"pem_private_key", "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC\n-----END PRIVATE KEY-----"},
	}

	for _, tc := range sensitiveCases {
		t.Run(tc.name, func(t *testing.T) {
			if !ContainsCredential(tc.in) {
				t.Fatalf("expected ContainsCredential(%q) = true", tc.in)
			}
			redacted := Text(tc.in)
			if redacted == tc.in || !strings.Contains(redacted, DefaultMarker) {
				t.Fatalf("expected Text to redact %q, got %q", tc.in, redacted)
			}
			if got := SafeMessage(tc.in); got != DefaultMarker {
				t.Fatalf("expected SafeMessage = %q, got %q", DefaultMarker, got)
			}
			if err := SafeError(errors.New(tc.in), "•••"); err == nil || err.Error() != "•••" {
				t.Fatalf("unexpected SafeError: %v", err)
			}
		})
	}

	benignCases := []string{
		"user@example.com",
		"session 550e8400-e29b-41d4-a716-446655440000 finished",
		"model gemini-2.5-pro-preview-05-06 quota exhausted",
		"connection timed out after 15s",
	}
	for _, raw := range benignCases {
		if ContainsCredential(raw) {
			t.Fatalf("unexpected false positive on %q", raw)
		}
		if got := SafeMessage(raw); got != raw {
			t.Fatalf("SafeMessage altered benign string %q -> %q", raw, got)
		}
	}
}

func TestPublicEndpointAndSlogHandler(t *testing.T) {
	if got := PublicEndpoint("https://user:pass@example.com/dav/team/?token=abc#frag", true, "http", "https"); got != "https://example.com/dav/team" {
		t.Fatalf("unexpected PublicEndpoint: %q", got)
	}
	if got := PublicEndpoint("socks5://user:pass@127.0.0.1:1080", false, "http", "https"); got != "" {
		t.Fatalf("expected disallowed scheme to return empty, got %q", got)
	}

	var buf bytes.Buffer
	logger := slog.New(NewSlogHandler(&buf, nil))
	logger.Info("connect Bearer sk-1234567890abcdef", slog.String("api_key", "raw-secret"), slog.String("host", "127.0.0.1"))
	out := buf.String()
	if strings.Contains(out, "sk-1234567890abcdef") || strings.Contains(out, "raw-secret") {
		t.Fatalf("slog output leaked secret: %s", out)
	}
	if !strings.Contains(out, "127.0.0.1") {
		t.Fatalf("slog output dropped non-sensitive field: %s", out)
	}
}
