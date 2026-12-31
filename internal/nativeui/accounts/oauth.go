package accounts

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (v *page) authorize(account *entry, importing bool) {
	title, icon, sub := "accountsAddDialogTitle", "user-plus", ""
	if account != nil {
		title, icon, sub = "accountsBrowserReauth", "log-in", v.Mask(account.Profile.Email)
	}
	v.openDialog(sheetOptions{
		title:    v.T(title),
		subtitle: sub,
		icon:     icon,
		width:    560,
	}, func(d *sheet) {
		if account != nil {
			ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
				kit.Muted(v.T("accountsReauthBrowserHint"))
			})
			d.oauth(account)
			return
		}
		initial := 0
		if importing {
			initial = 1
		}
		mode := ui.NewSignal(initial)
		kit.Segmented(mode, v.T("accountsAddTabOAuth"), v.T("accountsAddTabTokenImport")).FillEqually().Style(s.FontSize(13)).Disabled(func() bool { return v.Busy("oauth-start") || v.Busy("oauth-manual") || v.Busy("import") })
		resize := ui.Animate(&ui.Transition{Height: true, Animation: ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}})
		kit.TabContent(mode.Get, s.Of(s.Width(s.Fill), s.Gap(14), s.Overflow(s.Clip), resize), func(tab int) {
			if tab == 0 {
				kit.Muted(d.T("accountsAddDialogBrowserDesc"))
				d.oauth(nil)
			} else {
				d.importPanel()
			}
		})
	})
}

// 每次打开授权面板只持有自己的轮次，过期的等待结果不能关闭新弹窗。
type authorization struct {
	*sheet
	id      string
	choice  *browserChoice
	bind    *ui.Signal[bool]
	flow    *ui.Signal[*auth.OAuthURLResponse]
	message *ui.Signal[string]
	cancel  context.CancelFunc
}

func (d *sheet) oauth(e *entry) {
	a := &authorization{sheet: d, bind: ui.NewSignal(e == nil), flow: ui.NewSignal[*auth.OAuthURLResponse](nil), message: ui.NewSignal("")}
	if e != nil {
		a.id = e.ID
	}
	ui.Column().Style(kit.DialogSoftCardStyle).Children(func() {
		a.choice = d.browserPicker(e, "browserOAuthEnvLabel", func() bool { return a.flow.Get() != nil || d.Busy("oauth-start") }, false)
		if e == nil {
			ui.Show(func() bool { return a.flow.Get() == nil }, func() {
				kit.Checkbox(a.bind, d.T("browserOAuthAutoBind")).Disabled(func() bool { return d.Busy("oauth-start") })
			})
		}
	})
	ui.OnCleanup(func() {
		if a.cancel != nil {
			a.cancel()
		}
	})
	ui.Show(func() bool { return a.flow.Get() == nil }, func() {
		ui.Row().Style(line, s.Justify(s.End)).Children(func() {
			disabled := func() bool { return d.Busy("oauth-start") || d.Busy("oauth-manual") }
			ui.Show(func() bool { return d.Busy("oauth-start") }, func() { kit.Spinner() })
			kit.DialogOutlineButton(d.T("accountsAddCopyAuthUrl"), "copy", func() { a.start(false) }).Disabled(disabled)
			kit.DialogPrimaryButton(d.T("accountsAddOpenBrowser"), "external-link", func() { a.start(true) }).Disabled(disabled)
		})
	}, a.waitPanel)
	ui.Show(func() bool { return a.message.Get() != "" }, func() {
		ui.Row().Style(kit.DialogBannerStyle(warn)).Children(func() {
			kit.Icon("circle-alert", 14).Style(s.TextColor(warn))
			ui.Text(a.message).Style(stretch, s.TextColor(warn), s.FontSize(12))
		})
	})
}

