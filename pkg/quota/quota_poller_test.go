package quota

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestCalculateConcurrency(t *testing.T) {
	tests := []struct {
		accounts int
		expected int
	}{
		{0, 8},
		{5, 8},
		{15, 8},
		{20, 10},
		{40, 20},
		{70, 32},
		{100, 32},
	}

	for _, tt := range tests {
		actual := CalculateConcurrency(tt.accounts)
		if actual != tt.expected {
			t.Errorf("CalculateConcurrency(%d) = %d; expected %d", tt.accounts, actual, tt.expected)
		}
	}
}

func TestParseQuotaSummaryGroupsOfficialArray(t *testing.T) {
	metadata := []struct {
		name, displayName, description, bucketPrefix, family string
	}{
		{"displayName", "Claude models", "", "opaque", "claude"},
		{"description", "Shared quota", "Anthropic models", "opaque", "claude"},
		{"gptBucketID", "Shared quota", "", "gpt", "claude"},
		{"3pBucketID", "Shared quota", "", "3p", "claude"},
		{"geminiBucketID", "Shared quota", "", "gemini", "gemini"},
		{"geminiMetadataPriority", "Gemini", "GPT", "opaque", "gemini"},
	}
	wrappers := []struct{ name, format string }{
		{"root", `%s`},
		{"response", `{"response":%s}`},
		{"quotaSummary", `{"quotaSummary":%s}`},
		{"responseQuotaSummary", `{"response":{"quotaSummary":%s}}`},
	}
	reset := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC).Unix()
	for _, meta := range metadata {
		for _, wrapper := range wrappers {
			t.Run(meta.name+"/"+wrapper.name, func(t *testing.T) {
				payload := fmt.Sprintf(`{"groups":[{"displayName":%q,"description":%q,"buckets":[
					{"bucket_id":%q,"remaining_fraction":0.73,"reset_time":"2030-01-02T03:04:05Z"},
					{"bucketId":%q,"remainingFraction":0.42,"resetTime":"2030-01-02T03:04:05Z"}
				]}]}`, meta.displayName, meta.description, meta.bucketPrefix+"-5h-1", meta.bucketPrefix+"-weekly-5")
				groups := parseQuotaSummaryGroups(fmt.Sprintf(wrapper.format, payload))
				if len(groups) != 1 || groups[0].Family != meta.family || len(groups[0].Buckets) != 2 {
					t.Fatalf("unexpected groups: %+v", groups)
				}
				if groups[0].DisplayName != meta.displayName {
					t.Fatalf("display name not preserved: %q", groups[0].DisplayName)
				}
				for i, bucket := range groups[0].Buckets {
					wantWindow, wantFraction, wantPercentage := model.QuotaWindowFiveHour, 0.73, 73
					if i == 1 {
						wantWindow, wantFraction, wantPercentage = model.QuotaWindowWeekly, 0.42, 42
					}
					if bucket.Window != wantWindow || bucket.RemainingFraction != wantFraction || bucket.Percentage != wantPercentage || bucket.IsExhausted {
						t.Fatalf("unexpected bucket: %+v", bucket)
					}
					if bucket.Family == nil || *bucket.Family != meta.family || bucket.ResetTimeEpochSeconds == nil || *bucket.ResetTimeEpochSeconds != reset || bucket.ResetTimeIso == nil {
						t.Fatalf("family/reset not preserved: %+v", bucket)
					}
				}
			})
		}
	}
}

func TestParseQuotaSummaryGroupsLegacyShapes(t *testing.T) {
	tests := []struct {
		name, body, family, window string
		fraction                   float64
	}{
		{"familyKeyed", `{"claude":{"weekly":{"remainingFraction":0.4}}}`, "claude", "weekly", 0.4},
		{"groupsMap", `{"response":{"groups":{"gemini":{"fiveHour":{"remaining_fraction":0.6}}}}}`, "gemini", "5h", 0.6},
		{"nestedGroupsMap", `{"quotaSummary":{"groups":{"3p":{"weekly":{"percentage":25}}}}}`, "claude", "weekly", 0.25},
		{"flatBuckets", `{"quotaSummary":{"buckets":[{"family":"gpt","period":"weekly","percent":30}]}}`, "claude", "weekly", 0.3},
		{"flatDefaultWindow", `{"buckets":[{"family":"gemini","remaining":0.7}]}`, "gemini", "5h", 0.7},
		{"flatBucketAlias", `{"buckets":[{"bucket_id":"anthropic-weekly","remainingPercent":80}]}`, "claude", "weekly", 0.8},
		{"explicitWindow", `{"groups":[{"displayName":"Claude","buckets":[{"bucketId":"opaque","interval":"weekly","fraction":0.9}]}]}`, "claude", "weekly", 0.9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			groups := parseQuotaSummaryGroups(tt.body)
			if len(groups) != 1 || groups[0].Family != tt.family || len(groups[0].Buckets) != 1 {
				t.Fatalf("unexpected groups: %+v", groups)
			}
			bucket := groups[0].Buckets[0]
			if bucket.Window != tt.window || bucket.RemainingFraction != tt.fraction {
				t.Fatalf("unexpected bucket: %+v", bucket)
			}
			if bucket.ResetTimeEpochSeconds != nil || bucket.ResetTimeIso != nil {
				t.Fatalf("invented reset: %+v", bucket)
			}
		})
	}
}

