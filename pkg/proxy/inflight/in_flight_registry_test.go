package inflight

import (
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
)

func TestInFlightBroadcastSerializesReentryAndConcurrentTriggers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRegistry()
		defer r.Close()
		entered, release := make(chan struct{}), make(chan struct{})
		var snapshots [][]model.ActiveSessionNodeState
		var callbacks atomic.Int32
		r.SetBroadcaster(func(snapshot []model.ActiveSessionNodeState) {
			if callbacks.Add(1) != 1 {
				t.Error("overlapping callbacks")
			}
			defer callbacks.Add(-1)
			snapshots = append(snapshots, slices.Clone(snapshot))
			_ = r.GetActiveSessions()
			r.BroadcastActiveSessions()
			if len(snapshots) == 1 {
				close(entered)
				<-release
			}
			snapshot[0].AccountEmail = "callback-mutated"
		})
		reqID := r.RegisterSessionWithParams(RegisterSessionParams{
			SessionID:  "session",
			Host:       "app",
			Email:      "test@example.invalid",
			ModelName:  "model",
			IsOfficial: true,
		})
		<-entered
		r.UpdatePhase(reqID, model.PhaseThinking, 0, 0)
		r.UpdatePhase(reqID, model.PhaseStreamingBack, 12, 25)
		r.SetQuotaBadge(reqID, "updated")
		r.UpdateAttribution(reqID, "account", "test@example.invalid", true, model.SessionAttribution{RuntimeModelID: "resolved"})
		var wg sync.WaitGroup
		for range 32 {
			wg.Go(r.BroadcastActiveSessions)
		}
		wg.Wait()
		synctest.Wait()
		if len(snapshots) != 1 {
			t.Fatalf("published ahead of blocked callback: %d", len(snapshots))
		}
		close(release)
		synctest.Wait()
		if len(snapshots) != 2 {
			t.Fatalf("expected initial and latest snapshots, got %d", len(snapshots))
		}
		if got := snapshots[1][0]; got.FlowPhase != model.PhaseStreamingBack || got.TokensPerSecond != 12 || got.RuntimeModelID != "resolved" {
			t.Fatalf("lost latest state: %+v", got)
		}
		r.BroadcastActiveSessions()
		synctest.Wait()
		if len(snapshots) != 2 {
			t.Fatal("duplicate snapshot after callback mutation/reentry")
		}

		r.SetBroadcaster(nil)
		r.RegisterSessionWithParams(RegisterSessionParams{
			Request:    &http.Request{Header: http.Header{"X-Request-Id": {"a"}}},
			SessionID:  "second",
			Host:       "cli",
			ModelName:  "model",
			IsOfficial: true,
		})
		synctest.Wait()
		want := r.GetActiveSessions()
		for range 20 {
			if got := r.GetActiveSessions(); len(got) != 2 || got[0].RequestID != "a" || !slices.Equal(got, want) {
				t.Fatalf("unstable snapshot: %+v", got)
			}
		}
		calls := 0
		r.SetBroadcaster(func([]model.ActiveSessionNodeState) {
			calls++
			r.SetBroadcaster(nil)
			r.Close()
			r.BroadcastActiveSessions()
		})
		r.BroadcastActiveSessions()
		r.BroadcastActiveSessions()
		if calls != 1 {
			t.Fatalf("replacement/close callbacks = %d", calls)
		}
	})
}

