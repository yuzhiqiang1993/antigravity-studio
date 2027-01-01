package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 导入内容只在确认前保留在当前弹窗，绝不拼接到界面、错误或日志。
type importItem struct {
	Token string `json:"refresh_token"`
	Email string `json:"email,omitempty"`
	Name  string `json:"name,omitempty"`
	Note  string `json:"custom_note,omitempty"`
}

func parseInputs(raw []string) ([]importItem, error) {
	var items []importItem
	seen := make(map[string]bool)
	for _, text := range raw {
		rows, err := auth.ParseWithError(text)
		if err != nil || len(rows) == 0 {
			if text = strings.TrimSpace(text); strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
				if !json.Valid([]byte(text)) {
					return nil, errors.New("accountsImportInvalidJson")
				}
				return nil, errors.New("accountsImportUnsupportedJson")
			}
			return nil, errors.New("accountsAddUnrecognizedTokens")
		}
		for _, r := range rows {
			if !seen[r.Token] {
				items = append(items, importItem{r.Token, r.Email, r.Name, r.CustomNote})
				seen[r.Token] = true
			}
		}
	}
	return items, nil
}

func readInputFile(path string, limit int64) (string, error) {
	invalid := errors.New("accountsImportFileNoTokens")
	if !filepath.IsAbs(path) {
		return "", invalid
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", invalid
	}
	file, err := os.Open(path)
	if err != nil {
		return "", invalid
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return "", invalid
	}
	return string(data), nil
}

func countDetectedTokens(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 512*1024 {
		return 0
	}
	items, err := parseInputs([]string{trimmed})
	if err != nil {
		return 0
	}
	return len(items)
}

func (d *sheet) importPanel() {
	text := ui.NewSignal("")
	preview := ui.NewSignal[*[]importItem](nil)
	message := ui.NewSignal("")
	busy := func() bool { return d.Busy("import") || d.Busy("parse") || d.Busy("folder") }
	active := true
	ui.OnCleanup(func() { active = false })
	parse := func(raw string, paths []string) {
		d.runImportParse(raw, paths, text, preview, message, &active)
	}
	ui.Show(func() bool { return preview.Get() == nil }, func() {
		d.importPasteCard(text, message, parse, busy)
		d.importFileDropCard(parse, busy)
	}, func() {
		d.confirmImport(*preview.Peek(), func() { preview.Set(nil) })
	})
	ui.Show(busy, func() { ui.ProgressBar(-1.0).Label(d.T("accountsAddSubmitting")) })
	ui.Show(func() bool { return message.Get() != "" }, func() {
		ui.Row().Style(kit.DialogBannerStyle(bad), s.Align(s.Center), s.Gap(8)).Children(func() {
			kit.Icon("circle-alert", 14).Style(s.TextColor(bad), s.NoShrink(true))
			ui.Text(message).Style(stretch, s.FontSize(12), s.TextColor(bad), s.LineHeight(1.45))
		})
	})
}

func shouldPreviewImport(items []importItem, fromFiles, private bool) bool {
	if len(items) == 0 {
		return false
	}
	if private {
		return true
	}
	if !fromFiles || len(items) <= 1 {
		return false
	}
	for _, item := range items {
		if model.IsValidAccountEmail(item.Email) {
			return true
		}
	}
	return false
}

func (d *sheet) runImportParse(
	raw string,
	paths []string,
	text *ui.Signal[string],
	preview *ui.Signal[*[]importItem],
	message *ui.Signal[string],
	active *bool,
) {
	if strings.TrimSpace(raw) == "" && len(paths) == 0 {
		d.Toast(d.T("accountsAddClipboardEmpty"))
		return
	}
	paths = slices.Clone(paths)
	fromFiles := len(paths) > 0
	var items []importItem
	var issue string
	message.Set("")
	preview.Set(nil)
	d.Do("parse", func() error {
		inputs := []string{raw}
		if fromFiles {
			inputs = nil
			budget := int64(16 << 20)
			for _, file := range paths {
				content, err := readInputFile(file, budget)
				if err != nil {
					issue = "accountsImportReadFailedNotice"
					return nil
				}
				inputs = append(inputs, content)
				budget -= int64(len(content))
			}
		}
		var err error
		items, err = parseInputs(inputs)
		if err != nil {
			issue = err.Error()
		}
		return nil
	}, func() {
		if !*active || !d.current() {
			return
		}
		if issue != "" {
			message.Set(d.T(issue, "error", d.T("commonError")))
			return
		}
		if shouldPreviewImport(items, fromFiles, d.Private) {
			text.Set("")
			preview.Set(&items)
			return
		}
		d.importAccounts(items)
	})
}