func TestParseQuotaSummaryGroupsResetAliases(t *testing.T) {
	for _, field := range []string{"resetTime", "reset_time", "resetsAt", "resetAt", "resetTimeEpochSeconds", "resetTimeEpoch", "resetTimestamp"} {
		t.Run(field, func(t *testing.T) {
			value := `"2030-01-02T03:04:05.123Z"`
			want := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC).Unix()
			if strings.HasPrefix(field, "resetTimeEpoch") || field == "resetTimestamp" {
				value = fmt.Sprint(want)
			}
			groups := parseQuotaSummaryGroups(fmt.Sprintf(`{"groups":[{"displayName":"Gemini","buckets":[{"window":"weekly","remainingFraction":0.5,%q:%s}]}]}`, field, value))
			if len(groups) != 1 || len(groups[0].Buckets) != 1 {
				t.Fatalf("unexpected groups: %+v", groups)
			}
			reset := groups[0].Buckets[0].ResetTimeEpochSeconds
			if reset == nil || *reset != want {
				t.Fatalf("reset alias %s not parsed: %v", field, reset)
			}
		})
	}
}

func TestParseQuotaSummaryGroupsPreservesDistinctBuckets(t *testing.T) {
	groups := parseQuotaSummaryGroups(`{"groups":[
		{"displayName":"Claude","buckets":[
			{"bucketId":"shared","window":"5h","remainingFraction":0.8},
			{"bucketId":"shared","window":"5h","remainingFraction":0},
			{"window":"5h","remainingFraction":0.6}
		]},
		{"description":"GPT","buckets":[
			{"bucketId":"shared","window":"weekly","remainingFraction":0.5},
			{"window":"5h","remainingFraction":0.4}
		]}
	]}`)
	if len(groups) != 1 || groups[0].Family != "claude" || len(groups[0].Buckets) != 5 {
		t.Fatalf("lost buckets: %+v", groups)
	}
	seen := make(map[string]bool)
	for _, bucket := range groups[0].Buckets {
		if bucket.ID == "" || seen[bucket.ID] {
			t.Fatalf("bucket would be lost by downstream ID deduplication: %+v", bucket)
		}
		seen[bucket.ID] = true
	}
	if !groups[0].Buckets[1].IsExhausted || groups[0].Buckets[1].RemainingFraction != 0 {
		t.Fatal("exhausted duplicate bucket was lost")
	}
}

func TestParseQuotaSummaryGroupsDoesNotInventEvidence(t *testing.T) {
	for _, body := range []string{`{`, `{}`, `{"groups":null}`, `{"groups":[null,1,{"displayName":"Unknown","buckets":[]}]}`} {
		if groups := parseQuotaSummaryGroups(body); len(groups) != 0 {
			t.Fatalf("unexpected groups for invalid/empty payload: %+v", groups)
		}
	}
	groups := parseQuotaSummaryGroups(`{"groups":[{"displayName":"Claude","buckets":[
		{"bucketId":"quota-v7","remainingFraction":1.5,"resetTime":"invalid"},
		{"bucketId":"weekly","remainingFraction":null},
		{"bucketId":"5h","remainingFraction":-0.1,"resetTimeEpochSeconds":0}
	]}]}`)
	if len(groups) != 1 || len(groups[0].Buckets) != 3 {
		t.Fatalf("unexpected groups: %+v", groups)
	}
	buckets := groups[0].Buckets
	if buckets[0].Window != model.QuotaWindowUnknown || buckets[0].RemainingFraction != 1.5 || buckets[0].ResetTimeEpochSeconds != nil {
		t.Fatalf("invalid evidence was promoted to healthy: %+v", buckets[0])
	}
	if buckets[1].RemainingFraction != 0 || !buckets[1].IsExhausted || buckets[1].ResetTimeEpochSeconds != nil {
		t.Fatalf("missing evidence was promoted to healthy: %+v", buckets[1])
	}
	if buckets[2].RemainingFraction != -0.1 || !buckets[2].IsExhausted || buckets[2].ResetTimeEpochSeconds == nil || *buckets[2].ResetTimeEpochSeconds != 0 {
		t.Fatalf("nonpositive evidence not preserved: %+v", buckets[2])
	}
}

