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

// 验证在外部浏览器里由用户完成。这里只调用原有账号状态检查，关闭弹窗后不再发请求。
func (d *sheet) verificationStatus(e *entry) {
	busy := func() bool { return d.Busy("browser-open") }
	choice := d.browserPicker(e, "browserQuickLinksEnvLabel", busy, false)
	window := ui.Current()
	watching, checking := ui.NewSignal(false), ui.NewSignal(false)
	left, attempts := ui.NewSignal(6), ui.NewSignal(0)
	notice := ui.NewSignal("")
	scope := d.Child()
	check := func() {
		if !d.current() || scope.Ctx.Err() != nil || checking.Peek() || window.WindowHidden().Peek() {
			return
		}
		checking.Set(true)
		attempts.Set(attempts.Peek() + 1)
		notice.Set("")
		var result *model.AccountAvailabilityCheckResult
		scope.Load("availability", func() error {
			var err error
			result, err = scope.Svc.CheckAccountAvailability(e.ID)
			return err
		}, func(err error) {
			checking.Set(false)
			if !d.current() {
				return
			}
			status := model.AvailabilityProbeInconclusive
			if err == nil && result != nil {
				status = result.Status
			}
			if status == model.AvailabilityProbeAvailable {
				d.saved(d.T("accountsAnomalyWatchUnlockUnlocked"))
				return
			}
			if !watching.Peek() {
				d.reload()
				return
			}
			switch {
			case status == model.AvailabilityProbeSuspended || status == model.AvailabilityProbeRestricted || status == model.AvailabilityProbeExpired:
				notice.Set(d.T("accountsAnomalyWatchUnlockStoppedByStatus"))
				d.reload()
			case attempts.Peek() >= recheckLimit:
				notice.Set(d.T("accountsAnomalyWatchUnlockTimeout"))
			default:
				left.Set(6)
				return
			}
			watching.Set(false)
		})
	}
	start := func() {
		if d.current() && scope.Ctx.Err() == nil && !watching.Peek() {
			notice.Set("")
			attempts.Set(0)
			left.Set(6)
			watching.Set(true)
		}
	}
	watchRecheckClock(watching, checking, left, check)
	kit.Toolbar(func() {
		ui.Button(d.T("accountsAnomalyOpenUrl")).Disabled(busy).OnClick(func() { d.openThen(e.quota.ValidationURL, e.ID, choice.target(), start) })
		ui.Button(d.T("accountsAnomalyCopyVerificationUrl")).OnClick(func() { d.copy(e.quota.ValidationURL, d.T("commonCopied")) })
		ui.Button(d.T("accountsAnomalyWatchUnlockCheckNow")).Disabled(checking).OnClick(check)
		ui.PrimaryButton(func() string {
			if watching.Get() {
				return d.T("accountsAnomalyWatchUnlockStop")
			}
			return d.T("accountsAnomalyWatchUnlockAction")
		}).OnClick(func() {
			if watching.Peek() {
				watching.Set(false)
				return
			}
			if !checking.Peek() {
				start()
				check()
			}
		})
	})
	ui.Show(func() bool { return watching.Get() || checking.Get() || notice.Get() != "" }, func() {
		ui.Row().Style(noticeStyle, s.FontSize(11)).Children(func() {
			ui.Show(checking, func() { spinningRefresh(12) }, func() { dot(6, s.Palette.Accent) })
			ui.Text(func() string {
				if notice.Get() != "" {
					return notice.Get()
				}
				key, n := "accountsAnomalyWatchUnlockRunning", min(recheckLimit, attempts.Get()+1)
				if checking.Get() {
					key, n = "accountsAnomalyWatchUnlockChecking", attempts.Get()
				}
				return d.T(key, "attempt", strconv.Itoa(n), "max", strconv.Itoa(recheckLimit), "seconds", strconv.Itoa(left.Get()))
			}).Style(stretch)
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
