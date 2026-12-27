package backup

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (w *workspace) timestamp(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	format := "02/01 15:04"
	switch w.Lang {
	case "zh-CN", "zh-TW", "ja":
		format = "01/02 15:04"
	case "en-US":
		format = "01/02, 03:04 PM"
	case "ru":
		format = "02.01, 15:04"
	case "ko":
		format = "01. 02. 03:04 PM"
	case "id":
		format = "02/01, 15.04"
	}
	return time.UnixMilli(ms).Local().Format(format)
}

func bytesLabel(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(size)/(1<<10))
	default:
		return strconv.FormatInt(max(0, size), 10) + " B"
	}
}

func (w *workspace) label(key, normal, busy string) func() string {
	return func() string {
		if w.Busy(key) {
			return w.T(busy)
		}
		return w.T(normal)
	}
}

func problem(msg string) { alert(msg, s.Palette.Danger) }
func warning(msg string) { alert(msg, warningColor) }

func (w *workspace) warnings(lines []string, names ...string) {
	for _, msg := range lines {
		if w.Private {
			for _, name := range names {
				if name != "" {
					msg = strings.ReplaceAll(msg, name, "•••")
				}
			}
		}
		warning(w.Mask(msg))
	}
}

// 不把带身份信息的请求 URL、服务端响应正文或用户输入的密钥透传到错误提示中。
var (
	requestURL = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
	httpStatus = regexp.MustCompile(`(?i)HTTP\s+\d{3}`)
)

func cleanError(err error, secrets ...string) string {
	text := err.Error()
	if loc := httpStatus.FindStringIndex(text); loc != nil {
		text = text[:loc[1]]
		if strings.HasSuffix(text[:loc[0]], "（") {
			text += "）"
		} else if strings.HasSuffix(text[:loc[0]], "(") {
			text += ")"
		}
	}
	text = requestURL.ReplaceAllString(text, "…")
	for _, secret := range secrets {
		if secret != "" {
			for _, raw := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
				text = strings.ReplaceAll(text, raw, "•••")
			}
		}
	}
	return text
}

func (w *workspace) failure(key string, err error, secrets ...string) string {
	msg := w.T("commonError")
	if !w.Private {
		msg = cleanError(err, secrets...)
	}
	return w.T(key, "error", msg)
}

// 后台只执行服务调用，错误经脱敏后在主线程同步显示在操作区域与通知里。
func (w *workspace) write(key, failureKey string, issue *ui.Signal[string], work func() error, done func(), secrets ...string) {
	if issue != nil {
		issue.Set("")
	}
	const slot = "\x00"
	format, fallback, private := w.T(failureKey, "error", slot), w.T("commonError"), w.Private
	w.Do(key, func() error {
		if err := work(); err != nil {
			detail := fallback
			if !private {
				detail = cleanError(err, secrets...)
			}
			msg := strings.Replace(format, slot, detail, 1)
			if issue != nil {
				w.Post(func() { issue.Set(msg) })
			}
			return errors.New(msg)
		}
		return nil
	}, done)
}

func (w *workspace) encryptionLabel(encrypted bool) string {
	if encrypted {
		return w.T("backupEncryptedBadge")
	}
	return w.T("backupPlaintextBadge")
}

