package browsers

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (b *screen) storageFooter(e *environment) {
	custom := e.ProfilesRootDir != "" && e.DefaultProfilesRootDir != "" && e.ProfilesRootDir != e.DefaultProfilesRootDir
	path := b.visible(e.ProfilesRootDir, "•••")
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Padding(2, 2, 0)).Children(func() {
		ui.Row().Style(flex, s.MinWidth(200), s.Align(s.Center), s.Gap(6), s.TextColor(s.Palette.TextMuted)).Children(func() {
			kit.Icon("folder-open", 12).Style(s.Opacity(.75))
			ui.Text(b.T("browserStorageRootLabel")+":").Style(s.FontSize(11.5), s.SingleLine(true))
			ui.Text(shortPath(path)).Style(mono, s.FontSize(11.5)).Tooltip(path)
			if custom {
				badge(b.T("browserStorageRootCustomBadge"), s.Palette.Accent)
			}
		})
		action(b.T("browserStorageRootOpen"), textAction, nil).
			Label(b.T("browserStorageRootLabel")+" · "+b.T("browserStorageRootOpen")).
			Style(xs, s.Height(22), s.Padding(0, 6)).Disabled(b.busy).OnClick(func() { b.reveal(e.ProfilesRootDir) })
		action(b.T("browserStorageRootChange"), textAction, nil).
			Label(b.T("browserStorageRootLabel")+" · "+b.T("browserStorageRootChange")).
			Style(xs, s.Height(22), s.Padding(0, 6)).Disabled(b.busy).OnClick(func() {
			b.pickPath(false, b.T("browserStorageRootLabel"), func(picked string) {
				if picked != e.ProfilesRootDir {
					b.changeRoot(e, picked)
				}
			})
		})
		if custom {
			action(b.T("browserStorageRootReset"), textAction, func() { kit.Icon("rotate-ccw", 11) }).
				Label(b.T("browserStorageRootLabel")+" · "+b.T("browserStorageRootReset")).
				Style(xs, s.Height(22), s.Padding(0, 6)).Disabled(b.busy).OnClick(func() { b.changeRoot(e, "") })
		}
	})
}

func (b *screen) changeRoot(e *environment, directory string) {
	success, destination := b.T("browserToastRootUpdated"), directory
	if directory == "" {
		success, destination = b.T("browserToastRootReset"), e.DefaultProfilesRootDir
	}
	text := b.visible(e.ProfilesRootDir+"\n→ "+destination, b.T("browserStorageRootChange"))
	b.Confirm(b.T("browserStorageRootLabel"), text, func() {
		svc := b.Svc
		b.write(func() error { return svc.SetBrowserProfilesRootDir(directory) }, func() { b.Toast(success) })
	})
}

func (b *screen) reveal(path string) {
	if path == "" {
		return
	}
	svc := b.Svc
	b.Do("browsers.reveal", func() error { return svc.RevealInFileManager(path) }, nil)
}

func (b *screen) pickPath(executable bool, title string, apply func(string)) {
	pick := b.Svc.PickBrowserProfilesDirectory
	if executable {
		pick = b.Svc.PickBrowserExecutable
	}
	var path string
	b.Do(pickKey, func() error {
		var err error
		path, err = pick(title)
		return err
	}, func() {
		if path != "" {
			apply(path)
		}
	})
}

func (b *screen) engineName(value string) string {
	switch value {
	case model.BrowserEngineChromium:
		return b.T("browserKernelEngineChromium")
	case model.BrowserEngineGecko:
		return b.T("browserKernelEngineGecko")
	default:
		return b.T("browserKernelEngineGeneric")
	}
}

func (b *screen) kernelList(e *environment, query string) {
	found := false
	for _, custom := range []bool{false, true} {
		var items []model.DetectedBrowser
		for _, k := range e.Browsers {
			if k.IsCustom == custom && matches(query, b.kernelName(e, k.ID), k.Engine, b.visible(k.ExecutablePath, "")) {
				items = append(items, k)
			}
		}
		if len(items) == 0 && (custom || query != "") {
			continue
		}
		found = true
		title := b.T("browserKernelSectionDetected")
		if custom {
			title = b.T("browserKernelSectionCustom")
		}
		ui.Column().Style(tableCardStyle).Children(func() {
			ui.Row().Style(tableHeaderStyle, s.Padding(0, 16), s.Gap(6)).Children(func() {
				ui.Text(fmt.Sprintf("%s (%d)", title, len(items))).Style(subtle, s.FontSize(11.5), s.FontWeight(s.Semibold))
			})
			for _, k := range items {
				b.kernelRow(e, k)
			}
		})
	}
	if !found {
		b.empty(kernelTab, query)
	}
}

func (b *screen) kernelRow(e *environment, k model.DetectedBrowser) {
	t, name := directTarget(k), b.kernelName(e, k.ID)
	ui.Row().Style(rowStyle).Children(func() {
		ui.Box().Tooltip(b.engineName(k.Engine)).Children(func() { b.brand(k.ID, k.Engine, 15, false) })
		ui.Column().Style(flex, s.Gap(2)).Children(func() {
			b.title(name, e.DefaultTarget == t, func() {
				if !k.IsCustom {
					count := b.T("browserKernelNoProfileSupport")
					if k.SupportsProfiles {
						count = b.T("browserKernelProfileCount", "count", strconv.Itoa(k.ProfileCount))
					}
					tag(count, 200).Style(s.FontSize(10))
				}
				if !k.Available {
					badge(b.T("browserUnavailableBadge"), statusWarning)
				}
			})
			hint(strings.TrimSpace(b.visible(k.ExecutablePath, "•••") + "  " + b.visible(k.ExtraArgs, "")))
		})
		if k.IsCustom {
			action(b.T("browserKernelRemoveBtn"), destructive, func() { kit.Icon("trash-2", 12) }).Style(xs).Disabled(b.busy).OnClick(func() { b.removeKernel(e, k.ID, name) })
		}
		b.more(func(menu *ui.Menu) {
			menu.Item(b.T("browserActionOpen")).Disabled(!k.Available).OnClick(func() { b.launch("", &t, "") })
			if k.Available && k.SupportsProfiles {
				menu.Item(b.T("browserCreateManagedBtn")).OnClick(func() { b.editor.Set(&editRequest{browserID: k.ID}) })
			}
			b.targetActions(menu, e, t, k.Available)
			if k.ExecutablePath != "" {
				menu.Item(b.T("browserFormRevealFolder")).OnClick(func() { b.reveal(k.ExecutablePath) })
			}
		})
	})
}

