package activity

import (
	"math"
	"strconv"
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
	// 从历史中补回中间记录时，不应播放顶部新增的滑入动画。
	middle := model.ActivityLog{ID: "middle", ModelID: new("model-C"), StatusCode: 200, IsOfficialPassthrough: true}
	a.data.Set(&model.ActivityPage{Items: []model.ActivityLog{second, middle, first}})
	tt.Frame()
	if tt.Animating() || !tt.HasText("model-C") {
		t.Fatal("历史记录触发了入场动画")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestActivitySharedDisplayAndHoverSummary(t *testing.T) {
	var a *screen
	ts := time.Date(2026, 12, 27, 13, 25, 44, 0, time.Local).UnixMilli()
	page := &model.ActivityPage{Items: []model.ActivityLog{
		{
			ID: "off-1", Timestamp: ts, StatusCode: 200, DurationMs: 14200, FirstTokenMs: new(int64(14120)),
			IsOfficialPassthrough: true, IsSubagent: true, ClientSource: new("app"), SessionID: new("s1"), SessionTitle: new("Example table"),
			ModelID: new("gemini-4-neon-xhigh"), RoutedAccountEmail: new("ui_test_001@gmail.com"), RoutingStrategy: new(model.StrategyResetFirst),
			ToolCallName: new("run_command"), InputTokens: new(1200), OutputTokens: new(560), CacheReadTokens: new(154800),
			ModelIdentityJSON: new(`{"requested_model_id":"gemini-4-neon-xhigh","upstream_model_id":"gemini-4-neon-xhigh","response_model_id":"gemini-4-neon"}`),
			ExtraMetadataJSON: new(`{"decision_reason_code":"RESET_FIRST_EARLIEST_WEEKLY","context_limit_tokens":1000000}`),
		},
		{
			ID: "off-2", Timestamp: ts - 1000, StatusCode: 200, DurationMs: 137350, FirstTokenMs: new(int64(9210)),
			IsOfficialPassthrough: true, ClientSource: new("app"), SessionID: new("s1"), SessionTitle: new("Example table"),
			ModelID: new("gemini-4-neon-xhigh"), RoutedAccountEmail: new("ui_test_001@gmail.com"), RoutingStrategy: new(model.StrategyResetFirst),
			ToolCallName: new("edit_file"), InputTokens: new(1900), OutputTokens: new(1100), CacheReadTokens: new(127300),
			ModelIdentityJSON: new(`{"requested_model_id":"gemini-4-neon-xhigh","upstream_model_id":"gemini-4-neon-xhigh","response_model_id":"gemini-4-neon"}`),
			ExtraMetadataJSON: new(`{"decision_reason_code":"RESET_FIRST_EARLIEST_WEEKLY","context_limit_tokens":1000000}`),
		},
		{
			ID: "byok-1", Timestamp: ts - 2000, StatusCode: 200, DurationMs: 5200, FirstTokenMs: new(int64(1100)),
			IsOfficialPassthrough: false, ClientSource: new("app"), SessionID: new("s2"), SessionTitle: new("BYOK Reasoning Check"),
			ModelID: new("byok-gpt-6-3-astra-xhigh"), ProviderName: new("Codex"),
			ModelIdentityJSON: new(`{"upstream_model_id":"gpt-6.3-astra","response_model_id":"codex/gpt-6.3-astra","display_name":"GPT-6.3 Astra (Extra High)","reasoning_profile":{"level":"x_high"}}`),
		},
	}}
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		a.data = ui.NewSignal(page)
		a.loading = ui.NewSignal(false)
		a.timeline = ui.NewSignal(true)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(90, 0, 0, 0)).Children(a.results)
	}, 980, 440)
	defer tt.Close()
	tt.SetReduceMotion(true)
	a.plans.Set(map[string]string{"ui_test_001@gmail.com": "advanced"})
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	for _, want := range []string{"gemini-4-neon-xhigh", "GPT-6.3 Astra (Extra High)", "14.12s", "14.20s", "137.35s", "ui_test_001", a.T("accountsTierPro")} {
		if !tt.HasExactText(want) {
			t.Fatalf("调用日志紧凑表缺少预期文本 %q，当前文本: %v", want, tt.Texts())
		}
	}
	if tt.HasExactText("ui_test_001@gmail.com") {
		t.Fatalf("窄宽度下调用日志应省略 @gmail.com，当前文本: %v", tt.Texts())
	}
	subBox, ok := tt.Find(a.T("topologySubagentBadge"))
	if !ok || subBox.W > 24 || subBox.W < 18 {
		t.Fatalf("调用日志子代理标记尺寸不符合紧凑图标预期: %+v", subBox)
	}

	rowRect, ok := tt.Find("gemini-4-neon-xhigh")
	if !ok {
		t.Fatal("未找到官方记录行")
	}
	tt.MoveTo(ui.Point{X: rowRect.Center().X, Y: rowRect.Center().Y})
	tt.Advance(800 * time.Millisecond)
	tt.Frame()

	for _, want := range []string{
		model.SelectionStrategyLabel(model.StrategyResetFirst, "zh-CN"),
		"ui_test_001@gmail.com",
		a.T("modelsRouteResponse") + " gemini-4-neon",
		a.T("topologySubagentBadge"),
		a.T("dispatchTableClickDetailHint"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("调用日志悬停卡片缺少调度信息 %q，当前文本: %v", want, tt.Texts())
		}
	}

	tt.MoveTo(ui.Point{X: 1, Y: 1})
	tt.Resize(1480, 440)
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasExactText("ui_test_001@gmail.com") {
		t.Fatalf("宽宽度下调用日志应恢复完整 @gmail.com，当前文本: %v", tt.Texts())
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

// 模拟分页读取后所有可空字段都换了地址。相同的行不应随查询刷新和同布局的缩放被回收。
func TestActivityRefreshKeepsUnchangedRows(t *testing.T) {
	a, tt := timelineTable()
	defer tt.Close()
	rows := func() *model.ActivityPage {
		return &model.ActivityPage{Items: []model.ActivityLog{
			{ID: "one", ModelID: new("model-A"), StatusCode: 200, InputTokens: new(20), DurationMs: 1000},
			{ID: "two", ModelID: new("model-B"), StatusCode: 200, DurationMs: 2000},
		}}
	}
	a.profiles.Set(map[string]model.EffectiveContextProfile{"model-A": {WorkingLimit: 100}})
	a.data.Set(rows())
	tt.Advance(time.Second)
	if !tt.HasText("20%") {
		t.Fatal(tt.Texts())
	}
	before := tt.Stats().Made
	a.profiles.Set(map[string]model.EffectiveContextProfile{"model-A": {WorkingLimit: 100}})
	a.data.Set(rows())
	tt.Frame()
	tt.Resize(1100, 640)
	tt.Frame()
	if made := tt.Stats().Made - before; made != 0 {
		t.Fatalf("相同记录重建了 %d 个节点", made)
	}
	// 页码变化时旧行即将卸载，不能仅为读取相同的搜索词再挂载一遍。
	q := *a.query.Peek()
	q.Page++
	a.query.Set(&q)
	tt.Frame()
	if made := tt.Stats().Made - before; made != 0 {
		t.Fatalf("翻页前重建了 %d 个旧节点", made)
	}
	next := rows()
	next.Items[0].InputTokens = new(50)
	a.data.Set(next)
	tt.Frame()
	if !tt.HasText("50%") || tt.HasText("20%") {
		t.Fatal("补全的输入量未更新", tt.Texts())
	}
	a.profiles.Set(map[string]model.EffectiveContextProfile{"model-A": {WorkingLimit: 200}})
	tt.Frame()
	if !tt.HasText("25%") || tt.HasText("50%") {
		t.Fatal("模型窗口变化后仍使用旧比例", tt.Texts())
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestTimelineScrollKeepsHeaderAndReleasesTooltip(t *testing.T) {
	a, tt := timelineTable()
	defer tt.Close()
	tt.SetReduceMotion(true)
	page := activityBenchmarkPage(0)
	page.Items[32].ModelID = new("demo-focus")
	a.data.Set(page)
	tt.Frame()
	header := a.T("activityColTime")
	top, ok := tt.Find(header)
	if !ok {
		t.Fatal("缺少流水表头")
	}
	a.list.ScrollTo(30, s.Start)
	tt.Frame()
	if rect, ok := tt.Find(header); !ok || rect.Y != top.Y {
		t.Fatal("滚动后表头没有固定在列表顶端")
	}
	if err := tt.Hover("demo-focus"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText(a.T("dispatchTableClickDetailHint")) {
		t.Fatal("未出现悬浮摘要")
	}
	a.scrollToTop(false)
	tt.Frame()
	if issues := tt.DisposedMemos(); len(issues) > 0 {
		t.Fatal(issues)
	}
}

func timelineTable() (*screen, *ui.Tester) {
	var a *screen
	tt := ui.NewTester(func() {
		a = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		a.loading = ui.NewSignal(false)
		a.timeline = ui.NewSignal(true)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.results)
	}, 1108, 640)
	return a, tt
}

// 多行共用一个计时器，减少动态效果时按秒更新。窗口恢复后立即校准，滚出视口时停钟。
func TestActivityPendingClockLifecycle(t *testing.T) {
	a, tt := timelineTable()
	defer tt.Close()
	p := &model.ActivityPage{Items: make([]model.ActivityLog, 40)}
	started := tt.Now().Add(-2 * time.Second).UnixMilli()
	for i := range p.Items {
		p.Items[i] = model.ActivityLog{ID: strconv.Itoa(i), Timestamp: started, StatusCode: 200}
		if i < 6 {
			p.Items[i].StatusCode = 0
		}
	}
	a.data.Set(p)
	tt.Advance(350 * time.Millisecond)
	checkTimers := func(want int) {
		t.Helper()
		if got := tt.Timers(); got != want {
			t.Fatalf("计时器数量 %d，期望 %d", got, want)
		}
	}
	checkTimers(1)
	if !tt.HasExactText(compactDuration(duration(float64(a.pendingNow.Peek() - started)))) {
		t.Fatal("耗时未显示", tt.Texts())
	}
	tt.SetReduceMotion(true)
	tt.Frame()
	before := a.pendingNow.Peek()
	tt.Advance(500 * time.Millisecond)
	if a.pendingNow.Peek() != before {
		t.Fatal("减少动态效果时仍在高频更新")
	}
	tt.Advance(600 * time.Millisecond)
	if a.pendingNow.Peek() <= before {
		t.Fatal("减少动态效果后耗时停滞")
	}
	tt.SetWindowHidden(true)
	tt.Advance(2 * time.Second)
	checkTimers(0)
	resumeAt := tt.Now().UnixMilli()
	tt.SetWindowHidden(false)
	tt.Frame()
	checkTimers(1)
	if a.pendingNow.Peek() < resumeAt {
		t.Fatal("恢复后耗时未校准")
	}
	tt.SetReduceMotion(false)
	a.list.ScrollTo(30, s.Start)
	tt.Advance(400 * time.Millisecond)
	checkTimers(0)
	a.scrollToTop(false)
	tt.Advance(400 * time.Millisecond)
	checkTimers(1)
	a.data.Set(&model.ActivityPage{})
	tt.Advance(400 * time.Millisecond)
	checkTimers(0)
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}