func TestParseModelQuotasSummaryNormalizationDoesNotLeak(t *testing.T) {
	quotas := parseModelQuotas(`{"response":{"models":{
		"gpt-model":{"quotaInfo":{"remainingFraction":0.4}},
		"3p-model":{"quotaInfo":{"remainingFraction":0.5}},
		"claude-model":{"quotaInfo":{"remainingFraction":0.6}}
	}}}`)
	if len(quotas) != 3 {
		t.Fatalf("unexpected models: %+v", quotas)
	}
	want := map[string]string{"gpt-model": "gpt", "3p-model": "3p", "claude-model": "claude"}
	for _, quota := range quotas {
		if quota.Family == nil || *quota.Family != want[quota.ID] || quota.Window != model.QuotaWindowFiveHour {
			t.Fatalf("summary normalization leaked into catalog: %+v", quota)
		}
	}
}

type quotaFixtureTransport func(*http.Request) (*http.Response, error)

func (f quotaFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFetcherIncompleteQuotaSummaryRetainsModels(t *testing.T) {
	for _, tt := range []struct {
		name, summary string
		groupCount    int
	}{
		{"empty", `{"groups":[]}`, 0},
		{"malformed", `{`, 0},
		{"fiveHourOnly", `{"groups":[{"displayName":"Claude","buckets":[{"window":"5h","remainingFraction":0.7}]}]}`, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			previousWriter := log.Writer()
			log.SetOutput(&logs)
			defer log.SetOutput(previousWriter)
			calls := 0
			fetcher := NewFetcher(nil, nil)
			fetcher.httpClient.Transport = quotaFixtureTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				body := `{}`
				switch req.URL.Path {
				case "/v1internal:loadCodeAssist":
				case "/v1internal:retrieveUserQuotaSummary":
					body = tt.summary
				case "/v1internal:fetchAvailableModels":
					body = `{"models":{"claude-fixture":{"quotaInfo":{"remainingFraction":0.8}}}}`
				default:
					t.Fatalf("unexpected request: %s", req.URL.Path)
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			snapshot, err := fetcher.executeQuotaFetch(model.AccountInfo{}, "fixture-token")
			if err != nil || snapshot == nil {
				t.Fatalf("valid model snapshot rejected: %v", err)
			}
			if calls != 3 || snapshot.IsError || snapshot.IsForbidden || len(snapshot.Models) != 1 || snapshot.Models[0].RemainingFraction != 0.8 {
				t.Fatalf("valid model snapshot lost: %+v (calls=%d)", snapshot, calls)
			}
			if len(snapshot.Groups) != tt.groupCount {
				t.Fatalf("available summary groups lost: %+v", snapshot.Groups)
			}
			if tt.groupCount > 0 {
				buckets := snapshot.Groups[0].Buckets
				if len(buckets) != 1 || buckets[0].Window != model.QuotaWindowFiveHour || buckets[0].RemainingFraction != 0.7 {
					t.Fatalf("available 5h summary lost or weekly invented: %+v", buckets)
				}
			}
			if !strings.Contains(logs.String(), "summary") || !strings.Contains(logs.String(), "retaining") || strings.Contains(logs.String(), "fixture-token") {
				t.Fatalf("missing or unsafe summary warning: %s", logs.String())
			}
		})
	}
}

// TestComputeIdleWait 断言配额轮询按到期时间等待，而不是固定 1s 空转。
func TestComputeIdleWait(t *testing.T) {
	const now int64 = 1_700_000_000_000

	// 刚抓取过：距下次活跃刷新还有 60s，被 maxIdleWait 夹住。
	if got := computeIdleWait(now, now, now, 60, 600); got != maxIdleWait {
		t.Fatalf("刚抓取过应等待 %v，实际 %v", maxIdleWait, got)
	}

	// 距活跃到期还有 5s：按真实剩余时间等待。
	if got := computeIdleWait(now, now-55_000, now, 60, 600); got != 5*time.Second {
		t.Fatalf("应等待 5s，实际 %v", got)
	}

	// 已过期：至少 1s，避免忙循环。
	if got := computeIdleWait(now, now-120_000, now-700_000, 60, 600); got != time.Second {
		t.Fatalf("已过期应至少等待 1s，实际 %v", got)
	}

	// 后台到期更早时取后台。
	if got := computeIdleWait(now, now, now-595_000, 60, 600); got != 5*time.Second {
		t.Fatalf("应取更早到期的后台刷新 5s，实际 %v", got)
	}

	// 首次启动（从未抓取）：立即触发。
	if got := computeIdleWait(now, 0, 0, 60, 600); got != time.Second {
		t.Fatalf("首次启动应立即触发，实际 %v", got)
	}
}
