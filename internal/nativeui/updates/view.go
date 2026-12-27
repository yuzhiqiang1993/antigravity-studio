package updates

import (
	"cmp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 外层弹窗负责标题、关闭策略与遮罩。只有正文滚动，底部操作始终留在可视区。
func (v *screen) render() {
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1), s.Basis(s.Auto), s.FontSize(12)).Children(func() {
		ui.Show(v.loaded, func() {
			ui.DynamicOn(v.release.Get, v.content)
		}, func() {
			ui.Row().Style(s.Padding(24), s.Gap(8), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted)).Children(func() {
				spin(kit.Icon("loader-circle", 16))
				ui.Text(v.T("commonLoading"))
			})
		})
	})
}

func (v *screen) content(r model.UpdateCheckResult) {
	status := ui.NewMemo(func() string { return phase(r, v.download.Get()) })
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.Basis(s.Auto), s.MinHeight(0), s.Padding(4, 0, 8)).Children(func() {
		ui.Dynamic(v.checkNotice)
		if !r.HasUpdate {
			ui.Show(v.restricted, nil, v.checkSettings)
			return
		}
		v.policy(r)
		v.versionInfo(r)
		v.changelog(r.ReleaseNotes)
		ui.DynamicOn(status.Get, func(state string) { v.statusPanel(r, state) })
	})
	ui.Row().Style(s.NoShrink(true), s.Wrap(true), s.Gap(8), s.MarginX(-24), s.Padding(16, 24, 0, 24),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		if r.HasUpdate {
			ui.DynamicOn(status.Get, func(state string) { v.actions(r, state) })
		} else {
			ui.Show(v.restricted, func() {
				v.button("updateDialogRestrictedOpenReleases", outlined, "updates.releases", v.openReleases, nil).Style(s.MarginLeft(s.AutoMargin))
			}, v.checkActions)
		}
	})
}

func (v *screen) policy(r model.UpdateCheckResult) {
	title, key, minimum, tone := "updateDialogRecommendedTitle", "updateDialogRecommendedHint", r.MinRecommendedVersion, warning
	switch r.Enforcement {
	case model.UpdateEnforcementRequired:
		title, key, minimum, tone = "updateDialogRequiredTitle", "updateDialogRequiredHint", r.MinSupportedVersion, danger
	case model.UpdateEnforcementRecommended:
	default:
		return
	}
	first, second := r.PolicyNoticeEn, r.PolicyNotice
	if model.IsChineseLanguage(v.Lang) {
		first, second = second, first
	}
	ui.Row().Role(ui.RoleAlert).Label(v.T(title)).Style(noticeBox, tone, s.MarginBottom(12), s.Align(s.Start), s.Gap(10)).Children(func() {
		kit.Icon("triangle-alert", 15).Style(s.AlignSelf(s.Start), s.MarginTop(2))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(v.T(key, "minVersion", cmp.Or(minimum, r.LatestVersion))).Style(s.FontWeight(s.Semibold))
			if text := cmp.Or(strings.TrimSpace(first), strings.TrimSpace(second)); text != "" {
				ui.Text(v.Mask(text)).Style(s.Opacity(.9))
			}
		})
	})
}

func (v *screen) versionInfo(r model.UpdateCheckResult) {
	name := assetName(r)
	ui.Column().Role(ui.RoleGroup).Label(name).Tooltip(name).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
		s.Radius(12), s.Padding(14), s.Gap(10)).ContextMenu(v.versionMenu).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
			v.version("updateDialogCurrentVersion", cmp.Or(r.CurrentVersion, model.AppVersion), false)
			ui.Show(v.checking, func() {
				spin(kit.Icon("refresh-cw", 14).Label(v.T("settingsCheckingUpdate")).Style(s.TextColor(kit.TitleColor)))
			}, func() {
				ui.Text("→").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(kit.TitleColor), s.NoShrink(true))
			})
			v.version("updateDialogLatestVersion", r.LatestVersion, true)
		})
		ui.DynamicOn(func() bool { return ready(r, v.download.Get()) }, func(verified bool) {
			v.metadata(r, verified)
		})
	})
}

