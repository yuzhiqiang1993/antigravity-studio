package settings

import (
	"cmp"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (e *editor) overview() {
	e.presetStrip()
	e.atlasMatrix()
	e.overviewAboutBanner()
}

func (e *editor) presetStrip() {
	e.sectionHeader(e.T("settingsPresetsTitle"), e.T("settingsPresetsHint"), e.profileButton)
	ui.Dynamic(func() {
		c := e.preview()
		if c == nil {
			return
		}
		picked := e.previewPreset.Get()
		// 固定 3 张快捷场景卡：常规与最小桌面宽度下保持单行 3 列，避免退化成 2+1 浪费垂直空间。
		e.gridCols(10, 0, 580, 0, func() {
			for _, p := range presets {
				e.presetCard(p, p.active(c), picked == p.id)
			}
		})
		for _, p := range presets {
			if p.id == picked && !p.active(c) {
				e.presetConfirmBar(p)
				break
			}
		}
	})
}

func (e *editor) presetCard(p settingPreset, active, previewing bool) {
	tag := e.T("settingsPresetPreview")
	if active {
		tag = e.T("settingsPresetActive")
	} else if previewing {
		tag = e.T("settingsPresetPreviewing")
	}
	name := e.T(p.nameKey)
	ui.ButtonBase().Label(name).Disabled(e.locked).OnClick(func() {
		if active {
			e.previewPreset.Set("")
			return
		}
		if e.previewPreset.Peek() == p.id {
			e.previewPreset.Set("")
		} else {
			e.previewPreset.Set(p.id)
		}
	}).Style(
		s.Width(s.Fill), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start),
		s.Padding(11, 14), s.Gap(4), s.Radius(14), s.BorderWidth(1), s.Cursor(s.CursorPointer), cardShadow,
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			if active {
				return s.Of(s.Background(c.Container), s.BorderColor(c.Primary), s.TextColor(c.OnContainer))
			}
			if previewing {
				return s.Of(s.Background(cardBg()), s.BorderColor(c.Primary.Alpha(.7)), s.TextColor(s.Palette.Text))
			}
			return s.Of(s.Background(cardBg()), s.BorderColor(c.Border), s.TextColor(s.Palette.Text), s.Hover(s.BorderColor(c.Primary.Alpha(.55))))
		}), tileMotion,
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true)).TooltipTruncated()
			ui.Text(tag).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.Opacity(.82), s.NoShrink(true))
		})
		ui.Text(e.T(p.descKey)).Style(caption, s.Width(s.Fill), s.FontSize(12), s.MaxLines(2)).TooltipTruncated()
	})
}

func (e *editor) presetConfirmBar(p settingPreset) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Radius(12), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Wrap(true), s.Gap(10), s.Dynamic(func() s.Attr {
			c := kit.Colors()
			return s.Of(s.Background(c.Container), s.BorderWidth(1), s.BorderColor(c.Primary.Alpha(.35)), s.TextColor(c.OnContainer))
		})).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(2)).Children(func() {
			ui.Text(e.T("settingsPresetConfirmTitle", "name", e.T(p.nameKey))).Style(s.FontSize(12.5), s.FontWeight(s.Semibold))
			ui.Text(e.T(p.diffKey)).Style(s.FontSize(12), s.Opacity(.88))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			button("", e.T("commonCancel"), outline, func() { e.previewPreset.Set("") }).Style(s.Height(28), s.Padding(0, 10))
			button("check", e.T("settingsPresetApplyBtn"), filled, func() { e.applyPreset(p) }).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 12))
		})
	})
}

func (e *editor) atlasMatrix() {
	ui.Dynamic(func() {
		items := e.entries()
		modCount := 0
		byDomain := make(map[string][]settingEntry)
		for _, item := range items {
			if item.modified {
				modCount++
			}
			if item.overview {
				byDomain[item.domain] = append(byDomain[item.domain], item)
			}
		}
		e.sectionHeader(e.T("settingsAtlasTitle"), e.T("settingsAtlasHint", "count", strconv.Itoa(modCount)), nil)
		domains := []struct {
			id, labelKey, icon string
			tab                int
		}{
			{"workspace", "settingsGeneral", "monitor", generalTab},
			{"ai", "settingsAiPolicyTab", "bot", routingTab},
			{"network", "settingsNetwork", "router", networkTab},
			{"data", "settingsData", "hard-drive", dataTab},
		}
		// 4 大纯净配置域：宽屏固定 2×2 完美对称，一眼总览全部已生效配置。
		e.grid(12, 660, 0, func() {
			for _, d := range domains {
				e.atlasCard(d.labelKey, d.icon, d.tab, byDomain[d.id])
			}
		})
	})
}

