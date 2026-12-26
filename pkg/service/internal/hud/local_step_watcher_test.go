package hud

import (
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
)

func BenchmarkWatcherGatewayCheck(b *testing.B) {
	d := &Deps{ProxyServer: proxy.NewServer(nil, nil, nil, nil, nil, nil)}
	r := d.ProxyServer.GetInFlightRegistry()
	b.Cleanup(r.Close)
	for i := range 32 {
		r.RegisterSessionWithParams(inflight.RegisterSessionParams{SessionID: fmt.Sprintf("conv-%d", i), Host: "app"})
	}
	var calls atomic.Int64
	r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
		calls.Add(1)
		return nil
	})
	b.ReportAllocs()
	for b.Loop() {
		if hasActiveGatewayRequestForConv(d, "conv-absent") {
			b.Fatal("unexpected match")
		}
	}
	b.ReportMetric(float64(calls.Load())/float64(b.N), "provider/op")
}

func TestWatcherOnlyStopsForLiveGatewayRequests(t *testing.T) {
	d := &Deps{ProxyServer: proxy.NewServer(nil, nil, nil, nil, nil, nil)}
	r := d.ProxyServer.GetInFlightRegistry()
	defer r.Close()
	r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
		t.Error("观察本地步骤不应构造外部快照")
		return nil
	})
	const id = "session-1"
	register := func(kind string) string {
		req := r.RegisterSessionWithParams(inflight.RegisterSessionParams{SessionID: id, Host: "app"})
		r.SetLiveAction(req, kind, "", "", true)
		return req
	}
	for _, kind := range []string{"prompt_optimize", "prompt_prediction", "title_generation", "local_tool", "background_task"} {
		register(kind)
	}
	if hasActiveGatewayRequestForConv(d, id) {
		t.Fatal("辅助任务或本地步骤被当作真实推理")
	}
	first := register("thinking")
	second := register("responding")
	r.CompleteSession(second, 1)
	if !hasActiveGatewayRequestForConv(d, id) {
		t.Fatal("遗漏同会话的另一个在途请求")
	}
	r.CompleteSession(first, 1)
	if hasActiveGatewayRequestForConv(d, id) {
		t.Fatal("退场请求被判为仍在途")
	}
}

func TestMetricsTimestampPrecedesExternalLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &Deps{HUD: NewCoordinator(), ProxyServer: proxy.NewServer(nil, nil, nil, nil, nil, nil)}
		r := d.ProxyServer.GetInFlightRegistry()
		defer r.Close()
		const id = "session-1"
		req := r.RegisterSessionWithParams(inflight.RegisterSessionParams{SessionID: id, Host: "app"})
		r.UpdatePhase(req, model.PhaseStreamingBack, 12, 25)
		entered, release := make(chan struct{}), make(chan struct{})
		var calls atomic.Int32
		r.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}
			return nil
		})
		earlier := make(chan *model.ComposerHUDMetrics, 1)
		go func() { earlier <- BuildMetrics(d, t.Context(), model.HostTypeApp, id, "", "") }()
		<-entered
		time.Sleep(time.Millisecond)
		r.CompleteSession(req, 42)
		latest := BuildMetrics(d, t.Context(), model.HostTypeApp, id, "", "")
		time.Sleep(time.Millisecond)
		close(release)
		if old := <-earlier; old.UpdatedAt >= latest.UpdatedAt || calls.Load() != 2 {
			t.Fatalf("快照时间错序或重复读取，旧 %d 新 %d 读取 %d", old.UpdatedAt, latest.UpdatedAt, calls.Load())
		}
	})
}
