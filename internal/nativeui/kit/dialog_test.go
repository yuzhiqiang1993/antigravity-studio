package kit

import (
	"slices"
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 长菜单与二次确认共存时，Esc 只退一层，取消不应提交或提前移除主窗口的模糊。
func TestDialogSelectionAndDismissal(t *testing.T) {
	open, value := ui.NewSignal(false), ui.NewSignal("")
	options := []string{""}
	for i := range 40 {
		options = append(options, strconv.Itoa(i+1))
	}
	var depth *ui.Signal[int]
	var confirmed bool
	tt := ui.NewTester(func() {
		BindDialogBlur(ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)))
		depth = dialogDepth[ui.Current()]
		p := NewPage(nil, nil, "en-US", false, nil)
		ui.Dialog(open, func(panel ui.Element) {
			DialogScaffold(panel, DialogSpec{Title: "Options", OnClose: func() { open.Set(false) }}, func() {
				DialogSelect(value, options, func(id string) string { return "Profile " + id }).Label("Profiles")
			}, func() {
				DialogOutlineButton("Remove", "", func() {
					p.ConfirmDanger("Remove profile", "Profile "+value.Peek(), "Delete", func() { confirmed = true })
				})
			})
		})
	}, 1360, 760)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
	}
	open.Set(true)
	tt.Advance(300 * time.Millisecond)
	click("Profiles")
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if value.Peek() != "40" || !tt.Focused("Profiles") {
		t.Fatal("未选中末项或焦点未归还选择器")
	}
	click("Profiles")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if !open.Peek() || value.Peek() != "40" {
		t.Fatal("收起菜单时关闭了弹窗或重置了选择")
	}
	click("Remove")
	if depth.Peek() != 2 || !tt.Focused("Cancel") {
		t.Fatal("二次确认没有默认聚焦取消")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if depth.Peek() != 1 || confirmed || !open.Peek() {
		t.Fatal("取消确认影响了原弹窗")
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.Frame()
	if depth.Peek() != 0 {
		t.Fatal("减少透明度后仍然启用模糊")
	}
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	if depth.Peek() != 1 {
		t.Fatal("未恢复模糊")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if depth.Peek() != 0 || open.Peek() || tt.Animating() || len(tt.OwnedWrites())+len(tt.Untracked()) != 0 {
		t.Fatalf("弹窗未正确退出 depth=%d writes=%v reads=%v", depth.Peek(), tt.OwnedWrites(), tt.Untracked())
	}
}

func TestDialogMultiSelectToggleAndFocus(t *testing.T) {
	selected := ui.NewSignalFunc([]string{"alpha"}, slices.Equal[[]string])
	options := []string{"alpha", "beta", "gamma"}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20)).Children(func() {
			DialogMultiSelect(selected, options, "Pick tags").Label("Tags").Style(s.Width(240))
		})
	}, 600, 400)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Tags"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("beta"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := selected.Peek()
	if len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("多选未按预期更新，实际 %v", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	if !tt.Focused("Tags") || len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("关闭多选后焦点未归还或存在响应式漏绑 writes=%v reads=%v", tt.OwnedWrites(), tt.Untracked())
	}
}
