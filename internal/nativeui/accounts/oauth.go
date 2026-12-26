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
	title := "accountsAddDialogTitle"
	if account != nil {
		title = "accountsBrowserReauth"
	}
	v.open(title, func(d *sheet) {
		if account != nil {
			kit.Heading(v.Mask(account.Profile.Email))
			kit.Muted(v.T("accountsReauthBrowserHint"))
			d.oauth(account)
			return
		}
		mode := ui.NewSignal(0)
		if importing {
			mode.Set(1)
		}
		kit.Segmented(mode, v.T("accountsAddTabOAuth"), v.T("accountsAddTabTokenImport")).FillEqually().Disabled(func() bool { return v.Busy("oauth-start") || v.Busy("oauth-manual") || v.Busy("import") })
		ui.Show(func() bool { return mode.Get() == 0 }, func() {
			kit.Muted(v.T("accountsAddDialogBrowserDesc"))
			d.oauth(nil)
		}, d.importPanel)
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
	a.choice = d.browserPicker(e, "browserOAuthEnvLabel", func() bool { return a.flow.Get() != nil || d.Busy("oauth-start") }, false)
	ui.OnCleanup(func() {
		if a.cancel != nil {
			a.cancel()
		}
	})
	ui.Show(func() bool { return a.flow.Get() == nil }, func() {
		if e == nil {
			ui.Checkbox(a.bind, d.T("browserOAuthAutoBind")).Disabled(func() bool { return d.Busy("oauth-start") })
		}
		kit.Toolbar(func() {
			disabled := func() bool { return d.Busy("oauth-start") || d.Busy("oauth-manual") }
			ui.PrimaryButton(d.T("accountsAddOpenBrowser")).Disabled(disabled).OnClick(func() { a.start(true) })
			ui.Button(d.T("accountsAddCopyAuthUrl")).Disabled(disabled).OnClick(func() { a.start(false) })
			ui.Show(func() bool { return d.Busy("oauth-start") }, func() { ui.Spinner() })
		})
	}, a.waitPanel)
	ui.Text(a.message).Style(s.TextColor(s.Palette.Warning), s.FontSize(13))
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
	kit.Toolbar(func() { ui.Spinner(); ui.Text(a.T("accountsWaitingBrowserAuth")).Style(stretch) })
	kit.Toolbar(func() {
		ui.Button(a.T("accountsAddReopenBrowser")).Disabled(busy).OnClick(func() { a.openURL(flow.AuthURL, a.id, a.choice.target()) })
		ui.Button(a.T("accountsAddCopyAuthUrl")).Disabled(busy).OnClick(func() {
			svc, state := a.Svc, flow.State
			a.Do("oauth-link", func() error { svc.SkipOAuthBrowserBinding(state); return nil }, func() {
				if a.current() && a.flow.Peek() == flow {
					a.copy(flow.AuthURL, a.T("browserOAuthManualCopy"))
				}
			})
		})
		ui.Button(a.T("accountsAddCancelAuth")).Disabled(busy).OnClick(a.cancelFlow)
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
		ui.PrimaryButton(a.T("accountsAddSubmit")).Disabled(func() bool { return busy() || strings.TrimSpace(code.Get()) == "" }).OnClick(submit)
	})
}
