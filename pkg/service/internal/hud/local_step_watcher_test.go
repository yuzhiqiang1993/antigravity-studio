package hud

import (
	"fmt"
	"sync/atomic"
	"testing"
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
