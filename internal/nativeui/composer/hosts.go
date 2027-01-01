package composer

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

var clients = [...]string{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI}

const hostKey = "composer.host"

func (c *controller) hostBusy() bool { return c.Busy(hostKey) }

func (c *controller) probe() {
	svc := c.Svc
	var hosts []model.HostCDPStatus
	c.Load("composer.status", func() error {
		var err error
		hosts, err = svc.GetHostCDPStatus()
		return err
	}, func(err error) {
		c.probing.Set(false)
		if err != nil {
			msg := c.T("commonFetchFailed")
			if !c.Private {
				msg = c.safeText(err.Error())
			}
			c.probeError.Set(msg)
			return
		}
		c.probeError.Set("")
		c.hosts.Set(orderedHosts(hosts))
	})
}

func orderedHosts(raw []model.HostCDPStatus) []model.HostCDPStatus {
	var result []model.HostCDPStatus
	for _, key := range clients[:3] {
		for _, item := range raw {
			if model.NormalizeCoreHostType(item.HostType) != key {
				continue
			}
			item.HostType = key
			if item.State == "" {
				switch {
				case item.IsInjected:
					item.State = model.HostCDPStateInjected
				case !item.IsInstalled:
					item.State = model.HostCDPStateNotInstalled
				case !item.IsRunning:
					item.State = model.HostCDPStateNotRunning
				case !item.DebugEnabled:
					item.State = model.HostCDPStateDebugDisabled
				default:
					item.State = model.HostCDPStateReady
				}
			}
			result = append(result, item)
			break
		}
	}
	return result
}

func (c *controller) refresh() {
	c.probing.Set(true)
	c.loadAll()
}

func (c *controller) toolbar() {
	tooltipArea(240).Style(s.Direction(s.Horizontal), kit.ToolbarStyle, s.Gap(10), s.Padding(0, 0, 12, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
		ui.Dynamic(func() {
			hosts := c.hosts.Get()
			failed, probing := c.probeError.Get() != "", c.probing.Get()
			var ready, active int
			for _, h := range hosts {
				switch h.State {
				case model.HostCDPStateReady:
					ready++
				case model.HostCDPStateInjected:
					active++
				}
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				kit.Icon("sparkles", 15).Style(s.TextColor(kit.TitleColor))
				ui.Text(c.T("composerHudTitle")).Style(s.FontSize(14), s.FontWeight(s.Semibold))
				switch {
				case failed:
					kit.Muted(c.T("commonFetchFailed"))
				case len(hosts) == 0 && probing:
					kit.Muted(c.T("composerHudHeaderLoading"))
				case active > 0:
					ui.Dynamic(func() {
						badge(c.T("composerHudBadgeActive", "injected", strconv.Itoa(active), "total", strconv.Itoa(len(hosts))), kit.TitleColor(), true).Style(s.Dynamic(activeStyle))
					})
				case ready > 0:
					statusBadge(c.T("composerHudBadgeReady", "count", strconv.Itoa(ready)), info)
				default:
					statusBadge(c.T("composerHudBadgeIdle"), s.Palette.TextMuted)
				}
				ui.Show(func() bool { return c.width.Get().Width >= 768 }, func() { kit.Muted("· " + c.T("composerHudSubtitle")) })
			})
			kit.Spacer()
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				if active > 0 {
					c.hostAction("all", "stop", true)
				}
				if active == 0 || ready > 0 {
					c.hostAction("all", "inject", ready > 0)
				}
				title := c.T("composerHudRefreshStatus")
				ui.ButtonBase().Group().Label(title).Tooltip(title).Style(outlined, s.Width(26), s.Padding(0), s.Pressed(s.Scale(.97))).Disabled(func() bool { return c.probing.Get() || c.hostBusy() }).OnClick(c.refresh).Children(func() {
					ui.Dynamic(func() {
						if c.probing.Get() {
							spin(kit.Icon("refresh-cw", 14))
							return
						}
						kit.Icon("refresh-cw", 14).Style(iconMotion)
					})
				})
				c.AIAssistButton("hud").Style(s.Width(26), s.Height(26))
			})
		})
	})
	ui.Dynamic(func() {
		if msg := c.probeError.Get(); msg != "" {
			ui.Row().Role(ui.RoleAlert).Style(kit.ToolbarStyle, outline, s.Padding(9, 12), s.Radius(10), s.Background(s.Palette.Danger.Alpha(.08)), s.BorderColor(s.Palette.Danger.Alpha(.30)), s.TextColor(s.Palette.Danger)).Children(func() {
				kit.Icon("circle-alert", 14)
				ui.Text(msg).Style(s.Grow(1), s.MinWidth(0), s.Basis(200), s.FontSize(12), s.LineHeight(1.45))
				ui.Button(c.T("commonRetry")).Style(compact, s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(.35)), s.Background(s.Transparent), s.TextColor(s.Palette.Danger), s.Hover(s.Background(s.Palette.Danger.Alpha(.10)))).Disabled(c.probing).OnClick(c.refresh)
			})
		}
	})
}

