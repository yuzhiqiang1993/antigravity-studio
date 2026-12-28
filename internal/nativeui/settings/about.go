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
	if svc == nil {
		return
	}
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

var inlineLink = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.Gap(4), s.TextColor(kit.TitleColor), s.Hover(s.TextColor(s.Palette.Accent)), s.Pressed(s.Opacity(.8)), feedback)

func (e *editor) about() {
	e.aboutHeroCard()
	ui.Show(func() bool { return e.preview().DeveloperMode }, e.developerActiveSection)
	ui.DynamicOn(func() [3]string {
		if info := e.aboutInfo.Get(); info != nil {
			return [3]string{info.repo, info.releases, info.issues}
		}
		return [3]string{}
	}, func(links [3]string) {
		e.ecosystemSection(cmp.Or(links[0], model.UpdateRepositoryURL), cmp.Or(links[1], model.UpdateReleasesPageURL), cmp.Or(links[2], model.UpdateIssuesURL))
	})
	ui.Show(func() bool { return e.preview().DeveloperMode }, e.performanceInline)
	ui.DynamicOn(func() [3]string {
		if info := e.aboutInfo.Get(); info != nil {
			return [3]string{info.repo, info.releases, info.issues}
		}
		return [3]string{}
	}, func(links [3]string) {
		e.quickLinksFooter(cmp.Or(links[0], model.UpdateRepositoryURL), cmp.Or(links[1], model.UpdateReleasesPageURL), cmp.Or(links[2], model.UpdateIssuesURL))
	})
}

// 品牌与维护者英雄卡：采用用量页同款深主题渐变重质感卡片，突出开源仓库、维护者与求 Star 入口。
func (e *editor) aboutHeroCard() {
	heroCard(.88, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(360), s.Align(s.Center), s.Gap(16)).Children(func() {
				ui.ButtonBase().Label(model.AppName).Disabled(e.locked).OnClick(e.brandGesture()).Style(
					s.Size(60), s.Radius(16), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(heroWhite.Alpha(.5)),
					s.Background(heroWhite.Alpha(.95)), cardShadow,
					s.Hover(s.Scale(1.04)), s.Pressed(s.Scale(.95)), tileMotion).Children(func() {
					kit.Icon("studio", 38).Style(s.TextColor(primary))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(e.brandText)
			})
			ui.Dynamic(func() {
				repo := model.UpdateRepositoryURL
				var info aboutInfo
				if cur := e.aboutInfo.Get(); cur != nil {
					info = *cur
					repo = cmp.Or(cur.repo, repo)
				}
				ui.Row().Style(s.MarginLeft(s.AutoMargin), s.Align(s.Center), s.Wrap(true), s.Gap(10), s.MaxWidth(s.Fill)).Children(func() {
					button("star", e.T("aboutStarAction"), heroPrimaryBtn, e.openLink(repo)).Tooltip(e.T("aboutStarSupportHint")).
						Style(s.Height(38), s.Radius(11), s.PaddingX(18)).Children(func() { kit.Icon("arrow-up-right", 14) })
					e.updateAction(info)
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(11, 14), s.Radius(12), s.Align(s.Center), s.Wrap(true), s.Gap(10),
			s.Background(heroInk.Alpha(.22)), s.BorderWidth(1), s.BorderColor(heroWhite.Alpha(.16))).Children(func() {
			kit.Icon("star", 15).Style(s.TextColor(s.Hex("#fbbf24")))
			ui.Text(e.T("aboutStarCtaBanner")).Style(s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(heroWhite.Alpha(.92)), s.Grow(1), s.MinWidth(200))
			button("circle-user-round", "@"+model.UpdateGithubOwner, heroGhostBtn, e.openLink(creatorURL)).
				Style(s.Height(28), s.Radius(8), s.Padding(0, 11), s.FontSize(12), s.Font("monospace")).Children(func() { kit.Icon("arrow-up-right", 12) })
		})
	}).Style(s.Padding(22, 24), s.Gap(16))
}

func (e *editor) brandText() {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(model.AppName).Style(s.FontSize(20), s.FontWeight(s.Bold), s.LetterSpacing(-.45), s.TextColor(heroWhite))
		ui.Dynamic(func() {
			if info := e.aboutInfo.Get(); info != nil {
				ui.Text("v" + info.version).Style(heroChip).Tooltip(info.platform)
				e.updateBadge(*info, e.saved.Get())
			} else {
				ui.Text(e.T("commonLoading")).Style(s.FontSize(11.5), s.TextColor(heroWhite.Alpha(.72)))
			}
		})
		ui.Show(func() bool { return e.preview().DeveloperMode }, func() {
			ui.Row().Style(heroChip, s.Align(s.Center), s.Gap(4)).Children(func() { kit.Icon("terminal", 11); ui.Text(e.T("settingsDeveloperBadge")) })
		})
	})
	ui.Text(e.T("appSubtitle")).Style(s.FontSize(13), s.LineHeight(1.4), s.TextColor(heroWhite.Alpha(.84)))
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.MarginTop(2)).Children(func() {
		ui.Text(e.T("aboutMaintainerLabel")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(heroWhite.Alpha(.78)))
		button("", "@"+model.UpdateGithubOwner, heroLink, e.openLink(creatorURL)).Style(s.Font("monospace"))
		ui.Text("·").Style(s.FontSize(12), s.TextColor(heroWhite.Alpha(.55)))
		ui.DynamicOn(func() string {
			if info := e.aboutInfo.Get(); info != nil && info.repo != "" {
				return info.repo
			}
			return model.UpdateRepositoryURL
		}, func(repo string) {
			slug := strings.TrimPrefix(repo, "https://github.com/")
			button("", slug, heroLink, e.openLink(repo)).Style(s.Font("monospace")).Tooltip(repo).Children(func() { kit.Icon("arrow-up-right", 12) })
		})
	})
}