func (d *sheet) importPasteCard(
	text, message *ui.Signal[string],
	parse func(string, []string),
	busy func() bool,
) {
	liveCount := ui.NewMemo(func() int {
		if d.Private {
			return 0
		}
		return countDetectedTokens(text.Get())
	})
	pasteClipboard := func() {
		clip := strings.TrimSpace(ui.Current().Clipboard().Text())
		if clip == "" {
			d.Toast(d.T("accountsAddClipboardEmpty"))
			return
		}
		message.Set("")
		if d.Private {
			parse(clip, nil)
			return
		}
		if prev := strings.TrimSpace(text.Peek()); prev != "" && !strings.HasPrefix(prev, "{") && !strings.HasPrefix(prev, "[") && !strings.HasPrefix(clip, "{") && !strings.HasPrefix(clip, "[") {
			text.Set(prev + "\n" + clip)
			return
		}
		text.Set(clip)
	}
	ui.Column().Style(kit.DialogCardStyle, s.Gap(10), s.Padding(14, 16)).OnFileDrop(func(files []string) {
		if !busy() {
			parse("", files)
		}
	}).Children(func() {
		ui.Row().Style(line, s.Gap(8)).Children(func() {
			kit.Icon("key-round", 15).Style(s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(d.T("accountsImportPasteTitle")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
			ui.Show(func() bool { return liveCount.Get() > 0 }, func() {
				ui.Row().Style(s.Height(20), s.Padding(0, 7), s.Radius(10), s.Gap(4), s.Align(s.Center),
					s.Background(good.Alpha(.12)), s.BorderWidth(1), s.BorderColor(good.Alpha(.30))).Children(func() {
					kit.Icon("check", 11).Style(s.TextColor(good))
					ui.Text(func() string {
						return d.T("accountsImportLiveCount", "count", strconv.Itoa(liveCount.Get()))
					}).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(good))
				})
			})
			kit.Spacer()
			ui.Show(func() bool { return text.Get() != "" }, func() {
				kit.DialogQuietButton(d.T("commonClearInput"), "x", func() {
					text.Set("")
					message.Set("")
				}).Style(s.Height(26), s.Padding(0, 8), s.FontSize(11.5)).Disabled(busy)
			})
			kit.DialogOutlineButton(d.T("accountsAddPasteClipboard"), "copy", pasteClipboard).
				Style(s.Height(28), s.Padding(0, 10), s.FontSize(12), s.Radius(8)).Disabled(busy)
		})
		d.importPasteField(text, message, parse, busy)
		ui.Row().Style(line, s.Gap(10), s.PaddingTop(2)).Children(func() {
			ui.Text(d.T("accountsAddTokenBatchDesc")).Style(stretch, s.FontSize(11.5), s.LineHeight(1.4), s.TextColor(s.Palette.TextMuted))
			kit.DialogLabelButton(func() string {
				if n := liveCount.Get(); n > 0 {
					return fmt.Sprintf("%s (%d)", d.T("accountsAddSubmit"), n)
				}
				return d.T("accountsAddSubmit")
			}, "arrow-right", true, func() { parse(text.Peek(), nil) }).Disabled(func() bool {
				return busy() || strings.TrimSpace(text.Get()) == ""
			})
		})
	})
}

func (d *sheet) importPasteField(
	text, message *ui.Signal[string],
	parse func(string, []string),
	busy func() bool,
) {
	if d.Private {
		ui.TextInput(text).Password(true).OnPaste(func(raw string) bool {
			if strings.ContainsAny(raw, "\n\r") {
				parse(raw, nil)
				return true
			}
			return false
		}).Placeholder(d.T("accountsAddTokenPlaceholder")).OnSubmit(func() { parse(text.Peek(), nil) }).Disabled(busy)
		ui.Text(d.T("accountsImportPrivacyPasteHint")).Style(s.FontSize(11), s.LineHeight(1.4), s.TextColor(s.Palette.TextMuted))
		return
	}
	ui.TextArea(text).
		Placeholder(d.T("accountsAddTokenPlaceholder")).
		OnChange(func() {
			if message.Peek() != "" {
				message.Set("")
			}
		}).
		OnSubmit(func() { parse(text.Peek(), nil) }).
		Label(d.T("accountsImportPasteTitle")).
		Disabled(busy).
		Scrollbars(false).
		Style(
			s.Width(s.Fill), s.Height(132), s.Radius(10), s.Padding(10, 12),
			s.Font("monospace"), s.FontSize(12), s.LineHeight(1.5),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.75)),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.42) }),
			s.Focused(s.BorderColor(s.Palette.Accent)),
		)
}

