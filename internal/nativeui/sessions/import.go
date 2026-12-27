package sessions

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type importRow struct {
	*model.WorkspaceImportCandidate
	selected, expanded *ui.Signal[bool]
	project, name      *ui.Signal[string]
	completed          ui.Signal[bool]
	failure            ui.Signal[string]
}

type importPlan struct {
	requests        []model.WorkspaceImportItemRequest
	conflicts       []string
	conflicted      map[string]bool
	pending, synced int
}

func importRows(items []model.WorkspaceImportCandidate) []*importRow {
	rows := make([]*importRow, 0, len(items))
	for i := range items {
		c := &items[i]
		checked := c.RecommendedAction == model.WorkspaceImportActionCreate || c.RecommendedAction == model.WorkspaceImportActionUpdate
		rows = append(rows, &importRow{WorkspaceImportCandidate: c, selected: ui.NewSignal(checked), expanded: ui.NewSignal(false),
			project: ui.NewSignal(c.RecommendedProjectID), name: ui.NewSignal(c.DisplayName)})
	}
	rank := func(row *importRow) int {
		switch row.RecommendedAction {
		case model.WorkspaceImportActionUpToDate:
			return 2
		case model.WorkspaceImportActionInvalid:
			return 1
		}
		return 0
	}
	slices.SortStableFunc(rows, func(a, b *importRow) int { return rank(a) - rank(b) })
	return rows
}

func (r *importRow) candidate(id string) *model.WorkspaceImportTargetCandidate {
	if id != "" {
		for i := range r.Candidates {
			if r.Candidates[i].ProjectID == id {
				return &r.Candidates[i]
			}
		}
	}
	return nil
}

func (r *importRow) eligible() bool {
	if r.RecommendedAction == model.WorkspaceImportActionInvalid || r.ValidFolderCount <= 0 || r.completed.Get() {
		return false
	}
	id := r.project.Get()
	if id == "" {
		return true
	}
	c := r.candidate(id)
	return c != nil && !c.ExactMatch
}

func planImports(rows []*importRow) *importPlan {
	p := &importPlan{}
	targets := make(map[string]int)
	for _, r := range rows {
		if !r.eligible() {
			if c := r.candidate(r.project.Get()); r.completed.Get() || c != nil && c.ExactMatch {
				p.synced++
			}
			continue
		}
		p.pending++
		if !r.selected.Get() {
			continue
		}
		req := model.WorkspaceImportItemRequest{WorkspaceFile: r.WorkspaceFile, TargetProjectID: r.project.Get()}
		if id := req.TargetProjectID; id == "" {
			req.Action = model.WorkspaceImportActionCreate
			req.ProjectName = cmp.Or(strings.TrimSpace(r.name.Get()), r.DisplayName)
		} else {
			req.Action = model.WorkspaceImportActionUpdate
			targets[id]++
			if targets[id] == 2 {
				if p.conflicted == nil {
					p.conflicted = make(map[string]bool)
				}
				p.conflicted[id] = true
				p.conflicts = append(p.conflicts, r.candidate(id).ProjectName)
			}
		}
		p.requests = append(p.requests, req)
	}
	return p
}

type importer struct {
	*screen
	d              *dialog
	rows           ui.Signal[[]*importRow]
	plan           *ui.Memo[*importPlan]
	source, notice ui.Signal[string]
	scanning       *ui.Signal[bool]
}

// 只恢复用户选过的目录供手动重扫，不访问记录的路径。
func (v *screen) loadImportSource() {
	if v.Private {
		return
	}
	svc := v.Svc
	var prefs store.DesktopPreferences
	v.Load("sessions.import.source", func() error {
		var err error
		prefs, err = store.LoadDesktopPreferences(svc.GetAppInfo().DataDir)
		return safeError(err)
	}, func(err error) {
		if err != nil {
			v.Error(err)
		} else if v.lastSource.Peek() == "" {
			v.lastSource.Set(prefs.LastWorkspaceImportSource)
		}
	})
}

