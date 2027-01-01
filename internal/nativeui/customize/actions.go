package customize

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (g *gallery) tools(m *ui.Menu) {
	m.Item(g.T("hostThemeImportArchive")).OnClick(func() { g.pick(false) })
	m.Item(g.T("hostThemeImportFolder")).OnClick(func() { g.pick(true) })
	path := g.local.Peek().AppPluginsDir
	if !g.Private {
		m.Item(g.T("hostThemeOpenPluginsDir")).Disabled(path == "").OnClick(func() { g.reveal(path) })
	}
	m.Separator()
	cloud := g.cloud.Peek()
	m.Item(g.T("hostThemeCommunityRepoLink")).OnClick(func() { g.link(cmp.Or(cloud.Repository, model.ThemesRepositoryURL)) })
	m.Item(g.T("hostThemeCommunitySubmitBtn")).OnClick(func() { g.link(cmp.Or(cloud.SubmitURL, model.ThemesRepositoryURL+"/blob/main/CONTRIBUTING.md")) })
	m.Item(g.T("hostThemeGuideDesc")).Disabled(true)
	if g.tab.Peek() == discover {
		m.Separator()
		m.Item(g.T("hostThemeSortName")).Checked(g.sort.Peek() == "hostThemeSortName").OnClick(func() { g.sort.Set("hostThemeSortName"); g.page.Set(1) })
	}
}

func (g *gallery) cardMenu(c card, m *ui.Menu) {
	if c.installedID() != "" {
		if c.HasLight && c.HasDark {
			m.Submenu(g.T("hostThemeApplyBtn"), func(options *ui.Menu) {
				options.Item(g.T("hostThemeApplyLightOption")).OnClick(func() { g.activate(c, "light") })
				options.Item(g.T("hostThemeApplyDarkOption")).OnClick(func() { g.activate(c, "dark") })
			})
		} else {
			m.Item(g.T("hostThemeApplyBtn")).OnClick(func() { g.activate(c, "") })
		}
	}
	if c.Source != plugin || c.remote != nil {
		m.Item(g.installText(c)).OnClick(func() { g.install(c) })
	}
	if c.Source != community || c.installedID() != "" {
		source, id := c.Source, c.PackID
		if source == community {
			source, id = plugin, c.installedID()
		}
		m.Item(g.T("hostThemeExportArchive")).OnClick(func() { g.export(source, id) })
	}
	if c.Directory != "" && !g.Private {
		m.Item(g.T("hostThemeRevealDir")).OnClick(func() { g.reveal(c.Directory) })
	}
	if url := cmp.Or(c.Repository, c.Homepage); url != "" && !g.Private {
		m.Item(g.T("hostThemeOpenThemeRepo")).OnClick(func() { g.link(url) })
	}
	if !g.Private {
		if c.AuthorURL != "" {
			m.Item(g.T("hostThemeOpenAuthorProfile")).OnClick(func() { g.link(c.AuthorURL) })
		}
		if c.remote != nil && c.AuthorName != "" {
			m.Item(g.T("hostThemeFilterByAuthorHint")).OnClick(func() {
				g.switchTab(discover)
				g.author.Set(cmp.Or(c.remote.AuthorKey, c.remote.AuthorGitHub, c.AuthorName))
			})
		}
	}
	if target, ok := removable(c, g.local.Peek().Packs); ok {
		m.Separator()
		m.Item(g.T("hostThemeUninstall")).Danger().OnClick(func() { g.remove(target) })
	}
}

func (g *gallery) link(url string) {
	svc := g.Svc
	g.Do("theme-link", func() error { return publicFailure(svc.OpenExternalURL(url)) }, nil)
}
func (g *gallery) reveal(path string) {
	svc := g.Svc
	g.Do("theme-dir", func() error { return svc.RevealInFileManager(path) }, nil)
}
func (g *gallery) enableDiscovery() {
	svc := g.Svc
	g.Do(writeKey, func() error {
		on := true
		_, err := svc.ApplyTheme(model.ApplyThemeRequest{DiscoverAppPlugins: &on})
		return err
	}, func() { g.refresh(false) })
}