func (d *sheet) importFileDropCard(parse func(string, []string), busy func() bool) {
	files := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	selected := ui.NewSet[string]()
	pickFiles := func() {
		svc, title := d.Svc, d.T("accountsAddImportJsonFile")
		failed := errors.New(d.T("accountsImportReadFailedNotice", "error", d.T("commonError")))
		var picked []string
		d.Do("folder", func() error {
			var err error
			picked, err = svc.PickAccountImportFiles(title)
			if err != nil {
				return failed
			}
			return nil
		}, func() {
			if len(picked) > 0 && d.current() {
				parse("", picked)
			}
		})
	}
	pickFolder := func() {
		d.scanImportFolder(files, selected)
	}
	ui.Column().Style(kit.DialogSoftCardStyle, s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.BorderStyle(s.Dashed), s.Padding(12, 14), s.Gap(10)).OnFileDrop(func(dropped []string) {
		if !busy() {
			parse("", dropped)
		}
	}).Children(func() {
		ui.Row().Style(line, s.Gap(10)).Children(func() {
			ui.Box().Style(s.Size(32), s.NoShrink(true), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(s.Palette.Accent)).Children(func() {
				kit.Icon("file-key-2", 16)
			})
			ui.Column().Style(stretch, s.Gap(2)).Children(func() {
				ui.Text(d.T("accountsAddImportJsonFile")).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				ui.Text(d.T("accountsImportFileDropHint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
			})
			ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
				kit.DialogOutlineButton(d.T("accountsImportPickFiles"), "upload", pickFiles).
					Style(s.Height(30), s.Padding(0, 10), s.FontSize(12), s.Radius(8)).Disabled(busy)
				kit.DialogQuietButton(d.T("backupPickFolder"), "folder-open", pickFolder).
					Style(s.Height(30), s.Padding(0, 8), s.FontSize(12)).Disabled(busy)
			})
		})
		d.importFolderFileList(files, selected, parse, busy)
	})
}

func (d *sheet) scanImportFolder(files *ui.Signal[[]string], selected *ui.Set[string]) {
	svc, title := d.Svc, d.T("accountsAddImportJsonFile")
	failed := errors.New(d.T("accountsImportReadFailedNotice", "error", d.T("commonError")))
	var names []string
	d.Do("folder", func() error {
		dir, err := svc.PickSyncLocalDirectory(title)
		if err != nil {
			return failed
		}
		if dir == "" {
			return nil
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return failed
		}
		names = []string{}
		for _, item := range entries {
			if !item.Type().IsRegular() {
				continue
			}
			switch strings.ToLower(filepath.Ext(item.Name())) {
			case ".json", ".txt":
				names = append(names, filepath.Join(dir, item.Name()))
			}
		}
		return nil
	}, func() {
		if names == nil || !d.current() {
			return
		}
		selected.Replace(names...)
		files.Set(names)
		if len(names) == 0 {
			d.Toast(d.T("accountsImportFileNoTokens"))
		}
	})
}

func (d *sheet) importFolderFileList(
	files *ui.Signal[[]string],
	selected *ui.Set[string],
	parse func(string, []string),
	busy func() bool,
) {
	ui.Dynamic(func() {
		names := files.Get()
		if len(names) == 0 {
			return
		}
		ui.Divider()
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(124), s.Gap(4)).Children(func() {
			for i, name := range names {
				label := filepath.Base(name)
				if d.Private {
					label = fmt.Sprintf("#%d  %s", i+1, filepath.Ext(name))
				}
				checked := ui.NewSignal(selected.PeekHas(name))
				ui.Watch(func() bool { return selected.Has(name) }, func(on, _ bool) { checked.Set(on) })
				kit.Checkbox(checked, label).Disabled(busy).OnChange(func() { selected.Set(name, checked.Peek()) })
			}
		})
		kit.Toolbar(func() {
			kit.DialogQuietButton(d.T("relayDialogSelectAll"), "", func() { selected.Replace(names...) })
			kit.DialogQuietButton(d.T("relayDialogDeselectAll"), "", func() { selected.Clear() })
			kit.Spacer()
			kit.DialogLabelButton(func() string {
				return fmt.Sprintf("%s (%d)", d.T("accountsAddSubmit"), selected.Len())
			}, "arrow-right", true, func() { parse("", selected.PeekKeys()) }).Disabled(func() bool {
				return busy() || selected.Len() == 0
			})
		})
	})
}

