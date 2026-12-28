package settings

import (
	"cmp"
	"errors"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 仅把下拉框需要的名称和目标带到界面，不保留账号、代理凭据或目录快照。
type browserInfo struct {
	selected        model.BrowserLaunchTarget
	targets         map[string]model.BrowserLaunchTarget
	names           options
	managed, system int
	detail          map[string]string
	manual          bool
	urls            []string
}

func (e *editor) loadBrowsers() {
	var info browserInfo
	e.Load("settings.browsers", func() error {
		snapshot, err := e.BrowserChoices()
		if err != nil {
			return err
		}
		info = browserInfo{selected: snapshot.DefaultTarget, targets: make(map[string]model.BrowserLaunchTarget), detail: make(map[string]string), managed: len(snapshot.ManagedProfiles), system: len(snapshot.SystemProfiles)}
		if !e.Private {
			info.urls = snapshot.LaunchURLs
		}
		add := func(target model.BrowserLaunchTarget, name, detail string) {
			key := strconv.Itoa(len(info.names.ids))
			info.targets[key] = target
			info.names.add(key, name)
			info.detail[key] = detail
		}
		add(model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault}, e.T("browserSystemDefault"), "")
		for i, m := range snapshot.ManagedProfiles {
			if m.NeedsBrowser || !m.BrowserAvailable {
				continue
			}
			name := e.T("browserManagedBadge") + " #" + strconv.Itoa(i+1)
			if !e.Private {
				name = safeName(cmp.Or(m.Name, name)+" · "+m.BrowserName, name)
			}
			detail := e.T("browserManagedBadge")
			if m.IsRunning {
				detail = e.T("browserRunningBadge")
			}
			if m.DetectedEmail != "" && (!e.Private || model.IsValidAccountEmail(m.DetectedEmail)) {
				detail += " · " + e.Mask(safeName(m.DetectedEmail, "•••"))
			}
			add(model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: m.ID}, name, detail)
		}
		for i, p := range snapshot.SystemProfiles {
			name := e.T("browserTabSystem") + " #" + strconv.Itoa(i+1)
			detail := ""
			if !e.Private {
				name = safeName(p.BrowserName+" · "+cmp.Or(p.DisplayName, p.ProfileDirectory), name)
				detail = safeName(cmp.Or(p.DetectedEmail, p.ProfileDirectory), "•••")
			} else if model.IsValidAccountEmail(p.DetectedEmail) {
				detail = e.Mask(p.DetectedEmail)
			}
			add(model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemProfile, BrowserID: p.BrowserID, ProfileDirectory: p.ProfileDirectory}, name, detail)
		}
		for i, b := range snapshot.Browsers {
			if !b.Available {
				continue
			}
			target := model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemProfile, BrowserID: b.ID}
			name := safeName(b.Name, e.T("browserCustomBadge"))
			detail := e.T("browserTargetDefaultProfileHint")
			if b.IsCustom {
				detail = e.T("browserCustomBadge")
				target.Mode = model.BrowserTargetCustomBrowser
				if e.Private {
					name = e.T("browserCustomBadge") + " #" + strconv.Itoa(i+1)
				}
			}
			if info.selected.BrowserID == b.ID && b.SupportsProfiles && !e.Private && !info.selected.NeedsConfirmation && (info.selected.Mode == model.BrowserTargetCustomBrowser || info.selected.Mode == model.BrowserTargetSystemProfile) {
				info.manual = true
			}
			add(target, name, detail)
		}
		return nil
	}, func(err error) {
		if err != nil {
			e.Error(err)
			return
		}
		if !reflect.DeepEqual(e.browsers.Peek(), &info) {
			e.browsers.Set(&info)
		}
	})
}

