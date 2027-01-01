package browsers

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestBindingDialogSelectsOnlyUniqueBoundAccount(t *testing.T) {
	for _, tc := range []struct {
		name     string
		bindings map[string]target
		want     string
	}{
		{"unique", map[string]target{"b": managedTarget("p")}, "b"},
		{"unbound", nil, ""},
		{"multiple", map[string]target{"a": managedTarget("p"), "b": managedTarget("p")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := testEnvironment()
			e.ids = []string{"a", "b"}
			e.accounts["b"] = account{email: "second@example.invalid"}
			e.AccountBindings = tc.bindings
			var b *screen
			tt := ui.NewTester(func() {
				b = newScreen(kit.NewPage(nil, nil, "en-US", false, nil))
				b.data.Set(e)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Button("Menu").PopoverMenuButton(func(menu *ui.Menu) { b.targetActions(menu, e, managedTarget("p"), true) })
					ui.DialogFor(b.picker, b.targetDialog)
				})
			}, 900, 700)
			defer tt.Close()
			click := func(text string) {
				t.Helper()
				if err := tt.Click(text); err != nil {
					t.Fatal(err)
				}
				tt.Advance(300 * time.Millisecond)
			}
			click("Menu")
			click(b.T("browserActionBindAccount"))
			if req := b.picker.Peek(); req == nil || req.accountID != tc.want {
				t.Fatalf("selected account = %+v, want %q", req, tc.want)
			}
			if _, found := tt.AccessByRole(ui.RoleButton, b.T("browserActionSetDefault")); found {
				t.Fatal("account binding offered to overwrite global default")
			}
			if tc.want == "" {
				save, found := tt.AccessByRole(ui.RoleButton, b.T("browserAccountActionSaveBind"))
				if !found || !save.Disabled {
					t.Fatal("saving must wait for an account selection")
				}
				click(b.T("browserAccountChoose"))
				click(b.accountName(e, "b"))
				if tc.name == "unbound" {
					save, found = tt.AccessByRole(ui.RoleButton, b.T("browserAccountActionSaveBind"))
					if !found || save.Disabled {
						t.Fatal("explicit selection should enable binding")
					}
				}
			}
			if e.DefaultTarget.Mode != model.BrowserTargetSystemDefault {
				t.Fatal("dialog changed the global default")
			}
		})
	}
}

func TestBindingSearchKeepsDraft(t *testing.T) {
	var b *screen
	e := testEnvironment()
	tt := ui.NewTester(func() {
		b = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		b.data.Set(e)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.DialogFor(b.picker, b.targetDialog) })
	}, 510, 550)
	defer tt.Close()
	tt.SetReduceMotion(true)
	b.picker.Set(&pickRequest{accountID: "a"})
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("CHROME private-path")
	tt.Frame()
	if err := tt.Click(b.targetName(e, systemTarget(e.SystemProfiles[0]))); err != nil {
		t.Fatal(err)
	}
	check := func(disabled bool) {
		t.Helper()
		tt.Frame()
		for _, key := range []string{"browserAccountActionSaveBind", "browserActionOpenBrowser"} {
			n, ok := tt.AccessByRole(ui.RoleButton, b.T(key))
			if !ok || n.Disabled != disabled || n.Offscreen {
				t.Fatalf("绑定操作状态错误 %s", key)
			}
		}
	}
	check(false)
	if err := tt.Click(b.T("browserManualProfileToggle")); err != nil {
		t.Fatal(err)
	}
	tt.Type("-other")
	check(true)
	if !tt.Focused(b.T("browserManualProfileToggle")) {
		t.Fatal("修改目录不应使输入框失焦")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("no-match")
	tt.Frame()
	if !tt.HasText(b.T("browserEmptySearch")) {
		t.Fatal("找不到匹配项时缺少恢复入口")
	}
	check(true)
	if err := tt.Click(b.T("commonClearInput")); err != nil {
		t.Fatal(err)
	}
	check(false)
	if !tt.Focused(b.T("browserSearchPlaceholder")) || e.binding("a") != managedTarget("p") {
		t.Fatal("清空搜索应恢复焦点且不写入绑定")
	}
}
