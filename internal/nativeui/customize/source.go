package customize

import (
	"encoding/json"
	"maps"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var sourceField = s.Of(s.Width(s.Fill), s.FontSize(12), s.Radius(8), s.Padding(6, 10), s.BorderColor(s.Palette.Border), s.Background(func() s.Color { return kit.Colors().Surface }), s.Focused(s.BorderColor(s.Palette.Accent)))

func (e *workbench) sourcePanel() {
	d := e.doc.Peek()
	ui.Column().Style(s.Radius(12), s.Padding(12), s.Gap(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7))).Children(func() {
		ui.Text(e.T("themeWorkbenchMetaTitle")).Style(kit.MutedStyle, s.FontWeight(s.Semibold), s.FontSize(11))
		id := ui.NewSignal(d.PackID)
		ui.Watch(func() string { return e.doc.Get().PackID }, func(value, _ string) { id.Set(value) })
		ui.Column().Style(s.Gap(4)).Children(func() {
			kit.Muted(e.T("themeWorkbenchPackId"))
			ui.TextInput(id).Label(e.T("themeWorkbenchPackId")).OnChange(func() {
				e.change("id", func(d *draft, _ *model.EditableThemeVariant) { d.identify(strings.TrimSpace(id.Peek())) })
			}).Style(sourceField, s.Font("monospace"), s.When(func() bool { return !validID(id.Get()) }, s.BorderColor(s.Palette.Danger)))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			if !e.Private {
				e.metaField("themeWorkbenchAuthor", d.Manifest.AuthorName)
			}
			e.metaField("themeWorkbenchVersion", d.Manifest.Version)
		})
		if !e.Private {
			e.metaField("themeWorkbenchAuthorUrl", d.Manifest.AuthorURL)
			e.metaField("themeWorkbenchDesc", d.Manifest.Description)
		}
	})
	if !e.Private {
		e.sourceEditor()
	}
}

func (e *workbench) metaField(key, value string) {
	val, label := ui.NewSignal(value), e.T(key)
	change := func() {
		e.change(key, func(d *draft, _ *model.EditableThemeVariant) {
			switch key {
			case "themeWorkbenchVersion":
				d.Manifest.Version = val.Peek()
			case "themeWorkbenchAuthor":
				d.Manifest.AuthorName = val.Peek()
			case "themeWorkbenchAuthorUrl":
				d.Manifest.AuthorURL = val.Peek()
			case "themeWorkbenchDesc":
				d.Manifest.Description = val.Peek()
				d.Manifest.I18n = maps.Clone(d.Manifest.I18n)
				for lang, entry := range d.Manifest.I18n {
					entry.Description = ""
					d.Manifest.I18n[lang] = entry
				}
			}
		})
	}
	pair := key == "themeWorkbenchAuthor" || key == "themeWorkbenchVersion"
	ui.Column().Style(s.Gap(4), s.When(pair, s.Grow(1), s.Width(0))).Children(func() {
		ui.Text(label).Style(kit.MutedStyle, s.FontSize(11))
		if key == "themeWorkbenchDesc" {
			ui.TextArea(val).Label(label).OnChange(change).Style(sourceField, s.Height(52)).Scrollbars(false)
			return
		}
		ui.TextInput(val).Label(label).OnChange(change).Style(sourceField, s.When(key != "themeWorkbenchAuthor", s.Font("monospace")))
	})
}

// 编辑外部主题文件的 JSON，排除仅属于服务传输结构的 file_name。
type variantFile struct {
	ID         string                    `json:"id"`
	Label      string                    `json:"label"`
	Mode       string                    `json:"mode"`
	Seeds      model.ThemeSeeds          `json:"seeds"`
	Syntax     model.ThemeSyntax         `json:"syntax"`
	Wallpapers model.ThemeWallpapersSpec `json:"wallpapers"`
	Studio     *model.ThemeStudioOptions `json:"studio,omitempty"`
}

func sourceJSON(v model.EditableThemeVariant) string {
	buf, _ := json.MarshalIndent(variantFile{v.ID, v.Label, v.Mode, v.Seeds, v.Syntax, v.Wallpapers, v.Studio}, "", "  ")
	return string(buf)
}

// 未通过校验的输入只保存在文本框里，重建控件前先让用户决定是否丢弃。
func (e *workbench) beforeSourceChange(change func()) {
	if issue := e.sourceIssue.Peek(); issue != "" {
		e.ConfirmDanger(e.T("providerDiscardConfirmTitle"), e.T("themeWorkbenchJsonTitle")+" · "+issue, e.T("commonReset"), change)
		return
	}
	change()
}