func (g *gallery) pick(folder bool) {
	title, picker := g.T("hostThemeImportArchive"), g.Svc.PickThemeArchiveFile
	if folder {
		title, picker = g.T("hostThemeImportFolder"), g.Svc.PickThemeDirectory
	}
	svc := g.Svc
	var path string
	var report model.ThemeValidationReport
	g.Do(writeKey, func() error {
		var err error
		path, err = picker(title)
		if err == nil && path != "" {
			report = svc.ValidateThemePath(path)
		}
		return err
	}, func() {
		if path == "" {
			return
		}
		if !report.Valid {
			g.Error(fmt.Errorf("%s", g.T("hostThemeImportFailed", "error", cmp.Or(strings.Join(report.Errors, "\n"), g.T("commonUnknownError")))))
			return
		}
		detail := cmp.Or(report.Manifest.DisplayName, report.PackID) + "  ·  " + report.Manifest.Version
		if !g.Private && len(report.Warnings) > 0 {
			detail += "\n" + strings.Join(report.Warnings[:min(3, len(report.Warnings))], "\n")
		}
		g.Confirm(title, detail, func() {
			var res model.ThemePackActionResult
			g.Do(writeKey, func() error {
				var err error
				res, err = svc.InstallHostThemeFromPath(path)
				return err
			}, func() {
				g.switchTab(installed)
				g.Toast(g.T("hostThemeImportSuccess", "pack", res.PackID, "count", strconv.Itoa(res.ThemeCount)))
				g.refresh(false)
			})
		})
	})
}

func (g *gallery) export(source, id string) {
	svc, title := g.Svc, g.T("hostThemeExportArchive")
	var res model.ThemePackActionResult
	g.Do(writeKey, func() error {
		var err error
		res, err = svc.ExportThemeArchive(source, id, title)
		return err
	}, func() {
		if res.OutputPath == "" {
			return
		}
		out := res.OutputPath
		if g.Private {
			out = "•••"
		}
		g.Toast(g.T("hostThemeExportSuccess", "path", out))
	})
}

func (g *gallery) installText(c card) string {
	if c.HasUpdate {
		version := c.Version
		if c.remote != nil {
			version = c.remote.Version
		}
		return g.T("hostThemeUpdateBtn", "version", strings.TrimPrefix(version, "v"))
	}
	if c.InstalledInApp {
		return g.T("hostThemeReinstallBtn")
	}
	return g.T("hostThemeInstallBtn")
}

func installPack(svc *service.StudioService, c card) (string, error) {
	if c.remote != nil {
		r, err := svc.InstallCommunityTheme(cmp.Or(c.remote.UID, c.remote.ID))
		return r.PackID, publicFailure(err)
	}
	r, err := svc.ExportThemeToAntigravity(c.Source, c.PackID)
	return r.PackID, err
}

func removePack(svc *service.StudioService, c card) error {
	if c.Source == plugin {
		return svc.UninstallHostThemePlugin(c.PackID)
	}
	return svc.UninstallThemePack(c.PackID)
}

func (g *gallery) install(c card) {
	svc := g.Svc
	run := func() {
		g.Do(writeKey, func() error { _, err := installPack(svc, c); return err }, func() {
			if c.HasUpdate {
				g.Toast(g.T("hostThemeUpdateSuccess"))
			} else {
				g.Toast(g.T("hostThemeInstallSuccess"))
			}
			g.refresh(false)
		})
	}
	if c.InstalledInApp || c.HasUpdate {
		g.Confirm(g.installText(c), c.title(), run)
	} else {
		run()
	}
}

func (g *gallery) remove(c card) {
	svc := g.Svc
	detail := g.T("hostThemeUninstallMsg", "name", c.title())
	if c.Source == model.ThemeSourcePack {
		detail = g.T("hostThemeTabLocal") + " · " + c.title()
	}
	g.ConfirmDanger(g.T("hostThemeUninstallTitle"), detail, g.T("hostThemeUninstall"), func() {
		g.Do(writeKey, func() error { return removePack(svc, c) }, func() {
			g.Toast(g.T("hostThemeUninstallSuccess", "name", c.title()))
			g.refresh(false)
		})
	})
}