func TestInFlightBroadcastRetirementStepsAndReappearance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var snapshots [][]model.ActiveSessionNodeState
		events := make(chan []model.ActiveSessionNodeState, 16)
		r := NewRegistry(func(snapshot []model.ActiveSessionNodeState) {
			events <- snapshot
		})
		collect := func() {
			synctest.Wait()
			for len(events) > 0 {
				snapshots = append(snapshots, <-events)
			}
		}
		defer r.Close()
		var resolutions atomic.Int32
		r.SetQuotaResolver(func(string, string, string) string {
			resolutions.Add(1)
			return ""
		})
		r.BroadcastActiveSessions()
		if len(snapshots) != 0 {
			t.Fatal("initial idle snapshot was broadcast")
		}
		req := &http.Request{Header: http.Header{"X-Request-Id": {"request"}}}
		reqID := r.RegisterSessionWithParams(RegisterSessionParams{
			Request:    req,
			SessionID:  "session",
			Host:       "app",
			ModelName:  "model",
			IsOfficial: true,
		})
		collect()
		r.CompleteSession(reqID, 10)
		collect()
		if len(snapshots) != 2 || !snapshots[1][0].IsRetiring || snapshots[1][0].ExitAlpha != 1 {
			t.Fatalf("missing immediate retirement: %+v", snapshots)
		}
		for tick := 1; tick <= 10; tick++ {
			before := resolutions.Load()
			time.Sleep(30 * time.Millisecond)
			collect()
			if got, want := len(snapshots), 2+tick/2; got != want {
				t.Fatalf("tick %d: broadcasts = %d, want %d", tick, got, want)
			}
			if tick%2 == 1 && resolutions.Load() != before {
				t.Fatalf("unchanged retirement tick %d constructed a snapshot", tick)
			}
			last := snapshots[len(snapshots)-1]
			if tick == 10 {
				if last == nil || len(last) != 0 {
					t.Fatalf("missing final non-nil empty snapshot: %+v", last)
				}
			} else {
				want := max(0.2, 1-float64(tick/2)*0.2)
				if len(last) != 1 || last[0].ExitAlpha != want {
					t.Fatalf("tick %d: wrong retirement step: %+v", tick, last)
				}
			}
			r.BroadcastActiveSessions()
			collect()
			if len(snapshots) != 2+tick/2 {
				t.Fatalf("periodic path duplicated retirement tick %d", tick)
			}
		}
		r.RegisterSessionWithParams(RegisterSessionParams{
			Request:    req,
			SessionID:  "session",
			Host:       "app",
			ModelName:  "model",
			IsOfficial: true,
		})
		collect()
		if len(snapshots) != 8 || len(snapshots[7]) != 1 || snapshots[7][0].IsRetiring {
			t.Fatalf("identical session did not reappear: %+v", snapshots)
		}
		r.Close()
		time.Sleep(400 * time.Millisecond)
		r.BroadcastActiveSessions()
		collect()
		if len(snapshots) != 8 {
			t.Fatal("broadcast after close")
		}
	})
}

func TestInFlightContextTokensAndCompressionDetection(t *testing.T) {
	reg := NewRegistry()
	defer reg.Close()
	reqID := reg.RegisterSessionWithParams(RegisterSessionParams{
		SessionID:  "sess-1",
		Host:       "app",
		Email:      "user@example.com",
		ModelName:  "gemini-4-argon-medium",
		IsOfficial: true,
	})
	reg.SetContextTokens(reqID, 73200)

	snap := reg.GetActiveSessions()
	if len(snap) != 1 || snap[0].ContextTokens != 73200 {
		t.Fatalf("GetActiveSessions ContextTokens = %+v, want 73200", snap)
	}

	reg.CompleteSession(reqID, 75000, 73200)
	snapAfter := reg.GetActiveSessions()
	if len(snapAfter) != 1 || snapAfter[0].TokenCount != 75000 || snapAfter[0].ContextTokens != 73200 {
		t.Fatalf("CompleteSession GetActiveSessions = %+v, want TokenCount=75000 ContextTokens=73200", snapAfter)
	}
	item := snapAfter[0].ToSessionItem()
	if item.TotalTokens != 75000 || item.ContextTokens != 73200 || item.LastModelID != "gemini-4-argon-medium" {
		t.Fatalf("ToSessionItem = %+v, want TotalTokens=75000 ContextTokens=73200 LastModelID=gemini-4-argon-medium", item)
	}

	body := []byte(`{"requestId":"agent/123","checkpoint_index":42,"request":{"contents":[{"role":"user","parts":[{"text":"<CONTEXT_SUMMARY>\ntruncated history\n</CONTEXT_SUMMARY>"}]}]}}`)
	state := requestctx.DetectContextCompressionState(body)
	if state != requestctx.CompressionStateCompressed {
		t.Fatalf("DetectContextCompressionState = %v, want %v", state, requestctx.CompressionStateCompressed)
	}
	if requestctx.IsAuxiliaryTask(state) {
		t.Fatalf("IsAuxiliaryTask(CompressionStateCompressed) = true, want false")
	}
	cp := requestctx.ExtractCheckpointIndex(body)
	if cp == nil || *cp != 42 {
		t.Fatalf("ExtractCheckpointIndex = %v, want 42", cp)
	}
}

func TestInFlightAuxiliaryLock(t *testing.T) {
	reg := NewRegistry()
	defer reg.Close()
	reqComp := reg.RegisterSessionWithParams(RegisterSessionParams{
		SessionID:  "conv-lock",
		Host:       "app",
		Email:      "a@example.com",
		ModelName:  "gemini-3-flash",
		IsOfficial: true,
	})
	reg.SetLiveAction(reqComp, "compression_task", "", "", true)
	reg.SetLiveAction(reqComp, "responding", "", "", false)
	active := reg.GetActiveSessions()
	if len(active) != 1 || active[0].ActionKind != "compression_task" {
		t.Fatalf("expected locked compression_task action, got %+v", active)
	}
}