// 仅将完整合法的变体写回草稿，输入过程保留光标，切换变体或撤销由上层重建控件。
func (e *workbench) sourceEditor() {
	before := e.current()
	title := e.T("themeWorkbenchJsonTitle")
	expanded, raw := ui.NewSignal(false), ui.NewSignal(sourceJSON(before))
	ui.OnCleanup(func() { e.sourceIssue.Set("") })
	var applied *draft
	ui.Watch(e.doc.Get, func(d, _ *draft) {
		if d != applied && e.sourceIssue.Peek() == "" {
			raw.Set(sourceJSON(e.current()))
		}
	})
	edit := func() {
		wasReadOnly := e.doc.Peek().readOnly
		e.sourceIssue.Set(e.editSource(raw.Peek()))
		applied = e.doc.Peek()
		if wasReadOnly && !applied.readOnly {
			raw.Set(sourceJSON(e.current()))
		}
	}
	copyText := func() { e.copyJSON(raw.Peek()) }
	kit.Toolbar(func() {
		ui.Text(title+" ("+before.FileName+")").Style(kit.MutedStyle, s.Grow(1), s.Width(0), s.SingleLine(true), s.FontSize(11), s.FontWeight(s.Semibold)).TooltipTruncated()
		action("copy", e.T("themeWorkbenchCopyJson"), copyText).Style(s.FontSize(11), s.TextColor(s.Palette.Accent))
		kit.IconButton("maximize-2", title+" …", func() { expanded.Set(true) }).Style(s.Size(24))
	})
	area := s.Of(sourceField, s.Radius(12), s.Font("monospace"), s.FontSize(11), s.LineHeight(1.625), s.Padding(12), s.When(func() bool { return e.sourceIssue.Get() != "" }, s.BorderColor(s.Palette.Danger)))
	showError := func() {
		ui.Show(func() bool { return e.sourceIssue.Get() != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(e.sourceIssue).Role(ui.RoleAlert).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.Danger), s.MaxLines(3)).TooltipTruncated()
				kit.DialogQuietButton(e.T("commonReset"), "rotate-ccw", func() {
					e.beforeSourceChange(func() { raw.Set(sourceJSON(e.current())); e.sourceIssue.Set("") })
				})
			})
		})
	}
	showError()
	ui.TextArea(raw).Label(title).OnChange(edit).Style(area, s.Height(310)).Scrollbars(false)
	ui.Dialog(expanded, func(panel ui.Element) {
		closeDialog := func() { expanded.Set(false) }
		kit.StyleDialogPanel(panel, title, 700, .92).Style(s.Height(570))
		kit.DialogHeader(kit.DialogSpec{Title: title, Subtitle: before.FileName, Icon: "code", CloseLabel: e.T("commonClose"), OnClose: closeDialog})
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(8), s.Padding(0, 24, 14)).Children(func() {
			ui.TextArea(raw).Label(title).OnChange(edit).Style(area, s.Grow(1), s.MinHeight(0), s.FontSize(13)).Scrollbars(false).Focus()
			showError()
		})
		kit.DialogFooter(true, func() {
			kit.DialogQuietButton(e.T("themeWorkbenchCopyJson"), "copy", copyText)
			kit.DialogOutlineButton(e.T("commonClose"), "", closeDialog)
		})
	})
}

func (e *workbench) editSource(raw string) string {
	before := e.current()
	var file variantFile
	parser := json.NewDecoder(strings.NewReader(raw))
	parser.DisallowUnknownFields()
	if !json.Valid([]byte(raw)) || parser.Decode(&file) != nil {
		return e.T("themeWorkbenchInvalidJson")
	}
	v := model.EditableThemeVariant{FileName: before.FileName, ID: file.ID, Label: file.Label, Mode: file.Mode, Seeds: file.Seeds, Syntax: file.Syntax, Wallpapers: file.Wallpapers, Studio: file.Studio}
	if bad := invalidVariant(v); bad != "" {
		return e.T("themeWorkbenchInvalidJson") + " · " + bad
	}
	for _, slot := range slots {
		if wp := *wallSlot(&v.Wallpapers, slot); wp != nil && e.data(wp.Src) == "" {
			return e.T("themeImgReadFailed") + " · " + slot
		}
	}
	if sourceJSON(v) == sourceJSON(before) {
		return ""
	}
	e.change("json", func(_ *draft, current *model.EditableThemeVariant) {
		if v.ID == before.ID {
			v.ID = current.ID
		}
		if v.Label == before.Label {
			v.Label = current.Label
		}
		*current = v
	})
	return ""
}

func (e *workbench) current() model.EditableThemeVariant {
	return e.doc.Peek().Variants[e.variant.Peek()]
}
