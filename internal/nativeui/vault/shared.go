// Package vault 提供独立的密码本、二次验证动态码、冷静期与浏览器代理绑定视图。
package vault

import (
	"cmp"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const vaultMarker transfer.Format = "application/x-antigravity-studio-copy"
const disabledKey = "accountsDisabled"

var (
	line      = s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))
	short     = s.Of(s.MaxLines(1), s.FontSize(13))
	secondary = s.Of(short, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stretch   = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0))
	good      = s.Palette.Success
	warn      = s.Palette.Warning
	bad       = s.Palette.Danger
	feedback  = kit.Transition(150, ui.CubicBezier(.4, 0, .2, 1))
)

// Clipboard 抽象带格式标记和清理能力的系统剪贴板，便于隔离测试。
type Clipboard interface {
	kit.ClipboardWriter
	ReadFormat(transfer.Format) ([]byte, error)
	Clear()
}

type snapshot struct {
	accounts []model.AccountInfo
}

type sheetOptions struct {
	title         string
	subtitle      string
	subtitleView  func()
	icon          string
	iconColor     s.Color
	width         float32
	footerBetween bool
	footer        func(*sheet)
}

type sheet struct {
	*kit.Page
	dialog        *ui.Signal[*sheet]
	title         string
	subtitle      string
	subtitleView  func()
	icon          string
	iconColor     s.Color
	width         float32
	footerBetween bool
	build         func(*sheet)
	footerView    func(*sheet)
}

func openSheet(p *kit.Page, slot *ui.Signal[*sheet], opts sheetOptions, build func(*sheet)) {
	slot.Set(&sheet{
		Page: p, dialog: slot, title: opts.title, subtitle: opts.subtitle, subtitleView: opts.subtitleView, icon: opts.icon,
		iconColor: opts.iconColor, width: opts.width, footerBetween: opts.footerBetween,
		build: build, footerView: opts.footer,
	})
}

func (d *sheet) current() bool { return d != nil && d.dialog != nil && d.dialog.Peek() == d }

func (d *sheet) close() {
	if d.current() {
		d.dialog.Set(nil)
	}
}

func mountSheetDialog(p *kit.Page, slot *ui.Signal[*sheet]) {
	ui.DialogFor(slot, func(d *sheet, panel ui.Element) {
		var foot func()
		if d.footerView != nil {
			foot = func() { d.footerView(d) }
		}
		kit.DialogScaffold(panel, kit.DialogSpec{
			Title:         d.title,
			Subtitle:      d.subtitle,
			SubtitleView:  d.subtitleView,
			Icon:          d.icon,
			IconColor:     d.iconColor,
			Width:         cmp.Or(d.width, float32(540)),
			CloseLabel:    p.T("commonClose"),
			OnClose:       d.close,
			FooterBetween: d.footerBetween,
		}, func() { d.build(d) }, foot)
	})
}

// secretCopier 统一密码本全页与账号卡片原地弹窗的隐匿剪贴板写入、30 秒自动擦除与复制反馈。
type secretCopier struct {
	page      *kit.Page
	window    *ui.Context
	clipboard Clipboard
	copied    *ui.Signal[string]
	clearCopy func()
}

func newSecretCopier(p *kit.Page, window *ui.Context, clipboard Clipboard) secretCopier {
	if clipboard == nil {
		clipboard = mygo.Clipboard
	}
	return secretCopier{
		page:      p,
		window:    window,
		clipboard: clipboard,
		copied:    ui.NewSignal(""),
	}
}

func (c *secretCopier) erase() {
	if c.clearCopy != nil {
		c.clearCopy()
		c.clearCopy = nil
	}
}

// copySecret 写入 Concealed 剪贴板并附加随机标记；30 秒后仅在剪贴板仍属于本次复制时安全清空。
func (c *secretCopier) copySecret(text, token string) {
	c.erase()
	id := uuid.NewString()
	data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(text)), transfer.Bytes(vaultMarker, []byte(id))))
	if kit.WriteClipboardData(c.clipboard, data, mygo.ClipboardOptions{Concealed: true}) != nil {
		clearVaultCopy(c.clipboard, id)
		c.page.Toast(c.page.T("commonCopyFailed"))
		return
	}
	c.copied.Set(token)
	clearFeedback := c.window.After(1500*time.Millisecond, func() { c.copied.Set("") })
	cancel := c.window.After(30*time.Second, c.erase)
	c.clearCopy = func() {
		cancel()
		clearFeedback()
		c.copied.Set("")
		clearVaultCopy(c.clipboard, id)
	}
}

func (c *secretCopier) feedback(token string, idle ...func()) {
	ui.Show(func() bool { return c.copied.Get() == token }, func() {
		kit.Icon("check", 14).Style(s.TextColor(good))
	}, idle...)
}

func clearVaultCopy(clipboard Clipboard, id string) {
	if marker, err := clipboard.ReadFormat(vaultMarker); err == nil && string(marker) == id {
		clipboard.Clear()
	}
}

func dot(size int, color s.Color) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(float32(size)/2), s.NoShrink(true), s.Background(color))
}

func norm(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func value(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