func (a *authorization) start(open bool) {
	a.message.Set("")
	ctx, cancel := context.WithCancel(a.Ctx)
	a.cancel = cancel
	svc, id := a.Svc, a.id
	opts := model.StartOAuthBrowserOptions{OpenBrowser: open, Target: a.choice.target(), AutoBindAccount: id == "" && open && a.bind.Peek()}
	failure := errors.New(a.T("accountsAuthFailed"))
	post := a.Page.Post
	ready := func(flow *auth.OAuthURLResponse) {
		if ctx.Err() != nil || !a.current() {
			return
		}
		a.flow.Set(flow)
		if !open {
			a.copy(flow.AuthURL, a.T("noticeAuthLinkCopiedBrowser"))
		} else if result := flow.BrowserOpen; result != nil {
			if !result.Opened {
				a.message.Set(a.T("browserOAuthOpenFailed"))
			} else if result.UsedFallback {
				a.message.Set(a.T("browserToastFallback", "reason", a.T("commonUnknown")))
			}
		}
	}
	var complete bool
	// 启动与等待共用写锁，取消后必须等旧监听完全退出才允许启动下一轮。
	a.Do("oauth-start", func() error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var flow *auth.OAuthURLResponse
		var err error
		if id == "" {
			flow, err = svc.StartGoogleOAuthWithOptions(opts)
		} else {
			flow, err = svc.StartAccountReauthorizationWithOptions(id, opts)
		}
		if err != nil || flow == nil {
			cancel()
			return failure
		}
		stopped := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { svc.CancelOAuthFlow(); close(stopped) })
		if ctx.Err() == nil {
			post(func() { ready(flow) })
		}
		deadline := time.Now().Add(180 * time.Second)
		account, err := svc.WaitForOAuthResult(180)
		if err != nil && !time.Now().Before(deadline) {
			cancel()
		}
		if !stop() {
			<-stopped
		}
		complete = account != nil && err == nil
		return nil
	}, func() {
		defer cancel()
		if !a.current() || ctx.Err() != nil && a.flow.Peek() == nil {
			return
		}
		if complete {
			a.flow.Set(nil)
			a.saved(a.T("accountsAuthSuccess"))
			return
		}
		if !a.Busy("oauth-manual") && a.flow.Peek() != nil {
			a.flow.Set(nil)
			a.message.Set(a.T("accountsAuthFailed"))
		}
	})
}

func (a *authorization) cancelFlow() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.flow.Set(nil)
	a.message.Set("")
}

func (a *authorization) waitPanel() {
	flow := a.flow.Peek()
	busy := func() bool { return a.Busy("oauth-manual") || a.Busy("oauth-link") }
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		kit.Toolbar(func() {
			kit.Spinner()
			ui.Text(a.T("accountsWaitingBrowserAuth")).Style(stretch, s.FontWeight(s.Medium))
		})
		kit.Toolbar(func() {
			kit.DialogOutlineButton(a.T("accountsAddReopenBrowser"), "external-link", func() { a.openURL(flow.AuthURL, a.id, a.choice.target()) }).Disabled(busy)
			kit.DialogOutlineButton(a.T("accountsAddCopyAuthUrl"), "copy", func() {
				svc, state := a.Svc, flow.State
				a.Do("oauth-link", func() error { svc.SkipOAuthBrowserBinding(state); return nil }, func() {
					if a.current() && a.flow.Peek() == flow {
						a.copy(flow.AuthURL, a.T("browserOAuthManualCopy"))
					}
				})
			}).Disabled(busy)
			kit.DialogOutlineButton(a.T("accountsAddCancelAuth"), "", a.cancelFlow).Disabled(busy)
		})
		kit.Muted(a.T("accountsAddFallbackManualHint"))
		code := ui.NewSignal("")
		submit := func() {
			input := strings.TrimSpace(code.Peek())
			if input == "" || a.flow.Peek() != flow {
				return
			}
			svc, failure := a.Svc, errors.New(a.T("accountsAddCheckCallback"))
			a.Do("oauth-manual", func() error {
				account, err := svc.SubmitOAuthCode(input)
				if err != nil || account == nil {
					return failure
				}
				return nil
			}, func() {
				code.Set("")
				a.flow.Set(nil)
				a.saved(a.T("accountsAuthSuccess"))
			})
		}
		ui.Row().Style(line).Children(func() {
			ui.TextInput(code).Password(true).Placeholder(a.T("accountsAddFallbackManualPlaceholder")).OnSubmit(submit).Style(stretch)
			kit.DialogPrimaryButton(a.T("accountsAddSubmit"), "", submit).Disabled(func() bool { return busy() || strings.TrimSpace(code.Get()) == "" })
		})
	})
}