func (g *gallery) modeMenu(anchor ui.Element, c card) {
	open := ui.NewSignal(false)
	active := func() bool { return g.apply.Peek() != nil && g.apply.Peek().key() == c.key() }
	ui.Watch(g.apply.Get, func(value, _ *card) { open.Set(value != nil && value.key() == c.key()) })
	ui.Watch(open.Get, func(on, was bool) {
		if !on && was && active() {
			g.apply.Set(nil)
		}
	})
	ui.OnCleanup(func() {
		if active() {
			g.apply.Set(nil)
		}
	})
	anchor.OnClick(func() {
		if active() {
			g.apply.Set(nil)
		} else {
			g.apply.Set(&c)
		}
	}).Children(func() {
		kit.Icon("chevron-down", 11).Style(s.When(open, s.Rotate(180)), feedback)
	})
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Label(g.T("hostThemeApplyPickModeTitle")).Style(kit.PopupPanelStyle(), s.MinWidth(168), s.Gap(3))
		ui.Text(g.T("hostThemeApplyPickModeTitle")).Style(kit.MutedStyle, s.FontSize(11), s.Padding(5, 8))
		option := func(icon, key, mode string) {
			buttonBase(icon, g.T(key), func() { g.activate(c, mode) }).Style(kit.DropdownOptionStyle(), s.Justify(s.Start), s.Width(s.Fill), s.Height(32)).Checked(c.ActiveInHost && (c.ActiveHostMode == mode || c.ActiveHostMode == "both")).Disabled(g.busy)
		}
		if c.HasLight {
			option("sun", "hostThemeApplyLightOption", "light")
		}
		if c.HasDark {
			option("moon", "hostThemeApplyDarkOption", "dark")
		}
		kit.Divider()
		kit.DialogQuietButton(g.T("commonCancel"), "x", func() { g.apply.Set(nil) }).Style(s.Justify(s.Start), s.Width(s.Fill))
	}, ui.Placement{Align: s.End, SwallowOutside: true})
}

func (g *gallery) activate(c card, mode string) {
	svc, id := g.Svc, c.installedID()
	if id == "" || g.busy() {
		return
	}
	var result model.ThemeActivateHostResult
	g.Do(writeKey, func() error {
		var err error
		result, err = svc.ActivateHostTheme(plugin, id, mode)
		return err
	}, func() { g.apply.Set(nil); g.activated(c.title(), result); g.refresh(false) })
}

func (g *gallery) activated(title string, r model.ThemeActivateHostResult) {
	name := cmp.Or(r.DisplayName, title, r.PackID)
	if r.AppliedThemeMode == "dark" || r.AppliedThemeMode == "light" {
		g.Toast(g.T("hostThemeActivateModeSuccess", "name", name, "mode", g.mode(r.AppliedThemeMode)))
	} else {
		g.Toast(g.T("hostThemeActivateSuccess", "name", name))
	}
}

// 社区 ID 不能当成本机目录。以最新本地快照中的真实安装记录核对卸载权限。
func removable(c card, packs []model.ThemePackSummary) (card, bool) {
	if c.Source != community {
		return c, c.selectable()
	}
	id := c.installedID()
	if id != "" {
		for _, p := range packs {
			if p.Source == plugin && p.CanUninstall && strings.EqualFold(p.PackID, id) {
				return card{ThemePackSummary: p}, true
			}
		}
	}
	return card{}, false
}

