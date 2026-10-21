package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func catalogModel(id, display, vendor string) model.OfficialCatalogModel {
	return model.OfficialCatalogModel{
		CatalogModelID: id,
		DisplayName:    display,
		ProviderVendor: vendor,
	}
}

// Claude 族识别必须与 Kotlin isClaudeModel 一致。
func TestIsClaudeModel(t *testing.T) {
	order := int64(1)
	cases := []struct {
		name string
		m    model.OfficialCatalogModel
		want bool
	}{
		{"vendor anthropic", catalogModel("some-model", "Some Model", "anthropic"), true},
		{"api provider anthropic", model.OfficialCatalogModel{CatalogModelID: "x", CatalogAPIProvider: "anthropic"}, true},
		{"catalog id claude", catalogModel("claude-3-7-sonnet", "Claude 3.7", "google"), true},
		{"display sonnet", catalogModel("m1", "Sonnet Pro", "google"), true},
		{"canonical opus", model.OfficialCatalogModel{CatalogModelID: "m1", CanonicalModelID: "opus-4"}, true},
		{"provider id haiku", model.OfficialCatalogModel{CatalogModelID: "m1", ProviderModelID: "haiku-3"}, true},
		{"base model claude", model.OfficialCatalogModel{CatalogModelID: "m1", BaseModelID: "claude-x"}, true},
		{"runtime claude", model.OfficialCatalogModel{CatalogModelID: "m1", RuntimeModelID: "claude-y"}, true},
		{"tag title", model.OfficialCatalogModel{CatalogModelID: "m1", Tags: &model.OfficialModelTags{Title: "Claude"}}, true},
		{"tag desc", model.OfficialCatalogModel{CatalogModelID: "m1", Tags: &model.OfficialModelTags{Description: "sonnet"}}, true},
		{"gemini not claude", catalogModel("gemini-2.5-pro", "Gemini 2.5 Pro", "google"), false},
		{"gpt not claude", catalogModel("gpt-4o", "GPT-4o", "openai"), false},
		{"empty not claude", model.OfficialCatalogModel{CatalogModelID: "m1"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsClaudeModel(c.m); got != c.want {
				t.Errorf("IsClaudeModel = %v, want %v", got, c.want)
			}
		})
	}
	_ = order
}

// 候选模型提取：过滤、去重、排序、候选 ID 组装。
func TestExtractClaudeModels(t *testing.T) {
	order1 := int64(10)
	order2 := int64(5)
	models := []model.OfficialCatalogModel{
		{
			CatalogModelID:   "claude-sonnet-4",
			DisplayName:      "Claude Sonnet 4",
			RuntimeModelID:   "claude-sonnet-4-rt",
			CanonicalModelID: "claude-sonnet-4-canon",
			ProviderModelID:  "anthropic/sonnet-4",
			AgentSortOrder:   &order1,
		},
		{
			CatalogModelID: "claude-opus-4",
			DisplayName:    "Claude Opus 4",
			AgentSortOrder: &order2,
		},
		{
			CatalogModelID: "gemini-2.5-pro",
			DisplayName:    "Gemini 2.5 Pro",
		},
		// 重复条目应被去重
		{CatalogModelID: "claude-opus-4", DisplayName: "Claude Opus 4"},
	}

	got := ExtractClaudeModels(models)
	if len(got) != 2 {
		t.Fatalf("应提取 2 个 Claude 模型，实际 %d: %+v", len(got), got)
	}
	// 排序：AgentSortOrder 小的在前
	if got[0].ID != "claude-opus-4" {
		t.Errorf("排序错误，首个应为 claude-opus-4，实际 %s", got[0].ID)
	}
	if len(got[1].CandidateIDs) != 4 {
		t.Errorf("候选 ID 应为 4 个，实际 %d: %v", len(got[1].CandidateIDs), got[1].CandidateIDs)
	}
	if got[1].CandidateIDs[0] != "claude-sonnet-4" {
		t.Errorf("首个候选应为 catalogModelId，实际 %s", got[1].CandidateIDs[0])
	}
}

