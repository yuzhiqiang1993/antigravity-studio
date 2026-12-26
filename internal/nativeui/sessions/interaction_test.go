package sessions

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestInitialSessionQueryAndPrivacy(t *testing.T) {
	for _, private := range []bool{false, true} {
		var v *screen
		tt := ui.NewTester(func() {
			p := kit.NewPage(nil, nil, "zh-CN", private, nil)
			p.SessionID = " main-002 "
			v = newScreen(p, sampleCatalog())
			v.mount()
		}, 1080, 700)
		defer tt.Close()
		tt.Frame()
		if rows := v.shown.Peek().items; len(rows) != 1 || rows[0].ID != "main-002" || v.query.Peek() != "main-002" {
			t.Fatal("跨页定位未应用到会话搜索")
		}
		if private && (tt.HasText("main-002") || tt.HasText("Beta")) {
			t.Fatal("隐私模式下跨页搜索回显 ID 或标题")
		}
		if err := tt.Click(v.T("sessionsClearFilter")); err != nil {
			t.Fatal(err)
		}
		v.data.Set(sampleCatalog())
		tt.Frame()
		if len(v.shown.Peek().items) != 3 || v.query.Peek() != "" {
			t.Fatal("清空跨页搜索后，重载不应恢复旧条件")
		}
	}
}

func TestDeleteProgressAndHiddenResume(t *testing.T) {
	// 空服务只验证事件驱动的界面与重读请求，绝不调用宿主扫描或删除。
	bus := service.NewEventBus()
	var v *screen
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, bus, "zh-CN", false, nil)
		v = newScreen(p, sampleCatalog())
		v.mount()
		v.observe()
	}, 1080, 700)
	defer tt.Close()
	tt.Frame()
	v.loading.Set(false)
	v.selectOnly(v.data.Peek().items)
	emit := func(phase string, done int) {
		bus.EmitSessionDeleteProgress(model.SessionDeleteProgress{Phase: phase, Batch: true, Completed: done, Total: 4})
		tt.Frame()
	}
	emit(model.SessionDeletePhasePreparing, 0)
	if !tt.HasText(v.T("sessionsDeletePhasePreparing")) || !tt.HasText("0 / 4") {
		t.Fatal("未展示扫描阶段")
	}
	emit(model.SessionDeletePhaseDeletingFiles, 2)
	emit(model.SessionDeletePhaseDeletingFiles, 1)
	emit(model.SessionDeletePhasePreparing, 0)
	if !tt.HasText("2 / 4") || !tt.HasText("38%") || v.loading.Peek() {
		t.Fatal("乱序事件导致进度回退或提前刷新")
	}
	emit(model.SessionDeletePhaseSyncingHosts, 0)
	if !tt.HasText("65%") || !tt.HasText(v.T("sessionsDeletePhaseSyncing")) {
		t.Fatal("阶段切换后没有按本阶段重新计数")
	}
	emit(model.SessionDeletePhaseNotifyingHost, 5)
	if !tt.HasText("92%") || !tt.HasText("4 / 4") || v.loading.Peek() {
		t.Fatal("通知阶段计数越界或重复读取")
	}
	tt.SetWindowHidden(true)
	tt.Frame()
	emit(model.SessionDeletePhaseDone, 4)
	if v.loading.Peek() {
		t.Fatal("窗口不可见时发起了扫描")
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	if !v.loading.Peek() || !tt.HasText("96%") || !tt.HasText(v.T("sessionsDeletePhaseRefreshing")) {
		t.Fatalf("恢复后没有重读会话列表 %q", tt.Texts())
	}
	v.deletedCount = 4
	v.finishReload(sampleCatalog(), nil)
	tt.Frame()
	if v.batch.Peek() || v.selected.PeekLen() > 0 || !tt.HasText(v.count("sessionsDeleteSuccess", 4)) {
		t.Fatal("成功后未结束选择模式或没有显示真实删除数量")
	}
	if v.editing() || tt.HasText("96%") || v.loading.Peek() {
		t.Fatal("重读完成后仍保留了删除状态")
	}
	bus.NotifyDesktopRefresh()
	tt.Frame()
	if !v.loading.Peek() {
		t.Fatal("未处理桌面刷新请求")
	}
	v.finishReload(sampleCatalog(), nil)
	v.deleteTitle = "Alpha"
	bus.EmitSessionDeleteProgress(model.SessionDeleteProgress{Phase: model.SessionDeletePhaseDeletingFiles, Completed: 1, Total: 1})
	tt.Frame()
	if !tt.HasText(v.T("sessionsDeleteSingleProgress", "title", "Alpha", "phase", v.T("sessionsDeletePhaseFiles"))) {
		t.Fatal("单条删除没有显示标题和阶段")
	}
	bus.EmitSessionDeleteProgress(model.SessionDeleteProgress{Phase: model.SessionDeletePhaseDone, Completed: 1, Total: 1})
	tt.Frame()
	if !v.loading.Peek() || !tt.HasText("96%") {
		t.Fatal("可见窗口收到删除完成事件后没有重读列表")
	}
	v.finishReload(nil, errors.New("读取会话失败"))
	tt.Frame()
	if v.editing() || !v.failed.Peek() || tt.HasText("96%") {
		t.Fatal("重读失败后仍保留了删除状态")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("未跟踪的信号 %v", u)
	}
}

