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

func (v *page) copy(text, notice string) {
	if text == "" {
		v.Toast(v.T("commonCopyEmpty"))
		return
	}
	kit.WriteClipboardThen(ui.Current(), text, func(err error) {
		if err != nil {
			v.Toast(v.T("commonCopyFailed"))
			return
		}
		v.Toast(notice)
	})
}

func (v *page) copyToken(e *entry) {
	v.Confirm(v.T("accountsCopyToken"), v.Mask(e.Profile.Email)+"\n"+v.T("accountsExportSensitiveHint"), func() {
		var token string
		svc, id, failure := v.Svc, e.ID, errors.New(v.T("commonCopyFailed"))
		v.Do("export", func() error {
			var err error
			token, err = svc.GetAccountToken(id)
			if err != nil || token == "" {
				return failure
			}
			return nil
		}, func() { v.copy(token, v.T("accountsExportCopiedNotice", "count", "1")); token = "" })
	})
}

func (v *page) export(clipboard bool) {
	title, button, icon := "accountsExportDialogTitle", "accountsExportSaveAction", "download"
	formats := []string{"studio", "cpa", "sub2api"}
	labels := map[string]string{"studio": "accountsExportFormatStudio", "cpa": "accountsExportFormatCpa", "sub2api": "accountsExportFormatSub2api", "refresh_tokens": "accountsExportFormatTokens"}
	hints := map[string]string{"studio": "accountsExportStudioHint", "cpa": "accountsExportCpaHint", "sub2api": "accountsExportSub2apiHint", "refresh_tokens": "accountsExportTokensHint"}
	if clipboard {
		title, button, icon = "accountsExportCopyDialogTitle", "commonCopy", "copy"
		formats = append(formats, "refresh_tokens")
		hints["cpa"] = "accountsExportCpaCopyHint"
	}
	format := ui.NewSignal("studio")
	v.openDialog(sheetOptions{
		title: v.T(title),
		icon:  icon,
		width: 480,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("commonCancel"), "", d.close)
			kit.DialogPrimaryButton(v.T(button), icon, func() { d.runExport(format.Peek(), clipboard, v.data.Peek().exportable) }).Disabled(func() bool {
				n := v.data.Get().exportable
				return n == 0 || clipboard && format.Get() == "cpa" && n != 1 || v.Busy("export")
			})
		},
	}, func(d *sheet) {
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			ui.Text(func() string { return v.T("accountsExportReadyCount", "count", strconv.Itoa(v.data.Get().exportable)) }).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			kit.DialogSelect(format, formats, func(key string) string { return v.T(labels[key]) }).Label(v.T("accountsExportFormatLabel"))
			ui.Text(func() string { return v.T(hints[format.Get()]) }).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
		})
		ui.Row().Style(kit.DialogBannerStyle(warn), s.Align(s.Start)).Children(func() {
			kit.Icon("triangle-alert", 14).Style(s.TextColor(warn), s.MarginTop(2))
			ui.Text(v.T("accountsExportSensitiveHint")).Style(stretch, s.FontSize(12), s.LineHeight(1.45), s.TextColor(warn))
		})
	})
}

func (d *sheet) runExport(format string, clipboard bool, count int) {
	var result string
	svc, title := d.Svc, d.T("accountsExportDialogTitle")
	if format == "cpa" && count > 1 {
		title = d.T("accountsExportDirectoryDialogTitle")
	}
	failure := errors.New(d.T("accountsExportFailedNotice", "error", d.T("commonUnknownError")))
	d.Do("export", func() error {
		var err error
		if clipboard {
			result, err = svc.ExportAccountsForFormat(format)
		} else {
			result, err = svc.ExportAccountsToFile(format, title)
		}
		if err != nil {
			return failure
		}
		return nil
	}, func() {
		if result == "" {
			return
		}
		if clipboard {
			if d.current() {
				d.copy(result, d.T("accountsExportCopiedNotice", "count", strconv.Itoa(count)))
			}
			result = ""
		} else {
			filename := filepath.Base(result)
			if d.Private {
				filename = "•••"
			}
			d.Toast(d.T("accountsExportSuccessNotice", "filename", filename))
		}
		d.close()
	})
}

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