func TestInFlightLiveActionSyncsPhaseAndActionStartedAt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := NewRegistry()
		defer reg.Close()
		reqID := reg.RegisterSessionWithParams(RegisterSessionParams{
			SessionID:  "conv-phase-sync",
			Host:       "app",
			Email:      "a@example.com",
			ModelName:  "gemini-4-neon-xhigh",
			IsOfficial: true,
		})
		reg.SetLiveAction(reqID, "waiting", "", "", false)
		snap := reg.GetActiveSessions()
		if len(snap) != 1 || snap[0].FlowPhase != model.PhaseDispatching || snap[0].ActionKind != "waiting" || snap[0].ActionLabel != "等待响应" {
			t.Fatalf("waiting state = %+v", snap)
		}
		waitStart := snap[0].ActionStartedAtMs

		time.Sleep(2 * time.Second)
		reg.SetLiveAction(reqID, "thinking", "", "", false)
		// 思考期间收到分片只累计吞吐，不得把 FlowPhase 盲目改为 STREAMING_BACK。
		reg.RecordChunk(reqID, 12, true, 2000)
		snap = reg.GetActiveSessions()
		if len(snap) != 1 || snap[0].FlowPhase != model.PhaseThinking || snap[0].ActionKind != "thinking" || snap[0].ActionStartedAtMs <= waitStart {
			t.Fatalf("thinking state = %+v (waitStart=%d)", snap, waitStart)
		}
		thinkStart := snap[0].ActionStartedAtMs

		time.Sleep(1500 * time.Millisecond)
		reg.SetLiveAction(reqID, "tool_call", "edit_file", "main.go", false)
		snap = reg.GetActiveSessions()
		if len(snap) != 1 || snap[0].FlowPhase != model.PhaseStreamingBack || snap[0].ActionKind != "tool_call" || snap[0].ActionStartedAtMs <= thinkStart {
			t.Fatalf("tool_call state = %+v (thinkStart=%d)", snap, thinkStart)
		}

		reg.SetLiveAction(reqID, "retrying", "", "", false)
		snap = reg.GetActiveSessions()
		if len(snap) != 1 || snap[0].FlowPhase != model.PhaseDispatching || snap[0].ActionKind != "retrying" || snap[0].ActionLabel != "重试中" {
			t.Fatalf("retrying state = %+v", snap)
		}
	})
}

func TestInFlightReopenResumesTickerAndSkipsExpiredSnapshots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		events := make(chan []model.ActiveSessionNodeState, 32)
		r := NewRegistry(func(snapshot []model.ActiveSessionNodeState) {
			events <- snapshot
		})
		defer r.Close()

		drain := func() [][]model.ActiveSessionNodeState {
			synctest.Wait()
			var out [][]model.ActiveSessionNodeState
			for len(events) > 0 {
				out = append(out, <-events)
			}
			return out
		}

		// Close 后应忽略新注册，避免关闭窗口期遗留无法清理的孤儿条目。
		r.Close()
		r.RegisterSessionWithParams(RegisterSessionParams{
			SessionID:  "closed-sess",
			Host:       "app",
			Email:      "closed@example.com",
			ModelName:  "model",
			IsOfficial: true,
		})
		if got := r.GetActiveSessions(); len(got) != 0 {
			t.Fatalf("expected closed registry to stay empty, got %+v", got)
		}

		// Reopen 后恢复定时器（耗时递增 + 退场回收）与广播能力。
		r.Reopen()
		reqID := r.RegisterSessionWithParams(RegisterSessionParams{
			SessionID:  "reopened-sess",
			Host:       "app",
			Email:      "user@example.com",
			ModelName:  "gemini-4-neon-xhigh",
			IsOfficial: true,
		})
		_ = drain()

		time.Sleep(1100 * time.Millisecond)
		synctest.Wait()
		active := r.GetActiveSessions()
		if len(active) != 1 || active[0].ElapsedSeconds < 1 {
			t.Fatalf("expected reopened ticker to advance elapsedSeconds, got %+v", active)
		}

		r.CompleteSession(reqID, 42)
		_ = drain()

		// 即使在 stepTickerLocked 尚未删除前的临界时刻，snapshotLocked 也不得下发 ExitAlpha==0 的已过期幽灵节点。
		r.mu.RLock()
		expiredSnap := r.snapshotLocked(time.Now().Add(300 * time.Millisecond))
		r.mu.RUnlock()
		if len(expiredSnap) != 0 {
			t.Fatalf("expected expired retiring session to be omitted from snapshot, got %+v", expiredSnap)
		}

		time.Sleep(320 * time.Millisecond)
		snaps := drain()
		if got := r.GetActiveSessions(); len(got) != 0 {
			t.Fatalf("expected reopened ticker to reap retired session, got %+v", got)
		}
		if len(snaps) == 0 || len(snaps[len(snaps)-1]) != 0 {
			t.Fatalf("expected empty final broadcast after retirement, got %+v", snaps)
		}
	})
}

