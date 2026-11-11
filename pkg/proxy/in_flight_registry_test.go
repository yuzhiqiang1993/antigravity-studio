package proxy

import (
	"math"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestInFlightBroadcastSerializesReentryAndConcurrentTriggers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewInFlightRegistry()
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
			// Neither reads nor synchronous publication may deadlock on callback reentry.
			_ = r.GetActiveSessions()
			r.BroadcastActiveSessions()
			if len(snapshots) == 1 {
				close(entered)
				<-release
			}
			// Callback-owned payloads must not corrupt the deduplication cache.
			snapshot[0].AccountEmail = "callback-mutated"
		})
		reqID := r.RegisterSession(nil, "session", "app", "test@example.invalid", "model", false)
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

		// Stable request ordering makes repeated snapshots comparable even with multiple entries.
		r.SetBroadcaster(nil)
		r.RegisterSession(&http.Request{Header: http.Header{"X-Request-Id": {"a"}}}, "second", "cli", "", "model", false)
		synctest.Wait()
		want := r.GetActiveSessions()
		for range 20 {
			if got := r.GetActiveSessions(); len(got) != 2 || got[0].RequestID != "a" || !slices.Equal(got, want) {
				t.Fatalf("unstable snapshot: %+v", got)
			}
		}
		// Replacing the receiver must invalidate its cache; Close must also be reentrant.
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
		r := NewInFlightRegistry(func(snapshot []model.ActiveSessionNodeState) {
			events <- snapshot
		})
		collect := func() {
			synctest.Wait()
			for len(events) > 0 {
				snapshots = append(snapshots, <-events)
			}
		}
		defer r.Close()
		// An uncached badge also detects unnecessary snapshot construction on unchanged ticks.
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
		reqID := r.RegisterSession(req, "session", "app", "", "model", false)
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
		r.RegisterSession(req, "session", "app", "", "model", false)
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

func TestResolveQuotaBadgeTextFormatting(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	gemini := "gemini"
	if err := accountStore.SaveQuotaSnapshot("acc-1", model.AccountQuotaSnapshot{
		AccountID: "acc-1",
		Groups: []model.QuotaGroup{
			{
				ID:     "gemini",
				Family: gemini,
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Family: &gemini, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.99997, Percentage: 100},
					{ID: "gemini-weekly", Family: &gemini, Window: model.QuotaWindowWeekly, RemainingFraction: 1, Percentage: 100},
				},
			},
			{
				ID:     model.QuotaGroupGeminiArgon,
				Family: gemini,
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-argon-wtu-weekly", Family: &gemini, Window: model.QuotaWindowWeekly, RemainingFraction: 0.44284213, Percentage: 44},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	srv := &Server{accountStore: accountStore}
	if got := srv.resolveQuotaBadgeText("acc-1", "", "gemini-3.8-flash"); got != "5h 99.99%" {
		t.Fatalf("gemini badge = %q, want 5h 99.99%%", got)
	}
	if got := srv.resolveQuotaBadgeText("acc-1", "", "gemini-4-argon-high"); got != "周 44.28%" {
		t.Fatalf("argon badge = %q, want 周 44.28%%", got)
	}

	for _, tc := range []struct {
		q    model.ModelQuotaInfo
		want string
		ok   bool
	}{
		{model.ModelQuotaInfo{RemainingFraction: 1}, "100%", true},
		{model.ModelQuotaInfo{RemainingFraction: 0.00003}, "0.01%", true},
		{model.ModelQuotaInfo{RemainingFraction: 0}, "0%", true},
		{model.ModelQuotaInfo{RemainingFraction: 0.8, IsExhausted: true}, "0%", true},
		{model.ModelQuotaInfo{RemainingFraction: math.NaN()}, "", false},
	} {
		got, ok := formatQuotaBadgePercent(&tc.q)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("formatQuotaBadgePercent(%+v) = (%q, %v), want (%q, %v)", tc.q, got, ok, tc.want, tc.ok)
		}
	}
}

func TestInFlightContextTokensAndCompressionDetection(t *testing.T) {
	reg := NewInFlightRegistry()
	defer reg.Close()
	reqID := reg.RegisterSession(nil, "sess-1", "app", "user@example.com", "gemini-4-argon-medium", false)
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
	state := DetectContextCompressionState(body)
	if state != CompressionStateCompressed {
		t.Fatalf("DetectContextCompressionState = %v, want %v", state, CompressionStateCompressed)
	}
	if IsAuxiliaryTask(state) {
		t.Fatalf("IsAuxiliaryTask(CompressionStateCompressed) = true, want false")
	}
	cp := ExtractCheckpointIndex(body)
	if cp == nil || *cp != 42 {
		t.Fatalf("ExtractCheckpointIndex = %v, want 42", cp)
	}
}
