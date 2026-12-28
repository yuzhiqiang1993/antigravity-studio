package customize

import (
	"errors"
	"maps"
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var packIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func validID(id string) bool {
	return packIDPattern.MatchString(id) && !strings.HasSuffix(id, ".agtheme") && !strings.Contains(id, "--") && strings.TrimRight(id, "-._") == id
}

// 只有确切引用已安装包的原版预览才允许跳过写盘。旧包按目录名的回退匹配不足以激活。
func (e *workbench) target(d *draft) (card, string) {
	c := e.original
	if d.dirty {
		return c, ""
	}
	if d.SourceType == plugin {
		return c, d.SourcePackID
	}
	if d.SourceType == community {
		themes := e.cloud.Get().Themes
		for i := range themes {
			it := &themes[i]
			if it.ID == c.PackID && (c.UID == "" || it.UID == c.UID) {
				c.remote = it
				c.HasUpdate = it.HasUpdate
				c.InstalledInApp = it.InstalledInApp
				break
			}
		}
		if !c.HasUpdate {
			return c, c.installedID()
		}
	}
	if d.SourceType == model.ThemeSourcePack && !c.HasUpdate && c.UID != "" && !strings.HasPrefix(c.UID, "local/") {
		for _, p := range e.local.Get().Packs {
			if p.Source == plugin && p.UID == c.UID && p.PackID == c.PackID {
				return c, p.PackID
			}
		}
	}
	return c, ""
}

func (e *workbench) saveButtons() {
	d := e.doc.Get()
	c, id := e.target(d)
	primary, secondary := e.T("themeWorkbenchSaveAndApply"), e.T("themeWorkbenchSaveOnly")
	switch {
	case d.dirty:
	case id != "":
		primary, secondary = e.T("hostThemeApplyBtn"), ""
	case c.HasUpdate:
		primary, secondary = e.T("themeWorkbenchUpdateAndApply"), e.installText(c)
	default:
		primary, secondary = e.T("themeWorkbenchInstallAndApply"), e.T("themeWorkbenchInstallOriginal")
	}
	if !d.dirty && d.SourceType == plugin {
		outline("download", e.T("hostThemeExportArchive"), func() { e.export(plugin, d.SourcePackID) }).Disabled(e.busy).Style(s.Height(32))
	}
	if secondary != "" {
		outline("", secondary, func() { e.save(false) }).Disabled(e.busy).Style(s.Height(32))
	}
	ui.PrimaryButton(func() string {
		if e.Busy(writeKey) {
			return e.T("commonSaving")
		}
		return primary
	}).Disabled(e.busy).OnClick(func() { e.save(true) }).Style(compactButton, kit.PrimaryFillStyle(), s.Height(32), s.Padding(0, 12))
}

func (e *workbench) save(apply bool) {
	if issue := e.sourceIssue.Peek(); issue != "" {
		e.Toast(issue)
		return
	}
	d := e.doc.Peek()
	if d.dirty && !validID(d.PackID) {
		e.Toast(e.T("themeWorkbenchPackId"))
		return
	}
	if strings.TrimSpace(d.Manifest.DisplayName) == "" {
		e.Toast(e.T("themeWorkbenchDisplayName"))
		return
	}
	if d.dirty {
		for _, v := range d.Variants {
			if issue := invalidVariant(v); issue != "" {
				e.Toast(e.T("themeWorkbenchSaveFailed", "error", e.mode(v.Mode)+" · "+issue))
				return
			}
		}
	}
	c, id := e.target(d)
	mode := d.Variants[e.variant.Peek()].Mode
	if e.follow.Peek() {
		mode = ""
	}
	run := func() { e.persist(d, c, id, mode, apply) }
	if d.dirty && d.SourceType == plugin && d.PackID == d.SourcePackID {
		title := e.T("themeWorkbenchSaveOnly")
		if apply {
			title = e.T("themeWorkbenchSaveAndApply")
		}
		e.Confirm(title, d.Manifest.DisplayName+" · "+d.PackID, run)
	} else if !d.dirty && id == "" && (c.InstalledInApp || c.HasUpdate) {
		e.Confirm(e.installText(c), c.title(), run)
	} else {
		run()
	}
}

func (e *workbench) persist(d *draft, c card, id, mode string, apply bool) {
	svc, ctx, req := e.Svc, e.Ctx, d.SaveThemePackDraftRequest
	var result model.ThemeActivateHostResult
	var activationErr error
	written := d.dirty || id == ""
	e.Do(writeKey, func() error {
		if d.dirty {
			r, err := svc.SaveThemePackDraft(req)
			if err != nil {
				return err
			}
			id = r.PackID
		} else if id == "" {
			var err error
			id, err = installPack(svc, c)
			if err != nil {
				return err
			}
		}
		if apply && ctx.Err() == nil {
			result, activationErr = svc.ActivateHostTheme(plugin, id, mode)
			if !written {
				return activationErr
			}
		}
		return nil
	}, func() {
		if written && d == e.doc.Peek() {
			saved := *d
			saved.dirty = false
			saved.SourceType = plugin
			saved.SourcePackID = id
			saved.PackID = id
			saved.Manifest.Name = id
			maps.Copy(e.sources, saved.InlineWallpapers)
			saved.InlineWallpapers = map[string]string{}
			e.original = card{ThemePackSummary: model.ThemePackSummary{Source: plugin, PackID: id, DisplayName: saved.Manifest.DisplayName, InstalledInApp: true}}
			e.history = nil
			e.doc.Set(&saved)
			e.resetControls()
		}
		switch {
		case activationErr != nil:
			msg := activationErr.Error()
			if e.Private {
				msg = e.T("commonError")
			}
			e.Toast(e.T("themeWorkbenchSavedApplyFailed", "error", msg))
		case apply:
			e.activated(d.Manifest.DisplayName, result)
		case d.dirty:
			e.Toast(e.T("hostThemeSaveSuccess"))
		case c.HasUpdate:
			e.Toast(e.T("hostThemeUpdateSuccess"))
		default:
			e.Toast(e.T("hostThemeInstallSuccess"))
		}
		e.refresh(false)
	})
}

func invalidVariant(v model.EditableThemeVariant) string {
	if strings.TrimSpace(v.ID) == "" {
		return "id"
	}
	if strings.TrimSpace(v.Label) == "" {
		return "label"
	}
	if v.Mode != "light" && v.Mode != "dark" {
		return "mode"
	}
	for _, syntax := range []bool{false, true} {
		for i, field := range fields(&v, syntax) {
			if !syntax && i < 5 && strings.TrimSpace(*field.value) == "" {
				return field.key
			}
			if *field.value != "" && !validColor(*field.value, !syntax && i < 5) {
				return field.key
			}
		}
	}
	for _, slot := range slots {
		wp := *wallSlot(&v.Wallpapers, slot)
		if wp == nil {
			continue
		}
		if wp.Src == "" || wp.Rendering != "" && wp.Rendering != "auto" && wp.Rendering != "pixelated" {
			return slot
		}
		for _, a := range []float64{wp.Opacity, wp.OpacityDefault, wp.OpacityStrong} {
			if a < 0 || a > 1 {
				return slot
			}
		}
	}
	return ""
}

func (e *workbench) copyJSON(text string) {
	kit.WriteClipboardThen(ui.Current(), text, func(err error) {
		if err != nil {
			e.Error(errors.New(e.T("commonCopyFailed")))
			return
		}
		e.Toast(e.T("themeWorkbenchJsonCopied"))
	})
}
