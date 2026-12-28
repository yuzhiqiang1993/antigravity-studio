package guide

import (
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestWelcomeDialog(t *testing.T) {
	isolatedHome(t)
	svc := new(service.StudioService)
	service.SetDesktopHostBridge(svc, service.DesktopHostBridge{LocalControlStatus: func() (bool, int) { return true, 0 }})
	synctest.Test(t, func(t *testing.T) {
		var p *kit.Page
		open := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.DialogBase(open, func(_, panel ui.Element) {
				panel.Style(s.Width(580), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(86)))
				p = kit.NewPage(svc, nil, "zh-CN", true, nil)
				View(p)
			})
		}, 860, 820)
		defer tt.Close()
		synctest.Wait()
		tt.Frame()
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
		}
		if tt.HasExactText("Codex") {
			t.Fatal("弹窗初始应收起逐项安装设置")
		}
		click(p.T("welcomePromptCopy"))
		tt.Advance(1700 * time.Millisecond)
		if !tt.HasExactText(p.T("welcomePromptCopiedBtn")) {
			t.Fatal("复制成功提示提前结束")
		}
		tt.Advance(150 * time.Millisecond)
		if !tt.HasExactText(p.T("welcomePromptCopy")) {
			t.Fatal("复制反馈应在 1800 毫秒后恢复")
		}
		click(p.T("welcomeAiCopyMcp"))
		tt.Key(0, ui.KeyEscape)
		tt.Advance(250 * time.Millisecond)
		if !open.Peek() || tt.HasExactText(p.T("commonConfirm")) {
			t.Fatal("Esc 应先关闭确认框，保留向导")
		}
		tt.SetReduceMotion(true)
		click("CLI / MCP · " + p.T("modelsContextSkills"))
		if !tt.Checked("Agent Skills (~/.agents)") || tt.Checked("Codex") {
			t.Fatal("展开后应保留默认安装范围")
		}
		tt.Resize(390, 580)
		tt.Frame()
		for _, control := range tt.AccessAll() {
			b := control.UnclippedBounds
			if control.Focusable && (b.X < 0 || b.X+b.W > 391) {
				t.Errorf("控件 %q 超出窄窗口 %v", control.Name, b)
			}
		}
		if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
			t.Fatalf("未绑定读取 %v，渲染中写入 %v", tt.Untracked(), tt.OwnedWrites())
		}
	})
}
