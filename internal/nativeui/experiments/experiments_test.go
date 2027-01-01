package experiments

import (
	"maps"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestLinkedAndInvertedFlags(t *testing.T) {
	cfg := model.HostExperimentsConfig{Enabled: true, Overrides: map[string]bool{"enable-native-memory": true}}
	if countSelected(cfg, allItems) != 0 {
		t.Fatal("部分联动项或缺少反向标志时不能显示为已开启")
	}
	all := updated(cfg, allItems, true)
	if value, ok := all.Overrides["enable-model-selector-upgrade-prompts"]; !ok || value || countSelected(all, allItems) != 28 {
		t.Fatal("全部开启未正确应用联动项和反向标志")
	}
	if len(cfg.Overrides) != 1 {
		t.Fatal("更新污染了已保存的快照")
	}
	others := updated(all, groups[0].items, false)
	if countSelected(others, allItems) != 24 || !others.Enabled {
		t.Fatal("关闭推荐组误改了其余分组")
	}
	all.Enabled = false
	first := updated(all, allItems[:1], true)
	if first.Enabled || !maps.Equal(first.Overrides, all.Overrides) {
		t.Fatal("暂停期间编辑不能恢复总开关或丢失已有名单")
	}
}

func TestFeaturedThemeAndNarrowLayout(t *testing.T) {
	var v *panel
	tt := ui.NewTester(func() {
		kit.ApplyTheme(model.AppConfig{ThemeMode: "system"})
		v = newPanel(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Gap(12)).Children(v.content)
	}, 1040, 720)
	defer tt.Close()
	v.accept(model.HostExperimentsConfig{}, 1)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		for _, width := range []float32{1040, 520} {
			tt.Resize(width, 720)
			tt.Frame()
			first, ok := tt.AccessByRole(ui.RoleCheckBox, v.T(groups[0].items[0].key+"Title"))
			second, found := tt.AccessByRole(ui.RoleCheckBox, v.T(groups[0].items[1].key+"Title"))
			if !ok || !found || first.Offscreen || second.Offscreen || (width == 520) != (second.Bounds.X == first.Bounds.X) {
				t.Fatalf("宽度 %g 下推荐区未正确换列，%v，%v", width, first.Bounds, second.Bounds)
			}
			// 取选项卡片左侧间隙的背景，避免主题令牌直接 Mix 时变成纯黑。
			pixel := tt.Image().RGBAAt(int(first.Bounds.X)-5, int(first.Bounds.Center().Y))
			if pixel.B == 0 || (pixel.B < 128) != dark {
				t.Fatalf("深色模式 %t，宽度 %g，推荐区背景异常 %v", dark, width, pixel)
			}
		}
	}
}

// 仅在内存挂载，不绑定服务或触碰真实宿主。
func TestSearchAndFilterSurviveRefresh(t *testing.T) {
	var v *panel
	tt := ui.NewTester(func() {
		v = newPanel(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(v.content)
	}, 1080, 700)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	v.accept(model.HostExperimentsConfig{}, 1)
	v.stopped.Set(true)
	tt.Frame()
	if !tt.HasText(v.T("settingsHostDevModeGatewayStopped")) || !tt.HasText(v.T("settingsHostFlagRestartBadge")) {
		t.Fatal("缺少网关停用或需重启提示")
	}
	title := v.T("settingsHostNativeMemoryTitle")
	control, ok := tt.AccessByRole(ui.RoleCheckBox, title)
	if !ok || control.Offscreen {
		t.Fatal("找不到可见的原生勾选项")
	}
	tt.ClickAt(control.Bounds.Center())
	if after, ok := tt.AccessByRole(ui.RoleCheckBox, title); !ok || after.Checked {
		t.Fatal("无服务时不得将未保存的选项显示为已开启")
	}
	click(v.T("settingsHostFlagsSearchPlaceholder"))
	tt.Type(" ENABLE-NATIVE-MEMORY-CONSOLIDATION ")
	if !tt.HasText(v.T("settingsHostNativeMemoryTitle")) || tt.HasText(v.T("settingsHostDevModeTitle")) {
		t.Fatal("未按联动标志查询，或搜索时丢失输入焦点")
	}
	click(v.T("settingsHostFlagsFilterEnabled") + " 0")
	if !tt.HasText(v.T("settingsHostFlagsEmptyTitle")) {
		t.Fatal("已开启筛选未生效")
	}
	next := updated(model.HostExperimentsConfig{}, groups[0].items, true)
	v.accept(next, 3)
	v.accept(model.HostExperimentsConfig{}, 2)
	v.stopped.Set(false)
	tt.Resize(650, 600)
	tt.Frame()
	if !tt.HasText("4/4") || !tt.HasText(v.T("settingsHostNativeMemoryTitle")) || tt.HasText(v.T("settingsHostDevModeTitle")) || tt.HasText(v.T("settingsHostDevModeGatewayStopped")) {
		t.Fatal("刷新后应保留当前搜索、整组计数并同步网关状态")
	}
	click(v.T("settingsHostFlagsDisableAll") + " (4)")
	if !tt.HasExactText(v.T(groups[0].key)+" (4)") || !tt.HasText(v.T("commonCancel")) {
		t.Fatal("筛选后批量关闭仍需明确操作范围并确认")
	}
	click(v.T("commonCancel"))
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Key(0, ui.KeyEscape)
	if v.query.Peek() != "" || v.filter.Peek() != 1 {
		t.Fatal("搜索框 Esc 只应清除文本，保留筛选")
	}
	v.query.Set("no-results")
	tt.Frame()
	click(v.T("settingsHostFlagsClearFilter"))
	if v.query.Peek() != "" || v.filter.Peek() != 0 || !tt.HasText(v.T("settingsHostDevModeTitle")) {
		t.Fatal("清空未同时重置搜索与状态筛选")
	}
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatalf("响应式绑定错误，读取 %v，写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}