func (c *controller) actionsBlocked() bool {
	return c.hostBusy() || c.saving() || c.probing.Get() || c.probeError.Get() != ""
}

func (c *controller) hostAction(host, kind string, enabled bool) {
	ui.Dynamic(func() {
		pending := c.hostBusy() && c.pendingKind == kind && (c.pendingHost == host || c.pendingHost == "all")
		key, style, run := "composerHudInjectHostBtn", primaryButton, func() { c.inject(host) }
		switch kind {
		case "stop":
			key, style, run = "composerHudStopHostBtn", dangerButton, func() { c.stop(host) }
			if host == "all" {
				key = "composerHudStopAllBtn"
			}
			if pending {
				key = "composerHudStoppingBtn"
			}
		case "debug":
			key, style, run = "composerHudEnableDebugBtn", outlined, func() { c.debug(host, model.HostDisplayName(host)) }
			for _, h := range c.hosts.Get() {
				if h.HostType == host && h.State == model.HostCDPStateDebugDisabled {
					style = s.Of(compact, s.Background(func() s.Color { return kit.Colors().Container }), s.TextColor(func() s.Color { return kit.Colors().OnContainer }), s.Hover(s.Background(s.Palette.Accent.Alpha(.18))))
				}
			}
		default:
			if host == "all" {
				key = "composerHudInjectAllBtn"
			}
			if pending {
				key = "composerHudInjectingBtn"
			}
			if !enabled {
				style = outlined
			}
		}
		btn := ui.ButtonBase().Group().Label(c.T(key)).Style(style, s.When(pending, s.Disabled(s.Opacity(.8)))).Disabled(func() bool { return !enabled || c.actionsBlocked() }).OnClick(run)
		if !enabled {
			tooltip(btn, func() string { return c.T("composerHudNoReadyHostsHint") })
		}
		if kind == "debug" {
			tooltip(btn, func() string { return c.T("composerHudEnableDebugTooltip") })
		}
		btn.Children(func() {
			switch {
			case pending:
				spin(kit.Icon("loader-circle", 12).Label(c.T("composerHudHeaderBusy")))
			case kind == "stop":
				kit.Icon("square", 11).Style(iconMotion)
			case kind == "debug":
				kit.Icon("wrench", 12).Style(iconMotion)
			default:
				kit.Icon("play", 11).Style(iconMotion)
			}
			ui.Text(c.T(key)).Style(s.SingleLine(true))
		})
	})
}

func (c *controller) hostPanel() {
	ui.Dynamic(func() {
		prefs, hosts := c.prefs.Get(), c.hosts.Get()
		if len(hosts) == 0 && c.probing.Get() {
			kit.Muted(c.T("composerHudHeaderLoading"))
			return
		}
		if len(hosts) == 0 && c.probeError.Get() == "" {
			kit.Muted(c.T("composerHudNoReadyHostsHint"))
		}
		tooltipArea(240).Style(s.Width(s.Fill), s.Gap(12), s.Columns(func() s.TrackList {
			w := c.width.Get().Width
			switch {
			case w == 0 || w >= 864:
				return s.Repeat(3, s.Fr(1))
			case w >= 576:
				return s.Repeat(2, s.Fr(1))
			default:
				return s.Repeat(1, s.Fr(1))
			}
		})).Children(func() {
			for i, key := range clients[:3] {
				h := model.HostCDPStatus{HostType: key}
				if idx := slices.IndexFunc(hosts, func(v model.HostCDPStatus) bool { return v.HostType == key }); idx >= 0 {
					h = hosts[idx]
				}
				c.hostCard(i, h, prefs)
			}
		})
		if prefs != nil {
			c.cliRow(prefs)
			if prefs.hud.AutoInject {
				ui.Text(c.T("composerHudManualStopHint")).Style(hintStyle, s.FontSize(11), s.Padding(0, 2))
			}
		}
	})
	ui.Watch(c.hostBusy, func(busy, wasBusy bool) {
		if !busy && wasBusy {
			c.probe()
		}
	})
}