func (v *screen) importDialog(panel ui.Element, d *dialog) {
	v.dialogHeading(panel, "sessionsImportWorkspaceTitle", 860, v.T("sessionsImportWorkspaceSubtitle"))
	w := &importer{screen: v, d: d, scanning: ui.NewSignal(false)}
	w.plan = ui.NewMemo(func() *importPlan { return planImports(w.rows.Get()) })
	source := func() string { return cmp.Or(w.source.Get(), v.lastSource.Get()) }
	panel.Style(s.Gap(12), s.When(func() bool { return len(w.rows.Get()) > 0 }, s.Height(610)))
	ui.Row().Style(kit.ToolbarStyle, s.Radius(12), s.Background(s.Palette.Surface), s.Padding(8, 12)).Children(func() {
		kit.Icon("folder-open", 14).Style(s.TextColor(s.Palette.TextMuted))
		ui.Text(func() string { return cmp.Or(source(), v.T("sessionsImportWorkspaceEmptyTitle")) }).Style(mono, grow, s.TextColor(secondary)).Tooltip(source)
		ui.Show(func() bool { return source() != "" }, func() {
			ui.ButtonBase().Style(iconAction).Label(v.T("sessionsImportWorkspaceRescan")).Tooltip(v.T("sessionsImportWorkspaceRescan")).Disabled(w.busy).OnClick(func() { w.scanning.Set(true); w.scan(cmp.Or(w.source.Peek(), v.lastSource.Peek()), false) }).Children(func() {
				ui.Show(w.scanning, func() { kit.Icon("refresh-cw", 12).Style(spin()) }, func() { kit.Icon("refresh-cw", 12) })
			})
		})
		w.pickButtons(false)
	})
	ui.Show(func() bool { return w.notice.Get() != "" }, func() { ui.Text(&w.notice).Style(s.TextColor(s.Palette.Warning), s.MaxLines(2)).Tooltip(&w.notice) })
	ui.Show(w.scanning, func() {
		ui.ProgressBar(-1.0).Label(v.T("sessionsImportWorkspaceScanning"))
		kit.Empty(v.T("sessionsImportWorkspaceScanning"), "")
		kit.Spacer()
	}, func() { w.listImports() })
	w.footer()
}

func (w *importer) pickButtons(initial bool) {
	folder, file := "sessionsImportWorkspacePickDir", "sessionsImportWorkspacePickFile"
	look, sz := small, 12
	if initial {
		folder += "Initial"
		file += "Initial"
		look, sz = button, 14
	}
	ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center)).Children(func() {
		dir := ui.ButtonBase().Label(w.T(folder)).Style(look).Disabled(w.busy).OnClick(func() { w.pick("sessionsImportWorkspacePickDirInitial") })
		if initial {
			dir.Style(s.Background(container), s.TextColor(kit.TitleColor), s.BorderWidth(0))
		}
		dir.Children(func() { kit.Icon("folder-open", sz); ui.Text(w.T(folder)) })
		ui.ButtonBase().Label(w.T(file)).Style(look).Disabled(w.busy).OnClick(func() { w.pick("sessionsImportWorkspacePickFileInitial") }).Children(func() { kit.Icon("file-code-2", sz); ui.Text(w.T(file)) })
	})
}

func (w *importer) busy() bool { return w.scanning.Get() || w.editing() }

func (w *importer) pick(key string) {
	svc, title := w.Svc, w.T(key)
	pick := svc.PickWorkspaceImportDirectory
	if key == "sessionsImportWorkspacePickFileInitial" {
		pick = svc.PickWorkspaceImportFile
	}
	var source string
	w.scanning.Set(true)
	w.Load("sessions.import.pick", func() error {
		var err error
		source, err = pick(title)
		return safeError(err)
	}, func(err error) {
		if w.action.Peek() != w.d {
			return
		}
		if err != nil || source == "" {
			w.scanning.Set(false)
			if err != nil {
				w.notice.Set(err.Error())
			}
			return
		}
		w.scan(source, key == "sessionsImportWorkspacePickDirInitial")
	})
}

func (w *importer) scan(source string, remember bool) {
	svc := w.Svc
	var scan model.WorkspaceImportScanResult
	var saveErr error
	w.Load("sessions.import.scan", func() error {
		var err error
		scan, err = svc.ScanWorkspaceImportSource(source)
		if err == nil && remember {
			saveErr = store.UpdateDesktopPreferences(svc.GetAppInfo().DataDir, func(p *store.DesktopPreferences) {
				p.LastWorkspaceImportSource = source
			})
		}
		return safeError(err)
	}, func(err error) {
		if remember && err == nil {
			w.lastSource.Set(source)
			w.Error(safeError(saveErr))
		}
		if w.action.Peek() != w.d {
			return
		}
		w.scanning.Set(false)
		w.source.Set(source)
		if err != nil {
			w.rows.Set(nil)
			w.notice.Set(w.T("sessionsImportWorkspaceScanFailed") + "  " + err.Error())
			return
		}
		if len(scan.Items) == 0 {
			w.notice.Set("")
		} else {
			w.notice.Set(safeText(strings.Join(scan.Warnings, "\n")))
		}
		w.rows.Set(importRows(scan.Items))
	})
}