func (b *screen) removeKernel(e *environment, id, name string) {
	detail := []string{b.T("browserConfirmRemoveExternalDesc")}
	var affected int
	for _, m := range e.ManagedProfiles {
		if m.BrowserID == id {
			affected++
		}
	}
	if affected != 0 {
		detail = append(detail, join(b.T("browserTabManaged"), strconv.Itoa(affected), b.T("browserUnavailableBadge")))
	}
	if e.DefaultTarget.BrowserID == id {
		detail = append(detail, b.T("browserActionIsDefault"))
	}
	count := 0
	for _, t := range e.AccountBindings {
		if t.BrowserID == id {
			count++
		}
	}
	if count > 0 {
		detail = append(detail, b.T("browserBoundCount", "count", strconv.Itoa(count)))
	}
	b.ConfirmDanger(join(b.T("browserKernelRemoveBtn"), name), strings.Join(detail, "\n"), b.T("browserKernelRemoveBtn"), func() {
		svc := b.Svc
		b.write(func() error { return svc.RemoveCustomBrowser(id) }, func() { b.Toast(b.T("browserToastCustomRemoved")) })
	})
}

func (b *screen) kernelForm() {
	name, path, args := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	engine := ui.NewSignal(0)
	engines := []string{model.BrowserEngineChromium, model.BrowserEngineGecko, model.BrowserEngineGeneric}
	reset := func() { name.Set(""); path.Set(""); args.Set("") }
	pick := func() {
		b.pickPath(true, b.T("browserKernelPickFile"), func(picked string) {
			path.Set(picked)
			if strings.TrimSpace(name.Peek()) == "" {
				base := filepath.Base(picked)
				ext := filepath.Ext(base)
				if strings.EqualFold(ext, ".exe") || strings.EqualFold(ext, ".app") {
					base = strings.TrimSuffix(base, ext)
				}
				name.Set(base)
			}
		})
	}
	ui.Column().Style(sectionStyle, s.Padding(16), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.28) })).Children(func() {
		ui.Text(b.T("browserKernelAddTitle")).Style(strong, s.FontSize(12.5))
		columns(10, s.Repeat(2, s.Fr(1)), func() {
			b.input(name, "hostThemeSortName", "browserKernelNamePlaceholder").Style(s.Width(s.Fill), s.Height(34), s.FontSize(12))
			ui.Row().Style(s.Gap(6)).Children(func() {
				b.input(path, "browserKernelPathPlaceholder", "browserKernelPathPlaceholder").Style(flex, s.Height(34), s.FontSize(12))
				action(b.T("browserKernelPickFile"), outlined, func() { kit.Icon("folder-open", 13) }).Disabled(b.busy).OnClick(pick)
			})
		})
		ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
			labels := []string{b.engineName(engines[0]), b.engineName(engines[1]), b.engineName(engines[2])}
			seg := kit.Segmented(engine, labels...)
			compactSegments(seg, labels, 30)
			seg.Label(b.T("browserFieldBrowser"))
			b.input(args, "browserFieldExtraArgs", "browserKernelExtraArgsPlaceholder").Style(flex, s.MinWidth(140))
			tool(b.T("commonCancel"), 26, func() { kit.Icon("x", 12) }).Disabled(b.busy).OnClick(func() { reset(); engine.Set(0) })
			b.submitAction("browserKernelAddBtn", primary, func() { kit.Icon("plus", 13) }).Disabled(func() bool {
				return b.busy() || strings.TrimSpace(name.Get()) == "" || strings.TrimSpace(path.Get()) == ""
			}).OnClick(func() {
				svc := b.Svc
				req := model.AddCustomBrowserRequest{Name: strings.TrimSpace(name.Peek()), ExecutablePath: strings.TrimSpace(path.Peek()), Engine: engines[engine.Peek()], ExtraArgs: strings.TrimSpace(args.Peek())}
				b.write(func() error { _, err := svc.AddCustomBrowser(req); return err }, func() {
					reset()
					b.query.Set("")
					b.Toast(b.T("browserToastCustomAdded", "name", b.visible(req.Name, b.T("browserCustomBadge"))))
				})
			})
		})
	})
}

func (b *screen) input(v *ui.Signal[string], label, placeholder string) *ui.TextInputElement {
	field := ui.TextInput(v).Password(func() bool {
		return b.Private || sensitive(v.Get()) || (label == "browserProxyCustomHost" && strings.Contains(v.Get(), "@"))
	})
	if placeholder != "" {
		field.Placeholder(b.T(placeholder))
	}
	field.Label(b.T(label)).Style(fieldStyle)
	return field
}

func (b *screen) field(v *ui.Signal[string], label, placeholder string) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(b.T(label)).Style(caption)
		b.input(v, label, placeholder).Style(s.Width(s.Fill), s.MinWidth(0))
	})
}
