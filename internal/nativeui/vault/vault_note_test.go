package vault

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestVaultSharesStudioNote(t *testing.T) {
	tt, b := vaultFixture(t)
	const email = "two@example.test"
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		vaultWait(t, tt, b)
	}
	saveNote := func(text string) {
		t.Helper()
		click(b.T("vaultEdit") + " · " + email)
		vaultFill(t, tt, b, "vaultNote", "")
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Key(0, ui.KeyBackspace)
		if text != "" {
			tt.Type(text)
		}
		click(b.T("vaultSave"))
		if b.dialog.Peek() != nil || b.issue.Peek() != "" {
			t.Fatal("保存备注失败", b.issue.Peek())
		}
	}
	if err := b.Svc.UpdateAccountTags("b", []string{"keep"}, "Studio note"); err != nil {
		t.Fatal(err)
	}
	b.refreshAccounts()
	saveNote("updated in vault")
	if exists, err := b.book.Exists(); err != nil || exists {
		t.Fatal("仅编辑账号备注不应创建密码本")
	}
	checkAccount := func(want string) {
		t.Helper()
		for _, a := range b.Svc.GetAccounts() {
			if a.ID == "b" && value(a.CustomNote) == want && len(a.Tags) == 1 && a.Tags[0] == "keep" {
				return
			}
		}
		t.Fatal("账号备注或标签不一致")
	}
	checkAccount("updated in vault")
	if err := b.book.OpenLocal(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	legacy, err := b.book.Save(service.PasswordEntry{Email: "TWO@example.test", Note: "older local note"}, "fixture-pass", "", false)
	if err != nil {
		t.Fatal(err)
	}
	solo, err := b.book.Save(service.PasswordEntry{Email: "local@example.test", Note: "independent note"}, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	b.entries.Set([]service.PasswordEntry{legacy, solo})
	tt.Advance(time.Second)
	if !tt.HasText("updated in vault") || tt.HasText(legacy.Note) || !tt.HasText(solo.Note) {
		t.Fatal("列表备注来源错误")
	}
	if err := b.Svc.UpdateAccountNote("b", "current\nStudio note"); err != nil {
		t.Fatal(err)
	}
	b.refreshAccounts()
	tt.Advance(time.Second)
	click(b.T("vaultNote") + " · " + email)
	if b.copier.clipboard.(*vaultTestClipboard).text != "current\nStudio note" {
		t.Fatal("复制未使用 Studio 的完整备注")
	}
	b.query.Set(legacy.Note)
	tt.Frame()
	if len(b.rows.Peek()) != 0 {
		t.Fatal("搜索仍命中旧备注")
	}
	b.query.Set("current")
	tt.Frame()
	if len(b.rows.Peek()) != 1 {
		t.Fatal("搜索未命中最新备注")
	}
	b.query.Set("")
	tt.Advance(time.Second)
	saveNote("")
	checkAccount("")
	if tt.HasText(legacy.Note) || tt.HasText("current Studio note") || b.rows.Peek()[1].note != "" {
		t.Fatal("清空后旧备注重新出现")
	}
	if password, err := b.book.Password(legacy.ID); err != nil || password != "fixture-pass" {
		t.Fatal("修改备注影响密码")
	}
}

func TestVaultNoteRejectsConcurrentEdit(t *testing.T) {
	tt, b := vaultFixture(t)
	if err := tt.Click(b.T("vaultEdit") + " · " + vaultTestAccount); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	vaultFill(t, tt, b, "vaultNote", "older draft")
	if err := b.Svc.UpdateAccountNote("a", "newer in Studio"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(b.T("vaultSave")); err != nil {
		t.Fatal(err)
	}
	vaultWait(t, tt, b)
	if b.dialog.Peek() == nil || b.issue.Peek() != b.T("vaultNoteSaveFailed") || vaultStudioNote(b.data.Peek(), vaultTestAccount).text != "newer in Studio" {
		t.Fatal("旧草稿覆盖了更新的账号备注，或失败时丢失草稿")
	}
}
