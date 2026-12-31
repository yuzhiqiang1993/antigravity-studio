package accounts

import (
	"errors"
	"path/filepath"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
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
