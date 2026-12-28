package auxiliary

import "testing"

func TestParseAndFilterPrediction(t *testing.T) {
	accepted := []struct {
		raw  string
		want string
	}{
		{`{"text":"跑一下单测看看"}`, "跑一下单测看看"},
		{"```json\n{\"text\":\"“把 bridge_request.go 的改动提交一下”\"}\n```", "把 bridge_request.go 的改动提交一下"},
		{`{"text":"Run go test for v1.2 migration"}`, "Run go test for v1.2 migration"},
		{`{"text":"推送到远程"}`, "推送到远程"},
	}
	for _, tc := range accepted {
		if got := parsePrediction(tc.raw); got != tc.want {
			t.Fatalf("parsePrediction(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	rejected := []string{
		`{"text":""}`,
		`{"text":"done"}`,
		`{"text":"no suggestion"}`,
		`{"text":"无建议"}`,
		`{"text":"(已完成)"}`,
		`{"text":"建议：跑一下测试"}`,
		`{"text":"Next: run tests"}`,
		`{"text":"好的，谢谢"}`,
		`{"text":"Looks good, thanks!"}`,
		`{"text":"我来帮你提交代码"}`,
		`{"text":"Let me run the tests for you"}`,
		`{"text":"我先看看"}`,
		`{"text":"回头再说"}`,
		`{"text":"1"}`,
		`{"text":"**跑一下测试**"}`,
		`{"text":"先跑单测。然后再提交代码。"}`,
		`{"text":"Run the tests. Then commit the changes."}`,
		`{"text":"/plan 下一步"}`,
	}
	for _, raw := range rejected {
		if got := parsePrediction(raw); got != "" {
			t.Fatalf("parsePrediction(%q) = %q, want empty", raw, got)
		}
	}

	if got := FilterPrediction("提交代码", PredictionFilterContext{LastUser: "提交代码！"}); got != "" {
		t.Fatalf("duplicate of last user should be filtered, got %q", got)
	}
	if got := FilterPrediction("把改动提交一下", PredictionFilterContext{AlreadyCommitted: true}); got != "" {
		t.Fatalf("redundant commit after git commit should be filtered, got %q", got)
	}
	if got := FilterPrediction("推送到远程", PredictionFilterContext{AlreadyCommitted: true, AlreadyPushed: false}); got != "推送到远程" {
		t.Fatalf("push after commit-only should be allowed, got %q", got)
	}
	if got := FilterPrediction("推送到远程", PredictionFilterContext{AlreadyCommitted: true, AlreadyPushed: true}); got != "" {
		t.Fatalf("redundant push after git push should be filtered, got %q", got)
	}
}