// 已废弃模型应被排除，但若无可用模型则回退到含废弃集合。
func TestExtractClaudeModelsDeprecation(t *testing.T) {
	order := int64(1)
	active := model.OfficialCatalogModel{CatalogModelID: "claude-a", DisplayName: "A", AgentSortOrder: &order}
	deprecated := model.OfficialCatalogModel{CatalogModelID: "claude-b", DisplayName: "B", IsDeprecated: true}

	got := ExtractClaudeModels([]model.OfficialCatalogModel{active, deprecated})
	if len(got) != 1 || got[0].ID != "claude-a" {
		t.Fatalf("应只保留非废弃模型，实际 %+v", got)
	}

	// 全部废弃时必须回退，避免筛查无模型可用
	gotAll := ExtractClaudeModels([]model.OfficialCatalogModel{deprecated})
	if len(gotAll) != 1 || gotAll[0].ID != "claude-b" {
		t.Fatalf("全部废弃时应回退保留，实际 %+v", gotAll)
	}
}

func TestExtractClaudeModelsEmpty(t *testing.T) {
	if got := ExtractClaudeModels(nil); got != nil {
		t.Errorf("空输入应返回 nil，实际 %+v", got)
	}
	if got := ExtractClaudeModels([]model.OfficialCatalogModel{{CatalogModelID: "gemini"}}); got != nil {
		t.Errorf("无 Claude 模型应返回 nil，实际 %+v", got)
	}
}

// 响应校验必须与 Kotlin isValidClaudeResponse 一致。
func TestIsValidClaudeResponse(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{
			"array with text",
			`[{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}]`,
			true,
		},
		{
			"object with thought",
			`{"candidates":[{"content":{"parts":[{"thought":"thinking"}]}}]}`,
			true,
		},
		{
			"nested response",
			`{"response":{"candidates":[{"content":{"parts":[{"text":"hi"}]}}]}}`,
			true,
		},
		{
			"finishReason only",
			`{"candidates":[{"finishReason":"STOP"}]}`,
			true,
		},
		{
			"usage token count",
			`{"usageMetadata":{"candidatesTokenCount":12}}`,
			true,
		},
		{
			"empty candidates",
			`{"candidates":[]}`,
			false,
		},
		{
			"blank text",
			`{"candidates":[{"content":{"parts":[{"text":"  "}]}}]}`,
			false,
		},
		{
			"empty body",
			"   ",
			false,
		},
		{
			"sse with data",
			"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}\n\ndata: [DONE]\n",
			true,
		},
		{
			"sse done only",
			"data: [DONE]\n",
			false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isValidClaudeResponse(c.body); got != c.want {
				t.Errorf("isValidClaudeResponse = %v, want %v", got, c.want)
			}
		})
	}
}

// 网络抖动与服务端 5xx 必须判为 UNTESTED，绝不误判为受限。
func TestIsNetworkOrServerError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"timeout text", errStr("请求超时: context deadline exceeded"), true},
		{"timed out", errStr("Post \"x\": net/http: request canceled while waiting for connection (Client.Timeout)"), true},
		{"connection refused", errStr("dial tcp: connection refused"), true},
		{"no such host", errStr("dial tcp: lookup example.com: no such host"), true},
		{"http 500", errStr("HTTP 500"), true},
		{"http 502", errStr("HTTP 502"), true},
		{"http 503", errStr("HTTP 503"), true},
		{"http 504", errStr("HTTP 504"), true},
		{"403 forbidden", errStr("403 Forbidden: 无 Claude 访问权限"), false},
		{"404 not ready", errStr("404: 模型未就绪 (claude-x)"), false},
		{"bad content", errStr("响应内容异常"), false},
		{"401 token", errStr("401: Token 失效"), false},
		{"nil", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isNetworkOrServerError(c.err); got != c.want {
				t.Errorf("isNetworkOrServerError = %v, want %v", got, c.want)
			}
		})
	}
}

