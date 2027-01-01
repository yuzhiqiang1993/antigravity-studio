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
	// 卡片始终保留，展开或收起对照表时不移走键盘焦点。
	e.gridCols(10, 0, 580, 0, func() {
		for _, p := range presets {
			e.presetCard(p)
		}
	})
	ui.Dynamic(func() {
		picked := e.previewPreset.Get()
		for _, p := range presets {
			if p.id == picked && !p.active(e.saved.Get()) {
				e.presetConfirmBar(p)
				return
			}
		}
	})
}

func (e *editor) presetCard(p settingPreset) {
	active := ui.NewMemo(func() bool { return p.active(e.saved.Get()) })
	previewing := func() bool { return !active.Get() && e.previewPreset.Get() == p.id }
	name := e.T(p.nameKey)
	ui.ButtonBase().Label(name).Expanded(previewing).Disabled(func() bool { return e.locked() || active.Get() }).DimDisabled(false).OnClick(func() {
		if e.previewPreset.Peek() == p.id {
			e.previewPreset.Set("")
		} else {
			e.previewPreset.Set(p.id)
		}
	}).Style(
		s.Width(s.Fill), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start),
		s.Padding(11, 14), s.Gap(5), s.Radius(12), s.BorderWidth(1), s.Cursor(s.CursorPointer), cardShadow,
		s.Dynamic(func() s.Attr {
			c := kit.Colors()
			if previewing() {
				return s.Of(s.Background(c.Container), s.BorderColor(c.Primary), s.TextColor(c.OnContainer))
			}
			return s.Of(s.Background(cardBg()), s.BorderColor(c.Border), s.TextColor(s.Palette.Text), s.Hover(s.BorderColor(c.Primary.Alpha(.55))))
		}), tileMotion,
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Semibold), s.MaxLines(2)).TooltipTruncated()
			ui.Dynamic(func() {
				if active.Get() {
					kit.StatusBadge(e.T("settingsPresetActive"), s.Palette.Success)
				} else if previewing() {
					ui.Text(e.T("settingsPresetPreviewing")).Style(s.FontSize(11.5), s.FontWeight(s.Semibold))
				} else {
					ui.Text(e.T("settingsPresetPreview")).Style(caption, s.FontSize(11.5))
					kit.Icon("chevron-right", 12).Style(s.TextColor(variantText))
				}
			})
		})
		ui.Text(e.T(p.descKey)).Style(caption, s.Width(s.Fill), s.MaxLines(2), s.TextColor(func() s.Color {
			if previewing() {
				return kit.Colors().OnContainer
			}
			return variantText()
		})).TooltipTruncated()
	})
}

func (e *editor) presetConfirmBar(p settingPreset) {
	rows := e.presetDiff(p, e.saved.Get())
	panel := ui.Column().Style(softCard, s.Padding(12, 16), s.Gap(8), s.BorderColor(s.Palette.Accent.Alpha(.50)))
	panel.Children(func() {
		ui.Text(e.T("settingsPresetConfirmTitle", "name", e.T(p.nameKey))).Style(s.TextColor(kit.TitleColor), s.FontSize(13), s.FontWeight(s.Semibold))
		if len(rows) == 0 {
			ui.Text(e.T(p.diffKey)).Style(caption)
		} else {
			profileDiffRows(rows)
		}
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
			kit.DialogQuietButton(e.T("commonCancel"), "", func() { e.previewPreset.Set("") })
			kit.DialogPrimaryButton(e.T("settingsPresetApplyBtn"), "check", func() { e.applyPreset(p) }).Disabled(e.locked)
		})
	})
	ui.Watch(func() float32 { return e.size.Get().Width }, func(_, _ float32) {
		panel.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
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