func (e *editor) browserSettings() {
	e.panel("globe", "browserSettingsPanelTitle", "browserSettingsPanelSubtitle", 20, 12, func() {
		button("sparkles", e.T("browserAiAssistBtn"), outline, e.copySetup).Style(s.TextColor(kit.TitleColor), s.Background(s.Palette.Accent.Alpha(.10))).Tooltip(e.T("browserAiAssistTooltip"))
		button("sliders-horizontal", e.T("browserSettingsManageBtn"), outline, e.navigate("browsers")).Disabled(e.locked).Children(func() {
			ui.Dynamic(func() {
				if v := e.browsers.Get(); v != nil {
					ui.Text(e.T("browserSettingsManageSummary", "managed", strconv.Itoa(v.managed), "system", strconv.Itoa(v.system))).Style(caption, s.Font("monospace"), s.FontSize(10.5))
				}
			})
		})
	}, func() {
		settingRow("globe", e.T("browserSettingsDefaultLabel"), e.T("browserSettingsDefaultDesc"), func() {
			ui.DynamicOn(e.browsers.Get, e.browserSelect)
			button("external-link", e.T("browserSettingsTestOpen"), outline, e.testBrowser).Disabled(func() bool { return e.Busy("settings.browserOpen") || e.Busy("settings.browserSave") || e.locked() })
		})
		e.launchBar()
	})
}

var sensitiveLabel = regexp.MustCompile(`(?i)://[^/\s]*@|\b(?:authorization|bearer|cookie|password|secret|(?:api[_-]?)?key|(?:access[_-]?|refresh[_-]?)?token|code)[\s:=]+|[?&#](?:auth|signature|sig)=`)

func safeName(name, fallback string) string {
	if sensitiveLabel.MatchString(name) {
		return fallback
	}
	return name
}

