package accounts

import (
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/pquerna/otp/totp"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/zalando/go-keyring"
)

type vaultTestClipboard struct {
	marker    string
	text      string
	concealed bool
	cleared   bool
	flushErr  error
}

func (c *vaultTestClipboard) Write(d transfer.Data, opts ...mygo.ClipboardOptions) error {
	c.concealed = len(opts) == 1 && opts[0].Concealed
	value, _ := d.Read(transfer.Text)
	token, _ := d.Read(vaultMarker)
	c.text, c.marker, c.cleared = string(value), string(token), false
	return nil
}

func (c *vaultTestClipboard) ReadFormat(f transfer.Format) ([]byte, error) {
	if f != vaultMarker || c.marker == "" {
		return nil, transfer.ErrFormat
	}
	return []byte(c.marker), nil
}
func (c *vaultTestClipboard) Clear()       { c.cleared = true }
func (c *vaultTestClipboard) Flush() error { return c.flushErr }

const vaultTestAccount = "test.one@example.test"
const vaultTestSeed = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func vaultFixture(t *testing.T) (*ui.Tester, *vaultView) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.SaveAccounts([]model.AccountInfo{
		{ID: "a", Profile: model.AccountProfile{Email: vaultTestAccount}},
		{ID: "b", Profile: model.AccountProfile{Email: "two@example.test"}, CustomNote: new("Studio note")},
	}); err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, a, nil, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	var b *vaultView
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 20, 12), s.FontSize(13), s.Gap(12)).Children(func() {
			b = newVault(kit.NewPage(svc, nil, "zh-CN", false, func(string) {}), &vaultTestClipboard{})
			b.mount()
		})
	}, 1080, 700)
	t.Cleanup(tt.Close)
	vaultWait(t, tt, b)
	return tt, b
}

func vaultWait(t *testing.T, tt *ui.Tester, b *vaultView) {
	t.Helper()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		tt.Frame()
		if !b.busy.Peek() {
			tt.Advance(300 * time.Millisecond)
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("vault operation did not finish")
}

func vaultFill(t *testing.T, tt *ui.Tester, b *vaultView, key, text string) {
	t.Helper()
	pos, ok := tt.Find(b.T(key))
	if !ok {
		t.Fatal(key)
	}
	tt.ClickAt(ui.Point{X: pos.X + 8, Y: pos.Y + pos.H + 18})
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("input", key)
	}
	tt.Type(text)
}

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

func TestVaultBrowserPrompt(t *testing.T) {
	tt, b := vaultFixture(t)
	b.mask.Set(true)
	tt.Advance(time.Second)
	if err := tt.Click(b.T("browserAiAssistBtn")); err != nil {
		t.Fatal(err)
	}
	clip := b.clipboard.(*vaultTestClipboard)
	if clip.text != b.BrowserSetupPrompt().Prompt || !strings.Contains(clip.text, "--fingerprint-mode isolated") ||
		strings.Contains(clip.text, vaultTestAccount) || strings.Contains(clip.text, vaultTestSeed) {
		t.Fatal("浏览器模板缺失或泄露账号数据")
	}
}

