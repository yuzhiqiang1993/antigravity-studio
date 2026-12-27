package sessions

import (
	"cmp"
	"context"
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (v *screen) selectOnly(items []*entry) {
	if v.Private {
		return
	}
	ids := make([]string, len(items))
	for i, e := range items {
		ids[i] = e.ID
	}
	v.batch.Set(true)
	v.selected.Replace(ids...)
}

func (v *screen) selectedItems() []*entry {
	var items []*entry
	for _, e := range v.shown.Peek().items {
		if v.selected.PeekHas(e.ID) {
			items = append(items, e)
		}
	}
	return items
}

// 多资源写入可能在部分落盘后报错。observe 监听写锁释放，成功或失败都重读目录。
func (v *screen) write(status string, work func() error, done func()) {
	if v.Private || v.editing() {
		return
	}
	v.editStatus.Set(v.T(status))
	v.Do(editKey, func() error { return safeError(work()) }, done)
}

func (v *screen) remove(items []*entry, batch bool) {
	if len(items) == 0 || v.Private || v.editing() {
		return
	}
	ids := make([]string, len(items))
	children := 0
	for i, e := range items {
		ids[i] = e.ID
		children += max(e.SubagentCount, e.ActiveSubagentCount)
	}
	title, key := "sessionsDeleteConfirmTitle", "sessionsDeletePrompt"
	if batch {
		title, key = "sessionsBatchDeleteConfirmTitle", "sessionsBatchDeletePrompt"
	}
	detail := v.T(key, "title", clip(v.title(items[0]), 80), "count", strconv.Itoa(len(ids)), "sharedWarning", v.T("sessionsDeleteSharedWarning"))
	if children > 0 {
		detail += "\n" + v.count("sessionsDeleteSubagentsWarning", children)
	}
	label := v.T("sessionsDelete")
	if batch {
		label = v.count("sessionsBatchDeleteConfirmAction", len(ids))
	}
	v.ConfirmDanger(v.T(title), detail, label, func() {
		// 确认期间目录可能刷新，或者会话重新开始工作。旧确认不能越过新的清理保护。
		if v.editing() {
			return
		}
		if !v.stillSelected(items, batch) {
			v.Toast(v.T("sessionsDeleteFailed") + " · " + v.T("sessionsRefresh"))
			v.reload()
			return
		}
		svc := v.Svc
		n := 1
		targets := make(map[string]bool, len(ids))
		for _, id := range ids {
			targets[id] = true
		}
		if !batch {
			v.deleteTitle = clip(v.title(items[0]), 80)
		}
		v.progress.Set(model.SessionDeleteProgress{Phase: model.SessionDeletePhasePreparing, Total: len(targets), Batch: batch})
		v.deleting.Set(targets)
		v.Do(editKey, func() error {
			if !batch {
				return safeError(svc.DeleteSession(ids[0]))
			}
			var err error
			n, err = svc.DeleteSessions(ids)
			return safeError(err)
		}, func() { v.deletedCount = n })
	})
}

func (v *screen) stillSelected(items []*entry, batch bool) bool {
	if v.failed.Peek() || batch && len(items) != v.selected.PeekLen() {
		return false
	}
	byID := make(map[string]*entry, len(items))
	for _, e := range items {
		byID[e.ID] = e
	}
	for _, e := range v.shown.Peek().items {
		old := byID[e.ID]
		if old == nil {
			continue
		}
		if (batch && !v.selected.PeekHas(e.ID)) || e.SubagentCount != old.SubagentCount || e.ActiveSubagentCount != old.ActiveSubagentCount || e.IsPinned != old.IsPinned || e.Title != old.Title {
			return false
		}
		delete(byID, e.ID)
	}
	return len(byID) == 0
}

func (v *screen) moveDialog(panel ui.Element, d *dialog) {
	items := d.items
	if len(items) == 0 {
		return
	}
	key, info := "sessionsBatchMove", v.count("sessionsMoveBatchHint", len(items))
	if len(items) == 1 {
		key = "sessionsMoveWorkspace"
		info = v.T("sessionsMoveCurrentLocation", "workspace", cmp.Or(items[0].WorkspacePath, v.T("sessionsMoveUnassigned")))
	}
	v.dialogHeading(panel, key, 560, info)
	input, selection := ui.NewSignal(""), ui.NewSignal("")
	targetPath := func() string { return cmp.Or(selection.Get(), cleanPath(input.Get())) }
	valid := func() bool {
		value := targetPath()
		return !v.editing() && (filepath.IsAbs(value) || strings.HasPrefix(strings.ToLower(value), "file:/"))
	}
	ui.SearchField(input).Label(v.T("sessionsSelectTargetWorkspace")).OnChange(func() { selection.Set("") }).Placeholder(v.T("sessionsMoveWorkspaceSearchPlaceholder")).Style(s.Width(s.Fill), s.Height(38), s.FontSize(13)).Disabled(v.editing).Focus()
	v.projectList(input, selection, cleanPath(items[0].WorkspacePath), func(key string) {
		if !v.editing() {
			input.Set(path.Base(key))
			selection.Set(key)
		}
	})
	ui.Text(func() string {
		if !valid() {
			return v.T("sessionsMoveAbsolutePath")
		}
		if v.data.Get().counts[targetPath()] == 0 {
			return v.T("sessionsMoveNewPath") + "   " + v.T("sessionsMovePathHint")
		}
		return targetPath()
	}).Style(muted, s.FontSize(11), s.TextColor(kit.TitleColor)).Tooltip(targetPath)
	ui.Row().Style(kit.DialogActions).Children(func() {
		kit.Spacer()
		ui.Button(v.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(v.close)
		ui.PrimaryButton(v.T("commonConfirm")).Style(kit.DialogPrimaryStyle).Disabled(func() bool { return !valid() }).OnClick(func() {
			target := targetPath()
			v.Confirm(v.T(key), info+"\n→ "+target, func() { v.move(d, target) })
		})
	})
}

func (v *screen) move(d *dialog, target string) {
	ctx, svc := v.Ctx, v.Svc
	items := d.items
	results := make([]*service.SessionWorkspaceMoveResult, len(items))
	failures := make([]error, len(items))
	v.write("sessionsMovePending", func() error {
		for i, e := range items {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			results[i], failures[i] = svc.MoveSessionWorkspaceWithStatus(e.ID, target)
		}
		return nil
	}, func() {
		var pending, details []string
		var failed []*entry
		for i, e := range items {
			if err := failures[i]; err != nil {
				failed = append(failed, e)
				details = append(details, v.T("sessionsMoveErrorDetail", "title", v.title(e), "error", safeText(err.Error())))
				continue
			}
			v.selected.Delete(e.ID)
			if r := results[i]; r != nil {
				for _, h := range r.PendingHosts {
					if name := v.hostName(h); !slices.Contains(pending, name) {
						pending = append(pending, name)
					}
				}
				for _, w := range r.Warnings {
					details = append(details, safeText(w))
				}
			}
		}
		if v.action.Peek() == d && len(failed) < len(items) {
			v.close()
		}
		if len(failed) > 0 && len(items) > 1 {
			v.selectOnly(failed)
		}
		n := len(items) - len(failed)
		key := "sessionsMoveWorkspaceSuccess"
		if n > 1 {
			key = "sessionsBatchMoveSuccess"
		}
		if len(failed) > 0 {
			key = "sessionsBatchMovePartial"
		}
		message := v.T(key, "count", strconv.Itoa(n), "success", strconv.Itoa(n), "failed", strconv.Itoa(len(failed)), "folder", target)
		if len(pending) > 0 {
			message += "\n" + v.T("sessionsMovePendingHostHint", "hosts", strings.Join(pending, " / "))
		}
		if len(details) > 0 {
			message += "\n" + clip(strings.Join(details, "\n"), 420)
		}
		if n == 0 {
			v.Error(errors.New(message))
		} else {
			v.Toast(message)
		}
	})
}

func (v *screen) handoffDialog(panel ui.Element, d *dialog) {
	e := d.items[0]
	key, submit, target := "sessionsHandoffTitleToCLI", "sessionsHandoffSubmitCLI", model.SessionHandoffTargetCLI
	if e.toApp() {
		key, submit, target = "sessionsHandoffTitleToApp", "sessionsHandoffSubmitApp", model.SessionHandoffTargetSharedApp
	}
	v.dialogHeading(panel, key, 540, v.T("sessionsHandoffSubtitle"))
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(2), s.Background(s.Palette.Surface), s.Radius(12)).Children(func() {
		ui.Text(v.T("sessionsHandoffSourceLabel")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Text(v.title(e)).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true)).Tooltip(v.title(e))
		info := shortID(e.ID)
		if e.WorkspaceName != "" {
			info += " · " + e.WorkspaceName
		}
		ui.Text(info).Style(mono, s.FontSize(11), s.TextColor(tertiary))
	})
	result := ui.NewSignal[*model.SessionHandoffResult](nil)
	ui.Show(func() bool { return result.Get() == nil }, func() {
		project := ui.NewSignal("")
		if e.toApp() {
			v.projectChoices(d, project)
		}
		title := ui.NewSignal(editableTitle(e.Title))
		kit.Muted(v.T("sessionsHandoffNewTitleLabel"))
		ui.TextInput(title).Label(v.T("sessionsHandoffNewTitleLabel")).Placeholder(v.T("sessionsHandoffNewTitlePlaceholder")).Style(s.Width(s.Fill), s.Height(36), s.FontSize(13)).Disabled(v.editing)
		ui.Row().Style(kit.DialogActions).Children(func() {
			kit.Spacer()
			ui.Button(v.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(v.close)
			ui.PrimaryButton(func() string {
				if v.editing() {
					return v.T("sessionsHandoffSubmitting")
				}
				return v.T(submit)
			}).Style(kit.DialogPrimaryStyle).Disabled(v.editing).OnClick(func() {
				req := model.SessionHandoffRequest{SessionID: e.ID, Target: target, TargetProjectID: project.Peek(), NewTitle: strings.TrimSpace(title.Peek())}
				svc := v.Svc
				failure := errors.New(v.T("sessionsHandoffFailed"))
				var res *model.SessionHandoffResult
				v.write("sessionsHandoffSubmitting", func() error {
					var err error
					res, err = svc.HandoffSession(req)
					if err == nil && res == nil {
						return failure
					}
					return err
				}, func() {
					if v.action.Peek() == d {
						result.Set(res)
					} else {
						v.Toast(v.handoffStatus(res))
					}
				})
			})
		})
	}, func() { v.handoffResult(result.Peek()) })
}

func (v *screen) projectChoices(d *dialog, chosen *ui.Signal[string]) {
	svc := v.Svc
	items := ui.NewSignalFunc([]model.SessionHandoffProjectOption(nil), nil)
	var projects []model.SessionHandoffProjectOption
	v.Load("sessions.handoff.projects", func() error { projects = svc.ListSessionHandoffProjects(); return nil }, func(err error) {
		if v.action.Peek() != d {
			return
		}
		if err != nil {
			v.Error(err)
			return
		}
		items.Set(projects)
		path := cleanPath(d.items[0].WorkspacePath)
		for _, p := range projects {
			if path != "" && slices.ContainsFunc(p.Folders, func(dir string) bool { return strings.EqualFold(cleanPath(dir), path) }) {
				chosen.Set(p.ProjectID)
				break
			}
		}
	})
	kit.Muted(v.T("sessionsHandoffTargetProjectLabel"))
	ui.Dynamic(func() {
		ids := []string{""}
		labels := map[string]string{"": v.T("sessionsHandoffProjectKeepOrigin")}
		paths := map[string]string{}
		for _, p := range items.Get() {
			ids = append(ids, p.ProjectID)
			labels[p.ProjectID] = p.ProjectName + "   " + v.T("sessionsHandoffProjectMeta", "folders", strconv.Itoa(len(p.Folders)), "sessions", strconv.Itoa(p.SessionCount))
			paths[p.ProjectID] = strings.Join(p.Folders, "\n")
		}
		kit.DialogSelect(chosen, ids, func(id string) string { return labels[id] }).Style(s.Width(s.Fill)).Label(v.T("sessionsHandoffTargetProjectLabel")).Tooltip(func() string { return paths[chosen.Get()] }).Disabled(v.editing)
	})
}

func (v *screen) handoffStatus(r *model.SessionHandoffResult) string {
	if r.Target == model.SessionHandoffTargetCLI {
		return v.T("sessionsHandoffSuccessCLI")
	}
	if r.NeedsHostReload || r.LiveDelivered == 0 {
		return v.T("sessionsHandoffSuccessAppReload")
	}
	return v.T("sessionsHandoffSuccessAppLive")
}

func (v *screen) handoffResult(r *model.SessionHandoffResult) {
	ui.Text(v.handoffStatus(r)).Style(s.TextColor(s.Palette.Success))
	kit.Toolbar(func() {
		kit.Muted(v.T("sessionsHandoffNewIdLabel"))
		ui.Text(r.NewSessionID).Selectable()
		ui.Button(v.T("commonCopy")).OnClick(func() { v.copy(r.NewSessionID) })
	})
	if r.ProjectName != "" {
		kit.Muted(r.ProjectName)
	}
	if r.CLICommand != "" {
		kit.Muted(v.T("sessionsHandoffCLICommandLabel"))
		ui.Text(safeText(r.CLICommand)).Selectable()
		ui.Button(v.T("sessionsHandoffCopyCommand")).Disabled(safeText(r.CLICommand) != r.CLICommand).OnClick(func() { v.copy(r.CLICommand) })
	}
	ui.Button(v.T("sessionsHandoffDoneClose")).Style(kit.DialogOutlineStyle, s.AlignSelf(s.End)).OnClick(v.close)
}

func safeError(err error) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	return errors.New(clip(safeText(err.Error()), 400))
}