func (e *editor) browserSelect(v *browserInfo) {
	label := e.T("browserSettingsDefaultLabel")
	name := e.T("browserPendingTarget")
	if v != nil {
		name = e.T("browserUnavailableBadge")
		for _, id := range v.names.ids {
			target := v.targets[id]
			if target == v.selected {
				name = v.names.labels[id]
				break
			}
			if v.manual && target.BrowserID == v.selected.BrowserID && target.ProfileDirectory == "" {
				name = v.names.labels[id] + " · " + safeName(v.selected.ProfileDirectory, "•••")
			}
		}
		if v.selected.NeedsConfirmation {
			name = e.T("backupBrowserConfirmLocal")
		}
	}
	open := ui.NewSignal(false)
	trigger := ui.ButtonBase().Label(label).Value(name).Tooltip(name).Style(fieldStyle, s.Width(240), s.Gap(6), s.FontSize(11.5), s.Hover(s.BorderColor(s.Palette.BorderStrong)), s.When(open, s.BorderColor(s.Palette.Accent))).
		Disabled(func() bool { return v == nil || e.locked() || e.Busy("settings.browserSave") }).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		kit.Icon("globe", 13).Style(s.TextColor(s.Palette.Accent))
		ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		kit.Icon("chevron-down", 13).Style(s.TextColor(variantText), s.When(open, s.Rotate(180)), feedback)
	})
	if v == nil {
		return
	}
	ui.PopoverBase(trigger, open, func(panel ui.Element) {
		menuStyle(panel, 510, 340)
		panel.Style(s.Gap(6), s.Padding(8))
		e.browserMenu(v, func(target model.BrowserLaunchTarget) {
			open.Set(false)
			if target == v.selected || e.locked() {
				return
			}
			svc, stale := e.Svc, errors.New(e.T("accountsRelayConfigStale"))
			e.Do("settings.browserSave", func() error {
				if svc.GetConfig().ExternalBrowser.EffectiveDefaultTarget() != v.selected {
					return stale
				}
				return svc.SetDefaultExternalBrowser(target)
			}, func() { e.loadBrowsers(); e.Toast(e.T("browserToastDefaultSaved")) })
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4, EdgeMargin: 8, SwallowOutside: true})
}

func (e *editor) browserMenu(v *browserInfo, choose func(model.BrowserLaunchTarget)) {
	query := ui.NewSignal("")
	matches := func() []string {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		return slices.DeleteFunc(slices.Clone(v.names.ids), func(id string) bool {
			return !strings.Contains(strings.ToLower(v.names.labels[id]+" "+v.detail[id]), q)
		})
	}
	ui.SearchField(query).OnSubmit(func() {
		if ids := matches(); len(ids) > 0 {
			choose(v.targets[ids[0]])
		}
	}).Placeholder(e.T("browserSearchPlaceholder")).Label(e.T("browserSearchPlaceholder")).Style(fieldStyle, s.Width(s.Fill)).Focus()
	ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MaxHeight(284), s.MinHeight(32)).Children(func() {
		if v.manual {
			ui.Show(func() bool { return strings.TrimSpace(query.Get()) == "" }, func() {
				edit := ui.NewSignal(false)
				ui.Show(edit, func() {
					input := ui.NewSignal(v.selected.ProfileDirectory)
					apply := func() { t := v.selected; t.ProfileDirectory = strings.TrimSpace(input.Peek()); choose(t) }
					ui.Text(e.T("browserManualProfilePlaceholder")).Style(caption, s.FontSize(11))
					ui.Row().Style(s.Gap(6), s.MarginTop(6)).Children(func() {
						ui.TextInput(input).OnSubmit(apply).Label(e.T("browserManualProfileToggle")).Style(fieldStyle, s.Grow(1), s.MinWidth(0)).Focus()
						button("", e.T("commonApply"), filled, apply)
					})
				}, func() {
					button("", e.T("browserManualProfileToggle"), inlineLink, func() { edit.Set(true) }).Style(s.Height(30), s.Justify(s.Start))
				})
				divider()
			})
		}
		ui.Dynamic(func() {
			ids := matches()
			if len(ids) == 0 {
				ui.Text(e.T("browserEmptySearch")).Style(caption, s.Padding(12))
				return
			}
			groups := make(map[string][]string)
			var order []string
			for _, id := range ids {
				target := v.targets[id]
				group := ""
				switch {
				case target.Mode == model.BrowserTargetManagedProfile:
					group = "browserTabManaged"
				case target.ProfileDirectory != "":
					group = "browserTabSystem"
				case target.BrowserID != "":
					group = "browserTabKernels"
				}
				if len(groups[group]) == 0 {
					order = append(order, group)
				}
				groups[group] = append(groups[group], id)
			}
			for i, group := range order {
				if i > 0 {
					divider()
				}
				if group != "" {
					ui.Text(e.T(group)+" ("+strconv.Itoa(len(groups[group]))+")").Style(caption, s.FontSize(11), s.FontWeight(s.Semibold), s.Padding(6, 8))
				}
				for _, id := range groups[group] {
					target := v.targets[id]
					ui.ButtonBase().Label(v.names.labels[id]).Checked(target == v.selected).Style(s.Gap(8), s.Padding(6, 10), s.MinHeight(30), s.Radius(8), s.FontSize(12), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.Text.Alpha(.06))), s.Checked(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.1))), feedback).OnClick(func() { choose(target) }).Children(func() {
						kit.Icon("check", 12).Style(s.When(target != v.selected, s.Opacity(0)))
						kit.Icon("globe", 14)
						ui.Text(v.names.labels[id]).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(v.names.labels[id])
						if detail := v.detail[id]; detail != "" {
							ui.Text(detail).Style(caption, s.FontSize(11), s.MaxWidth(s.Percent(44)), s.SingleLine(true)).Tooltip(detail)
						}
					})
				}
			}
		})
	})
}

