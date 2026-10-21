package proxy

import (
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestInFlightRegistry_LifecycleAndRetirement(t *testing.T) {
	var broadcastMu sync.Mutex
	var lastBroadcast []model.ActiveSessionNodeState

	onBroadcast := func(sessions []model.ActiveSessionNodeState) {
		broadcastMu.Lock()
		defer broadcastMu.Unlock()
		lastBroadcast = make([]model.ActiveSessionNodeState, len(sessions))
		copy(lastBroadcast, sessions)
	}

	registry := NewInFlightRegistry(onBroadcast)
	defer registry.Close()

	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req.Header.Set("User-Agent", "antigravity-vscode/1.0")

	// 1. Register session
	reqID := registry.RegisterSession(req, "sess-123", "vscode", "dev@example.com", "gemini-2.5-pro", false)
	if reqID == "" {
		t.Fatal("expected non-empty request ID")
	}

	sessions := registry.GetActiveSessions()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 active session, got %d", len(sessions))
	}
	s := sessions[0]
	if s.FlowPhase != model.PhaseDispatching {
		t.Errorf("expected phase DISPATCHING, got %s", s.FlowPhase)
	}
	if s.SourceHost != "vscode" {
		t.Errorf("expected source_host vscode, got %s", s.SourceHost)
	}
	if s.ExitAlpha != 1.0 {
		t.Errorf("expected exitAlpha 1.0, got %f", s.ExitAlpha)
	}

	// 2. Update to thinking
	registry.UpdatePhase(reqID, model.PhaseThinking, 0, 0)
	sessions = registry.GetActiveSessions()
	if sessions[0].FlowPhase != model.PhaseThinking {
		t.Errorf("expected phase THINKING, got %s", sessions[0].FlowPhase)
	}

	// 3. Record first chunk
	registry.RecordChunk(reqID, 15, true, 250)
	sessions = registry.GetActiveSessions()
	if sessions[0].FlowPhase != model.PhaseStreamingBack {
		t.Errorf("expected phase STREAMING_BACK, got %s", sessions[0].FlowPhase)
	}
	if sessions[0].TimeToFirstTokenMs != 250 {
		t.Errorf("expected TTFT 250ms, got %d", sessions[0].TimeToFirstTokenMs)
	}

	// 4. Complete session and verify 300ms retirement
	registry.CompleteSession(reqID, 150)
	sessions = registry.GetActiveSessions()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session still in retiring state, got %d", len(sessions))
	}
	if !sessions[0].IsRetiring {
		t.Errorf("expected is_retiring true")
	}

	// Wait 100ms: should be at alpha 0.8
	time.Sleep(100 * time.Millisecond)
	sessions = registry.GetActiveSessions()
	if len(sessions) > 0 && sessions[0].ExitAlpha >= 1.0 {
		t.Errorf("expected exitAlpha to have decreased, got %f", sessions[0].ExitAlpha)
	}

	// Wait full 350ms for complete retirement
	time.Sleep(280 * time.Millisecond)
	sessions = registry.GetActiveSessions()
	if len(sessions) != 0 {
		t.Errorf("expected 0 sessions after retirement, got %d", len(sessions))
	}
}

func TestInFlightRegistry_RetirementCancellationOnNewRequest(t *testing.T) {
	registry := NewInFlightRegistry()
	defer registry.Close()

	req1 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	reqID1 := registry.RegisterSession(req1, "sess-reuse", "app", "user@test.com", "claude-3-7-sonnet", false)

	// Complete first request -> enters retirement
	registry.CompleteSession(reqID1, 50)
	time.Sleep(70 * time.Millisecond)

	sessions := registry.GetActiveSessions()
	if len(sessions) != 1 || !sessions[0].IsRetiring {
		t.Fatalf("expected retiring session")
	}

	// Now register a new request on same session
	req2 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	reqID2 := registry.RegisterSession(req2, "sess-reuse", "app", "user@test.com", "claude-3-7-sonnet", false)
	if reqID2 == reqID1 {
		t.Errorf("expected new request ID")
	}

	sessions = registry.GetActiveSessions()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 active session replacing the retired one, got %d", len(sessions))
	}
	if sessions[0].IsRetiring {
		t.Errorf("expected new session to not be retiring")
	}
	if sessions[0].ExitAlpha != 1.0 {
		t.Errorf("expected exitAlpha reset to 1.0, got %f", sessions[0].ExitAlpha)
	}
}

func TestInFlightRegistry_ConcurrentAccess(t *testing.T) {
	registry := NewInFlightRegistry()
	defer registry.Close()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
			reqID := registry.RegisterSession(req, "", "ide", "bot@ai.com", "gemini-flash", id%2 == 0)
			registry.UpdatePhase(reqID, model.PhaseThinking, 20.0, 100)
			registry.RecordChunk(reqID, 10, true, 80)
			_ = registry.GetActiveSessions()
			_ = registry.GetActiveSessionItems()
			_ = registry.ActiveCount()
			registry.CompleteSession(reqID, 100)
		}(i)
	}

	wg.Wait()
}