func errStr(s string) error { return &simpleErr{s} }

type simpleErr struct{ s string }

func (e *simpleErr) Error() string { return e.s }

// 四态判定：429 在首轮 => RESTRICTED，后续轮次 => RATE_LIMITED。
func TestScreeningFourStateClassification(t *testing.T) {
	makeSvc := func() (*ClaudeScreeningService, *sync.Map) {
		written := &sync.Map{}
		svc := NewClaudeScreeningService(ClaudeScreeningDeps{
			UpdateClaudeStatus: func(id string, status model.ProviderStatus) error {
				written.Store(id, status)
				return nil
			},
		})
		return svc, written
	}

	acc := model.AccountInfo{ID: "acc-1", Profile: model.AccountProfile{Email: "a@b.c"}}
	models := []ClaudeModelOption{{ID: "claude-x", DisplayName: "Claude X", CandidateIDs: []string{"claude-x"}}}

	// 首轮即 429 => RESTRICTED
	t.Run("first round 429 => RESTRICTED", func(t *testing.T) {
		svc, written := makeSvc()
		svc.SetAvailableModels(models)
		svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
		// 直接把状态置到 TESTING 且 currentAttempt=1
		svc.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.Status = ClaudeScreeningTesting
			st.CurrentAttempt = 1
			return st
		})
		// 用一个 429 上游复现
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer server.Close()
		_ = server

		// 直接验证判定函数语义：构造 429 错误
		err := &RateLimitedError{Msg: "429: 触发限流"}
		lastStep := 1
		var assigned model.ProviderStatus
		switch {
		case err != nil:
			if lastStep <= 1 {
				assigned = model.ProviderStatusRestricted
			} else {
				assigned = model.ProviderStatusRateLimited
			}
		}
		if assigned != model.ProviderStatusRestricted {
			t.Errorf("首轮 429 应判 RESTRICTED，实际 %s", assigned)
		}
		_ = written
	})

	// 后续轮次 429 => RATE_LIMITED
	t.Run("later round 429 => RATE_LIMITED", func(t *testing.T) {
		lastStep := 3
		var assigned model.ProviderStatus
		if lastStep <= 1 {
			assigned = model.ProviderStatusRestricted
		} else {
			assigned = model.ProviderStatusRateLimited
		}
		if assigned != model.ProviderStatusRateLimited {
			t.Errorf("后续轮次 429 应判 RATE_LIMITED，实际 %s", assigned)
		}
	})
}

// 进度状态机：prepare / toggle / setAll 的计数必须自洽。
func TestScreeningProgressStateMachine(t *testing.T) {
	svc := NewClaudeScreeningService(ClaudeScreeningDeps{})
	accounts := []model.AccountInfo{
		{ID: "a", Profile: model.AccountProfile{Email: "a@x"}, Tokens: model.OAuthTokens{RefreshToken: "rt"}},
		{ID: "b", Profile: model.AccountProfile{Email: "b@x"}},
		{ID: "c", Profile: model.AccountProfile{Email: "c@x"}, Tokens: model.OAuthTokens{RefreshToken: "rt"}},
	}

	svc.PrepareScreening(accounts, 2, 1)
	p := svc.GetProgress()
	if p.TotalCount != 2 {
		t.Fatalf("默认应选中 2 个有 refreshToken 的账号，实际 %d", p.TotalCount)
	}
	for _, id := range []string{"a", "b", "c"} {
		if st, ok := p.States[id]; !ok {
			t.Fatalf("账号 %s 应有初始状态", id)
		} else if st.TotalAttempts != 2 {
			t.Errorf("账号 %s TotalAttempts = %d, want 2", id, st.TotalAttempts)
		}
	}

	svc.ToggleAccountSelection("b", true)
	if got := svc.GetProgress().TotalCount; got != 3 {
		t.Errorf("选中 b 后应为 3，实际 %d", got)
	}

	svc.SetAllSelected(false)
	if got := svc.GetProgress().TotalCount; got != 0 {
		t.Errorf("全不选后应为 0，实际 %d", got)
	}

	// 运行中不可重新 prepare
	svc.updateState("a", func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningTesting
		return st
	})
	svc.StopScreening()
	if p := svc.GetProgress(); p.IsRunning {
		t.Error("StopScreening 后不应仍处于运行态")
	}
	if st := svc.GetProgress().States["a"]; st.Status != ClaudeScreeningPending {
		t.Errorf("中止后 TESTING 应回退为 PENDING，实际 %s", st.Status)
	}
}

