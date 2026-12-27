package accounts

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const recheckLimit = 20

type unlockWatcher struct {
	sheet    *sheet
	account  *entry
	scope    *kit.Page
	watching *ui.Signal[bool]
	checking *ui.Signal[bool]
	left     *ui.Signal[int]
	attempts *ui.Signal[int]
	notice   *ui.Signal[string]
	mounted  bool
}

func newUnlockWatcher(e *entry) *unlockWatcher {
	return &unlockWatcher{
		account:  e,
		watching: ui.NewSignal(false),
		checking: ui.NewSignal(false),
		left:     ui.NewSignal(6),
		attempts: ui.NewSignal(0),
		notice:   ui.NewSignal(""),
	}
}

func (w *unlockWatcher) attach(d *sheet) {
	if w.mounted {
		return
	}
	w.mounted = true
	w.sheet = d
	w.scope = d.Child()
	watchRecheckClock(w.watching, w.checking, w.left, w.check)
}

// 验证在外部浏览器里由用户完成。这里只调用原有账号状态检查，关闭弹窗后不再发请求。
func (w *unlockWatcher) check() {
	if w.sheet == nil || !w.sheet.current() || w.scope == nil || w.scope.Ctx.Err() != nil || w.checking.Peek() || ui.Current().WindowHidden().Peek() {
		return
	}
	w.checking.Set(true)
	w.attempts.Set(w.attempts.Peek() + 1)
	w.notice.Set("")
	var result *model.AccountAvailabilityCheckResult
	w.scope.Load("availability", func() error {
		var err error
		result, err = w.scope.Svc.CheckAccountAvailability(w.account.ID)
		return err
	}, func(err error) {
		w.checking.Set(false)
		if !w.sheet.current() {
			return
		}
		status := model.AvailabilityProbeInconclusive
		if err == nil && result != nil {
			status = result.Status
		}
		if status == model.AvailabilityProbeAvailable {
			w.sheet.saved(w.sheet.T("accountsAnomalyWatchUnlockUnlocked"))
			return
		}
		if !w.watching.Peek() {
			w.sheet.reload()
			return
		}
		switch {
		case status == model.AvailabilityProbeSuspended || status == model.AvailabilityProbeRestricted || status == model.AvailabilityProbeExpired:
			w.notice.Set(w.sheet.T("accountsAnomalyWatchUnlockStoppedByStatus"))
			w.sheet.reload()
		case w.attempts.Peek() >= recheckLimit:
			w.notice.Set(w.sheet.T("accountsAnomalyWatchUnlockTimeout"))
		default:
			w.left.Set(6)
			return
		}
		w.watching.Set(false)
	})
}

func (w *unlockWatcher) start(immediate bool) {
	if w.sheet == nil || !w.sheet.current() || w.scope == nil || w.scope.Ctx.Err() != nil {
		return
	}
	if !w.watching.Peek() {
		w.notice.Set("")
		w.attempts.Set(0)
		w.left.Set(6)
		w.watching.Set(true)
	}
	if immediate && !w.checking.Peek() {
		w.check()
	}
}

func (w *unlockWatcher) toggle() {
	if w.watching.Peek() {
		w.watching.Set(false)
		return
	}
	w.start(true)
}

func (w *unlockWatcher) statusBar() {
	ui.Show(func() bool { return w.watching.Get() || w.checking.Get() || w.notice.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(7, 10), s.Radius(8),
			s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.35)),
			s.Background(func() s.Color { return kit.Colors().Surface.Alpha(.85) }), s.FontSize(11.5)).Children(func() {
			ui.Dynamic(func() {
				switch {
				case w.checking.Get():
					spinningRefresh(12)
				case w.watching.Get():
					dot(7, s.Palette.Accent)
				default:
					kit.Icon("circle-alert", 13).Style(s.TextColor(warn))
				}
			})
			ui.Text(func() string {
				if msg := w.notice.Get(); msg != "" {
					return msg
				}
				key, n := "accountsAnomalyWatchUnlockRunning", min(recheckLimit, w.attempts.Get()+1)
				if w.checking.Get() {
					key, n = "accountsAnomalyWatchUnlockChecking", max(1, w.attempts.Get())
				}
				return w.sheet.T(key, "attempt", strconv.Itoa(n), "max", strconv.Itoa(recheckLimit), "seconds", strconv.Itoa(w.left.Get()))
			}).Style(stretch, s.LineHeight(1.4))
		})
	})
}

func watchRecheckClock(watching, checking *ui.Signal[bool], left *ui.Signal[int], check func()) {
	window := ui.Current()
	ui.Effect(func() {
		if !watching.Get() || checking.Get() || window.WindowHidden().Get() {
			return
		}
		seconds := left.Get()
		ui.OnCleanup(window.After(time.Second, func() {
			if seconds <= 1 {
				check()
			} else {
				left.Set(seconds - 1)
			}
		}))
	})
}