func (e *editor) testBrowser() {
	svc := e.Svc
	var result model.ExternalURLOpenResult
	failed := errors.New(e.T("commonError"))
	e.Do("settings.browserOpen", func() error {
		var err error
		result, err = svc.LaunchBrowserProfileSession("", nil, "")
		if err != nil && !sensitiveLabel.MatchString(err.Error()) {
			return err
		}
		if err != nil || !result.Opened {
			return failed
		}
		return nil
	}, func() {
		switch {
		case result.UsedFallback:
			e.Toast(e.T("browserToastFallback", "reason", e.T("browserUnavailableBadge")))
		case result.ProxySkippedReason == "proxy_auth_unsupported":
			e.Toast(e.T("browserToastProxyAuthSkipped"))
		default:
			name := safeName(result.ResolvedLabel, e.T("browserDialogTitle"))
			if name == model.BrowserTargetSystemDefault {
				name = e.T("browserSystemDefault")
			} else if e.Private {
				name = e.T("browserDialogTitle")
			}
			e.Toast(e.T("browserToastOpened", "target", name))
		}
	})
}

func (e *editor) copySetup() {
	window, svc := ui.Current(), e.Svc
	prompt := e.T("browserAiFallbackPrompt")
	copyText := func() {
		kit.WriteClipboardThen(window, prompt, func(err error) {
			if err != nil {
				e.Toast(e.T("commonCopyFailed"))
			} else {
				e.Toast(e.T("browserAiAssistCopied"))
			}
		})
	}
	if e.Private {
		copyText()
		return
	}
	e.Load("settings.prompt", func() error {
		for _, item := range svc.GetLocalControlInfo().PromptTemplates {
			if item.ID == "browser" && item.Prompt != "" {
				prompt = item.Prompt
				break
			}
		}
		return nil
	}, func(error) { copyText() })
}

func shortURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || sensitiveLabel.MatchString(raw) {
		return "•••"
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	if u.Path == "/" {
		return host
	}
	path := []rune(u.Path)
	if len(path) > 18 {
		return host + string(path[:18]) + "…"
	}
	return host + u.Path
}

func (e *editor) launchBar() {
	open := ui.NewSignal(false)
	toggle := func() { open.Set(!open.Peek()) }
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.48)), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.28) })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.ButtonBase().Expanded(open).Label(e.T("browserLaunchUrlsLabel")).Style(s.Grow(1), s.Basis(200), s.Gap(8), s.Justify(s.Start), s.Wrap(true)).OnClick(toggle).Disabled(e.Private).Children(func() {
				kit.Icon("chevron-right", 13).Style(s.When(open, s.Rotate(90)), feedback)
				kit.Icon("globe", 13).Style(s.TextColor(kit.TitleColor))
				ui.Text(e.T("browserLaunchUrlsLabel")).Style(s.FontSize(12), s.FontWeight(s.Medium))
				ui.Dynamic(func() {
					if v := e.browsers.Get(); v != nil && !e.Private {
						for _, u := range v.urls {
							ui.Text(shortURL(u)).Style(s.MaxWidth(180), s.Font("monospace"), s.SingleLine(true), s.FontSize(10.5), s.Padding(2, 6), s.Background(s.Palette.Text.Alpha(.05)), s.Radius(6))
						}
					}
				})
			})
			if e.Private {
				kit.Muted(e.T("privacyModeOn"))
				return
			}
			ui.ButtonBase().Style(inlineLink).OnClick(toggle).Children(func() {
				ui.Text(func() string {
					if open.Get() {
						return e.T("browserLaunchUrlsCollapse")
					}
					return e.T("browserLaunchUrlsEdit")
				})
			})
		})
		if !e.Private {
			ui.Show(func() bool { return e.browsers.Get() != nil }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Hidden(func() bool { return !open.Get() }).Children(e.launchEditor)
			})
		}
	})
}