func (c *controller) hostCard(i int, h model.HostCDPStatus, pref *preferences) {
	name := model.HostDisplayName(h.HostType)
	key, color := "commonUnknown", s.Palette.TextMuted
	frame := s.Hover(s.BorderColor(s.Palette.BorderStrong))
	icon := s.Of(s.Background(low), s.BorderColor(s.Palette.Border.Alpha(.75)))
	switch h.State {
	case model.HostCDPStateNotInstalled:
		key = "composerHudStateNotInstalled"
	case model.HostCDPStateNotRunning:
		key = "composerHudStateNotRunning"
	case model.HostCDPStateDebugDisabled:
		key, color = "composerHudStateDebugDisabled", warning
	case model.HostCDPStateReady:
		key, color = "composerHudStateReady", info
	case model.HostCDPStateInjected:
		key, color = "composerHudStateInjected", kit.TitleColor()
	}
	if color != s.Palette.TextMuted {
		frame = s.BorderColor(color.Alpha(.30))
		icon = s.Of(frame, s.Background(color.Alpha(.10)))
	}
	if h.State == model.HostCDPStateInjected {
		frame = s.Of(s.BorderColor(primary().Alpha(.30)), s.Background(surface().Mix(kit.Colors().Container, .32)))
		icon = s.Dynamic(activeStyle)
	}
	editor := h.HostType == model.HostTypeIDE || h.HostType == model.HostTypeExtension
	restart := editor && !h.DebugEnabled && !h.IsInjected && (h.NeedsRestart || h.IsRunning && h.ArgvConfigured)
	debug := editor && !restart && (h.State == model.HostCDPStateDebugDisabled || h.State == model.HostCDPStateNotRunning && h.IsInstalled && !h.ArgvConfigured)
	ui.Column().Style(card, frame, s.Padding(14), s.Gap(10), feedback).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(outline, icon, s.NoShrink(true), s.Width(32), s.Height(32), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.When(color == s.Palette.TextMuted && !debug, s.Opacity(.55))).Children(func() {
				switch h.HostType {
				case model.HostTypeApp:
					kit.Icon("monitor", 16)
				case model.HostTypeIDE:
					kit.Icon("code", 16)
				default:
					kit.Icon("puzzle", 16)
				}
			})
			ui.Text(name).Style(labelStyle, s.Grow(1), s.MinWidth(0), s.MaxLines(2)).TooltipTruncated()
			b := badge(c.T(key), color, false)
			if h.State == model.HostCDPStateInjected {
				b.Style(s.Dynamic(activeStyle))
			}
			var details []string
			if h.DebugEnabled && h.DebugPort > 0 && !c.Private {
				details = append(details, "CDP · "+strconv.Itoa(h.DebugPort))
			}
			if h.TargetCount > 0 {
				details = append(details, strconv.Itoa(h.InjectedCount)+" / "+strconv.Itoa(h.TargetCount))
			}
			if len(details) > 0 {
				b.Tooltip(strings.Join(details, " · "))
			}
		})
		c.hostNote(h, restart, pref, i)
		ui.Row().Style(kit.ToolbarStyle, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45)), s.Padding(10, 0, 0, 0), s.Justify(s.SpaceBetween)).Children(func() {
			if pref != nil {
				c.pathButton(i, pref)
			}
			switch h.State {
			case model.HostCDPStateInjected:
				c.hostAction(h.HostType, "stop", true)
			case model.HostCDPStateReady:
				c.hostAction(h.HostType, "inject", true)
			default:
				if debug {
					c.hostAction(h.HostType, "debug", true)
				}
			}
		})
	})
}

func (c *controller) hostNote(h model.HostCDPStatus, restart bool, prefs *preferences, i int) {
	ui.Row().Style(s.Grow(1), s.Align(s.Start), s.Gap(4), s.FontSize(11)).Children(func() {
		switch {
		case restart:
			kit.Icon("circle-check", 12).Style(s.TextColor(success))
			ui.Text(c.T("composerHudRestartRequiredHint")).Style(s.TextColor(success))
		case h.HostType == model.HostTypeApp && h.State == model.HostCDPStateDebugDisabled:
			ui.Text(c.T("composerHudAppDebugHint")).Style(s.TextColor(warning), s.LineHeight(1.375))
		case h.LastError != "" && h.State != model.HostCDPStateInjected:
			msg := c.T("commonError")
			if !c.Private {
				msg = c.safeText(h.LastError)
			}
			kit.Icon("circle-alert", 12).Style(s.TextColor(s.Palette.Danger))
			ui.Text(msg).Style(s.SingleLine(true), s.TextColor(s.Palette.Danger)).Tooltip(msg)
		case prefs != nil:
			summary, detail := c.pathSummary(i, prefs)
			ui.Text(summary).Style(hintStyle, s.SingleLine(true)).Tooltip(detail)
		}
	})
}

