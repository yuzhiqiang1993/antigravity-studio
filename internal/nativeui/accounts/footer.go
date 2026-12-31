package accounts

import (
	"fmt"
	"maps"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type operation struct {
	message   string
	color     s.Color
	switching bool
}

func (v *page) report(id, message string, color s.Color, switching bool) {
	if cancel := v.clearReport[id]; cancel != nil {
		cancel()
	}
	current := maps.Clone(v.feedback.Peek())
	current[id] = operation{message, color, switching}
	v.feedback.Set(current)
	v.clearReport[id] = ui.Current().After(2400*time.Millisecond, func() {
		delete(v.clearReport, id)
		updated := maps.Clone(v.feedback.Peek())
		delete(updated, id)
		v.feedback.Set(updated)
	})
}

func (v *page) cardFooter(e *entry, pref preferences) {
	busy := func() bool { return v.Busy("refresh:"+e.ID) || v.refreshing.Get()[e.ID].IsRefreshing }
	switching := func() bool { return v.Busy("switch") && v.switchID.Get() == e.ID }
	result := ui.NewMemo(func() operation { return v.feedback.Get()[e.ID] })
	ui.Column().Style(s.Width(s.Fill), s.Margin(s.AutoMargin, 0, 0, 0), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Height(1), s.Background(s.Palette.Border.Alpha(.42)))
		ui.Row().Style(line, s.Padding(5, 0, 0, 0), s.Height(29), s.When(pref.compact, s.Height(27), s.Gap(6))).Children(func() {
			info := ui.Row()
			// 行内各卡片等宽。换池或切换隐私时先沿用上次测量，避免时间戳闪成短格式。
			width := info.Size()
			ui.Watch(width.Get, func(size, _ ui.Size) {
				if size.Width > 0 {
					v.footerWidth = size.Width
				}
			})
			availableWidth := func() float32 {
				if w := width.Get().Width; w > 0 {
					return w
				}
				return v.footerWidth
			}
			dense := func() bool {
				_, ticker := v.refreshing.Get()[e.ID]
				return !pref.compact && ticker && availableWidth() < 166
			}
			info.Style(stretch, s.Gap(8), s.Overflow(s.Clip), s.When(pref.compact, s.Gap(6)), s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Medium), s.When(dense, s.Gap(4), s.FontSize(10.5), s.LetterSpacing(-.5)), s.TextColor(func() s.Color { return kit.Colors().VariantText })).Tooltip(func() string { return v.refreshTip(e) }).Children(func() {
				ui.Dynamic(func() {
					if switching() {
						ui.Text(v.T("accountsSwitching")).Style(s.SingleLine(true))
						return
					}
					if r := result.Get(); r.message != "" && !busy() {
						ui.Text(r.message).Style(s.TextColor(r.color), s.SingleLine(true)).Tooltip(r.message)
						return
					}
					if pref.synced {
						at := e.LastRefreshedAt
						if e.quota != nil && e.quota.FetchedAt > 0 {
							at = e.quota.FetchedAt
						}
						if at > 0 {
							stamp := time.UnixMilli(at)
							ui.Text(func() string {
								available := availableWidth()
								if dense() {
									available -= 32
								}
								if !pref.compact && available >= 110 {
									return stamp.Format("2006/01/02 15:04")
								}
								if available < 78 || pref.compact && stamp.Format("2006/01/02") == time.Unix(v.clock.Get(), 0).Format("2006/01/02") {
									return stamp.Format("15:04")
								}
								return stamp.Format("01/02 15:04")
							}).Style(s.SingleLine(true), s.NoShrink(true), s.When(pref.compact, s.FontSize(10.5), s.TextColor(s.Palette.TextMuted)))
						}
						v.refreshCountdown(e, pref.compact, busy())
					}
				})
			})
			v.cardActions(e, pref.compact, result, busy, switching)
		})
	})
}