func TestRememberedImportSourceStaysIdle(t *testing.T) {
	v, tt := mountTest(t, false)
	v.lastSource.Set("/selected/directory")
	if err := tt.Click(v.T("sessionsImportWorkspaceAction")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("/selected/directory") || tt.HasText(v.T("sessionsImportWorkspaceScanning")) || tt.HasText(v.T("sessionsImportWorkspaceNoFiles")) {
		t.Fatal("恢复上次选择只能展示目录，不能自动开始扫描或显示扫描结果")
	}
}

func TestSourceToggleAndGroupedActions(t *testing.T) {
	v, tt := mountTest(t, false)
	tt.SetReduceMotion(true)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click(v.hostName(model.SessionSourceCLI))
	if !tt.HasText("Beta") || tt.HasText("Gamma") || !tt.HasText("1 / 3") {
		t.Fatal("来源与标题计数未同步")
	}
	click(v.hostName(model.SessionSourceCLI))
	if v.source.Peek() != 0 || !tt.HasText("Alpha") {
		t.Fatal("再次点击来源未回到全部")
	}
	click(v.T("sessionsViewGrouped"))
	click(v.T("sessionsCollapseAll"))
	if tt.HasText("Alpha") || tt.HasText("Beta") {
		t.Fatal("全部折叠后仍显示会话")
	}
	click(v.T("sessionsExpandAll"))
	click(v.T("sessionsBatchMode"))
	click(v.T("sessionsSelectGroup", "group", "server"))
	if v.selected.PeekLen() != 2 || v.selected.PeekHas("main-001") || v.collapsed.PeekHas("/work/server") {
		t.Fatal("组选择影响到其他分组或意外折叠")
	}
	click(v.T("sessionsBatchModeExit"))
	if err := tt.Hover("Alpha"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(v.T("sessionsMoveWorkspace"))
	if d := v.action.Peek(); d == nil || d.kind != "move" || len(d.items) != 1 || d.items[0].ID != "main-001" {
		t.Fatal("悬停按钮未操作当前行")
	}
	click(v.T("commonCancel"))
	v.trackLive([]model.ActiveSessionNodeState{{SessionID: "main-001::a", FlowPhase: model.PhaseStreamingBack}})
	tt.Frame()
	if !tt.HasText(v.T("sessionsRunning")) {
		t.Fatal("未显示在途会话状态")
	}
	click(v.T("sessionsCopySessionId"))
	tt.Frame()
	if tt.Clipboard() != "main-003" || !tt.HasText(v.T("sessionsIdCopied")) {
		t.Fatal("复制提示未绑定当前会话")
	}
	tt.Advance(1900 * time.Millisecond)
	if tt.HasText(v.T("sessionsIdCopied")) {
		t.Fatal("复制提示未恢复")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("未跟踪的信号 %v", u)
	}
}

func TestMenuSelectionAndRefreshOptions(t *testing.T) {
	v, tt := mountTest(t, false)
	if err := tt.Click(v.T("sessionsSortTooltip", "sort", v.T("sessionsSortRecent"))); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.T("sessionsSortSize")); err != nil {
		t.Fatal(err)
	}
	if v.order.Peek() != "sessionsSortSize" {
		t.Fatal("排序菜单没有应用选择")
	}
	if err := tt.Click(v.T("sessionsAutoRefreshSeconds", "seconds", "60")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(v.T("sessionsAutoRefreshOff")) || !tt.HasText(v.T("sessionsAutoRefreshSeconds", "seconds", "300")) {
		t.Fatal("缺少自动刷新选项")
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText(v.T("sessionsAutoRefreshOff")) {
		t.Fatal("自动刷新菜单未关闭")
	}
}

func TestFirstRevealAndReducedMotion(t *testing.T) {
	v, tt := mountTest(t, false)
	start, _ := tt.Find("Alpha")
	tt.Advance(400 * time.Millisecond)
	rest, _ := tt.Find("Alpha")
	if start.Y <= rest.Y || start.Y-rest.Y > 8.1 {
		t.Fatalf("首屏位移不符合 8px 上浮 %.1f → %.1f", start.Y, rest.Y)
	}
	v.data.Set(sampleCatalog())
	tt.Frame()
	same, _ := tt.Find("Alpha")
	if same.Y != rest.Y {
		t.Fatalf("数据刷新重播了入场动画 %.1f → %.1f", rest.Y, same.Y)
	}
	v.query.Set("empty result")
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.Animating() {
		t.Fatal("空态图标没有悬浮动画")
	}
	tt.SetReduceMotion(true)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.Animating() {
		t.Fatal("减少动态后未停止循环")
	}
	v.query.Set("")
	tt.Frame()
	v.trackLive([]model.ActiveSessionNodeState{{SessionID: "main-001", FlowPhase: model.PhaseStreamingBack}})
	tt.Frame()
	tt.Advance(time.Second)
	if tt.Animating() || !tt.HasText(v.T("sessionsRunning")) {
		t.Fatal("减少动态时应保持静态运行标记")
	}
}