func (e *editor) launchEditor() {
	original := func() []string { return e.browsers.Get().urls }
	base := ui.NewSignalFunc(slices.Clone(e.browsers.Peek().urls), slices.Equal)
	draft := ui.NewSignalFunc(slices.Clone(base.Peek()), slices.Equal)
	input := ui.NewSignal("")
	ui.WatchFunc(original, func(items, _ []string) {
		if slices.Equal(draft.Peek(), base.Peek()) || slices.Equal(draft.Peek(), items) {
			base.Set(items)
			draft.Set(items)
		}
	}, slices.Equal)
	update := func(raw string, toggle bool) {
		items := slices.Clone(draft.Peek())
		if i := slices.Index(items, raw); i >= 0 {
			if toggle && len(items) > 1 {
				draft.Set(slices.Delete(items, i, i+1))
			}
			return
		}
		if len(items) >= model.MaxBrowserLaunchURLs {
			e.Toast(e.T("browserLaunchUrlsMaxHint"))
			return
		}
		draft.Set(append(items, raw))
		input.Set("")
	}
	ui.Text(e.T("browserLaunchUrlsDesc")).Style(caption, s.FontSize(11))
	kit.Toolbar(func() {
		kit.Muted(e.T("browserLaunchUrlsPresetsLabel"))
		for _, preset := range []struct{ key, raw string }{
			{"Google", model.DefaultBrowserLaunchURL}, {"Gmail", "https://mail.google.com/"}, {"IPPure", "https://ippure.com/IP-Outbound-Detect"}, {"GoogleAccount", "https://myaccount.google.com/"},
		} {
			active := func() bool { return slices.Contains(draft.Get(), preset.raw) }
			button("", e.T("browserLaunchUrlsPreset"+preset.key), outline, func() { update(preset.raw, true) }).Checked(active).Style(s.Height(24), s.Radius(12), s.FontSize(11), s.Dynamic(func() s.Attr {
				return s.Checked(s.Background(s.Palette.Accent.Alpha(.12)), s.BorderColor(s.Palette.Accent.Alpha(.55)), s.TextColor(kit.TitleColor()))
			}))
		}
	})
	ui.Dynamic(func() {
		for i, raw := range draft.Get() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Background(surface), s.Padding(6, 10), s.Radius(8)).Children(func() {
				ui.Text(strconv.Itoa(i + 1)).Style(caption)
				ui.Text(safeName(raw, "•••")).Style(s.Font("monospace"), s.FontSize(11.5), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				if i > 0 {
					kit.IconButton("arrow-up", e.T("browserLaunchUrlsLabel")+" "+strconv.Itoa(i+1)+" → "+strconv.Itoa(i), func() {
						items := slices.Clone(draft.Peek())
						items[i], items[i-1] = items[i-1], items[i]
						draft.Set(items)
					}).Style(s.Size(24))
				}
				kit.IconButton("x", e.T("commonDelete"), func() { update(raw, true) }).Disabled(func() bool { return len(draft.Get()) <= 1 }).Style(s.Size(24))
			})
		}
	})
	add := func() {
		raw := strings.TrimSpace(input.Peek())
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			e.Toast(e.T("browserLaunchUrlsInvalidUrl"))
			return
		}
		update(raw, false)
	}
	kit.Toolbar(func() {
		ui.TextInput(input).OnSubmit(add).Placeholder(e.T("browserLaunchUrlsAddPlaceholder")).Label(e.T("browserLaunchUrlsAddPlaceholder")).Style(fieldStyle, s.Grow(1), s.Basis(200))
		button("plus", e.T("browserLaunchUrlsAddBtn"), outline, add)
		button("rotate-ccw", e.T("browserLaunchUrlsResetDefault"), inlineLink, func() { draft.Set([]string{model.DefaultBrowserLaunchURL}) }).Hidden(func() bool { return slices.Equal(draft.Get(), []string{model.DefaultBrowserLaunchURL}) })
		button("", e.T("commonSave"), filled, func() {
			svc, old, next := e.Svc, base.Peek(), draft.Peek()
			stale := errors.New(e.T("accountsRelayConfigStale"))
			e.Do("settings.browserSave", func() error {
				if !slices.Equal(svc.GetConfig().ExternalBrowser.EffectiveLaunchURLs(), old) {
					return stale
				}
				return svc.SetBrowserLaunchURLs(next)
			}, func() { e.loadBrowsers(); e.Toast(e.T("browserToastLaunchUrlsSaved")) })
		}).Disabled(func() bool {
			return e.locked() || e.Busy("settings.browserSave") || slices.Equal(base.Get(), draft.Get())
		})
	})
}