func TestVaultNativeFlow(t *testing.T) {
	tt, b := vaultFixture(t)
	if !tt.HasText(vaultTestAccount) || !tt.HasText("Studio note") || tt.HasText(b.T("vaultMaster")) {
		t.Fatal("expected account list without setup", tt.Texts())
	}
	if exists, err := b.book.Exists(); exists || err != nil {
		t.Fatal("opening page created a book")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		vaultWait(t, tt, b)
	}
	fill := func(key, text string) { t.Helper(); vaultFill(t, tt, b, key, text) }
	edit := b.T("vaultEdit") + " · " + vaultTestAccount
	click(edit)
	const password = "fixture-only-32"
	const phone = "+1 202-555-0100"
	const mail = "other@example.test"
	fill("vaultPassword", password)
	fill("vaultSeed", vaultTestSeed)
	fill("vaultPhone", phone)
	fill("vaultRecovery", mail)
	fill("vaultNote", "login note")
	click(b.T("vaultSave"))
	if len(b.entries.Peek()) != 1 || b.entries.Peek()[0].AccountID != "a" || !tt.HasText(password) || !tt.HasText(phone) || !tt.HasText(mail) || !tt.HasText("login note") {
		t.Fatal("saved data missing", b.issue.Peek())
	}
	tt.SetWindowActive(false)
	for _, delta := range []time.Duration{time.Second, 31 * time.Second} {
		tt.Advance(delta)
		code, _ := totp.GenerateCode(vaultTestSeed, tt.Now())
		if !tt.HasText(code) || !tt.HasText(strconv.Itoa(30-int(tt.Now().Unix()%30))+" s") {
			t.Fatal("code or countdown stale")
		}
	}
	for _, value := range []string{vaultTestAccount, password, phone, mail, "login note"} {
		if !tt.HasText(value) {
			t.Fatal("window blur masked a visible field")
		}
	}
	tt.SetWindowActive(true)
	tt.Frame()
	click(b.T("privacyModeOff"))
	tt.SetWindowActive(false)
	tt.SetWindowHidden(true)
	tt.Frame()
	tt.SetWindowHidden(false)
	tt.SetWindowActive(true)
	tt.Advance(time.Second)
	code, _ := totp.GenerateCode(vaultTestSeed, tt.Now())
	texts := strings.Join(tt.Texts(), " ")
	if !tt.HasText("tes***ne@example.test") || !tt.HasText("ot***er@example.test") || !tt.HasText("•••• 0100") {
		t.Fatal("missing masked account, recovery email or phone suffix")
	}
	for _, secret := range []string{vaultTestAccount, password, phone, mail, vaultTestSeed, code, "login note", "Studio note"} {
		if strings.Contains(texts, secret) {
			t.Fatal("privacy mode leaked data")
		}
	}
	click(b.T("privacyModeOn"))
	click(edit)
	fill("vaultPassword", "replacement")
	click(b.T("vaultSave"))
	if !tt.HasText("replacement") || tt.HasText(password) {
		t.Fatal("stale password")
	}
	click(edit)
	click(b.T("vaultRemoveSeed"))
	click(b.T("vaultSave"))
	if b.entries.Peek()[0].HasTOTP {
		t.Fatal("TOTP was not removed")
	}
	click(b.T("vaultAccess"))
	fill("vaultMaster", "7")
	fill("vaultRepeat", "7")
	click(b.T("commonSave"))
	if !b.protected.Peek() {
		t.Fatal("access password not enabled", b.issue.Peek())
	}
	tt.Advance(121 * time.Second)
	if !b.ready.Peek() {
		t.Fatal("unexpected second prompt")
	}
	tt.SetWindowHidden(true)
	tt.Frame()
	tt.SetWindowHidden(false)
	tt.Advance(time.Second)
	if !b.ready.Peek() || !tt.HasText("replacement") {
		t.Fatal("covering the window locked the protected vault")
	}
	b.lock()
	tt.SetWindowHidden(true)
	tt.Frame()
	if b.ready.Peek() || tt.HasText(vaultTestAccount) || tt.HasText("replacement") {
		t.Fatal("still open in tray")
	}
	tt.SetWindowHidden(false)
	tt.Advance(time.Second)
	click(b.T("vaultPinSidebar"))
	if b.ready.Peek() || tt.HasText(vaultTestAccount) || !tt.HasText(b.T("vaultUnpinSidebar")) {
		t.Fatal("固定入口不应解锁密码本")
	}
	fill("vaultMaster", "8")
	click(b.T("vaultUnlock"))
	if b.ready.Peek() || tt.HasText(vaultTestAccount) {
		t.Fatal("wrong password accepted")
	}
	fill("vaultMaster", "7")
	click(b.T("vaultUnlock"))
	click(b.T("vaultUnpinSidebar"))
	if !b.ready.Peek() || !tt.HasText(b.T("vaultAccess")) {
		t.Fatal("correct password rejected", b.issue.Peek())
	}
	click(b.T("vaultAccess"))
	click(b.T("vaultRemoveAccess"))
	click(b.T("commonConfirm"))
	if b.protected.Peek() || b.dialog.Peek() != nil {
		t.Fatal("failed to remove the viewing password")
	}
	b.hideBook()
	tt.SetWindowHidden(true)
	tt.Frame()
	tt.SetWindowHidden(false)
	vaultWait(t, tt, b)
	if !tt.HasText("replacement") || !tt.HasText(phone) || !tt.HasText(mail) {
		t.Fatal("device reopen did not restore data")
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("writes in view %v", got)
	}
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked reads %v", got)
	}
}

func TestVaultCopyFlushFailure(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("仅 macOS 主动提交剪贴板")
	}
	tt, b := vaultFixture(t)
	clip := b.clipboard.(*vaultTestClipboard)
	clip.flushErr = transfer.ErrFormat
	if err := tt.Click(b.T("vaultCopyEmail") + " · " + vaultTestAccount); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	if !clip.cleared || b.copied.Peek() != "" || !tt.HasText(b.T("commonCopyFailed")) {
		t.Fatal("系统写入失败后仍显示成功或保留本次复制")
	}
}