func (w *importer) listImports() {
	ui.Show(func() bool { return len(w.rows.Get()) > 0 }, func() {
		ui.Column().Style(grow, s.MinHeight(0), s.Width(s.Fill), s.Background(surface), s.Radius(16), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85))).Children(func() {
			head := ui.Row().Style(line, s.Gap(12), s.Padding(8, 16), s.Background(s.Palette.Surface), s.FontSize(11), s.TextColor(tertiary), divider)
			width := head.Size()
			head.Children(func() {
				all := ui.NewSignal(false)
				ui.Watch(func() bool { p := w.plan.Get(); return p.pending > 0 && p.pending == len(p.requests) }, func(value, _ bool) { all.Set(value) })
				kit.Checkbox(all, "").Label(w.T("sessionsImportWorkspaceSelectAll")).Style(s.Width(24)).Disabled(func() bool { return w.busy() || w.plan.Get().pending == 0 }).OnChange(func() {
					for _, r := range w.rows.Peek() {
						r.selected.Set(all.Peek() && r.eligible())
					}
				})
				ui.Row().Style(grow, s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(w.T("sessionsImportWorkspaceColFile"))
					ui.Text(func() string {
						p := w.plan.Get()
						var parts []string
						if p.pending > 0 {
							parts = append(parts, w.count("sessionsImportWorkspaceSummaryPending", p.pending))
						}
						if p.synced > 0 {
							parts = append(parts, w.count("sessionsImportWorkspaceSummarySynced", p.synced))
						}
						return strings.Join(parts, " · ")
					}).Style(grow, s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
				})
				ui.Show(func() bool { return width.Get().Width >= 700 }, func() {
					ui.Text(w.T("sessionsImportWorkspaceColTarget")).Style(s.Width(340), s.SingleLine(true))
					ui.Text(w.T("sessionsImportWorkspaceColChange")).Style(s.Width(92), s.TextAlign(s.End))
					ui.Box().Style(s.Width(20))
				})
			})
			ui.List(&w.rows, func(r *importRow) string { return r.WorkspaceFile }, func(r *importRow, _ ui.ListRow) { w.row(r) }).EstimatedRowHeight(64).Style(s.Width(s.Fill), s.MinHeight(0), s.Grow(1)).Label(w.T("sessionsImportWorkspaceColFile")).Scrollbars(false)
		})
	}, func() {
		ui.Dynamic(func() {
			if w.source.Get() == "" {
				ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Padding(48, 24), s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Border), s.Radius(16)).Children(func() {
						ui.Text(w.T("sessionsImportWorkspaceEmptyTitle")).Style(s.FontSize(14), s.FontWeight(s.Semibold))
						ui.Text(w.T("sessionsImportWorkspaceEmptyHint")).Style(s.MaxWidth(448), s.TextAlign(s.Center), s.FontSize(12), s.TextColor(tertiary))
						w.pickButtons(true)
					})
				})
			} else if w.notice.Get() == "" {
				kit.Empty(w.T("sessionsImportWorkspaceNoFiles"), "")
			}
		})
		kit.Spacer()
	})
}

func (w *importer) footer() {
	ui.Dynamic(func() {
		if p := w.plan.Get(); len(p.conflicts) > 0 {
			ui.Text(w.T("sessionsImportWorkspaceConflictNotice", "names", strings.Join(p.conflicts, ", "))).Style(s.TextColor(s.Palette.Danger), s.MaxLines(2))
		}
	})
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.Text(func() string {
			if n := len(w.plan.Get().requests); n > 0 {
				return w.count("sessionsImportWorkspaceFooterHint", n)
			}
			return w.T("sessionsImportWorkspaceFooterNone")
		}).Style(muted, grow)
		ui.Button(w.T("commonCancel")).Style(kit.DialogOutlineStyle).Disabled(w.editing).OnClick(w.close)
		ui.PrimaryButton(func() string {
			if w.editing() {
				return w.T("sessionsImportWorkspaceSubmitting")
			}
			if len(w.plan.Get().requests) == 0 {
				return w.T("sessionsImportWorkspaceSubmit")
			}
			return w.count("sessionsImportWorkspaceSubmitCount", len(w.plan.Get().requests))
		}).Style(kit.DialogPrimaryStyle).Disabled(func() bool { p := w.plan.Get(); return w.busy() || len(p.conflicts) > 0 || len(p.requests) == 0 }).OnClick(func() {
			p := w.plan.Peek()
			if len(p.requests) == 0 || len(p.conflicts) > 0 {
				return
			}
			w.Confirm(w.T("sessionsImportWorkspaceSubmit"), w.count("sessionsImportWorkspaceFooterHint", len(p.requests)), func() { w.apply(p.requests) })
		})
	})
}

