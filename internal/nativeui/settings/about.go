package settings

import (
	"cmp"
	"fmt"
	"path"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type aboutInfo struct {
	version, platform, repo, releases, issues string
	available, latest, ready, downloading     bool
	updateVersion                             string
	percent                                   string
}

func (e *editor) loadAbout() {
	svc := e.Svc
	var info aboutInfo
	e.Load("settings.about", func() error {
		app := svc.GetAppInfo()
		info.version = app.Version
		info.platform = strings.Join([]string{app.Platform + "/" + app.Architecture, app.GoVersion}, " · ")
		info.repo, info.releases, info.issues = app.RepoURL, app.ReleasesURL, app.IssuesURL
		info.readUpdate(svc.GetUpdateSnapshot())
		return nil
	}, func(err error) {
		if err != nil {
			e.Error(err)
			return
		}
		e.aboutInfo.Set(&info)
	})
}

func (a *aboutInfo) readUpdate(snapshot model.UpdateSnapshot) {
	r, state := snapshot.Release, snapshot.DownloadState
	if r == nil {
		return
	}
	a.available, a.latest, a.updateVersion = r.HasUpdate, !r.HasUpdate && r.LatestVersion != "", r.LatestVersion
	a.ready = state.Status == "completed" && r.AssetName != "" && path.Base(strings.ReplaceAll(state.FilePath, `\`, "/")) == r.AssetName
	a.downloading = state.Status == "downloading"
	if a.downloading && state.TotalBytes > 0 {
		a.percent = fmt.Sprintf(" %.0f%%", min(100, max(0, 100*float64(state.BytesDownloaded)/float64(state.TotalBytes))))
	}
}

const creatorURL = "https://github.com/" + model.UpdateGithubOwner

var (
	versionChip = s.Of(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)), s.Padding(2, 10), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.8) }), s.TextColor(variantText))
	inlineLink  = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Gap(4), s.TextColor(kit.TitleColor), s.Hover(s.TextColor(s.Palette.Accent)), s.Pressed(s.Opacity(.8)), feedback)
)

func (e *editor) about() {
	ui.Column().Style(frame, s.Padding(20, 24), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(340), s.Align(s.Center), s.Gap(16)).Children(func() {
				ui.ButtonBase().Label(e.T("settingsDeveloperHint")).Tooltip(e.T("settingsDeveloperHint")).Disabled(e.locked).OnClick(e.brandGesture()).Style(
					s.Size(56), s.Radius(16), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(func() s.Color { return kit.Colors().Low }),
					s.Hover(s.Scale(1.04)), s.Pressed(s.Scale(.95)), tileMotion).Children(func() { kit.Icon("studio", 36).Style(s.TextColor(s.Palette.Accent)) })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(e.brandText)
			})
			ui.Dynamic(func() {
				if info := e.aboutInfo.Get(); info != nil {
					ui.Row().Style(s.MarginLeft(s.AutoMargin), s.Align(s.Center), s.Wrap(true), s.Gap(10), s.MaxWidth(s.Fill)).Children(func() {
						e.star(cmp.Or(info.repo, model.UpdateRepositoryURL)).Style(s.Height(36), s.Radius(12), s.PaddingX(14), s.FontSize(13)).Children(func() { kit.Icon("arrow-up-right", 13) })
						e.updateAction(*info)
					})
				}
			})
		})
		ui.Show(func() bool { return e.preview().DeveloperMode }, func() {
			ui.Column().Style(s.Padding(14), s.Radius(12), s.Gap(4), s.BorderWidth(1), s.BorderColor(func() s.Color { return kit.Colors().Tertiary.Alpha(.30) }), s.Background(func() s.Color { return kit.Colors().Tertiary.Alpha(.08) })).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.TextColor(func() s.Color { return kit.Colors().Tertiary })).Children(func() {
					kit.Icon("shield-check", 14)
					ui.Text(e.T("settingsDeveloperActiveTitle")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0))
					kit.IconButton("gauge", e.T("settingsPerformanceTab"), func() { e.tab.Set(performanceTab) }).Style(s.Size(20)).Disabled(e.locked)
				})
				ui.Text(e.T("settingsDeveloperActiveHint")).Style(caption)
			})
		})
	})
	ui.DynamicOn(func() [3]string {
		if info := e.aboutInfo.Get(); info != nil {
			return [3]string{info.repo, info.releases, info.issues}
		}
		return [3]string{}
	}, func(links [3]string) {
		e.links(cmp.Or(links[0], model.UpdateRepositoryURL), cmp.Or(links[1], model.UpdateReleasesPageURL), cmp.Or(links[2], model.UpdateIssuesURL))
	})
}

func (e *editor) brandText() {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(model.AppName).Style(s.FontSize(17), s.FontWeight(s.Bold), s.LetterSpacing(-.4))
		ui.Dynamic(func() {
			if info := e.aboutInfo.Get(); info != nil {
				ui.Text("v" + info.version).Style(versionChip).Tooltip(info.platform)
				e.updateBadge(*info, e.saved.Get())
			} else {
				kit.Muted(e.T("commonLoading"))
			}
		})
		ui.Show(func() bool { return e.preview().DeveloperMode }, func() {
			ui.Row().Style(versionChip, s.Align(s.Center), s.Gap(4), s.TextColor(func() s.Color { return kit.Colors().Tertiary })).Children(func() { kit.Icon("terminal", 11); ui.Text(e.T("settingsDeveloperBadge")) })
		})
	})
	ui.Text(e.T("appSubtitle")).Style(caption, s.FontSize(13))
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8), s.MarginTop(2)).Children(func() {
		button("", "@"+model.UpdateGithubOwner, inlineLink, e.openLink(creatorURL)).Style(s.Font("monospace"))
		ui.Text("·").Style(caption)
		ui.Text(e.T("aboutStarSupportHint")).Style(caption)
	})
}

func (e *editor) brandGesture() func() {
	var last time.Time
	var count int
	return func() {
		now := ui.Current().Now()
		if now.Sub(last) >= 600*time.Millisecond {
			count = 0
		}
		last = now
		count++
		if count < 8 {
			return
		}
		count = 0
		c := e.saved.Peek()
		on := !c.DeveloperMode
		d := field(c, func(c *model.AppConfig) *bool { return &c.DeveloperMode }, on)
		d.done = func() {
			if on {
				e.Toast(e.T("settingsDeveloperEnabled"))
			} else {
				e.Toast(e.T("settingsDeveloperDisabled"))
			}
		}
		if on {
			e.Confirm(e.T("settingsDeveloperBadge"), e.T("settingsDeveloperActiveHint"), func() { e.submit(d) })
		} else {
			e.submit(d)
		}
	}
}

func (e *editor) updateBadge(info aboutInfo, c *model.AppConfig) {
	if info.available {
		status, color := e.T("settingsNewVersionBadge")+" v"+info.updateVersion, s.Palette.Accent
		switch {
		case info.ready:
			status, color = e.T("settingsUpdateReadyBadge")+" v"+info.updateVersion, s.Palette.Success
		case info.downloading:
			status = e.T("settingsUpdateDownloadingBadge") + cmp.Or(info.percent, "…")
		}
		button("", status, versionChip, e.navigate("updates")).Disabled(e.locked).Style(s.TextColor(color), s.Background(color.Alpha(.1)), s.BorderColor(color.Alpha(.25)), s.Hover(s.Opacity(.85)), feedback)
	} else if ignored := stringValue(c.IgnoredVersion); ignored != "" {
		button("", e.T("settingsIgnoredVersionBadge", "version", ignored), versionChip, func() {
			e.Do("settings.unignore", e.Svc.ClearIgnoredVersion, func() {
				e.Toast(e.T("settingsClearIgnoredVersionNotice"))
				e.reload()
				e.navigate("updates")()
			})
		}).Disabled(func() bool { return e.locked() || e.Busy("settings.unignore") }).Style(s.Hover(s.Opacity(.8)), feedback)
	} else if info.latest {
		ui.Text(e.T("settingsLatestVersionBadge")).Style(versionChip, s.FontWeight(s.Medium))
	}
}

func (e *editor) updateAction(info aboutInfo) {
	label, icon := "settingsCheckUpdateBtn", "refresh-cw"
	if info.available {
		label, icon = "updateBeaconReview", "download"
		if info.downloading {
			label = "settingsViewDownloadProgress"
		} else if info.ready {
			icon = "rotate-cw"
		}
	}
	// 验签、安装与在途会话检查仍由更新页统一负责。
	button(icon, e.T(label), filled, e.navigate("updates")).Disabled(e.locked).Style(s.Height(36), s.FontSize(13), s.PaddingX(16), s.Radius(12), tileMotion)
}

func (e *editor) openLink(target string) func() {
	return func() { svc := e.Svc; e.Do("settings.open", func() error { return svc.OpenExternalURL(target) }, nil) }
}

func (e *editor) star(repo string) ui.Element {
	return button("star", e.T("aboutStarAction"), outline, e.openLink(repo)).Tooltip(e.T("aboutStarSupportHint")).Style(s.TextColor(kit.TitleColor), s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.25)), s.Hover(s.Background(s.Palette.Accent.Alpha(.15))))
}

func (e *editor) links(repo, releases, issues string) {
	e.panel("git-branch", "aboutEcosystemTitle", "aboutEcosystemSubtitle", 16, 0, nil, func() {
		e.grid(14, 780, 0, func() {
			e.repository("studio", "settingsRepo", "aboutStudioRepoDesc", repo, func() {
				button("history", e.T("aboutReleasesTitle"), outline, e.openLink(releases)).Style(s.Height(28), s.PaddingX(10))
				button("message-square-warning", e.T("settingsFeedback"), outline, e.openLink(issues)).Style(s.Height(28), s.PaddingX(10))
			})
			e.repository("palette", "aboutThemesRepoTitle", "aboutThemesRepoDesc", model.ThemesRepositoryURL, func() {
				button("sparkles", e.T("aboutSubmitThemeBtn"), outline, e.openLink(model.ThemesRepositoryURL+"/blob/main/CONTRIBUTING.md")).Style(s.Height(28), s.PaddingX(10))
			})
		})
	})
	e.panel("book-open", "aboutQuickLinksTitle", "", 16, 0, func() {
		kit.IconButton("sparkles", e.T("sidebarGuideTrigger"), e.navigate("guide")).Style(s.Size(24)).Disabled(e.locked)
	}, func() {
		e.grid(12, 560, 1080, func() {
			e.quickLink("book-open", "settingsUserGuide", "settingsUserGuideDesc", e.openLink("https://"+model.UpdateGithubOwner+".github.io/"+model.UpdateGithubRepo+"/"))
			e.quickLink("history", "aboutReleasesTitle", "aboutReleasesDesc", e.openLink(releases))
			e.quickLink("message-square-warning", "settingsFeedback", "settingsFeedbackDesc", e.openLink(issues))
			e.quickLink("folder-cog", "settingsConfigDir", "settingsOpenConfigDir", func() { e.openDirectory(false) }).Disabled(func() bool { return e.Busy("settings.directory") })
		})
	})
	kit.Toolbar(func() {
		button("", "© 2026 @"+model.UpdateGithubOwner, inlineLink, e.openLink(creatorURL)).Style(s.TextColor(s.Palette.Text))
		ui.Text("·").Style(caption)
		ui.Text(e.T("aboutBuiltWith")).Style(caption)
		button("scale", e.T("aboutLicenseLabel"), inlineLink, e.openLink(strings.TrimRight(repo, "/")+"/blob/main/LICENSE")).Style(s.TextColor(variantText), s.MarginLeft(s.AutoMargin))
	})
}

func (e *editor) repository(icon, title, desc, repo string, actions func()) {
	ui.Column().Style(s.Padding(16), s.Gap(10), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return kit.Colors().Low }), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.42))), tileMotion).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(12)).Children(func() {
			iconBox(icon, 40, 22)
			ui.Column().Style(s.Basis(140), s.Grow(1), s.MinWidth(0), s.Gap(2), s.Align(s.Start)).Children(func() {
				ui.Text(e.T(title)).Style(s.FontSize(14), s.SingleLine(true), s.FontWeight(s.Semibold))
				slug := strings.TrimPrefix(repo, "https://github.com/")
				button("", slug, inlineLink, e.openLink(repo)).Style(s.Font("monospace")).Tooltip(repo).Children(func() { kit.Icon("arrow-up-right", 12) })
			})
			e.star(repo)
		})
		ui.Text(e.T(desc)).Style(caption, s.LineHeight(1.625), s.Grow(1))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.MarginTop(10)).Children(func() {
			actions()
			button("code-xml", e.T("aboutViewRepoBtn"), outline, e.openLink(repo)).Style(s.Height(28), s.PaddingX(10))
		})
	})
}

func (e *editor) quickLink(icon, title, desc string, open func()) ui.Element {
	return ui.ButtonBase().Label(e.T(title)).Group().OnClick(open).Tooltip(e.T(desc)).Style(s.Width(s.Fill), s.Gap(12), s.Padding(12, 14), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Background(func() s.Color { c := kit.Colors(); return c.Surface.Mix(c.Variant, .38) }), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.42))), s.Pressed(s.Scale(.995)), tileMotion).Children(func() {
		ui.Box().Style(s.Size(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(surface), s.GroupHover(s.Background(s.Palette.Accent.Alpha(.14))), tileMotion).Children(func() { kit.Icon(icon, 16).Style(s.TextColor(s.Palette.Accent)) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(e.T(title)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
			ui.Text(e.T(desc)).Style(caption, s.SingleLine(true))
		})
		kit.Icon("arrow-up-right", 14).Style(s.TextColor(variantText), s.Opacity(.55), s.GroupHover(s.Translate(2, -2), s.Opacity(1)), feedback)
	})
}