func (g *gallery) bulkTools(items, shown []card, tab int) {
	if progress := g.progress.Get(); progress != "" {
		kit.Muted(progress)
		return
	}
	var chosen, updates, installable, uninstallable []card
	packs := g.local.Get().Packs
	for _, c := range items {
		if !g.selection.Has(c.key()) || !c.selectable() {
			continue
		}
		chosen = append(chosen, c)
		if c.HasUpdate {
			updates = append(updates, c)
		}
		if !c.InstalledInApp || c.HasUpdate {
			installable = append(installable, c)
		}
		if target, ok := removable(c, packs); ok {
			uninstallable = append(uninstallable, target)
		}
	}
	count, selected, available := 0, 0, 0
	for _, c := range shown {
		if c.selectable() {
			count++
			if g.selection.Has(c.key()) {
				selected++
			}
			if !c.InstalledInApp || c.HasUpdate {
				available++
			}
		}
	}
	icon, key := "square", "hostThemeBatchSelectAll"
	all := count > 0 && count == selected
	if all {
		icon, key = "square-check-big", "hostThemeBatchDeselectPage"
	}
	outline(icon, g.T(key), func() {
		for _, c := range shown {
			if c.selectable() {
				g.selection.Set(c.key(), !all)
			}
		}
	}).Disabled(count == 0)
	if tab != installed && available > 0 {
		outline("", fmt.Sprintf("%s (%d)", g.T("hostThemeBatchSelectInstallable"), available), func() {
			for _, c := range shown {
				if c.selectable() {
					g.selection.Set(c.key(), c.HasUpdate || !c.InstalledInApp)
				}
			}
		})
	}
	kit.Muted(g.count("hostThemeBatchSelectedCount", len(chosen)))
	if len(chosen) > 0 {
		action("", g.T("hostThemeBatchClear"), func() { g.selection.Clear() })
	}
	kit.Spacer()
	if tab != installed {
		primary("download", g.count("hostThemeBatchInstallBtn", len(installable)), func() { g.runBatch(installable, false) }).Disabled(func() bool { return g.busy() || len(installable) == 0 })
	}
	if len(updates) > 0 {
		outline("circle-arrow-up", g.count("hostThemeBatchUpdateBtn", len(updates)), func() { g.runBatch(updates, false) }).Disabled(g.busy)
	}
	if len(uninstallable) > 0 || tab != discover {
		outline("trash-2", g.count("hostThemeBatchUninstallBtn", len(uninstallable)), func() { g.runBatch(uninstallable, true) }).Style(s.TextColor(s.Palette.Danger), s.BorderColor(s.Palette.Danger.Alpha(.45)), s.Hover(s.Background(s.Palette.Danger.Alpha(.09)), s.BorderColor(s.Palette.Danger.Alpha(.7)), s.TextColor(s.Palette.Danger))).Disabled(func() bool { return g.busy() || len(uninstallable) == 0 })
	}
	outline("x", g.T("hostThemeBatchDoneBtn"), func() { g.selection.Clear(); g.batch.Set(false) })
}

func (g *gallery) runBatch(items []card, uninstall bool) {
	svc, total := g.Svc, len(items)
	if total == 0 {
		return
	}
	title := g.count("hostThemeBatchInstallBtn", total)
	var names []string
	updates := 0
	for _, c := range items {
		if c.HasUpdate {
			updates++
		}
		if len(names) < 5 {
			names = append(names, c.title())
		}
	}
	if updates == total {
		title = g.count("hostThemeBatchUpdateBtn", total)
	}
	detail := strings.Join(names, " · ")
	if uninstall {
		title = g.count("hostThemeBatchUninstallTitle", total)
		if items[0].Source == plugin {
			detail = g.count("hostThemeBatchUninstallMsg", total) + "\n" + detail
		} else {
			detail = g.T("hostThemeTabLocal") + " · " + detail
		}
	}
	run := func() {
		var failed []string
		var next func(int)
		next = func(i int) {
			if i == total {
				g.progress.Set("")
				if len(failed) == 0 {
					g.batch.Set(false)
					g.selection.Clear()
				}
				g.refresh(false)
				switch {
				case len(failed) > 0:
					g.Toast(g.T("hostThemeBatchPartialResult", "ok", strconv.Itoa(total-len(failed)), "failed", strconv.Itoa(len(failed)), "error", failed[0]))
				case uninstall:
					g.Toast(g.count("hostThemeBatchUninstallSuccess", total))
				case updates == total:
					g.Toast(g.count("hostThemeBatchUpdateSuccess", total))
				case updates == 0:
					g.Toast(g.count("hostThemeBatchInstallSuccess", total))
				default:
					g.Toast(g.T("hostThemeBatchMixedSuccess", "installed", strconv.Itoa(total-updates), "updated", strconv.Itoa(updates)))
				}
				return
			}
			c := items[i]
			g.progress.Set(g.T("hostThemeBatchProgress", "done", strconv.Itoa(i), "total", strconv.Itoa(total)))
			var failure error
			g.Do(writeKey, func() error {
				if uninstall {
					failure = removePack(svc, c)
				} else {
					_, failure = installPack(svc, c)
				}
				return nil // 单项错误汇总后展示，继续处理剩余项。
			}, func() {
				if failure != nil {
					msg := c.title()
					if !g.Private {
						msg += " · " + failure.Error()
					}
					failed = append(failed, msg)
				} else {
					g.selection.Delete(c.key())
				}
				next(i + 1)
			})
		}
		next(0)
	}
	if uninstall {
		g.ConfirmDanger(title, detail, g.count("hostThemeBatchUninstallBtn", total), run)
	} else {
		g.Confirm(title, detail, run)
	}
}
