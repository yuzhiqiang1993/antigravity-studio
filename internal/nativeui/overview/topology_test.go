package overview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 同宿主并发请求共用目标卡，但每条连线独立。退场占位不得反向影响调度表和活跃数。
func TestOverviewConcurrentRetirement(t *testing.T) {
	var d *dashboard
	var stage *ui.Signal[stageModel]
	tt := ui.NewTester(func() {
		d = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, nil))
		stage = d.visibleCards()
	}, 1108, 760)
	defer tt.Close()
	tt.SetReduceMotion(false)
	app := model.ActiveSessionNodeState{SourceHost: model.HostTypeApp, RequestID: "a", SessionID: "root", IsOfficial: true, AccountEmail: "test@local.invalid", ModelName: "example", FlowPhase: model.PhaseThinking}
	child, ide := app, app
	child.RequestID, child.SessionID, child.ParentSessionID = "b", "child", "root"
	ide.RequestID, ide.SourceHost = "c", model.HostTypeIDE
	d.receiveSessions([]model.ActiveSessionNodeState{ide, child, app})
	tt.Frame()
	v := stage.Peek()
	if len(v.groups) != 2 || len(v.groups[0].rows) != 2 || v.colors["a"] == v.colors["b"] {
		t.Fatal("同目标并发请求应合并卡片并分别着色")
	}
	if groups := d.clusters(d.feed.Peek(), "all", true); len(groups) != 2 || len(groups[0].rows) != 2 {
		t.Fatal("记录应按根会话和宿主归组")
	}
	ide.IsRetiring, ide.ExitAlpha, ide.FlowPhase = true, .6, model.PhaseCompleted
	d.receiveSessions([]model.ActiveSessionNodeState{app, ide})
	tt.Frame()
	if len(d.live.Peek()) != 1 || len(d.feed.Peek()) != 1 || len(stage.Peek().groups) != 2 {
		t.Fatal("退场只保留画面，不计入活跃请求或调度记录")
	}
	d.receiveSessions([]model.ActiveSessionNodeState{app})
	tt.Advance(140 * time.Millisecond)
	if cards := stage.Peek().groups; len(cards) != 2 || !cards[1].retired {
		t.Fatal("退出时提前移除了占位")
	}
	app.ElapsedSeconds++
	d.receiveSessions([]model.ActiveSessionNodeState{app})
	tt.Advance(140 * time.Millisecond)
	if len(stage.Peek().groups) != 1 {
		t.Fatal("新快照延长了退场计时")
	}
	tt.SetReduceMotion(true)
	d.receiveSessions(nil)
	tt.Frame()
	if len(stage.Peek().groups) != 0 {
		t.Fatal("减少动态时仍延迟移除")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("未跟踪读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}