func (v *screen) version(key, value string, latest bool) {
	col := ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Align(s.Start))
	if latest {
		col.Style(s.Align(s.End), s.TextColor(kit.TitleColor))
	}
	col.Children(func() {
		label := ui.Text(v.T(key)).Style(s.FontSize(11), s.LineHeight(1.5))
		if latest {
			label.Style(s.FontWeight(s.Semibold), s.TextAlign(s.End))
		} else {
			label.Style(s.TextColor(variantText))
		}
		ui.Text("v"+value).Style(mono, s.FontSize(16), s.FontWeight(s.Bold), s.LineHeight(1.5), s.BreakAll(true))
	})
}

func (v *screen) metadata(r model.UpdateCheckResult, verified bool) {
	var parts []string
	day, _, _ := strings.Cut(strings.TrimSpace(r.PublishedAt), "T")
	if date, err := time.Parse(time.DateOnly, day); err == nil {
		parts = append(parts, date.Format(time.DateOnly))
	}
	if r.AssetSize > 0 {
		parts = append(parts, bytesText(r.AssetSize))
	}
	if verified {
		parts = append(parts, v.T("updateDialogSignatureVerified"))
	} else if canDownload(r) {
		parts = append(parts, v.T("updateDialogSignatureSupported"))
	}
	if len(parts) == 0 {
		return
	}
	ui.Row().Style(mono, s.FontSize(11), s.LineHeight(1.5),
		s.TextColor(tertiary), s.GapX(8), s.GapY(4), s.Wrap(true), s.PaddingTop(10),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
		for i, part := range parts {
			if i > 0 {
				ui.Text("·").AccessHidden(true)
			}
			ui.Text(part).Style(s.When(verified && i == len(parts)-1, s.FontWeight(s.Semibold), s.TextColor(successText)))
		}
	})
}

// 有新版时保留原生版的复查和发布页入口，避免挤占旧版弹窗的主操作区。
func (v *screen) versionMenu(m *ui.Menu) {
	m.Item(v.T("settingsCheckUpdateBtn")).Disabled(v.blocked() || v.download.Peek().Status == "downloading" || v.launched.Peek()).
		OnClick(func() { v.check(manualCheck) })
	m.Item(v.T("updateDialogRestrictedOpenReleases")).Disabled(v.releasesDisabled()).OnClick(v.openReleases)
	cfg := v.prefs.Peek()
	if cfg.loaded && v.release.Peek().Enforcement != model.UpdateEnforcementRequired {
		m.Separator()
		m.Item(v.T("settingsAutoCheckUpdate")).Checked(cfg.check).Disabled(v.blocked()).OnClick(func() { v.savePreference(true, !cfg.check) })
		m.Item(v.T("settingsAutoDownloadUpdate")).Checked(cfg.download).Disabled(!cfg.check || v.blocked()).OnClick(func() { v.savePreference(false, !cfg.download) })
	}
}

func (v *screen) restricted() bool {
	return strings.HasPrefix(v.checkError.Get(), "[rate_limited]")
}

func (v *screen) checkNotice() {
	message := v.checkError.Get()
	if message == "" {
		return
	}
	for _, tag := range []string{"[rate_limited]", "[server_error]", "[network_error]"} {
		if text, found := strings.CutPrefix(message, tag); found {
			message = strings.TrimSpace(text)
			break
		}
	}
	if !v.restricted() {
		ui.Text(v.problem("storeUpdateCheckFailedDetail", message)).Role(ui.RoleAlert).Style(noticeBox, danger, s.MarginBottom(12))
		return
	}
	ui.Column().Role(ui.RoleAlert).Style(s.Gap(6), s.MarginBottom(12)).Children(func() {
		ui.Text(v.T("updateCheckRestrictedTitle")).Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text(v.T("updateCheckRestrictedHint")).Style(s.TextColor(tertiary), s.LineHeight(1.375))
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(96), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(12)).Children(func() {
			ui.Text(v.safeMessage(message)).Style(mono, s.FontSize(11), s.TextColor(variantText), s.BreakAll(true))
		})
	})
}