func (e *editor) ecosystemSection(repo, releases, issues string) {
	e.sectionHeader(e.T("aboutEcosystemTitle"), e.T("aboutEcosystemSubtitle"), nil)
	e.grid(14, 760, 0, func() {
		e.repository("studio", "settingsRepo", "aboutStudioRepoDesc", repo, func() {
			button("history", e.T("aboutReleasesTitle"), outline, e.openLink(releases)).Style(s.Height(28), s.PaddingX(10))
			button("message-square-warning", e.T("settingsFeedback"), outline, e.openLink(issues)).Style(s.Height(28), s.PaddingX(10))
		})
		e.repository("palette", "aboutThemesRepoTitle", "aboutThemesRepoDesc", model.ThemesRepositoryURL, func() {
			button("sparkles", e.T("aboutSubmitThemeBtn"), outline, e.openLink(model.ThemesRepositoryURL+"/blob/main/CONTRIBUTING.md")).Style(s.Height(28), s.PaddingX(10))
		})
	})
}

func (e *editor) developerActiveSection() {
	e.BindSpotlight(ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Radius(12), s.Gap(12), s.Align(s.Center), s.Wrap(true), s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			t := kit.Colors().Tertiary
			return s.Of(s.BorderColor(t.Alpha(.30)), s.Background(t.Alpha(.08)))
		})).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.TextColor(func() s.Color { return kit.Colors().Tertiary })).Children(func() {
				kit.Icon("shield-check", 14)
				ui.Text(e.T("settingsDeveloperActiveTitle")).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			})
			ui.Text(e.T("settingsDeveloperActiveHint")).Style(caption)
		})
		button("x", e.T("settingsSessionAutoRefreshOff"), outline, func() {
			c := e.saved.Peek()
			d := field(c, func(x *model.AppConfig) *bool { return &x.DeveloperMode }, false)
			d.done = func() { e.Toast(e.T("settingsDeveloperDisabled")) }
			e.submit(d)
		}).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 10), s.NoShrink(true))
	}), "devMode", 12, true)
}