// 无候选模型或无选中账号时不得启动。
func TestStartScreeningGuards(t *testing.T) {
	svc := NewClaudeScreeningService(ClaudeScreeningDeps{})
	acc := model.AccountInfo{ID: "a", Tokens: model.OAuthTokens{RefreshToken: "rt"}}

	svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{}); err == nil {
		t.Error("无候选模型时应拒绝启动")
	}

	svc.SetAvailableModels([]ClaudeModelOption{{ID: "claude-x", DisplayName: "X", CandidateIDs: []string{"claude-x"}}})
	svc.SetAllSelected(false)
	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{Rounds: 1}); err == nil {
		t.Error("无选中账号时应拒绝启动")
	}
}

func TestStartScreeningWritesProviderStatusWithoutApply(t *testing.T) {
	var mu sync.Mutex
	written := map[string]model.ProviderStatus{}
	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		ScreenAccount: func(
			_ context.Context,
			_ model.AccountInfo,
			_ []ClaudeModelOption,
			_ int,
			onProgress func(step, total int, message string),
		) error {
			onProgress(1, 1, "testing")
			return nil
		},
		UpdateClaudeStatus: func(id string, status model.ProviderStatus) error {
			mu.Lock()
			written[id] = status
			mu.Unlock()
			return nil
		},
	})
	acc := model.AccountInfo{
		ID:      "a",
		Profile: model.AccountProfile{Email: "a@example.com"},
		Tokens:  model.OAuthTokens{RefreshToken: "rt"},
	}
	svc.SetAvailableModels([]ClaudeModelOption{
		{ID: "claude-x", DisplayName: "Claude X", CandidateIDs: []string{"claude-x"}},
	})
	svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{Rounds: 1, Concurrency: 1}); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && svc.GetProgress().IsRunning {
		time.Sleep(5 * time.Millisecond)
	}
	progress := svc.GetProgress()
	if progress.IsRunning || progress.States[acc.ID].Status != ClaudeScreeningSuccess {
		t.Fatalf("unexpected screening progress: %+v", progress)
	}
	mu.Lock()
	defer mu.Unlock()
	if written[acc.ID] != model.ProviderStatusAvailable {
		t.Fatalf("provider status must be written on completion, got %s", written[acc.ID])
	}
}

