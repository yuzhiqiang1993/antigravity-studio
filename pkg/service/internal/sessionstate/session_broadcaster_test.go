package sessionstate

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
)

func TestSessionBroadcasterSharesImmediateAndPeriodicSnapshots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		registry := inflight.NewRegistry()
		defer registry.Close()
		broadcaster := NewSessionBroadcaster(registry, func([]model.ActiveSessionNodeState) {})
		if broadcaster.interval != 400*time.Millisecond {
			t.Fatalf("changed metrics interval: %v", broadcaster.interval)
		}
		var snapshots [][]model.ActiveSessionNodeState
		events := make(chan []model.ActiveSessionNodeState, 16)
		registry.SetBroadcaster(func(snapshot []model.ActiveSessionNodeState) {
			events <- snapshot
		})
		collect := func() {
			synctest.Wait()
			for len(events) > 0 {
				snapshots = append(snapshots, <-events)
			}
		}
		broadcaster.Start()
		defer broadcaster.Stop()
		reqID := registry.RegisterSessionWithParams(inflight.RegisterSessionParams{
			SessionID:  "session",
			Host:       "app",
			ModelName:  "model",
			IsOfficial: true,
		})
		collect()
		registry.RecordChunk(reqID, 10, true, 100)
		collect()
		if len(snapshots) != 2 || snapshots[1][0].FlowPhase != model.PhaseStreamingBack {
			t.Fatalf("missing immediate first chunk: %+v", snapshots)
		}
		time.Sleep(200 * time.Millisecond)
		registry.RecordChunk(reqID, 30, false, 200)
		collect()
		if len(snapshots) != 2 {
			t.Fatal("ordinary chunk bypassed periodic cadence")
		}
		time.Sleep(200 * time.Millisecond)
		collect()
		if len(snapshots) != 3 || snapshots[2][0].TokensPerSecond != 200 {
			t.Fatalf("periodic metrics missing at 400ms: %+v", snapshots)
		}
		time.Sleep(400 * time.Millisecond)
		collect()
		if len(snapshots) != 3 {
			t.Fatal("unchanged 400ms snapshot was repeated")
		}
		registry.SetQuotaBadge(reqID, "updated")
		collect()
		if len(snapshots) != 4 || snapshots[3][0].QuotaBadgeText != "updated" {
			t.Fatal("deduplication lost quota change")
		}
		broadcaster.Stop()
		registry.Close()
		time.Sleep(800 * time.Millisecond)
		collect()
		if len(snapshots) != 4 {
			t.Fatal("stopped broadcaster continued publishing")
		}
	})
}

func TestSessionBroadcasterLifecycleIsIdempotent(t *testing.T) {
	broadcaster := NewSessionBroadcaster(inflight.NewRegistry(), func([]model.ActiveSessionNodeState) {})
	broadcaster.Stop()
	broadcaster.Start()
	broadcaster.Start()
	broadcaster.Stop()
	broadcaster.Stop()
	broadcaster.Start()
	broadcaster.Stop()

	broadcaster.mu.Lock()
	defer broadcaster.mu.Unlock()
	if broadcaster.stopCh != nil || broadcaster.doneCh != nil || broadcaster.stopping {
		t.Fatalf("broadcaster did not fully stop: %+v", broadcaster)
	}
}

func TestStopDoesNotWaitForNextBroadcast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := inflight.NewRegistry()
		defer r.Close()
		id := r.RegisterSessionWithParams(inflight.RegisterSessionParams{SessionID: "session-test", Host: "app"})
		synctest.Wait()
		b := NewSessionBroadcaster(r, func([]model.ActiveSessionNodeState) {})
		first, next := make(chan struct{}), make(chan struct{})
		reads := 0
		r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			reads++
			if reads == 1 {
				<-first
			} else {
				<-next
			}
			return nil
		})
		b.Start()
		time.Sleep(b.interval)
		synctest.Wait()
		done := make(chan struct{})
		go func() { b.Stop(); close(done) }()
		synctest.Wait()
		r.UpdatePhase(id, model.PhaseStreamingBack, 10, 20)
		close(first)
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Error("停止周期广播器仍在等待后续变更")
		}
		close(next)
		synctest.Wait()
		if reads != 2 {
			t.Fatalf("在途变更丢失或重复采样 %d 次", reads)
		}
	})
}
