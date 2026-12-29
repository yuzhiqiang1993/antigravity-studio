package accounts

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/zalando/go-keyring"
)

const vaultPopupTestSeed = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

type vaultPopupTestClipboard struct {
	formats   map[transfer.Format][]byte
	text      string
	concealed bool
	cleared   bool
}

func (c *vaultPopupTestClipboard) Write(d transfer.Data, opts ...mygo.ClipboardOptions) error {
	c.concealed = len(opts) == 1 && opts[0].Concealed
	c.formats = make(map[transfer.Format][]byte)
	for _, f := range d.Formats() {
		if raw, err := d.Read(f); err == nil {
			c.formats[f] = append([]byte(nil), raw...)
		}
	}
	c.text = string(c.formats[transfer.Text])
	c.cleared = false
	return nil
}

func (c *vaultPopupTestClipboard) ReadFormat(f transfer.Format) ([]byte, error) {
	if raw, ok := c.formats[f]; ok && len(raw) > 0 {
		return raw, nil
	}
	return nil, transfer.ErrFormat
}

func (c *vaultPopupTestClipboard) Clear()       { c.cleared = true; c.formats = nil }
func (c *vaultPopupTestClipboard) Flush() error { return nil }

func TestVaultAccountEntrypoints(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	title := v.T("navAccountManager")
	if !tt.HasText(title) {
		t.Fatal("未固定时应显示账号页入口")
	}
	v.SetSidebarPinned(kit.AccountManager, true)
	tt.Advance(300 * time.Millisecond)
	if tt.HasText(v.T("browserEntryPillLabel")) || tt.HasText(title) {
		t.Fatal("账号管理已固定时仍有重复入口")
	}
	v.profiles.Set(browserCounts{running: 2, defaultBrowser: v.T("browserSystemDefault")})
	tt.Advance(300 * time.Millisecond)
	if _, ok := tt.Find(v.T("browserTopBarCloseAllTooltip", "count", "2")); !ok {
		t.Fatal("固定浏览器入口后丢失批量关闭能力")
	}
	if !tt.HasText(v.T("browserActionCloseBrowser")) {
		t.Fatal("顶部关闭浏览器按钮缺少文字说明")
	}
	v.SetSidebarPinned(kit.AccountManager, false)
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(title) {
		t.Fatal("取消固定后未恢复账号管理入口")
	}
	e := v.data.Peek().accounts[0]
	var target kit.Destination
	v.Jump = func(id string, d kit.Destination) {
		if id == "passwords" {
			target = d
		}
	}
	if err := tt.RightClick(v.Mask(e.Profile.Email)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(v.T("vaultTitle")); err != nil || target.PasswordAccountID != e.ID {
		t.Fatalf("卡片入口未定位到对应账号 %v", err)
	}
}

func TestAccountCardVaultPopupAndFallback(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	acctStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, acctStore, nil, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })

	// 预先往密码本写入第 0 号账号的信息（第 1 号账号不录入密码本）。
	tt, v := isolatedView(t, false, "zh-CN")
	accounts := v.data.Peek().accounts
	savedBook := service.DesktopPasswordBook(svc)
	if err := savedBook.OpenLocal(v.Ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := savedBook.Save(service.PasswordEntry{
		Email:         accounts[0].Profile.Email,
		AccountID:     accounts[0].ID,
		Phone:         "+1 555 010 9988",
		RecoveryEmail: "backup@example.test",
		Status:        "正常使用",
		CoolingStart:  tt.Now().Unix() - 3600,
		CoolingDays:   7,
	}, "secret-pass-42", vaultPopupTestSeed, false); err != nil {
		t.Fatal(err)
	}
	savedBook.Lock()

	clip := &vaultPopupTestClipboard{}
	var jumped kit.Destination
	var lastBook *service.PasswordBook
	v.Svc = svc
	v.vaultHost.Clipboard = clip
	v.vaultHost.Book = func() *service.PasswordBook {
		lastBook = service.DesktopPasswordBook(svc)
		return lastBook
	}
	v.Jump = func(route string, dest kit.Destination) {
		if route == "passwords" {
			jumped = dest
		}
	}

	waitUntil := func(cond func() bool, msg string) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
			tt.Frame()
			if cond() {
				tt.Advance(200 * time.Millisecond)
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("%s: texts=%q", msg, tt.Texts())
	}

	// 1. 账号 0 在密码本中：点击卡片菜单「密码本」直接弹窗展示，不跳转页面。
	if err := tt.RightClick(v.Mask(accounts[0].Profile.Email)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(v.T("vaultTitle")); err != nil {
		t.Fatal(err)
	}
	waitUntil(func() bool { return v.vaultHost.HasOpenDialog() }, "密码本详情弹窗未打开")
	if jumped.PasswordAccountID != "" {
		t.Fatalf("已收录账号不应直接跳转密码本页: %+v", jumped)
	}
	if !tt.HasText(v.T("vaultPassword")) || !tt.HasText(v.T("vaultPhone")) || !tt.HasText("正常使用") || !tt.HasText(v.T("browserActionOpenBrowser")) {
		t.Fatalf("密码本详情弹窗未正确展示账号信息或打开浏览器按钮: texts=%q", tt.Texts())
	}
	// 冷静期内的账号点击弹窗「打开浏览器」会先弹出冷静期确认框。
	if err := tt.Click(v.T("browserActionOpenBrowser")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(v.T("vaultCoolingActive")) {
		t.Fatal("冷静期内点击打开浏览器未弹出确认提示")
	}
	if err := tt.Click(v.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	// 点击复制密码应使用 Concealed 剪贴板写入并携带清理标记；关闭弹窗后立即锁定并清除剪贴板。
	if err := tt.Click(v.T("vaultPassword")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if clip.text != "secret-pass-42" || !clip.concealed || clip.cleared {
		t.Fatalf("密码复制不符合安全约束: %+v", clip)
	}
	if err := tt.Click(v.T("commonClose")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if v.vaultHost.HasOpenDialog() || lastBook.IsOpen() || !clip.cleared {
		t.Fatalf("关闭弹窗后未锁定密码本或清理剪贴板: open=%v cleared=%v", lastBook.IsOpen(), clip.cleared)
	}

	// 2. 账号 1 不在密码本中：点击「密码本」保持原样跳转到密码本页并定位到账号 1。
	if err := tt.RightClick(v.Mask(accounts[1].Profile.Email)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(v.T("vaultTitle")); err != nil {
		t.Fatal(err)
	}
	waitUntil(func() bool { return jumped.PasswordAccountID == accounts[1].ID }, "未收录账号未跳转至密码本页")
	if v.vaultHost.HasOpenDialog() {
		t.Fatal("未收录账号不应弹出详情弹窗")
	}

	// 3. 启用查看密码后点击账号 0：先弹主密码解锁框，输入主密码后原地切到详情视图。
	if err := savedBook.OpenLocal(v.Ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := savedBook.ChangeProtection(v.Ctx, "master-999"); err != nil {
		t.Fatal(err)
	}
	savedBook.Lock()
	jumped = kit.Destination{}

	if err := tt.RightClick(v.Mask(accounts[0].Profile.Email)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(v.T("vaultTitle")); err != nil {
		t.Fatal(err)
	}
	waitUntil(func() bool { return v.vaultHost.HasOpenDialog() && tt.HasText(v.T("vaultUnlock")) }, "启用查看密码后未弹出解锁框")
	pos, ok := tt.Find(v.T("vaultMaster"))
	if !ok {
		t.Fatal("未找到查看密码输入框标题")
	}
	tt.ClickAt(ui.Point{X: pos.X + 8, Y: pos.Y + pos.H + 18})
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("主密码输入框未聚焦")
	}
	tt.Type("master-999")
	tt.Frame()
	if err := tt.Click(v.T("vaultUnlock")); err != nil {
		t.Fatal(err)
	}
	waitUntil(func() bool { return tt.HasText(v.T("vaultPassword")) && tt.HasText("正常使用") }, "解锁后未切换到账号密码本详情")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
}
