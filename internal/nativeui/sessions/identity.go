package sessions

import (
	"cmp"
	"fmt"
	"path"
	"runtime"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (v *screen) hostName(source string) string {
	switch source {
	case "":
		return v.T("commonAll")
	case model.SessionSourceStandaloneApp, "app":
		return v.T("usageSourceApp")
	case model.SessionSourceIDE:
		return v.T("usageSourceIde")
	case model.SessionSourceCLI:
		return v.T("usageSourceCli")
	case model.SessionSourceVSCode, "extension":
		return v.T("usageSourceVsCode")
	}
	return v.T("sessionsSourceUnknown")
}

func (v *screen) sources(e *entry) string {
	var labels []string
	for _, h := range e.sources {
		label := v.hostName(h)
		if slices.Contains(e.SourceInferredHosts, h) || e.SourceInferredHosts == nil && e.SourceInferred {
			label += " *"
		}
		labels = append(labels, label)
	}
	if len(labels) == 0 || len(e.SourceHosts) > len(labels) {
		labels = append(labels, v.T("sessionsSourceUnknown"))
	}
	return strings.Join(labels, " / ")
}

func (v *screen) contextInfo(e *entry) string {
	fmtFull := func(n int64) string { return kit.FormatTokenWithCompact(v.Lang, n) }
	parts := []string{v.T("sessionsCumulativeTokens", "tokens", fmtFull(e.TotalTokens))}
	if !v.Private && e.LastModelID != "" {
		parts = append(parts, safeText(e.LastModelID))
	}
	if e.limit > 0 {
		parts = append(parts, v.T("modelsContextUsed", "used", fmtFull(e.ContextTokens), "limit", fmtFull(e.limit)))
	}
	if b := e.ContextBreakdown; b != nil {
		for i, n := range []int64{b.SystemPromptTokens, b.ToolsTokens, b.MessagesTokens, b.McpTokens, b.SkillsTokens} {
			label := []string{"modelsContextSystemPrompt", "modelsContextTools", "modelsContextMessages", "modelsContextMcp", "modelsContextSkills"}[i]
			parts = append(parts, fmt.Sprintf("%s   %s", v.T(label), fmtFull(n)))
		}
	}
	return strings.Join(parts, "\n")
}

func (v *screen) copy(text string) {
	if v.Private || text == "" {
		return
	}
	kit.WriteClipboardThen(ui.Current(), text, func(err error) {
		if err != nil {
			v.Toast(v.T("commonCopyFailed"))
			return
		}
		v.Toast(v.T("commonCopied"))
	})
}

func (v *screen) menu(m *ui.Menu, e *entry) {
	if v.Private || v.batch.Peek() || v.editing() {
		return
	}
	m.Style(s.Background(kit.PopupSurface()))
	pin, handoff := "sessionsTogglePin", "sessionsHandoffToCLI"
	if e.IsPinned {
		pin = "sessionsUnpin"
	}
	if e.toApp() {
		handoff = "sessionsHandoffToApp"
	}
	m.Item(v.T(pin)).OnClick(func() { v.pin(e) })
	m.Item(v.T("modelsContextMessages")).OnClick(func() { v.open("messages", e) })
	m.Item(v.T("sessionsRenameAiHint")).OnClick(func() { v.open("rename", e) })
	m.Item(v.T("sessionsMoveWorkspace")).OnClick(func() { v.open("move", e) })
	m.Item(v.T(handoff)).OnClick(func() { v.open("handoff", e) })
	m.Separator()
	m.Item(v.T("sessionsCopySessionId")).OnClick(func() { v.copy(e.ID) })
	dir := cmp.Or(e.BrainPath, e.WorkspacePath)
	m.Item(v.T("sessionsOpenWorkspace")).Disabled(dir == "").OnClick(func() { v.reveal(dir) })
	m.Separator()
	m.Item(v.T("sessionsDelete")).Danger().OnClick(func() { v.remove([]*entry{e}, false) })
}

func (v *screen) reveal(dir string) {
	svc := v.Svc
	v.Do("sessions.reveal", func() error { return safeError(svc.RevealInFileManager(dir)) }, nil)
}

func (v *screen) pin(e *entry) {
	svc, id := v.Svc, e.ID
	v.write("commonSaving", func() error { return svc.TogglePinSession(id) }, nil)
}

func (v *screen) rowActions(e *entry, menu func(*ui.Menu), active func() bool) {
	if v.Private {
		return
	}
	ui.Show(func() bool { return v.deleting.Get()[e.ID] }, func() {
		ui.Row().Style(s.Height(24), s.Gap(4), s.PaddingX(8), s.Align(s.Center), s.FontSize(11), s.Radius(12), s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.1))).Children(func() {
			kit.Icon("loader-circle", 11).Style(spin())
			ui.Text(v.T("sessionsDeleting"))
		})
	}, func() {
		ui.Show(func() bool { return !v.batch.Get() && !v.editing() }, func() {
			label := v.T("sessionsActions")
			show := func() bool { return active() && !v.compact(564) }
			open := ui.NewSignal(false)
			opts := dropdown(164)
			opts.Open = open
			more := ui.ButtonBase().Style(iconAction, s.Width(24), s.Height(24), s.Radius(6)).Label(label).Tooltip(label).Children(func() {
				kit.Icon("ellipsis", 14).Style(s.Opacity(.75))
			}).PopoverMenuButton(menu, opts)
			more.Hidden(func() bool { return !open.Get() && !more.Focused() && show() })
			ui.Show(func() bool { return !open.Get() && !more.Focused() && show() }, func() { v.dock(e) })
		})
	})
}

