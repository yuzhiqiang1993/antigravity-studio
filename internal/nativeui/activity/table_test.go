package activity

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestActivityTableEmptyResizeAndContext(t *testing.T) {
	var a *screen
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		a.data = ui.NewSignal(&model.ActivityPage{})
		a.loading = ui.NewSignal(false)
		a.detailed = ui.NewSignal(false)
		a.timeline = ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.results)
	}, 1108, 640)
	defer tt.Close()
	tt.SetReduceMotion(true)
	tt.Frame()
	for _, width := range []int{640, 1108} {
		tt.Resize(float32(width), 640)
		tt.Frame()
		r, ok := tt.Find(a.T("activityTimeRangeEmpty"))
		if !ok || r.H > 32 || r.W < 90 || math.Abs(float64(r.Center().X)-float64(width)/2) > 5 {
			t.Fatalf("empty title at %d: %+v", width, r)
		}
	}
	a.data.Set(&model.ActivityPage{Items: []model.ActivityLog{
		{ID: "one", SessionID: new("s"), StatusCode: 200, IsOfficialPassthrough: true, ModelID: new("model-A"), InputTokens: new(20), ExtraMetadataJSON: new(`{"context_limit_tokens":100}`)},
		{ID: "two", SessionID: new("s"), StatusCode: 200, ProviderName: new("provider-B"), ModelID: new("model-B")},
	}})
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText(a.T("activityColRouteTarget")) || tt.Animating() {
		t.Fatal("mixed header or reduced motion")
	}
	click(t, tt, "20%")
	if a.selected.Peek() != nil || !tt.HasText(a.T("modelsContextUsage")) {
		t.Fatal("context click opened the wrong surface")
	}
	click(t, tt, a.T("commonClose"))
	click(t, tt, a.T("activityClusterCount", "count", "2"))
	if tt.HasText("model-A") || tt.HasText(a.T("activityColTime")) {
		t.Fatal("collapsed group retained its rows or column header")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

// MyGo 虚拟列表会回收并重建行。用测试时钟验证首次新增只移动 4 DIP，同 ID 的补全不重播。
func TestActivityInsertMotion(t *testing.T) {
	var a *screen
	first := model.ActivityLog{ID: "first", ModelID: new("model-A"), StatusCode: 200, IsOfficialPassthrough: true}
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		a.loading = ui.NewSignal(false)
		a.data = ui.NewSignal(&model.ActivityPage{Items: []model.ActivityLog{first}})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.results)
	}, 1108, 640)
	defer tt.Close()
	tt.SetReduceMotion(false)
	tt.Advance(350 * time.Millisecond)
	second := model.ActivityLog{ID: "second", ModelID: new("model-B"), StatusCode: 200, IsOfficialPassthrough: true}
	a.data.Set(&model.ActivityPage{Items: []model.ActivityLog{second, first}})
	tt.Frame()
	start, ok := tt.Find("model-B")
	if !ok || !tt.Animating() {
		t.Fatal("missing insertion animation")
	}
	tt.Advance(220 * time.Millisecond)
	end, ok := tt.Find("model-B")
	if !ok || math.Abs(float64(end.Y-start.Y)-4) > .1 {
		t.Fatal("row did not slide into place", start, end)
	}
	second.DurationMs = 1234
	a.data.Set(&model.ActivityPage{Items: []model.ActivityLog{second, first}})
	tt.Frame()
	if tt.Animating() || !tt.HasText("1.23s") {
		t.Fatal("completion replayed the insertion or left a stale duration")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}
