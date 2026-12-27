package overview

import (
	"cmp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (d *dashboard) loadCDP() {
	svc := d.Svc
	var hosts []model.HostCDPStatus
	d.Load("cdp", func() error {
		var err error
		hosts, err = svc.GetHostCDPStatus()
		return err
	}, func(err error) {
		d.cdpFailed.Set(err != nil)
		if err == nil {
			d.cdp.Set(hosts)
		}
	})
}

func (d *dashboard) hudLabel() string {
	return d.T("composerHudHeaderLabel") + "  ·  " + d.hudStatus()
}

func (d *dashboard) hudStatus() string {
	if d.Busy("cdpAction") {
		return d.T("composerHudHeaderBusy")
	}
	if d.cdpFailed.Get() {
		return d.T("commonRetry")
	}
	if d.cdp.Get() == nil {
		return d.T("composerHudHeaderLoading")
	}
	injected, ready, need := 0, 0, false
	for _, h := range d.cdp.Get() {
		switch h.State {
		case model.HostCDPStateInjected:
			injected++
		case model.HostCDPStateReady:
			ready++
		case model.HostCDPStateDebugDisabled:
			need = true
		}
	}
	switch {
	case injected > 0:
		return d.T("composerHudHeaderActive", "count", count(injected))
	case ready > 0:
		return d.T("composerHudHeaderReady", "count", count(ready))
	case need:
		return d.T("composerHudHeaderAttention")
	default:
		return d.T("composerHudHeaderIdle")
	}
}

func (d *dashboard) hostEnhancements(editPath func(string)) {
	ui.Show(d.cdpFailed, func() { d.failure(d.loadCDP) })
	ui.Dynamic(func() {
		rows := d.cdp.Get()
		if len(rows) == 0 {
			kit.Muted(d.T("composerHudNoReadyHostsHint"))
			return
		}
		canStart, canStop := false, false
		for _, item := range rows {
			k, ok := model.NormalizeCDPHostType(item.HostType)
			if !ok {
				continue
			}
			canStart = canStart || item.State == model.HostCDPStateReady
			canStop = canStop || item.IsInjected || item.State == model.HostCDPStateInjected
			d.enhancementRow(k, item, editPath)
			ui.Divider()
		}
		ui.Row().Style(kit.ToolbarStyle, s.PaddingTop(5)).Children(func() {
			kit.DialogQuietButton(d.T("composerHudInjectAllBtn"), "circle-check", func() { d.cdpAction("all", "inject") }).Disabled(func() bool { return !canStart || d.Busy("cdpAction") })
			kit.DialogQuietButton(d.T("composerHudStopAllBtn"), "square", func() {
				d.ConfirmDanger(d.T("composerHudStopAllBtn"), d.T("composerHudManualStopHint"), d.T("composerHudStopAllBtn"), func() { d.cdpAction("all", "stop") })
			}).Disabled(func() bool { return !canStop || d.Busy("cdpAction") })
		})
	})
}

func (d *dashboard) enhancementRow(k string, h model.HostCDPStatus, editPath func(string)) {
	state := map[string]string{
		model.HostCDPStateNotInstalled: "composerHudStateNotInstalled", model.HostCDPStateNotRunning: "composerHudStateNotRunning",
		model.HostCDPStateDebugDisabled: "composerHudStateDebugDisabled", model.HostCDPStateReady: "composerHudStateReady", model.HostCDPStateInjected: "composerHudStateInjected",
	}
	busy := func() bool { return d.Busy("cdpAction") }
	tone := s.Palette.TextMuted
	if h.IsInjected || h.State == model.HostCDPStateInjected {
		tone = s.Palette.Success
	} else if h.State == model.HostCDPStateDebugDisabled {
		tone = s.Palette.Warning
	}
	ui.Row().Style(kit.ToolbarStyle, s.Gap(12), s.Padding(8, 2)).Children(func() {
		ui.Box().Style(s.Size(32), s.Align(s.Center), s.Justify(s.Center), s.Radius(9), s.Background(s.Palette.Text.Alpha(.045))).Children(func() { hostIcon(k, 18) })
		ui.Column().Style(s.Grow(1), s.MinWidth(130), s.Gap(3)).Children(func() {
			ui.Text(hostName(k)).Style(strong, s.FontSize(14))
			ui.Text(d.T(cmp.Or(state[h.State], "commonUnknown"))).Style(s.TextColor(tone), s.FontSize(13))
		})
		switch {
		case h.IsInjected || h.State == model.HostCDPStateInjected:
			ui.Button(d.T("composerHudStopHostBtn")).Style(kit.DialogOutlineStyle, s.Height(32), s.PaddingX(12)).Disabled(busy).OnClick(func() { d.cdpAction(k, "stop") })
		case h.State == model.HostCDPStateReady:
			ui.Button(d.T("composerHudInjectHostBtn")).Style(kit.DialogOutlineStyle, s.Height(32), s.PaddingX(12)).Disabled(busy).OnClick(func() { d.cdpAction(k, "inject") })
		case k != model.HostTypeApp && h.IsInstalled && !h.DebugEnabled && !h.ArgvConfigured:
			ui.Button(d.T("composerHudEnableDebugBtn")).Style(kit.DialogOutlineStyle, s.Height(32), s.PaddingX(12)).Disabled(busy).OnClick(func() {
				d.Confirm(d.T("composerHudEnableDebugBtn")+" · "+hostName(k), d.T("composerHudEnableDebugTooltip"), func() { d.cdpAction(k, "debug") })
			})
		}
		if h.NeedsRestart && h.IsRunning {
			ui.Button(d.T("hostRestartToApplyBtn")).Style(kit.DialogOutlineStyle, s.Height(32), s.PaddingX(12)).Disabled(d.checking).OnClick(func() { d.showHUD.Set(false); d.confirmProcess(k, "restart") })
		}
		kit.DialogQuietButton(d.T("composerHudClientPathBtn"), "sliders-horizontal", func() { editPath(k) }).Disabled(func() bool { return d.Private || busy() })
	})
	if h.NeedsRestart {
		kit.Muted(d.T("composerHudRestartRequiredHint"))
	} else if k == model.HostTypeApp && h.State == model.HostCDPStateDebugDisabled {
		kit.Muted(d.T("composerHudAppDebugHint"))
	}
	if h.LastError != "" {
		if d.Private {
			kit.Muted(d.T("commonError"))
		} else {
			kit.Muted(d.display(h.LastError))
		}
	}
}

func (d *dashboard) cdpAction(k, action string) {
	svc := d.Svc
	work, key := svc.InjectHostComposer, "composerHudInjectPending"
	switch action {
	case "stop":
		work, key = svc.StopHostComposer, "composerHudStopSuccess"
	case "debug":
		work, key = svc.EnableHostCDPDebug, "composerHudEnableDebugSuccess"
	}
	d.Do("cdpAction", func() error { return safeError(work(k)) }, func() { d.Toast(d.T(key, "name", hostName(k))); d.loadCDP() })
}