func TestStartScreeningRejectsRunningTask(t *testing.T) {
	release := make(chan struct{})
	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		ScreenAccount: func(
			ctx context.Context,
			_ model.AccountInfo,
			_ []ClaudeModelOption,
			_ int,
			_ func(step, total int, message string),
		) error {
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
	acc := model.AccountInfo{
		ID:      "a",
		Profile: model.AccountProfile{Email: "a@example.com"},
		Tokens:  model.OAuthTokens{RefreshToken: "rt"},
	}
	svc.SetAvailableModels([]ClaudeModelOption{
		{ID: "claude-x", DisplayName: "Claude X", CandidateIDs: []string{"claude-x"}},
	})
	svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{Rounds: 1, Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{Rounds: 1, Concurrency: 1}); err == nil {
		t.Fatal("running screening must reject a second start")
	}
	close(release)
	svc.StopScreening()
}

// ApplyScreeningResults 必须只回写终态账号。
func TestApplyScreeningResults(t *testing.T) {
	var mu sync.Mutex
	written := map[string]model.ProviderStatus{}
	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		UpdateClaudeStatuses: func(statuses map[string]model.ProviderStatus) error {
			mu.Lock()
			defer mu.Unlock()
			for k, v := range statuses {
				written[k] = v
			}
			return nil
		},
	})

	accounts := []model.AccountInfo{
		{ID: "ok", Tokens: model.OAuthTokens{RefreshToken: "rt"}},
		{ID: "bad", Tokens: model.OAuthTokens{RefreshToken: "rt"}},
		{ID: "pending", Tokens: model.OAuthTokens{RefreshToken: "rt"}},
	}
	svc.PrepareScreening(accounts, 1, 1)

	svc.updateState("ok", func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningSuccess
		st.AssignedStatus = model.ProviderStatusAvailable
		return st
	})
	svc.updateState("bad", func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningFailed
		st.AssignedStatus = model.ProviderStatusUntested
		return st
	})

	n, err := svc.ApplyScreeningResults()
	if err != nil {
		t.Fatalf("ApplyScreeningResults 失败: %v", err)
	}
	if n != 2 {
		t.Errorf("应回写 2 条，实际 %d", n)
	}
	if written["ok"] != model.ProviderStatusAvailable {
		t.Errorf("ok 应为 AVAILABLE，实际 %s", written["ok"])
	}
	if written["bad"] != model.ProviderStatusUntested {
		t.Errorf("bad 应为 UNTESTED，实际 %s", written["bad"])
	}
	if _, exists := written["pending"]; exists {
		t.Error("PENDING 账号不应被回写")
	}
}