func (w *importer) apply(requests []model.WorkspaceImportItemRequest) {
	svc := w.Svc
	var result model.WorkspaceImportApplyResult
	w.write("sessionsImportWorkspaceSubmitting", func() error {
		var err error
		result, err = svc.ApplyWorkspaceImport(requests)
		return err
	}, func() {
		if result.Failed == 0 && result.Succeeded > 0 {
			w.Toast(w.count("sessionsImportWorkspaceSuccess", result.Succeeded))
			if w.action.Peek() == w.d {
				w.close()
			}
			return
		}
		byFile := make(map[string]*importRow)
		for _, r := range w.rows.Peek() {
			byFile[r.WorkspaceFile] = r
		}
		var failures []string
		for _, applied := range result.Applied {
			msg := safeText(applied.Error)
			if applied.Error != "" {
				msg = cmp.Or(msg, w.T("sessionsImportWorkspaceApplyFailed"))
				failures = append(failures, filepath.Base(applied.WorkspaceFile)+"  "+msg)
			}
			if r := byFile[applied.WorkspaceFile]; r != nil {
				r.failure.Set(msg)
				if applied.Error == "" {
					r.completed.Set(true)
					r.selected.Set(false)
				}
			}
		}
		msg := w.T("sessionsImportWorkspacePartial", "ok", strconv.Itoa(result.Succeeded), "fail", strconv.Itoa(result.Failed), "detail", clip(strings.Join(failures, "\n"), 512))
		if w.action.Peek() == w.d {
			w.notice.Set(msg)
		} else {
			w.Toast(msg)
		}
	})
}

func (w *importer) row(r *importRow) {
	invalid := r.RecommendedAction == model.WorkspaceImportActionInvalid
	conflict := func() bool { return r.selected.Get() && w.plan.Get().conflicted[r.project.Get()] }
	exact := func() bool { c := r.candidate(r.project.Get()); return r.completed.Get() || c != nil && c.ExactMatch }
	toggle := func() { r.expanded.Set(!r.expanded.Peek()) }
	ui.Column().Style(divider, s.Width(s.Fill), s.Gap(8), s.Padding(12, 16), s.When(r.expanded, s.Background(s.Palette.Surface.Alpha(.45))), s.When(conflict, s.Background(s.Palette.Danger.Alpha(.07))), feedback).Children(func() {
		ui.Row().Style(line, s.Wrap(true), s.Gap(12), s.Hover(s.Background(s.Palette.Text.Alpha(.03))), s.When(exact, s.Opacity(.65), s.Hover(s.Opacity(.95))), feedback).OnClick(toggle).Children(func() {
			ui.Box().Style(s.Width(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if invalid {
					kit.Icon("circle-alert", 16).Style(s.TextColor(warnText))
					return
				}
				ui.Show(exact, func() { kit.Icon("circle-check", 16).Style(s.TextColor(success)) }, func() {
					kit.Checkbox(r.selected, "").Label(r.DisplayName).Disabled(func() bool { return w.busy() || !r.eligible() })
				})
			})
			ui.Column().Style(grow, s.MinWidth(126), s.Gap(4)).OnClick(toggle).Children(func() {
				ui.Text(filepath.Base(r.WorkspaceFile)).Style(s.SingleLine(true), s.FontWeight(s.Semibold)).Tooltip(r.WorkspaceFile)
				text := w.count("sessionsImportWorkspaceFoldersCount", r.ValidFolderCount)
				if len(r.MissingFolders) > 0 {
					text += "   " + w.count("sessionsImportWorkspaceMissingCount", len(r.MissingFolders))
				}
				kit.Muted(text)
			})
			if !invalid {
				w.target(r)
			}
			ui.Text(func() string { return w.change(r) }).Style(muted, s.FontSize(11), s.Width(92), s.TextAlign(s.End), s.FontWeight(s.Semibold), s.When(exact, s.TextColor(success)), s.When(conflict, s.TextColor(errorText))).Tooltip(func() string { return w.change(r) })
			ui.ButtonBase().Style(iconAction).Label(r.WorkspaceFile).Expanded(r.expanded).OnClick(toggle).Children(func() { kit.Icon("chevron-right", 15).Style(feedback, s.When(r.expanded, s.Rotate(90))) })
		})
		if r.ParseError != "" {
			ui.Text(safeText(r.ParseError)).Style(s.TextColor(s.Palette.Danger))
		}
		ui.Show(func() bool { return r.failure.Get() != "" }, func() { ui.Text(&r.failure).Style(s.TextColor(s.Palette.Danger)) })
		ui.Show(r.expanded, func() { w.details(r) })
	})
}