func (w *workspace) dialog(panel ui.Element, title, subtitle string, width s.Length, icon, closeDialog func(), busy func() bool) {
	size := ui.Current().Size()
	panel.Label(w.T(title)).Style(s.Width(width), s.MaxWidth(func() s.Length { return s.Length(size.Get().Width * .92) }), s.MaxHeight(func() s.Length { return s.Length(min(size.Get().Height*.88, size.Get().Height-48)) }), s.Gap(0), s.Padding(0), s.FontSize(12),
		s.Background(func() s.Color { return kit.Colors().High }), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(24),
		s.Shadow(s.BoxShadow{Y: 25, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, .28)}),
		s.When(motionEnabled, s.Enter(s.Scale(.96), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOut}, Pose: true, Opacity: true})))
	ui.Row().Style(s.Padding(24, 24, 16, 24), s.Gap(12), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Radius(8), s.BorderWidth(1), s.NoShrink(true), s.BorderColor(s.Palette.Accent.Alpha(.2)),
			s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(kit.TitleColor), s.Align(s.Center), s.Justify(s.Center)).Children(icon)
		ui.Column().Style(cell(1), s.Gap(2)).Children(func() {
			ui.Text(w.T(title)).Style(s.FontSize(16), s.LineHeight(1.25), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(w.T(title))
			ui.Text(w.T(subtitle)).Style(secondary, s.LineHeight(1.375), s.MaxLines(3)).Tooltip(w.T(subtitle))
		})
		kit.IconButton("x", w.T("commonClose"), closeDialog).Disabled(busy).Style(s.TextColor(s.Palette.TextMuted), s.Radius(6), noMotion)
	})
}

func formBody(busy func() bool, body func()) {
	ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Gap(14), s.Padding(4, 24, 12, 24)).Disabled(busy).Children(body)
}

func footer(content func()) {
	ui.Row().Style(s.NoShrink(true), s.Wrap(true), s.Justify(s.End), s.Gap(8), s.Padding(16, 24, 24, 24)).Children(content)
}

func (w *workspace) actions(closeDialog, submit func(), label func() string, disabled, busy func() bool, icon func()) {
	footer(func() {
		button(w.T("commonCancel"), false, nil, closeDialog).Disabled(busy)
		busyButton(label, true, icon, busy, submit).Disabled(disabled)
	})
}

// 明文只在用户明确切换后显示；切换预设或关闭弹窗时随控件销毁。
func (w *workspace) passwordInput(value *ui.Signal[string], label string, placeholder func() string, changed func()) {
	revealed := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill)).Children(func() {
		ui.TextInput(value).Password(func() bool { return !revealed.Get() }).Placeholder(placeholder).OnChange(changed).Label(w.T(label)).Style(inputStyle, cell(1), s.PaddingRight(38))
		ui.Show(revealed, func() {
			kit.IconButton("eye-off", w.T("commonHideSecret"), func() { revealed.Set(false) }).Style(eyeStyle)
		}, func() {
			kit.IconButton("eye", w.T("commonShowSecret"), func() { revealed.Set(true) }).Style(eyeStyle)
		})
	})
}

var eyeStyle = s.Of(s.Position(s.Absolute), s.Right(6), s.Top(5), s.Width(26), s.Height(26), s.TextColor(s.Palette.TextMuted), noMotion)

type scopeFields struct{ accounts, byok, proxy, browser *ui.Signal[bool] }

func newScope(cfg model.SyncScopeConfig) scopeFields {
	return scopeFields{ui.NewSignal(cfg.Accounts), ui.NewSignal(cfg.BYOK), ui.NewSignal(cfg.IncludeAccountProxy), ui.NewSignal(cfg.IncludeAccountBrowser)}
}

func (f scopeFields) value() model.SyncScopeConfig {
	accounts := f.accounts.Peek()
	return model.SyncScopeConfig{Accounts: accounts, BYOK: f.byok.Peek(), IncludeAccountProxy: accounts && f.proxy.Peek(), IncludeAccountBrowser: accounts && f.browser.Peek()}
}

func (w *workspace) scopeWarning(f scopeFields) {
	ui.Show(func() bool { return !f.accounts.Get() && !f.byok.Get() }, func() { warning(w.T("backupNoScopeSelectedError")) })
}

func (w *workspace) saveScope(next model.SyncScopeConfig) {
	w.invalidate()
	svc := w.Svc
	var status model.SyncTargetStatus
	w.write(saveScopeKey, "backupConfigFailed", nil, func() error {
		var err error
		status, err = svc.SaveSyncScope(next)
		return err
	}, func() { w.acceptStatus(status) })
}