func (d *sheet) importPanel() {
	kit.Muted(d.T("accountsAddTokenBatchDesc"))
	text, path := ui.NewSignal(""), ui.NewSignal("")
	preview := ui.NewSignal[*[]importItem](nil)
	message := ui.NewSignal("")
	busy := func() bool { return d.Busy("import") || d.Busy("parse") || d.Busy("folder") }
	active := true
	ui.OnCleanup(func() { active = false })
	parse := func(raw string, paths []string) {
		if raw == "" && len(paths) == 0 {
			d.Toast(d.T("accountsAddClipboardEmpty"))
			return
		}
		paths = slices.Clone(paths)
		var items []importItem
		var issue string
		message.Set("")
		preview.Set(nil)
		d.Do("parse", func() error {
			inputs := []string{raw}
			if len(paths) > 0 {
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
			if !active || !d.current() {
				return
			}
			if issue != "" {
				message.Set(d.T(issue, "error", d.T("commonError")))
				return
			}
			text.Set("")
			path.Set("")
			preview.Set(&items)
		})
	}
	ui.Show(func() bool { return preview.Get() == nil }, func() {
		ui.TextInput(text).Password(true).OnPaste(func(raw string) bool {
			if strings.ContainsAny(raw, "\n\r") {
				parse(raw, nil)
				return true
			}
			return false
		}).Placeholder(d.T("accountsAddTokenPlaceholder")).OnSubmit(func() { parse(text.Peek(), nil) }).Disabled(busy)
		kit.Toolbar(func() {
			kit.DialogOutlineButton(d.T("accountsAddPasteClipboard"), "copy", func() { parse(ui.Current().Clipboard().Text(), nil) }).Disabled(busy)
			kit.Spacer()
			kit.DialogPrimaryButton(d.T("accountsAddSubmit"), "", func() { parse(text.Peek(), nil) }).Disabled(func() bool { return busy() || strings.TrimSpace(text.Get()) == "" })
		})
		ui.Column().Style(kit.DialogSoftCardStyle, s.BorderStyle(s.Dashed), s.Padding(14)).OnFileDrop(func(files []string) {
			if !busy() {
				parse("", files)
			}
		}).Children(func() {
			ui.Row().Style(line).Children(func() {
				kit.Icon("folder-input", 15).Style(s.TextColor(s.Palette.Accent))
				ui.Text(d.T("accountsAddImportJsonFile")).Style(s.FontSize(13), s.FontWeight(s.Semibold))
			})
			d.importFolder(func(paths []string) { parse("", paths) }, busy)
			ui.Row().Style(line).Children(func() {
				ui.TextInput(path).Password(d.Private).Placeholder(d.T("sessionsMoveAbsolutePath")).OnSubmit(func() { parse("", []string{strings.TrimSpace(path.Peek())}) }).Disabled(busy).Style(stretch)
				kit.DialogOutlineButton(d.T("accountsAddImportJsonFile"), "", func() { parse("", []string{strings.TrimSpace(path.Peek())}) }).Disabled(func() bool { return busy() || strings.TrimSpace(path.Get()) == "" })
			})
		})
	}, func() { d.confirmImport(*preview.Peek(), func() { preview.Set(nil) }) })
	ui.Show(busy, func() { ui.ProgressBar(-1.0).Label(d.T("accountsAddSubmitting")) })
	ui.Text(message).Style(s.TextColor(s.Palette.Danger))
}

func (d *sheet) confirmImport(items []importItem, reset func()) {
	kit.Heading(d.T("accountsAddRecognized", "count", strconv.Itoa(len(items))))
	off := ui.NewSet[int]()
	count := ui.NewMemo(func() int { return len(items) - off.Len() })
	ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(210), s.Gap(8)).Children(func() {
		for i, item := range items {
			label := fmt.Sprintf("#%d", i+1)
			if model.IsValidAccountEmail(item.Email) {
				label += "  " + d.Mask(item.Email)
			}
			on := ui.NewSignal(true)
			kit.Checkbox(on, label).Disabled(func() bool { return d.Busy("import") }).OnChange(func() {
				off.Set(i, !on.Peek())
			})
		}
	})
	kit.Toolbar(func() {
		kit.DialogOutlineButton(d.T("commonClearInput"), "", reset).Disabled(func() bool { return d.Busy("import") })
		kit.Spacer()
		kit.DialogLabelButton(func() string { return d.T("accountsAddConfirmSelection", "count", strconv.Itoa(count.Get())) }, "check", true, func() {
			var batch []importItem
			for i, item := range items {
				if !off.PeekHas(i) {
					batch = append(batch, item)
				}
			}
			d.importAccounts(batch)
		}).Disabled(func() bool { return d.Busy("import") || count.Get() == 0 })
	})
}

func (d *sheet) importAccounts(items []importItem) {
	svc, rejected := d.Svc, errors.New(d.T("accountsAddImportRejected"))
	var success, failed int
	d.Do("import", func() error {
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

// 共用桌面的目录选择器。只列出本层普通文件，直到用户选中并提交才读内容。
func (d *sheet) importFolder(parse func([]string), busy func() bool) {
	files := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	selected := ui.NewSet[string]()
	ui.Button(d.T("backupPickFolder")).Disabled(busy).OnClick(func() {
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
			selected.Clear()
			files.Set(names)
			if len(names) == 0 {
				d.Toast(d.T("accountsImportFileNoTokens"))
			}
		})
	})
	ui.Dynamic(func() {
		names := files.Get()
		if len(names) == 0 {
			return
		}
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(120), s.Gap(4)).Children(func() {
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
			ui.Button(d.T("relayDialogSelectAll")).OnClick(func() { selected.Replace(names...) })
			ui.Button(d.T("relayDialogDeselectAll")).OnClick(func() { selected.Clear() })
			kit.Spacer()
			ui.Button(func() string { return fmt.Sprintf("%s (%d)", d.T("accountsAddSubmit"), selected.Len()) }).Disabled(func() bool { return busy() || selected.Len() == 0 }).OnClick(func() { parse(selected.PeekKeys()) })
		})
	})
}