func (v *screen) dock(e *entry) {
	ui.Row().Style(s.Align(s.Center), s.Height(24), s.Gap(2), s.Radius(8), s.PaddingX(4), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.6)), s.Background(high), shadow).Children(func() {
		action := func(key string, fn func()) ui.Element {
			return ui.ButtonBase().Style(iconAction).Label(v.T(key)).Tooltip(v.T(key)).OnClick(fn)
		}
		pin := "sessionsTogglePin"
		if e.IsPinned {
			pin = "sessionsUnpin"
		}
		action(pin, func() { v.pin(e) }).Style(s.When(e.IsPinned, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.08)))).Children(func() { kit.Icon("pin", 13) })
		action("sessionsMoveWorkspace", func() { v.open("move", e) }).Children(func() { kit.Icon("folder-input", 13) })
		if e.toApp() {
			action("sessionsHandoffToApp", func() { v.open("handoff", e) }).Children(func() { kit.Icon("monitor-up", 13) })
		} else {
			action("sessionsHandoffToCLI", func() { v.open("handoff", e) }).Children(func() { kit.Icon("terminal", 13) })
		}
		action("sessionsRenameAiHint", func() { v.open("rename", e) }).Children(func() { kit.Icon("pencil", 13) })
		action("modelsContextMessages", func() { v.open("messages", e) }).Children(func() { kit.Icon("message-circle", 13) })
		dir := cmp.Or(e.BrainPath, e.WorkspacePath)
		action("sessionsOpenWorkspace", func() { v.reveal(dir) }).Disabled(dir == "").Children(func() { kit.Icon("external-link", 13) })
		ui.Box().Style(s.Height(12), s.Width(1), s.MarginX(2), s.Background(s.Palette.Border.Alpha(.75)))
		action("sessionsDelete", func() { v.remove([]*entry{e}, false) }).Style(s.Hover(s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.09)))).Children(func() { kit.Icon("trash-2", 13) })
	})
}

func (v *screen) identity(e *entry, grouped bool, narrow func() bool) {
	ui.Row().Style(grow, s.Align(s.Center), s.Gap(6), s.Height(19), s.FontSize(11.5), s.TextColor(secondary), s.Overflow(s.Clip), s.When(narrow, s.Width(s.Fill), s.Grow(0))).Children(func() {
		dot := func() { ui.Text("·").Style(s.TextColor(s.Palette.TextMuted), s.Opacity(.6)) }
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(32), s.Overflow(s.Clip)).Tooltip(v.sources(e)).Children(func() {
			for i, h := range e.sources {
				if i > 0 {
					dot()
				}
				switch h {
				case model.SessionSourceStandaloneApp:
					kit.Icon("app-window", 12)
				case model.SessionSourceCLI:
					kit.Icon("terminal", 12)
				case model.SessionSourceIDE:
					kit.Icon("laptop", 12)
				case model.SessionSourceVSCode:
					kit.Icon("code-xml", 12)
				}
				ui.Text(v.hostName(h)).Style(s.SingleLine(true), s.FontWeight(s.Medium), s.MinWidth(0))
			}
			if len(e.sources) == 0 || len(e.SourceHosts) > len(e.sources) {
				ui.Text(v.T("sessionsSourceUnknown")).Style(s.SingleLine(true))
			}
		})
		if e.SourceDetectionIncomplete {
			dot()
			kit.Icon("triangle-alert", 11).Style(s.TextColor(warnText))
			ui.Text(v.T("sessionsSourceIncompleteBadge")).Style(s.TextColor(warnText), s.SingleLine(true))
		}
		if v.Private {
			return
		}
		if !grouped {
			dot()
			workspace := cmp.Or(e.WorkspaceName, cleanPath(e.WorkspacePath), v.T("sessionsGeneralWorkspace"))
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.MaxWidth(300), s.When(func() bool { return v.compact(964) }, s.MaxWidth(240))).Children(func() {
				kit.Icon("folder", 12).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(path.Base(workspace)).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(cmp.Or(strings.Join(e.paths, "\n"), workspace))
				if e.WorkspacePath != "" {
					v.pathActions(e.WorkspacePath, 11)
				}
			})
		}
		dot()
		v.idButton(e.ID, e.BrainPath)
	})
}

