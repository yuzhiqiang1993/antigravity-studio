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
