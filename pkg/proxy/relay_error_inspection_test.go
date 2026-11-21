package proxy

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestContextOverflowAndRateLimitInspection(t *testing.T) {
	for _, tc := range inspectionCases {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{
				StatusCode: tc.status,
				Header:     tc.headers,
				Body:       io.NopCloser(strings.NewReader(tc.body)),
			}
			if resp.Header == nil {
				resp.Header = make(http.Header)
			}
			got := inspectRelayResponse(resp)
			if got.FailureKind != tc.wantKind || got.ContextLimit != tc.wantContextLimit || got.RetryAfterMs != tc.wantRetryAfterMs {
				t.Fatalf("got=%+v want=(kind=%q limit=%d retryMs=%d)", got, tc.wantKind, tc.wantContextLimit, tc.wantRetryAfterMs)
			}
			replayed, err := io.ReadAll(resp.Body)
			if err != nil || string(replayed) != tc.body {
				t.Fatalf("body replay corrupted: err=%v body=%q", err, string(replayed))
			}
			_ = resp.Body.Close()
		})
	}
}

var inspectionCases = []struct {
	name             string
	status           int
	headers          http.Header
	body             string
	wantKind         string
	wantContextLimit int64
	wantRetryAfterMs int64
}{
	{
		name:             "gemini_input_token_count_exceeds",
		status:           400,
		body:             `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"The input token count (1200000) exceeds the maximum number of tokens allowed (1048576)."}}`,
		wantKind:         "context_overflow",
		wantContextLimit: 1048576,
	},
	{
		name:             "openai_maximum_context_length",
		status:           400,
		body:             `{"error":{"code":"context_length_exceeded","message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 135000 tokens."}}`,
		wantKind:         "context_overflow",
		wantContextLimit: 128000,
	},
	{
		name:             "prompt_exceeds_maximum_context_length",
		status:           400,
		body:             `{"error":{"message":"prompt exceeds maximum context length of 65536 tokens"}}`,
		wantKind:         "context_overflow",
		wantContextLimit: 65536,
	},
	{
		name:             "max_tokens_exceeded",
		status:           400,
		body:             `{"error":{"message":"max_tokens exceeded (limit: 8192)"}}`,
		wantKind:         "context_overflow",
		wantContextLimit: 8192,
	},
	{
		name:             "anthropic_prompt_too_long",
		status:           400,
		body:             `{"error":{"type":"invalid_request_error","message":"prompt is too long: 210000 tokens > 200000 maximum"}}`,
		wantKind:         "context_overflow",
		wantContextLimit: 200000,
	},
	{
		name:             "context_window_exceeded_on_500",
		status:           500,
		body:             `{"error":{"message":"context window exceeds limit of 32,768 tokens"}}`,
		wantKind:         "context_overflow",
		wantContextLimit: 32768,
	},
	{
		name:     "context_capacity_too_long",
		status:   413,
		body:     `{"error":{"message":"context capacity is too long for this model"}}`,
		wantKind: "context_overflow",
	},
	{
		name:     "exclude_context_deadline_exceeded",
		status:   500,
		body:     `{"error":{"status":"DEADLINE_EXCEEDED","message":"context deadline exceeded while calling upstream"}}`,
		wantKind: "",
	},
	{
		name:     "exclude_deadline_exceeded",
		status:   500,
		body:     `{"error":{"message":"Request failed: deadline exceeded"}}`,
		wantKind: "",
	},
	{
		name:     "exclude_stream_idle_timeout",
		status:   400,
		body:     `{"error":{"message":"upstream stream idle timeout after 120s"}}`,
		wantKind: "",
	},
	{
		name:     "429_quota_exhausted_current_quota",
		status:   429,
		body:     `{"error":{"code":"insufficient_quota","message":"You exceeded your current quota, please check your plan."}}`,
		wantKind: "quota_exhausted",
	},
	{
		name:             "429_rate_limited_header_retry_after",
		status:           429,
		headers:          http.Header{"Retry-After": []string{"12"}},
		body:             `{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource has been exhausted."}}`,
		wantKind:         "rate_limited",
		wantRetryAfterMs: 12000,
	},
	{
		name:             "429_rate_limited_details_retry_delay",
		status:           429,
		body:             `{"error":{"status":"RESOURCE_EXHAUSTED","message":"Resource has been exhausted.","details":[{"reason":"RATE_LIMIT_EXHAUSTED","retryDelay":"15s"}]}}`,
		wantKind:         "rate_limited",
		wantRetryAfterMs: 15000,
	},
	{
		name:             "429_rate_limited_body_retry_in_seconds",
		status:           429,
		body:             `{"error":{"message":"Too many requests. Please retry in 3.5s."}}`,
		wantKind:         "rate_limited",
		wantRetryAfterMs: 3500,
	},
	{
		name:             "429_rate_limited_body_compound_retry_duration",
		status:           429,
		body:             `{"error":{"message":"Rate limit reached (RPM). Try again in 1m30s."}}`,
		wantKind:         "rate_limited",
		wantRetryAfterMs: 90000,
	},
	{
		name:     "429_httpmethod_does_not_false_match_tpm",
		status:   429,
		body:     `{"error":{"message":"httpmethod rejected"}}`,
		wantKind: "",
	},
}