func (e *editor) atlasCard(titleKey, icon string, tab int, rows []settingEntry) {
	ui.Column().Style(softCard, s.Padding(14, 16, 12, 16), s.Gap(8), hoverSoft).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.PaddingBottom(10),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(9)).Children(func() {
				iconBox(icon, 28, 15)
				ui.Text(e.T(titleKey)).Style(s.FontSize(14), s.FontWeight(s.Bold), s.LetterSpacing(-.25), s.TextColor(kit.TitleColor))
			})
			ui.ButtonBase().Label(e.T("settingsAtlasConfigure")+" "+e.T(titleKey)).OnClick(func() { e.selectTab(tab) }).Style(
				s.Align(s.Center), s.Gap(3), s.Padding(4, 9), s.Radius(7), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(variantText),
				s.Dynamic(func() s.Attr { return s.Hover(s.Background(softTint()), s.TextColor(kit.TitleColor())) }), feedback).Children(func() {
				ui.Text(e.T("settingsAtlasConfigure"))
				kit.Icon("chevron-right", 12)
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			for _, item := range rows {
				e.atlasRow(item)
			}
		})
	})
}

func (e *editor) atlasRow(item settingEntry) {
	ui.ButtonBase().Label(item.title).Disabled(e.locked).OnClick(func() { e.locateItem(item) }).Style(
		s.Width(s.Fill), s.MinHeight(30), s.Padding(5, 8), s.Radius(7), s.Gap(10), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer), hoverSurf, feedback,
	).Children(func() {
		ui.Text(item.title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(variantText), s.SingleLine(true)).Tooltip(item.title)
		valStyle := s.Of(s.FontSize(12.5), s.FontWeight(s.Medium), s.SingleLine(true), s.MaxWidth(s.Percent(56)))
		if item.accentOK {
			valStyle = s.Of(valStyle, s.TextColor(s.Palette.Success))
		} else if item.modified {
			valStyle = s.Of(valStyle, s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold))
		}
		ui.Text(item.current).Style(valStyle).Tooltip(item.current)
	})
}

func (e *editor) overviewAboutBanner() {
	ui.Dynamic(func() {
		repo := model.UpdateRepositoryURL
		ver := ""
		if info := e.aboutInfo.Get(); info != nil {
			repo = cmp.Or(info.repo, repo)
			if info.version != "" {
				ver = "v" + info.version
			}
		}
		devOn := e.preview() != nil && e.preview().DeveloperMode
		heroCard(.86, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(14)).Children(func() {
				ui.Box().Style(s.Size(40), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(11),
					s.Background(heroWhite.Alpha(.94)), cardShadow).Children(func() {
					kit.Icon("studio", 24).Style(s.TextColor(primary))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text(model.AppName).Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(heroWhite))
						if ver != "" {
							ui.Text(ver).Style(heroChip)
						}
						if devOn {
							ui.Row().Style(heroChip, s.Align(s.Center), s.Gap(4)).Children(func() {
								kit.Icon("terminal", 11)
								ui.Text(e.T("settingsDeveloperBadge"))
							})
						}
						button("", "@"+model.UpdateGithubOwner, heroLink, e.openLink(creatorURL)).Style(s.Font("monospace"))
					})
					ui.Text(e.T("aboutStarSupportHint")).Style(s.FontSize(12), s.TextColor(heroWhite.Alpha(.82)))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					button("star", e.T("aboutStarAction"), heroPrimaryBtn, e.openLink(repo)).Style(s.Height(32), s.Radius(9), s.Padding(0, 14), s.FontSize(12.5))
					button("", e.T("settingsAboutTab"), heroGhostBtn, func() { e.selectTab(aboutTab) }).Style(s.Height(32), s.Radius(9), s.Padding(0, 12), s.FontSize(12))
				})
			})
		}).Style(s.Padding(14, 18))
	})
}