func TestVaultCopyWhileCovered(t *testing.T) {
	tt, b := vaultFixture(t)
	clip := b.clipboard.(*vaultTestClipboard)
	if err := b.book.OpenLocal(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	e, err := b.book.Save(service.PasswordEntry{Email: vaultTestAccount}, "fixture-password", "", false)
	if err != nil {
		t.Fatal(err)
	}
	b.entries.Set([]service.PasswordEntry{e})
	tt.Advance(time.Second)
	if err := tt.Click(b.T("vaultCopyPassword") + " · " + e.Email); err != nil {
		t.Fatal(err)
	}
	tt.SetWindowActive(false)
	tt.SetWindowHidden(true)
	tt.Advance(2 * time.Second)
	if !b.ready.Peek() || !b.book.IsOpen() {
		t.Fatal("covering the window locked the vault")
	}
	if clip.cleared || clip.text != "fixture-password" || !clip.concealed {
		t.Fatal("switching to the paste target discarded the copy")
	}
	tt.Advance(29 * time.Second)
	if !clip.cleared {
		t.Fatal("copy must expire even while covered")
	}
}

func TestVaultClipboardOwnership(t *testing.T) {
	tt, b := vaultFixture(t)
	clip := b.clipboard.(*vaultTestClipboard)
	if err := b.book.OpenLocal(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	e, err := b.book.Save(service.PasswordEntry{Email: vaultTestAccount, Phone: "5551234", RecoveryEmail: "backup@example.test"}, "fixture-password", vaultTestSeed, false)
	if err != nil {
		t.Fatal(err)
	}
	b.entries.Set([]service.PasswordEntry{e})
	b.mask.Set(true)
	tt.Advance(time.Second)
	copyValue := func(key, want string) {
		t.Helper()
		if err := tt.Click(b.T(key) + " · " + kit.MaskEmails(e.Email)); err != nil {
			t.Fatal(err)
		}
		if !clip.concealed || clip.text != want || clip.marker == "" {
			t.Fatal("unexpected clipboard payload")
		}
		if tt.HasText(want) || tt.HasText(vaultTestSeed) {
			t.Fatal("clipboard feedback disclosed a secret")
		}
	}
	copyValue("vaultCopyEmail", e.Email)
	copyValue("vaultPhone", e.Phone)
	copyValue("vaultRecovery", e.RecoveryEmail)
	copyValue("vaultCopyPassword", "fixture-password")
	clip.marker = "replacement"
	tt.Advance(31 * time.Second)
	if clip.cleared {
		t.Fatal("cleared subsequent copy")
	}
	code, _ := totp.GenerateCode(vaultTestSeed, tt.Now())
	copyValue("vaultCopyCode", code)
	tt.Advance(31 * time.Second)
	if !clip.cleared {
		t.Fatal("clipboard did not expire")
	}
	copyValue("vaultCopyPassword", "fixture-password")
	b.edit(e)
	tt.Advance(time.Second)
	if err := tt.Click(b.T("vaultCopySeed")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if clip.text == vaultTestSeed {
		t.Fatal("setup key copied before confirmation")
	}
	if err := tt.Click(b.T("commonConfirm")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if clip.text != vaultTestSeed || !clip.concealed || tt.HasText(vaultTestSeed) {
		t.Fatal("unexpected setup key handling")
	}
	b.lock()
	tt.Frame()
	if _, err := b.book.List(); err == nil || !clip.cleared || b.dialog.Peek() != nil {
		t.Fatal("incomplete screen lock")
	}
}

func TestVaultEditorKeepsOnlyConfirmedAccount(t *testing.T) {
	tt, b := vaultFixture(t)
	data := b.data.Peek()
	linked := service.PasswordEntry{Email: vaultTestAccount, AccountID: "a"}
	b.edit(linked)
	tt.Advance(time.Second)
	next := *data
	next.accounts = data.accounts[1:]
	b.data.Set(&next)
	tt.Frame()
	if !tt.HasText(b.T("vaultStale")) {
		t.Fatal("deleted account still selected")
	}
	if err := tt.Click(b.T("vaultSave")); err != nil {
		t.Fatal(err)
	}
	if b.dialog.Peek() == nil || b.book.IsOpen() {
		t.Fatal("saved stale link")
	}
}
