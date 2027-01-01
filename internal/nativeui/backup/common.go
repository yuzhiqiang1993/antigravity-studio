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

func (w *workspace) dialog(panel ui.Element, title, subtitle string, width float32, icon, closeDialog func(), busy func() bool) {
	kit.StyleDialogPanel(panel, w.T(title), width, .88)
	size := ui.Current().Size()
	kit.DialogHeader(kit.DialogSpec{Title: w.T(title), SubtitleView: func() {
		ui.Text(w.T(subtitle)).Style(s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(s.Palette.TextMuted), s.MaxLines(3), s.When(func() bool { return size.Get().Height < 560 }, s.MaxLines(2))).TooltipTruncated()
	}, IconView: icon,
		CloseLabel: w.T("commonClose"), OnClose: closeDialog, CloseDisabled: busy})
}

func formBody(busy func() bool, body func()) {
	ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Gap(14), s.Padding(4, 24, 12, 24)).Disabled(busy).Children(body)
}

func footer(content func()) {
	kit.DialogFooter(false, content)
}

func (w *workspace) actions(closeDialog, submit func(), label func() string, disabled, busy func() bool, icon func()) {
	footer(func() {
		kit.DialogOutlineButton(w.T("commonCancel"), "", closeDialog).Disabled(busy)
		busyButton(label, true, icon, busy, submit).Style(kit.DialogPrimaryStyle).Disabled(disabled)
	})
}

// 密码只在用户明确切换后显示。回到同一预设时重新掩码，关闭弹窗后释放草稿。
func (w *workspace) passwordInput(value *ui.Signal[string], label string, placeholder func() string, changed func()) ui.Element {
	var input ui.Element
	revealed := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill)).Children(func() {
		input = ui.TextInput(value).Password(func() bool { return !revealed.Get() }).Placeholder(placeholder).OnChange(changed).Label(w.T(label)).Style(inputStyle, cell(1), s.PaddingRight(38))
		ui.Show(revealed, func() {
			kit.IconButton("eye-off", w.T("commonHideSecret"), func() { revealed.Set(false) }).Style(eyeStyle)
		}, func() {
			kit.IconButton("eye", w.T("commonShowSecret"), func() { revealed.Set(true) }).Style(eyeStyle)
		})
	})
	return input
}

var eyeStyle = s.Of(s.Position(s.Absolute), s.Right(6), s.Top(5), s.Width(26), s.Height(26), s.TextColor(s.Palette.TextMuted), noMotion)

type scopeFields struct {
	accounts, creds, proxy, browser *ui.Signal[bool]
	passwordBook, passwordSecrets   *ui.Signal[bool]
	browserProfiles, byok           *ui.Signal[bool]
}

func newScope(cfg model.SyncScopeConfig) scopeFields {
	return scopeFields{
		accounts:        ui.NewSignal(cfg.Accounts),
		creds:           ui.NewSignal(cfg.IncludesAccountCredentials()),
		proxy:           ui.NewSignal(cfg.IncludeAccountProxy),
		browser:         ui.NewSignal(cfg.IncludeAccountBrowser),
		passwordBook:    ui.NewSignal(cfg.PasswordBook),
		passwordSecrets: ui.NewSignal(cfg.IncludesPasswordSecrets()),
		browserProfiles: ui.NewSignal(cfg.BrowserProfiles),
		byok:            ui.NewSignal(cfg.BYOK),
	}
}

func (f scopeFields) value() model.SyncScopeConfig {
	accounts := f.accounts.Peek()
	creds := accounts && f.creds.Peek()
	pb := f.passwordBook.Peek()
	pbSecrets := pb && f.passwordSecrets.Peek()
	return model.SyncScopeConfig{
		Accounts:                  accounts,
		IncludeAccountCredentials: &creds,
		IncludeAccountProxy:       accounts && f.proxy.Peek(),
		IncludeAccountBrowser:     accounts && f.browser.Peek(),
		PasswordBook:              pb,
		IncludePasswordSecrets:    &pbSecrets,
		BrowserProfiles:           f.browserProfiles.Peek(),
		BYOK:                      f.byok.Peek(),
	}
}

func (f scopeFields) hasAny() bool {
	return f.accounts.Get() || f.passwordBook.Get() || f.browserProfiles.Get() || f.byok.Get()
}

func (w *workspace) scopeWarning(f scopeFields) {
	ui.Show(func() bool { return !f.hasAny() }, func() { warning(w.T("backupNoScopeSelectedError")) })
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