// 异步剪贴板回调及延迟清除只属于触发它的可见行。
func (v *screen) copyFeedback(text string, delay time.Duration) (*ui.Signal[bool], func()) {
	copied := ui.NewSignal(false)
	var cancel func()
	var seq int
	ui.OnCleanup(func() {
		seq++
		if cancel != nil {
			cancel()
		}
	})
	return copied, func() {
		if v.Private || text == "" {
			return
		}
		seq++
		version := seq
		if cancel != nil {
			cancel()
		}
		win := ui.Current()
		kit.WriteClipboardThen(win, text, func(err error) {
			if version != seq {
				return
			}
			copied.Set(err == nil)
			if err != nil {
				v.Toast(v.T("commonCopyFailed"))
				return
			}
			cancel = win.After(delay, func() { copied.Set(false) })
		})
	}
}

func (v *screen) pathActions(dir string, size int) {
	if v.Private || dir == "" {
		return
	}
	reveal := "usageWbProjectRevealLinux"
	switch runtime.GOOS {
	case "darwin":
		reveal = "usageWbProjectRevealMac"
	case "windows":
		reveal = "usageWbProjectRevealWindows"
	}
	copied, copyPath := v.copyFeedback(dir, 1800*time.Millisecond)
	style := s.Of(iconAction, s.Width(size+8), s.Height(size+8), s.Radius(6), s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.1))))
	ui.Row().Style(s.Gap(2), s.NoShrink(true), s.When(size == 11, s.Opacity(.65), s.GroupHover(s.Opacity(1)), s.FocusWithin(s.Opacity(1)), feedback)).Children(func() {
		ui.ButtonBase().Label(v.T("usageWbProjectCopyPath")).Tooltip(func() string {
			if copied.Get() {
				return v.T("usageWbProjectPathCopied")
			}
			return v.T("usageWbProjectCopyPath")
		}).Style(style).OnClick(copyPath).Children(func() {
			ui.Show(copied, func() { kit.Icon("check", size).Style(s.TextColor(success)) }, func() { kit.Icon("copy", size) })
		})
		ui.ButtonBase().Label(v.T(reveal)).Tooltip(v.T(reveal)).Style(style).OnClick(func() { v.reveal(dir) }).Children(func() { kit.Icon("folder-open", size) })
	})
}

func (v *screen) idButton(id, dir string) { v.copyID(id, dir, false) }

func (v *screen) copyID(id, dir string, agent bool) {
	if v.Private || id == "" {
		return
	}
	text, caption, duration := id, "#"+shortID(id), 1800*time.Millisecond
	if dir != "" {
		text = v.T("sessionsCopyWithPath", "id", id, "path", dir)
	}
	if agent {
		caption = shortID(id)
		duration = 1200 * time.Millisecond
	}
	copied, trigger := v.copyFeedback(text, duration)
	label := v.T("sessionsCopySessionId")
	b := ui.ButtonBase().Label(label).Tooltip(func() string {
		if copied.Get() {
			return ""
		}
		return label + "\n" + id
	}).OnClick(trigger).Style(mono, s.FontSize(11), s.Gap(4), s.Height(19), s.Radius(4), s.PaddingX(4), s.MinWidth(74), s.TextColor(s.Palette.TextMuted), feedback,
		s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.08))), s.Pressed(s.Scale(.95)), s.When(agent, s.MinWidth(0), s.FontSize(10)), s.When(copied, s.FontWeight(s.Semibold), s.TextColor(success), s.Background(success.Alpha(.09))))
	if !agent {
		b.Style(pop(func() string {
			if copied.Get() {
				return id
			}
			return ""
		}, 1.08))
	}
	b.Children(func() {
		if agent {
			kit.Icon("copy", 10)
		}
		ui.Text(func() string {
			if copied.Get() {
				return v.T("sessionsIdCopied")
			}
			return caption
		}).Style(s.SingleLine(true))
		if !agent {
			ui.Show(copied, func() { kit.Icon("check", 11) }, func() { kit.Icon("copy", 10).Style(s.Opacity(.6), s.GroupHover(s.Opacity(.9)), feedback) })
		}
	})
}