func (v *screen) safeMessage(message string) string {
	if v.Private || sensitive.MatchString(message) {
		message = ""
	}
	message = errorURL.ReplaceAllString(message, "…")
	return cmp.Or(message, v.T("commonUnknownError"))
}

func (v *screen) problem(key, message string) string {
	return v.T(key, "error", v.safeMessage(message))
}

func (v *screen) checkSettings() {
	ui.Column().Style(s.Gap(12)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Text(model.AppName).Style(s.FontSize(17), s.FontWeight(s.Bold), s.LetterSpacing(-.4))
			ui.Text("v"+model.AppVersion).Style(mono, pill, s.FontWeight(s.Bold), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.82)))
			ui.Dynamic(v.versionBadge)
		})
		ui.Show(func() bool { return v.prefs.Get().loaded }, func() {
			v.preference("settingsAutoCheckUpdate", true)
			v.preference("settingsAutoDownloadUpdate", false)
		})
	})
}

func (v *screen) versionBadge() {
	if v.checking.Get() {
		return
	}
	if v.Busy(configKey) {
		kit.Muted(v.T("commonSaving"))
		return
	}
	cfg := v.prefs.Get()
	if cfg.ignored != "" {
		label := v.T("settingsIgnoredVersionBadge", "version", cfg.ignored)
		ui.ButtonBase().Label(label).Tooltip(v.T("commonReset")).Disabled(v.blocked).
			OnClick(func() { v.clearIgnored(cfg.ignored) }).Style(pill, feedback, s.Cursor(s.CursorPointer),
			s.Background(outline.Alpha(.15)), s.Hover(s.Opacity(.8))).Children(func() { ui.Text(label) })
		return
	}
	checked := time.UnixMilli(cfg.checkedAt)
	if age := time.Since(checked); v.checkError.Get() == "" && age >= 0 && age < 7*24*time.Hour {
		ui.Text(v.T("settingsLatestVersionBadge")).Style(pill).Tooltip(checked.Format(time.DateTime))
	}
}

func (v *screen) preference(key string, check bool) {
	value := func() bool {
		cfg := v.prefs.Get()
		if check {
			return cfg.check
		}
		return cfg.download
	}
	active := func() bool { return v.prefs.Get().check && value() }
	selected := ui.NewSignal(false)
	ui.Watch(value, func(next, _ bool) { selected.Set(next) })
	ui.Row().Style(s.Gap(14), s.Padding(12, 16), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Transparent),
		checkFeedback, s.Dynamic(func() s.Attr {
			c := kit.Colors()
			if active() {
				return s.Of(s.BorderColor(c.Primary.Alpha(.34)), s.Background(c.Surface.Mix(c.Container, .3)))
			}
			return s.Background(c.Surface.Mix(c.Variant, .42))
		})).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(12), s.Align(s.Start), s.TextColor(func() s.Color {
			if active() {
				return primaryColor()
			}
			return variantText()
		})).Children(func() {
			if check {
				kit.Icon("refresh-cw", 16).Style(s.AlignSelf(s.Start), s.MarginTop(2))
			} else {
				kit.Icon("download", 16).Style(s.AlignSelf(s.Start), s.MarginTop(2))
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.LineHeight(1.375)).Children(func() {
				ui.Text(v.T(key)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				ui.Text(v.T(key+"Desc")).Style(s.FontSize(12), s.TextColor(variantText))
			})
		})
		ui.SwitchBase(selected).Group().Label(v.T(key)).Style(switchStyle, s.Cursor(s.CursorPointer)).Disabled(func() bool {
			return !check && !v.prefs.Get().check || v.blocked()
		}).OnChange(func() {
			next := selected.Peek()
			selected.Set(!next) // 保存后的配置快照才改变开关，失败保留原值。
			v.savePreference(check, next)
		}).Children(func() {
			ui.Box().Style(thumbStyle, s.When(selected, s.X(19), s.Background(s.Hex("#fff"))))
		})
	})
}