func (c *controller) cliRow(prefs *preferences) {
	tooltipArea(240).Style(s.Direction(s.Horizontal), kit.ToolbarStyle, outline, s.Radius(12), s.Gap(10), s.Padding(10, 14), feedback, s.Dynamic(func() s.Attr {
		if prefs.custom[3] {
			return s.Of(s.Background(surface().Mix(primary(), .04)), s.BorderColor(primary().Alpha(.4)))
		}
		return s.Of(s.Background(low().Alpha(.55)), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Hover(s.BorderColor(s.Palette.BorderStrong)))
	})).Children(func() {
		ui.Box().Style(outline, s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.Background(surface)).Children(func() { kit.Icon("terminal", 14) })
		ui.Text(c.T("settingsHostPathDialogTitleCli")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold))
		ui.Text(c.T("composerHudClientCliOnly")).Style(pillStyle, s.FontSize(10), s.Background(surface))
		ui.Show(func() bool { return c.width.Get().Width >= 576 }, separator)
		text, _ := c.pathSummary(3, prefs)
		ui.Text(text).Style(hintStyle, s.Grow(1), s.Basis(90), s.SingleLine(true)).Tooltip(text)
		c.pathButton(3, prefs)
	})
}

func (c *controller) debug(host, name string) {
	svc := c.Svc
	c.Confirm(name+" · "+c.T("composerHudEnableDebugBtn"), c.T("composerHudEnableDebugTooltip"), func() {
		c.pendingHost, c.pendingKind = host, "debug"
		c.Do(hostKey, func() error { return safeError(svc.EnableHostCDPDebug(host)) }, func() {
			c.Toast(c.T("composerHudEnableDebugSuccess", "name", name))
		})
	})
}

func (c *controller) stop(host string) {
	label := c.T("composerHudStopAllBtn")
	title := label
	if host != "all" {
		label = c.T("composerHudStopHostBtn")
		title = model.HostDisplayName(host) + " · " + label
	}
	svc := c.Svc
	c.ConfirmDanger(title, c.T("composerHudManualStopHint"), label, func() {
		c.pendingHost, c.pendingKind = host, "stop"
		c.Do(hostKey, func() error { return safeError(svc.StopHostComposer(host)) }, func() {
			c.Toast(c.T("composerHudStopSuccess"))
		})
	})
}

func (c *controller) inject(host string) {
	var targets []string
	for _, h := range c.hosts.Peek() {
		if (host == "all" || host == h.HostType) && h.State == model.HostCDPStateReady {
			targets = append(targets, h.HostType)
		}
	}
	if len(targets) == 0 {
		c.Toast(c.T("composerHudNoReadyHostsHint"))
		return
	}
	svc, ctx := c.Svc, c.Ctx
	var effective bool
	c.pendingHost, c.pendingKind = host, "inject"
	c.Do(hostKey, func() error {
		if err := svc.InjectHostComposer(host); err != nil {
			return safeError(err)
		}
		var err error
		effective, err = waitForInjection(ctx, svc, targets)
		return safeError(err)
	}, func() {
		if effective {
			c.Toast(c.T("composerHudInjectSuccess"))
		} else {
			c.Toast(c.T("composerHudInjectPending"))
		}
	})
}

// 仅复核操作开始时就绪的宿主，已经注入的其他宿主不能替本次操作报成功。
func waitForInjection(ctx context.Context, svc *service.StudioService, targets []string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 4200*time.Millisecond)
	defer cancel()
	tick := time.NewTicker(350 * time.Millisecond)
	defer tick.Stop()
	for ctx.Err() == nil {
		items, err := svc.GetHostCDPStatus()
		if err != nil {
			return false, err
		}
		applied := 0
		for _, h := range orderedHosts(items) {
			if !slices.Contains(targets, h.HostType) {
				continue
			}
			if h.State == model.HostCDPStateInjected {
				applied++
				continue
			}
			if text := strings.TrimSpace(h.LastError); text != "" {
				return false, errors.New(text)
			}
			if h.State != model.HostCDPStateReady {
				return false, nil
			}
		}
		if applied == len(targets) {
			return true, nil
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-tick.C:
		}
	}
	return false, nil
}