func (d *sheet) confirmImport(items []importItem, reset func()) {
	off := ui.NewSet[int]()
	count := ui.NewMemo(func() int { return len(items) - off.Len() })
	ui.Column().Style(kit.DialogCardStyle, s.Gap(10), s.Padding(14, 16)).Children(func() {
		ui.Row().Style(line, s.Gap(8)).Children(func() {
			kit.Icon("circle-check", 16).Style(s.TextColor(good), s.NoShrink(true))
			ui.Text(d.T("accountsAddRecognized", "count", strconv.Itoa(len(items)))).Style(stretch, s.FontSize(13.5), s.FontWeight(s.Semibold))
			if len(items) > 1 {
				kit.DialogQuietButton(d.T("relayDialogSelectAll"), "", func() { off.Clear() }).Disabled(func() bool { return d.Busy("import") })
				kit.DialogQuietButton(d.T("relayDialogDeselectAll"), "", func() {
					all := make([]int, len(items))
					for i := range items {
						all[i] = i
					}
					off.Replace(all...)
				}).Disabled(func() bool { return d.Busy("import") })
			}
		})
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(224), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.45)),
			s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.38) }), s.Padding(4, 8)).Children(func() {
			for i, item := range items {
				d.confirmImportRow(i, item, off)
			}
		})
		kit.Toolbar(func() {
			kit.DialogOutlineButton(d.T("commonClearInput"), "arrow-left", reset).Disabled(func() bool { return d.Busy("import") })
			kit.Spacer()
			kit.DialogLabelButton(func() string {
				return d.T("accountsAddConfirmSelection", "count", strconv.Itoa(count.Get()))
			}, "check", true, func() {
				var batch []importItem
				for i, item := range items {
					if !off.PeekHas(i) {
						batch = append(batch, item)
					}
				}
				d.importAccounts(batch)
			}).Disabled(func() bool { return d.Busy("import") || count.Get() == 0 })
		})
	})
}

func (d *sheet) confirmImportRow(i int, item importItem, off *ui.Set[int]) {
	label := fmt.Sprintf("#%d", i+1)
	hasEmail := model.IsValidAccountEmail(item.Email)
	if hasEmail {
		label += "  " + d.Mask(item.Email)
	}
	on := ui.NewSignal(!off.PeekHas(i))
	ui.Watch(func() bool { return !off.Has(i) }, func(checked, _ bool) { on.Set(checked) })
	ui.Row().Style(line, s.MinHeight(34), s.Padding(4, 6), s.Gap(8),
		s.When(i > 0, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.35)))).Children(func() {
		kit.Checkbox(on, label).Disabled(func() bool { return d.Busy("import") }).OnChange(func() {
			off.Set(i, !on.Peek())
		})
		if !hasEmail {
			ui.Text(d.T("accountsImportTokenOnlyHint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}
		if !d.Private && strings.TrimSpace(item.Note) != "" {
			kit.Spacer()
			ui.Text(oneLine(item.Note)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxWidth(150), s.SingleLine(true))
		}
	})
}

func (d *sheet) importAccounts(items []importItem) {
	svc, rejected := d.Svc, errors.New(d.T("accountsAddImportRejected"))
	var success, failed int
	d.Do("import", func() error {
		if svc == nil {
			return rejected
		}
		data, err := json.Marshal(items)
		if err != nil {
			return rejected
		}
		result, err := svc.ImportBatchInput(string(data))
		if err != nil || result == nil || result.SuccessCount == 0 {
			return rejected
		}
		success, failed = result.SuccessCount, result.FailedCount
		return nil
	}, func() {
		msg := d.T("accountsAddImported", "count", strconv.Itoa(success))
		if failed > 0 {
			msg = d.T("accountsAddImportedPartial", "success", strconv.Itoa(success), "failed", strconv.Itoa(failed))
		}
		d.saved(msg)
	})
}