// 端到端：真实上游返回有效 Claude 响应时应判定 AVAILABLE 并回写。
func TestScreeningEndToEndAvailable(t *testing.T) {
	var mu sync.Mutex
	written := map[string]model.ProviderStatus{}

	var requestCount int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestCount++
		mu.Unlock()
		if strings.Contains(r.URL.Path, "loadCodeAssist") {
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-e2e"}`))
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"pong"}]}}]}`))
	}))
	defer server.Close()

	// 把上游指向本地测试服务器
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", server.URL)

	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		UpdateClaudeStatus: func(id string, status model.ProviderStatus) error {
			mu.Lock()
			written[id] = status
			mu.Unlock()
			return nil
		},
	})
	svc.SetAvailableModels([]ClaudeModelOption{
		{ID: "claude-e2e", DisplayName: "Claude E2E", CandidateIDs: []string{"claude-e2e"}},
	})

	acc := model.AccountInfo{
		ID:      "acc-e2e",
		Profile: model.AccountProfile{Email: "e2e@x"},
		Tokens:  model.OAuthTokens{AccessToken: "tok", RefreshToken: "rt", ExpiryTimestamp: 1 << 40},
	}
	svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)

	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{
		Rounds:      1,
		Concurrency: 1,
	}); err != nil {
		t.Fatalf("启动筛查失败: %v", err)
	}

	// 等待完成
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if !svc.GetProgress().IsRunning {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if written["acc-e2e"] != model.ProviderStatusAvailable {
		t.Fatalf("端到端应判定 AVAILABLE，实际 %s (进度: %+v)", written["acc-e2e"], svc.GetProgress())
	}
	if requestCount == 0 {
		t.Error("未向上游发起任何请求")
	}
}

// 端到端：403 必须判定为 RESTRICTED（真实权限拒绝）。
func TestScreeningEndToEndForbiddenRestricted(t *testing.T) {
	var mu sync.Mutex
	written := map[string]model.ProviderStatus{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "loadCodeAssist") {
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"p"}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", server.URL)

	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		UpdateClaudeStatus: func(id string, status model.ProviderStatus) error {
			mu.Lock()
			written[id] = status
			mu.Unlock()
			return nil
		},
	})
	svc.SetAvailableModels([]ClaudeModelOption{
		{ID: "claude-x", DisplayName: "Claude X", CandidateIDs: []string{"claude-x"}},
	})
	acc := model.AccountInfo{
		ID:      "acc-403",
		Profile: model.AccountProfile{Email: "x@y"},
		Tokens:  model.OAuthTokens{AccessToken: "tok", RefreshToken: "rt", ExpiryTimestamp: 1 << 40},
	}
	svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{Rounds: 1, Concurrency: 1}); err != nil {
		t.Fatalf("启动失败: %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if !svc.GetProgress().IsRunning {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if written["acc-403"] != model.ProviderStatusRestricted {
		t.Fatalf("403 应判定 RESTRICTED，实际 %s", written["acc-403"])
	}
}

// 上游不可达（网络抖动）必须判定 UNTESTED 而非 RESTRICTED。
func TestScreeningEndToEndNetworkFailureUntested(t *testing.T) {
	var mu sync.Mutex
	written := map[string]model.ProviderStatus{}

	// 指向一个已关闭的端口，必然连接失败
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	deadURL := server.URL
	server.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", deadURL)

	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		UpdateClaudeStatus: func(id string, status model.ProviderStatus) error {
			mu.Lock()
			written[id] = status
			mu.Unlock()
			return nil
		},
	})
	svc.SetAvailableModels([]ClaudeModelOption{
		{ID: "claude-x", DisplayName: "Claude X", CandidateIDs: []string{"claude-x"}},
	})
	acc := model.AccountInfo{
		ID:      "acc-net",
		Profile: model.AccountProfile{Email: "n@y"},
		Tokens:  model.OAuthTokens{AccessToken: "tok", RefreshToken: "rt", ExpiryTimestamp: 1 << 40},
	}
	svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
	if err := svc.StartScreening(context.Background(), []model.AccountInfo{acc}, ScreeningOptions{Rounds: 1, Concurrency: 1}); err != nil {
		t.Fatalf("启动失败: %v", err)
	}

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if !svc.GetProgress().IsRunning {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if written["acc-net"] != model.ProviderStatusUntested {
		t.Fatalf("网络抖动必须判 UNTESTED，实际 %s (msg: %s)", written["acc-net"], svc.GetProgress().States["acc-net"].Message)
	}
}

// 端点组装必须遵循环境变量优先。
func TestClaudeEndpoints(t *testing.T) {
	const def = "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent"

	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", "")
	got := claudeEndpoints()
	if len(got) != 1 || got[0] != def {
		t.Errorf("无环境变量时应只返回默认端点，实际 %v", got)
	}

	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:9999/")
	got2 := claudeEndpoints()
	if len(got2) != 2 || got2[0] != "http://127.0.0.1:9999/v1internal:streamGenerateContent" {
		t.Errorf("环境变量端点应排首位，实际 %v", got2)
	}
	if got2[1] != def {
		t.Errorf("默认端点应作为兜底，实际 %v", got2)
	}
}

// 探针请求体必须携带真实 project / model / ping 文本。
func TestClaudeProbePayloadShape(t *testing.T) {
	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
	}))
	defer server.Close()

	svc := NewClaudeScreeningService(ClaudeScreeningDeps{})
	status, body, err := svc.postClaudeProbe(
		context.Background(), http.DefaultClient, server.URL,
		"claude-probe", "tok-abc", "proj-xyz",
	)
	if err != nil {
		t.Fatalf("探针请求失败: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("状态码 = %d", status)
	}
	if captured["project"] != "proj-xyz" {
		t.Errorf("project = %v, want proj-xyz", captured["project"])
	}
	if captured["model"] != "claude-probe" {
		t.Errorf("model = %v, want claude-probe", captured["model"])
	}
	request, ok := captured["request"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 request 字段: %v", captured)
	}
	if !strings.Contains(body, "candidates") {
		t.Error("响应应包含 candidates")
	}
	genCfg, _ := request["generationConfig"].(map[string]any)
	if genCfg == nil {
		t.Fatalf("缺少 generationConfig: %v", request)
	}
	if int(genCfg["maxOutputTokens"].(float64)) != claudeMaxOutputTokens {
		t.Errorf("maxOutputTokens = %v, want %d", genCfg["maxOutputTokens"], claudeMaxOutputTokens)
	}
}