func TestDominantFlowPhase(t *testing.T) {
	cases := []struct {
		phases   []model.SessionFlowPhase
		expected model.SessionFlowPhase
	}{
		{[]model.SessionFlowPhase{}, model.PhaseUnknown},
		{[]model.SessionFlowPhase{model.PhaseDispatching, model.PhaseThinking}, model.PhaseThinking},
		{[]model.SessionFlowPhase{model.PhaseThinking, model.PhaseStreamingBack}, model.PhaseStreamingBack},
		{[]model.SessionFlowPhase{model.PhaseCompleted, model.PhaseStreamingBack}, model.PhaseStreamingBack},
		{[]model.SessionFlowPhase{model.PhaseFailed, model.PhaseCompleted}, model.PhaseCompleted},
		{[]model.SessionFlowPhase{model.PhaseFailed, model.PhaseInterrupted}, model.PhaseFailed},
	}

	for i, tc := range cases {
		got := model.DominantFlowPhase(tc.phases)
		if got != tc.expected {
			t.Errorf("case %d: expected %s, got %s", i, tc.expected, got)
		}
	}
}

func TestInFlightRegistry_RefreshAccountQuotasDoesNotDeadlock(t *testing.T) {
	registry := NewInFlightRegistry(func([]model.ActiveSessionNodeState) {})
	defer registry.Close()

	// 每次解析都返回新值，保证刷新时必然发生徽章变更并触发广播。
	var reads atomic.Int64
	registry.SetQuotaResolver(func(string, string, string) string {
		return strconv.FormatInt(reads.Add(1), 10) + "%"
	})

	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	registry.RegisterSession(req, "sess-quota", "app", "dev@example.com", "gemini-flash", false, true, "acc_1")

	done := make(chan struct{})
	go func() {
		registry.RefreshAccountQuotas("acc_1")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("RefreshAccountQuotas deadlocked while holding the registry lock")
	}
}

func TestInFlightRegistry_DynamicQuotaResolution(t *testing.T) {
	registry := NewInFlightRegistry()
	defer registry.Close()

	currentQuota := "5h 68%"
	registry.SetQuotaResolver(func(accountID, accountEmail, modelName string) string {
		if accountEmail == "dev@example.com" {
			return currentQuota
		}
		return ""
	})

	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	reqID := registry.RegisterSession(req, "sess-1", "app", "dev@example.com", "gemini-flash", false, true, "acc_1")
	registry.SetQuotaBadge(reqID, "5h 68%")

	sessions := registry.GetActiveSessions()
	if len(sessions) != 1 || sessions[0].QuotaBadgeText != "5h 68%" {
		t.Fatalf("expected 5h 68%%, got %v", sessions[0].QuotaBadgeText)
	}

	// 模拟外部配额更新至 67%
	currentQuota = "5h 67%"
	// 动态快照校准
	sessionsAfterUpdate := registry.GetActiveSessions()
	if sessionsAfterUpdate[0].QuotaBadgeText != "5h 67%" {
		t.Fatalf("expected dynamically resolved 5h 67%%, got %s", sessionsAfterUpdate[0].QuotaBadgeText)
	}

	// 显式触发账号刷新
	registry.RefreshAccountQuotas("acc_1")
	sessionsAfterRefresh := registry.GetActiveSessions()
	if sessionsAfterRefresh[0].QuotaBadgeText != "5h 67%" {
		t.Fatalf("expected refreshed 5h 67%%, got %s", sessionsAfterRefresh[0].QuotaBadgeText)
	}
}

// TestInFlightRegistry_TickerBroadcastThrottled 断言 30ms ticker 只在内容变化时广播。
// 回归点：历史实现每个 tick 无条件广播，有请求在途时产生 33 次/秒 IPC 与前端渲染，
// 而 elapsedSeconds 只有整秒粒度，绝大多数 payload 完全相同。
func TestInFlightRegistry_TickerBroadcastThrottled(t *testing.T) {
	var count atomic.Int32
	registry := NewInFlightRegistry(func([]model.ActiveSessionNodeState) {
		count.Add(1)
	})
	defer registry.Close()

	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	registry.RegisterSession(req, "sess-throttle", "app", "dev@example.com", "gemini-flash", false)

	// 等待注册时的初始广播落地。
	time.Sleep(100 * time.Millisecond)
	count.Store(0)

	// 1.1 秒内 elapsedSeconds 只会跳变 1~2 次，广播次数应远低于 30ms ticker 的 36 次。
	time.Sleep(1100 * time.Millisecond)

	if got := count.Load(); got > 4 {
		t.Fatalf("1.1s 内广播次数应 <= 4（仅整秒变化），实际 %d 次", got)
	}
	if got := count.Load(); got == 0 {
		t.Fatal("整秒 elapsedSeconds 变化仍应触发广播，实际 0 次")
	}
}