func (v *page) refreshCountdown(e *entry, compact, busy bool) {
	state, exists := v.refreshing.Get()[e.ID]
	if !exists && !busy {
		return
	}
	scheduled := !e.Disabled && state.AutoRefreshEnabled && state.NextRefreshAt > 0
	ui.Row().Style(s.Gap(4), s.FontSize(10), s.NoShrink(true), s.When(compact, s.Padding(0, 6), s.Height(18), s.Radius(6), s.Background(s.Palette.Border.Alpha(.24))),
		s.When(busy || state.IsActive, s.TextColor(s.Palette.Accent)), s.When(state.LastError != "", s.TextColor(warn))).Children(func() {
		if !busy && !scheduled {
			kit.Icon("timer-off", 11)
		} else {
			kit.Icon("timer", 11)
		}
		ui.Text(func() string {
			switch {
			case busy:
				return v.T("accountsQuotaRefreshRunning")
			case e.Disabled || !state.AutoRefreshEnabled:
				return v.T("accountsQuotaRefreshManual")
			case !scheduled:
				return v.T("accountsQuotaRefreshPaused")
			}
			left := (state.NextRefreshAt+999)/1000 - v.clock.Get()
			if left <= 0 {
				return v.T("accountsQuotaRefreshDue")
			}
			if left >= 3600 {
				return fmt.Sprintf("%d:%02d:%02d", left/3600, left/60%60, left%60)
			}
			return fmt.Sprintf("%d:%02d", left/60, left%60)
		}).Style(s.SingleLine(true))
	})
}

func cardButtonStyle(size int) s.Attr {
	return s.Of(toolStyle, s.Radius(8), s.Padding(0), s.MinWidth(size), s.Size(size), s.When(kit.MotionEnabled, s.Pressed(s.Scale(.95))))
}

var cardButton, compactCardButton = cardButtonStyle(32), cardButtonStyle(26)

func (v *page) cardActions(e *entry, compact bool, result ui.Reader[operation], busy, switching func() bool) {
	style, icon := cardButton, 14
	if compact {
		style, icon = compactCardButton, 13
	}
	button := func(key string) ui.Element {
		label := v.T(key)
		return ui.ButtonBase().Group().Label(label).Tooltip(label).Style(style)
	}
	feedbackIcon := func(isSwitch bool, running func() bool, normal func()) {
		ui.Dynamic(func() {
			r := result.Get()
			switch {
			case running():
				spinningRefresh(icon)
			case r.message == "" || r.switching != isSwitch:
				normal()
			case r.color == good:
				kit.Icon("check", 16).Style(s.TextColor(good))
			case r.color == warn:
				kit.Icon("triangle-alert", 16).Style(s.TextColor(warn))
			default:
				kit.Icon("circle-alert", 16).Style(s.TextColor(bad))
			}
		})
	}
	opened := ui.NewSignal(false)
	ui.Row().Style(s.Gap(2), s.NoShrink(true), s.Opacity(.75), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), feedback,
		s.When(func() bool { return opened.Get() || busy() || switching() || v.browserFor(e.ID).isRunning() }, s.Opacity(1))).Children(func() {
		ui.Dynamic(func() {
			target := v.browserFor(e.ID)
			key := "browserChipOpenTooltip"
			if target.isRunning() {
				key = "browserChipCloseTooltip"
			}
			label := v.T(key, "target", target.name)
			button("browserActionOpen").Label(label).Tooltip(label).Disabled(func() bool { return v.Busy("browser-open") }).OnClick(func() { v.toggleBrowser(e, target) }).Children(func() {
				if target.isRunning() {
					actionIcon(kit.Icon("power", icon).Style(s.TextColor(warn)))
				} else {
					actionIcon(kit.Icon("globe", icon))
				}
			})
		})
		switchTip := "accountsSetAsActiveTooltip"
		if e.NeedsAICodeReauth {
			switchTip = "accountsAICodeRequired"
		} else if e.login != "" {
			switchTip = "accountsSyncToOtherHost"
		}
		button("accountsSwitchDialogTitle").Tooltip(func() string {
			if r := result.Get(); r.switching && r.message != "" {
				return r.message
			}
			return v.T(switchTip)
		}).Disabled(func() bool { return v.Busy("switch") }).OnClick(func() { v.switchAccount(e) }).Children(func() {
			feedbackIcon(true, switching, func() {
				if e.NeedsAICodeReauth {
					actionIcon(kit.Icon("key-round", icon).Style(s.TextColor(warn)))
				} else {
					actionIcon(kit.Icon("repeat", icon))
				}
			})
		})
		button("accountsRefreshThisTooltip").Tooltip(func() string {
			if busy() {
				return v.T("accountsRefreshingTooltip")
			}
			if r := result.Get(); !r.switching && r.message != "" {
				return r.message
			}
			if e.issue == "accountsBadgeSuspendedAccount" {
				return v.T("accountsAnomalySuspendedRefreshHint")
			}
			return v.T("accountsRefreshThisTooltip")
		}).Disabled(func() bool { return busy() || !e.Disabled && v.Busy("refresh") }).OnClick(func() { v.refreshDialog(e) }).Children(func() {
			feedbackIcon(false, busy, func() { actionIcon(kit.Icon("refresh-cw", icon)) })
		})
		trigger := button("accountsMoreActionsTooltip").Children(func() { actionIcon(kit.Icon("ellipsis-vertical", icon)) })
		v.cardMenu(trigger.MenuBase(opened), e)
	})
}