func (e *editor) quickLinksFooter(repo, releases, issues string) {
	e.sectionHeader(e.T("aboutQuickLinksTitle"), "", nil)
	e.grid(10, 580, 1020, func() {
		e.quickLink("book-open", "settingsUserGuide", "settingsUserGuideDesc", e.openLink("https://"+model.UpdateGithubOwner+".github.io/"+model.UpdateGithubRepo+"/"))
		e.quickLink("history", "aboutReleasesTitle", "aboutReleasesDesc", e.openLink(releases))
		e.quickLink("message-square-warning", "settingsFeedback", "settingsFeedbackDesc", e.openLink(issues))
		e.quickLink("folder-cog", "settingsConfigDir", "settingsOpenConfigDir", func() { e.openDirectory(false) }).Disabled(func() bool { return e.Busy("settings.directory") })
	})
	kit.Toolbar(func() {
		button("", "© 2026 @"+model.UpdateGithubOwner, inlineLink, e.openLink(creatorURL)).Style(s.TextColor(s.Palette.Text))
		ui.Text("·").Style(caption)
		ui.Text(e.T("aboutBuiltWith")).Style(caption)
		button("scale", e.T("aboutLicenseLabel"), inlineLink, e.openLink(strings.TrimRight(repo, "/")+"/blob/main/LICENSE")).Style(s.TextColor(variantText), s.MarginLeft(s.AutoMargin))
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
		status := e.T("settingsNewVersionBadge") + " v" + info.updateVersion
		switch {
		case info.ready:
			status = e.T("settingsUpdateReadyBadge") + " v" + info.updateVersion
		case info.downloading:
			status = e.T("settingsUpdateDownloadingBadge") + cmp.Or(info.percent, "…")
		}
		button("", status, heroChip, e.navigate("updates")).Disabled(e.locked).Style(s.Background(heroWhite.Alpha(.22)), s.Hover(s.Background(heroWhite.Alpha(.30)), s.TextColor(heroWhite)), feedback)
	} else if ignored := stringValue(c.IgnoredVersion); ignored != "" {
		button("", e.T("settingsIgnoredVersionBadge", "version", ignored), heroChip, func() {
			e.Do("settings.unignore", e.Svc.ClearIgnoredVersion, func() {
				e.Toast(e.T("settingsClearIgnoredVersionNotice"))
				e.reload()
				e.navigate("updates")()
			})
		}).Disabled(func() bool { return e.locked() || e.Busy("settings.unignore") }).Style(s.Hover(s.Background(heroWhite.Alpha(.24)), s.TextColor(heroWhite)), feedback)
	} else if info.latest {
		ui.Text(e.T("settingsLatestVersionBadge")).Style(heroChip, s.FontWeight(s.Medium))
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
	button(icon, e.T(label), heroGhostBtn, e.navigate("updates")).Disabled(e.locked).Style(s.Height(38), s.FontSize(13), s.PaddingX(14), s.Radius(11))
}

func (e *editor) openLink(target string) func() {
	return func() {
		svc := e.Svc
		if svc == nil {
			return
		}
		e.Do("settings.open", func() error { return svc.OpenExternalURL(target) }, nil)
	}
}

func (e *editor) star(repo string) ui.Element {
	return button("star", e.T("aboutStarAction"), softAccent, e.openLink(repo)).Tooltip(e.T("aboutStarSupportHint"))
}

func (e *editor) repository(icon, title, desc, repo string, actions func()) {
	ui.Column().Style(softCard, s.Padding(18, 20), s.Gap(12), hoverSoft).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Grow(1), s.MinWidth(0)).Children(func() {
				iconBox(icon, 40, 20)
				ui.Text(e.T(title)).Style(s.FontSize(15), s.SingleLine(true), s.FontWeight(s.Bold), s.TextColor(kit.TitleColor))
			})
			e.star(repo).Style(s.Height(30), s.Padding(0, 12), s.NoShrink(true))
		})
		slug := strings.TrimPrefix(repo, "https://github.com/")
		button("", slug, inlineLink, e.openLink(repo)).Style(s.Font("monospace"), s.AlignSelf(s.Start)).Tooltip(repo).Children(func() { kit.Icon("arrow-up-right", 12) })
		ui.Text(e.T(desc)).Style(caption, s.LineHeight(1.6), s.Grow(1))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.PaddingTop(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.5))).Children(func() {
			actions()
			button("code-xml", e.T("aboutViewRepoBtn"), outline, e.openLink(repo)).Style(s.Height(28), s.PaddingX(10))
		})
	})
}

func (e *editor) quickLink(icon, title, desc string, open func()) ui.Element {
	return ui.ButtonBase().Label(e.T(title)).Group().OnClick(open).Tooltip(e.T(desc)).Style(
		softCard, s.Radius(14), s.Gap(12), s.Padding(14, 16), hoverSoft, s.Pressed(s.Scale(.995)),
	).Children(func() {
		ui.Box().Style(s.Size(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(10),
			s.Background(func() s.Color { return primary().Alpha(.10) }), s.GroupHover(s.Background(s.Palette.Accent.Alpha(.18))), tileMotion).Children(func() {
			kit.Icon(icon, 16).Style(s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(e.T(title)).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true))
			ui.Text(e.T(desc)).Style(caption, s.SingleLine(true))
		})
		kit.Icon("arrow-up-right", 14).Style(s.TextColor(variantText), s.Opacity(.6), s.GroupHover(s.Translate(2, -2), s.Opacity(1)), feedback)
	})
}
