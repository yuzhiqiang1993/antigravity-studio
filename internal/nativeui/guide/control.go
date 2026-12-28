package guide

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (g *guide) selection(info model.LocalControlInfo) (map[string]*ui.Signal[bool], func() []model.LocalControlSkillTarget) {
	picked := make(map[string]*ui.Signal[bool])
	for _, t := range info.SkillTargets {
		if installable(t.Status) && t.ID != "" {
			checked, ok := g.choices[t.ID]
			if !ok {
				checked = autoTarget(t)
			}
			picked[t.ID] = ui.NewSignal(checked)
		}
	}
	selected := func() []model.LocalControlSkillTarget {
		var targets []model.LocalControlSkillTarget
		for _, t := range info.SkillTargets {
			if box := picked[t.ID]; box != nil && box.Get() {
				targets = append(targets, t)
			}
		}
		return targets
	}
	return picked, selected
}

func (g *guide) connection(info model.LocalControlInfo) {
	kit.Panel(func() {
		kit.Toolbar(func() {
			kit.Heading("CLI / MCP")
			if info.Running {
				ui.Text(g.T("hostStatusRunning")).Style(s.TextColor(s.Palette.Success))
				if info.Port > 0 {
					ui.Text(model.LoopbackAddress(info.Port)).Style(s.Font("monospace")).Selectable()
				}
			} else {
				kit.Muted(g.T("hostStatusStopped"))
			}
			kit.Spacer()
			if info.CLIStatus != "custom" && info.CLIStatus != "blocked" || !info.Running || !info.Enabled {
				g.recheckButton("welcomeRecheck")
			}
			reset := g.T("commonReset") + " Token"
			smallAction(reset).Disabled(func() bool { return !info.Running || g.busy() }).OnClick(func() {
				g.request(change{rotate: true}, reset, "CLI / MCP · Token → "+g.T("trayDispatchCredentialExpired"))
			})
			// 以回读为准，取消确认或启停失败不留下乐观开关状态。
			kit.Switch(ui.NewSignal(info.Enabled), "CLI / MCP").Disabled(g.busy).OnClick(func() {
				label, state := "composerHudInjectHostBtn", "hostStatusRunning"
				if info.Enabled {
					label, state = "composerHudStopHostBtn", "hostStatusStopped"
				}
				g.request(change{enable: new(!info.Enabled)}, g.T(label)+" CLI / MCP", "CLI / MCP → "+g.T(state)+"\n"+g.T("welcomeSafeNote"))
			})
		})
		if !g.Private && info.MCPConfigJSON != "" {
			ui.Collapsible("MCP · JSON", ui.NewSignal(false), func() {
				ui.Text(info.MCPConfigJSON).Style(s.Font("monospace"), s.BreakAll(true)).Selectable()
				if info.StateFilePath != "" {
					filePath(info.StateFilePath)
				}
			})
		}
		ui.Divider()
		g.cli(info)
	})
}

func (g *guide) cli(info model.LocalControlInfo) {
	kit.Toolbar(func() {
		kit.Heading("studioctl")
		g.fileStatus(info.CLIStatus)
		if info.CLIStatus == "current" {
			key := "browserUnavailableBadge"
			if info.CLIInPath {
				key = "hostReadyLabel"
			}
			kit.Muted("PATH · " + g.T(key))
		}
		kit.Spacer()
		if installable(info.CLIStatus) {
			label, hint := "hostCliInstallManual", "welcomeSetupNeedCli"
			if info.CLIStatus == "outdated" {
				label, hint = "welcomeRepairBtn", "welcomeSetupNeedRepair"
			}
			smallAction(g.T(label)).Disabled(g.busy).OnClick(func() {
				g.request(change{cli: true}, g.T(label)+" studioctl", g.T(hint))
			})
		} else if info.CLIStatus == "current" && info.CLICommand != "" {
			cmd := info.CLICommand + " status --json"
			smallAction(g.T("activityCopyCommand")).OnClick(func() {
				g.copyLocal(cmd, "activityCopyCommand", "commonCopied", hasLocalPath(info.CLICommand))
			})
		}
		g.reveal(info.CLIPath, info.CLIStatus)
	})
	if info.CLIStatus == "custom" || info.CLIStatus == "blocked" {
		if !info.Running || !info.Enabled {
			ui.Text(g.protectedNotice(info)).Style(s.TextColor(s.Palette.Warning), s.BreakAll(true)).Selectable()
		}
	} else if !g.Private && info.CLIPath != "" {
		filePath(info.CLIPath)
	}
}