type browserStatus struct {
	name, browser, running string
	target                 model.BrowserLaunchTarget
	active                 bool
}

func (b browserStatus) isRunning() bool { return b.active || b.running != "" }

type browserCounts struct {
	managed, running int
	defaultBrowser   string
}

func (v *page) browserFor(id string) browserStatus {
	statuses := v.browsers.Get()
	if target, ok := statuses[id]; ok {
		return target
	}
	if fallback, ok := statuses[""]; ok {
		return fallback
	}
	return browserStatus{name: v.T("browserPendingTarget")}
}

// 仅取显示名称、底层浏览器名和已运行的托管环境 ID，启动目标仍由服务端按账号绑定解析。
func (v *page) loadBrowsers() {
	svc, private := v.Svc, v.Private
	var states map[string]browserStatus
	var counts browserCounts
	system, managed := v.T("browserSystemDefault"), v.T("browserTabManaged")
	v.Load("browser-status", func() error {
		env := service.DesktopAccountBrowsers(svc)
		counts.managed = len(env.ManagedProfiles)
		managedRunning := 0
		profiles := make(map[string]browserStatus)
		for _, b := range env.ManagedProfiles {
			info := browserStatus{name: b.Name, browser: b.BrowserName, target: model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: b.ID}, active: b.IsRunning}
			if private {
				info.name, info.browser = managed, ""
			}
			if b.IsRunning {
				managedRunning++
				info.running = b.ID
			}
			profiles[b.ID] = info
		}
		if env.RunningInstanceCount > 0 {
			counts.running = env.RunningInstanceCount
		} else {
			counts.running = managedRunning
		}
		resolve := func(t model.BrowserLaunchTarget) browserStatus {
			if !t.NeedsConfirmation && t.Mode == model.BrowserTargetManagedProfile {
				if info, ok := profiles[t.ProfileID]; ok {
					return info
				}
			}
			if !t.NeedsConfirmation && (t.Mode == model.BrowserTargetSystemProfile || t.Mode == model.BrowserTargetCustomBrowser) {
				for _, b := range env.Browsers {
					if b.ID != t.BrowserID {
						continue
					}
					label := system
					if !private {
						label = b.Name
						if t.ProfileDirectory != "" {
							label = b.Name + " · " + t.ProfileDirectory
						}
					}
					return browserStatus{name: label, browser: b.Name, target: t, active: b.IsRunning}
				}
			}
			return browserStatus{name: system, target: model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault}, active: env.DefaultTargetRunning}
		}
		defaultStatus := resolve(env.DefaultTarget)
		if env.DefaultTarget.Mode != model.BrowserTargetManagedProfile {
			counts.defaultBrowser = defaultStatus.name
		}
		states = map[string]browserStatus{"": defaultStatus}
		for id, t := range env.AccountBindings {
			states[id] = resolve(t)
		}
		return nil
	}, func(err error) {
		if err == nil {
			v.browsers.Set(states)
			v.profiles.Set(counts)
		}
	})
}

func (v *page) toggleBrowser(e *entry, target browserStatus) {
	if !target.isRunning() {
		v.openURL("", e.ID, nil)
		return
	}
	svc := v.Svc
	if target.running != "" {
		v.Do("browser-open", func() error { return svc.CloseManagedBrowserProfile(target.running) }, func() {
			v.Toast(v.T("browserToastClosed", "name", target.name))
			v.loadBrowsers()
		})
		return
	}
	body := v.T("browserChipCloseTooltip", "target", target.name) + "\n" + v.T("browserCloseAllIncludeDefaultHint", "target", target.name)
	v.Confirm(v.T("browserActionCloseBrowser"), body, func() {
		v.Do("browser-open", func() error { return svc.CloseBrowserTarget(target.target) }, func() {
			v.Toast(v.T("browserToastClosed", "name", target.name))
			v.loadBrowsers()
		})
	})
}