func (w *importer) change(r *importRow) string {
	if r.RecommendedAction == model.WorkspaceImportActionInvalid {
		return w.T("sessionsImportWorkspaceInvalidChange")
	}
	c := r.candidate(r.project.Get())
	if r.completed.Get() || c != nil && c.ExactMatch {
		return w.T("sessionsImportWorkspaceUpToDateChange")
	}
	if c == nil {
		return w.count("sessionsImportWorkspaceCreateChange", r.ValidFolderCount)
	}
	add, remove := len(c.AddedFolders), len(c.RemovedFolders)
	if add+remove == 0 {
		return w.T("sessionsImportWorkspaceDiffReorderOnly")
	}
	return w.T("sessionsImportWorkspaceDiffSummary", "add", strconv.Itoa(add), "remove", strconv.Itoa(remove))
}

func (w *importer) target(r *importRow) {
	ids := make([]string, 0, len(r.Candidates)+1)
	labels := map[string]string{}
	for _, c := range r.Candidates {
		ids = append(ids, c.ProjectID)
		key := "sessionsImportWorkspaceTriggerUpdate"
		if c.ExactMatch {
			key = "sessionsImportWorkspaceTriggerExact"
		}
		labels[c.ProjectID] = w.T(key, "name", c.ProjectName) + "   " + w.T("sessionsImportWorkspaceOptionMetaWithSessions", "sessions", strconv.Itoa(c.SessionCount), "overlap", strconv.Itoa(c.OverlapCount), "total", strconv.Itoa(r.ValidFolderCount))
	}
	kit.DialogSelect(r.project, append(ids, ""), func(id string) string {
		if id == "" {
			return w.T("sessionsImportWorkspaceTriggerCreate", "name", cmp.Or(strings.TrimSpace(r.name.Get()), r.DisplayName))
		}
		return labels[id]
	}).Style(s.Width(340), s.MaxWidth(s.Percent(52)), s.Height(32), s.FontSize(12), s.Radius(8)).Label(w.T("sessionsImportWorkspaceColTarget")).Disabled(func() bool { return w.busy() || r.completed.Get() }).OnChange(func() {
		r.failure.Set("")
		r.selected.Set(r.eligible())
		r.expanded.Set(true)
	})
}

func (w *importer) details(r *importRow) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(8, 12), s.Background(s.Palette.Background), s.Radius(8)).Children(func() {
		ui.Text(r.WorkspaceFile).Style(muted).Selectable()
		ui.Show(func() bool { return r.project.Get() == "" && r.RecommendedAction != model.WorkspaceImportActionInvalid }, func() {
			kit.Muted(w.T("sessionsImportWorkspaceDetailRenameLabel"))
			ui.TextInput(r.name).Label(w.T("sessionsImportWorkspaceDetailRenameLabel")).Placeholder(w.T("sessionsImportWorkspaceDetailRenamePlaceholder")).Style(s.Width(s.Fill)).Disabled(func() bool { return w.busy() || r.completed.Get() })
		})
		kit.Muted(w.T("sessionsImportWorkspaceDetailOrderHint"))
		ui.Dynamic(func() {
			c := r.candidate(r.project.Get())
			first := true
			for _, folder := range r.Folders {
				if !folder.Exists {
					continue
				}
				label := folder.Path
				if first {
					label += "   " + w.T("sessionsImportWorkspaceDetailPrimaryTag")
					first = false
				}
				if c != nil && slices.Contains(c.AddedFolders, folder.Path) {
					label += "   + " + w.T("sessionsImportWorkspaceDetailAddedTag")
				}
				ui.Text(label).Selectable()
			}
			if c != nil && len(c.RemovedFolders) > 0 {
				ui.Text(w.count("sessionsImportWorkspaceDetailRemovedTitle", len(c.RemovedFolders))).Style(s.TextColor(s.Palette.Danger))
				ui.Text(strings.Join(c.RemovedFolders, "\n")).Selectable()
			}
		})
		if len(r.MissingFolders) > 0 {
			ui.Text(w.count("sessionsImportWorkspaceDetailMissingTitle", len(r.MissingFolders))).Style(s.TextColor(s.Palette.Warning))
			ui.Text(strings.Join(r.MissingFolders, "\n")).Selectable()
		}
	})
}