func (g *guide) protectedNotice(info model.LocalControlInfo) string {
	location := info.CLIPath
	if g.Private {
		location = g.T("privacyModeOn")
	} else if location == "" {
		location = g.T("commonUnknown")
	}
	return g.T("welcomeCliProtected") + " " + location
}

func filePath(path string) {
	ui.Text(path).Style(s.Font("monospace"), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.BreakAll(true), s.MinWidth(0)).Selectable()
}

func (g *guide) reveal(path, status string) {
	if !g.Private && path != "" && status != "missing" {
		smallAction(g.T("updateDialogShowInFolder")).OnClick(func() {
			svc := g.Svc
			g.Do("guide.reveal", func() error { return svc.RevealInFileManager(path) }, nil)
		})
	}
}

func (g *guide) fileStatus(status string) {
	key, color := "commonUnknown", s.Palette.TextMuted
	switch status {
	case "current":
		key, color = "hostThemeInstalledBadge", s.Palette.Success
	case "missing":
		key = "hostThemeUninstalled"
	case "outdated":
		key, color = "settingsNewVersionBadge", s.Palette.Accent
	case "custom":
		key, color = "settingsHostPathStatusCustom", s.Palette.Warning
	case "blocked":
		key, color = "claudeScreeningStatusRestricted", s.Palette.Danger
	}
	ui.Text(g.T(key)).Style(s.TextColor(color), s.FontWeight(s.Medium))
}

func skillsLabel(targets []model.LocalControlSkillTarget) string {
	if slices.ContainsFunc(targets, func(t model.LocalControlSkillTarget) bool { return t.Status == "outdated" }) {
		return "welcomeUpdateSkills"
	}
	return "welcomeSyncSkills"
}

func (g *guide) skills(targets []model.LocalControlSkillTarget, picked map[string]*ui.Signal[bool], selected func() []model.LocalControlSkillTarget) {
	kit.Panel(func() {
		kit.Toolbar(func() {
			kit.Heading(g.T("modelsContextSkills"))
			if len(picked) == 0 {
				return
			}
			ui.Text(func() string {
				return g.T("hostThemeBatchSelectedCount", "count", strconv.Itoa(len(selected())))
			}).Style(s.TextColor(s.Palette.TextMuted))
			kit.Spacer()
			g.syncButton(selected)
		})
		if len(targets) == 0 {
			kit.Muted(g.T("welcomeCheckFailed"))
		}
		for _, t := range targets {
			ui.Divider()
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(108), s.Gap(6)).Children(func() {
					if box := picked[t.ID]; box != nil {
						skillBox(box, t.Name).Disabled(g.busy).OnChange(func() { g.choices[t.ID] = box.Peek() })
					} else {
						ui.Text(t.Name).Style(s.FontWeight(s.Medium))
					}
					if !g.Private && t.SkillFile != "" {
						filePath(t.SkillFile)
					}
				})
				if !t.Detected && t.Status == "missing" && t.ID != "agents" {
					kit.Muted(g.T("hostStatusNotInstalled"))
				} else {
					g.fileStatus(t.Status)
				}
				if picked[t.ID] != nil {
					action := g.T("hostCliInstallManual")
					if t.Status == "outdated" {
						action = g.T("hostUpdateShortAction")
					}
					title := action + " · " + t.Name
					smallAction(action).Label(title).Disabled(g.busy).OnClick(func() {
						g.request(change{skills: []model.LocalControlSkillTarget{t}}, title, "")
					})
				} else {
					g.reveal(t.SkillFile, t.Status)
				}
			})
		}
	})
}