func TestAccountActivityUsesLiveGatewayIdentityOnly(t *testing.T) {
	reg := NewRegistry()
	defer reg.Close()
	reg.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
		t.Fatal("polling accounts should not load external sessions")
		return nil
	})
	sessions := []model.ActiveSessionNodeState{
		{IsOfficial: true, AccountID: "a"},
		{IsOfficial: true, AccountEmail: " B@example.com "},
		{IsOfficial: true, AccountID: "a"},
		{IsOfficial: true, AccountID: "c", IsRetiring: true},
		{IsOfficial: true, AccountID: "d", ActionKind: "local_tool"},
		{IsOfficial: true, AccountID: "e", ActionKind: "background_task"},
		{IsOfficial: false, AccountID: "f"},
		{IsOfficial: true, AccountID: "missing"},
	}
	var accounts []model.AccountInfo
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		accounts = append(accounts, model.AccountInfo{ID: id, Profile: model.AccountProfile{Email: id + "@example.com"}})
	}
	for i, entry := range sessions {
		reg.sessions[strconv.Itoa(i)] = &activeEntry{accountID: entry.AccountID, accountEmail: entry.AccountEmail, isOfficial: entry.IsOfficial, isRetiring: entry.IsRetiring, actionKind: entry.ActionKind}
	}
	for _, activity := range []AccountActivity{reg.AccountActivity(), SessionActivity(sessions)} {
		ids := activity.IDs(accounts)
		if len(ids) != 2 || !ids["a"] || !ids["b"] {
			t.Fatalf("unexpected active IDs %v", ids)
		}
	}
}

func TestBroadcastDuringExternalLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewRegistry()
		defer r.Close()
		id := r.RegisterSessionWithParams(RegisterSessionParams{SessionID: "session-1", Host: "app"})
		synctest.Wait()
		var last model.SessionFlowPhase
		r.SetBroadcaster(func(nodes []model.ActiveSessionNodeState) {
			if len(nodes) > 0 {
				last = nodes[0].FlowPhase
			}
		})
		entered, release := make(chan struct{}), make(chan struct{})
		once := true
		r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			if once {
				once = false
				close(entered)
				<-release
			}
			return nil
		})
		go r.BroadcastActiveSessions()
		<-entered
		r.UpdatePhase(id, model.PhaseStreamingBack, 12, 25)
		synctest.Wait()
		close(release)
		synctest.Wait()
		if last != model.PhaseStreamingBack {
			t.Fatalf("读取外部会话期间的新状态丢失，最后收到 %q", last)
		}
	})
}

func BenchmarkBroadcastWhileBusy(b *testing.B) {
	r := NewRegistry()
	defer r.Close()
	id := r.RegisterSessionWithParams(RegisterSessionParams{SessionID: "session-1", Host: "app"})
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	r.SetBroadcaster(func(nodes []model.ActiveSessionNodeState) {
		select {
		case <-entered:
		default:
			close(entered)
			<-release
		}
	})
	go r.BroadcastActiveSessions()
	<-entered
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		r.UpdatePhase(id, model.PhaseStreamingBack, float64(i+1), 25)
	}
}

func TestBroadcastReplacesProviderDuringRead(t *testing.T) {
	r := NewRegistry()
	defer r.Close()
	var published []string
	r.SetBroadcaster(func(nodes []model.ActiveSessionNodeState) {
		for _, n := range nodes {
			published = append(published, n.SessionID)
		}
	})
	reads := 0
	r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
		r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			reads++
			if reads > 2 {
				t.Fatal("提供器重入导致重复广播")
			}
			r.BroadcastActiveSessions()
			return []model.ActiveSessionNodeState{{SessionID: "new-session"}}
		})
		return []model.ActiveSessionNodeState{{SessionID: "old-session"}}
	})
	r.BroadcastActiveSessions()
	if !slices.Equal(published, []string{"new-session"}) {
		t.Fatalf("接收了过期快照或重复回调 %v", published)
	}
}

func TestBroadcastIncludesFinalLocalRemoval(t *testing.T) {
	r := NewRegistry()
	defer r.Close()
	var published []string
	local := "first"
	r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
		if local == "" {
			return nil
		}
		return []model.ActiveSessionNodeState{{SessionID: local}}
	})
	r.SetBroadcaster(func(nodes []model.ActiveSessionNodeState) {
		if len(nodes) == 0 {
			published = append(published, "")
			return
		}
		published = append(published, nodes[0].SessionID)
		if local == "first" {
			local = "second"
		} else {
			local = ""
		}
		r.BroadcastActiveSessions()
	})
	r.BroadcastActiveSessions()
	if !slices.Equal(published, []string{"first", "second", ""}) {
		t.Fatalf("最后一次本地任务移除未广播 %q", published)
	}
}
