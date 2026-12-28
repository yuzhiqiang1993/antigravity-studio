package settings

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (e *editor) blueprintText(onlyModified bool) string {
	items := e.entries()
	var lines []string
	count := 0
	for _, item := range items {
		if onlyModified && !item.modified {
			continue
		}
		count++
		val := item.current
		if e.Private {
			val = e.Mask(val)
		}
		lines = append(lines, item.key+" = "+val)
	}
	header := "# Antigravity Studio Config (" + strconv.Itoa(count) + ")"
	if len(lines) == 0 {
		lines = append(lines, "# "+e.T("settingsModifiedEmpty"))
	}
	return strings.Join(append([]string{header}, lines...), "\n")
}

func (e *editor) copyBlueprintSummary() {
	txt := e.blueprintText(true)
	kit.WriteClipboardThen(ui.Current(), txt, func(err error) {
		if err != nil {
			e.Toast(e.T("commonCopyFailed"))
		} else {
			e.Toast(e.T("settingsAiBlueprintCopied"))
		}
	})
}

func (e *editor) controlPromptID() string {
	switch e.tab.Peek() {
	case networkTab:
		return "network"
	case dataTab:
		return "pricing"
	case aboutTab:
		return "changelog"
	default:
		return "settings"
	}
}

func (e *editor) aiBlueprintDialog() {
	mode := ui.NewSignal(0)
	ui.Dialog(e.aiBlueprintOpen, func(panel ui.Element) {
		dismiss := func() { e.aiBlueprintOpen.Set(false) }
		kit.DialogScaffold(panel, kit.DialogSpec{
			Title:         e.T("settingsAiBlueprintTitle"),
			Subtitle:      e.T("settingsAiBlueprintSubtitle"),
			Icon:          "sparkles",
			Width:         600,
			CloseLabel:    e.T("commonClose"),
			OnClose:       dismiss,
			FooterBetween: true,
		}, func() {
			ui.Dynamic(func() {
				modCnt := strconv.Itoa(e.modifiedCount())
				tabs := kit.Segmented(mode, e.T("settingsAiBlueprintDiffTab", "count", modCnt), e.T("settingsAiBlueprintAllTab"))
				tabs.Label(e.T("settingsAiBlueprintTitle")).Style(s.Padding(3), s.AlignSelf(s.Start))
				for i := range 2 {
					tabs.Choice(i).Style(s.Height(26), s.MinHeight(26), s.Padding(0, 12), s.FontSize(12))
				}
				txt := e.blueprintText(mode.Get() == 0)
				ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MaxHeight(340), s.Padding(14, 16), s.Radius(12), s.Background(softTint)).Children(func() {
					ui.Text(txt).Style(s.Font("monospace"), s.FontSize(12), s.LineHeight(1.6), s.BreakAll(true)).Selectable()
				})
			})
		}, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.DialogOutlineButton(e.T("browserAiAssistBtn"), "sparkles", func() { e.CopyControlPrompt(e.controlPromptID()) })
				kit.DialogQuietButton(e.T("settingsLocalControlManageBtn"), "terminal", func() {
					dismiss()
					e.navigate("guide")()
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				kit.DialogOutlineButton(e.T("commonClose"), "", dismiss)
				kit.DialogPrimaryButton(e.T("settingsAiBlueprintCopy"), "copy", func() {
					txt := e.blueprintText(mode.Peek() == 0)
					kit.WriteClipboardThen(ui.Current(), txt, func(err error) {
						if err != nil {
							e.Toast(e.T("commonCopyFailed"))
						} else {
							e.Toast(e.T("settingsAiBlueprintCopied"))
						}
					})
				})
			})
		})
	})
}
