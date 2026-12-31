package activity

import (
	"path/filepath"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 页面只持有用于显示的本地字段。日志的高频补全不重复扫描会话目录。
type sessionInfo struct{ title, workspace, path, brain string }

func (a *screen) readSessions() {
	svc := a.Svc
	index := make(map[string]sessionInfo)
	a.Load("activity.sessions", func() error {
		items, err := svc.GetSessions(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.ID == "" {
				continue
			}
			path := strings.TrimSpace(item.WorkspacePath)
			name := strings.TrimSpace(item.WorkspaceName)
			if path != "" && name == "" {
				name = filepath.Base(path)
			}
			index[item.ID] = sessionInfo{clean(item.Title), clean(name), clean(path), clean(item.BrainPath)}
		}
		return nil
	}, func(err error) {
		if err == nil {
			a.metadata.Set(index)
		}
	})
}

func (a *screen) sessionCopy(id string) string {
	if path := a.metadata.Peek()[id].brain; path != "" && path != redacted {
		return a.T("sessionsCopyWithPath", "id", clean(id), "path", path)
	}
	return clean(id)
}

func (a *screen) workspace(id string) {
	if a.Private {
		return
	}
	ui.DynamicOn(func() sessionInfo { return a.metadata.Get()[id] }, func(item sessionInfo) {
		if item.workspace == "" {
			return
		}
		ui.Text("·").Style(kit.MutedStyle)
		box := ui.Row().Group().Style(s.Align(s.Center), s.Gap(3), s.MaxWidth(280), s.MinWidth(0), s.FontSize(12.5), s.TextColor(secondary))
		box.Children(func() {
			kit.Icon("folder", 12)
			a.highlight(item.workspace).Style(s.SingleLine(true)).Tooltip(strings.TrimSpace(item.workspace + "\n" + item.path))
			if item.path == "" || item.path == redacted {
				return
			}
			key := "usageWbProjectRevealLinux"
			switch runtime.GOOS {
			case "darwin":
				key = "usageWbProjectRevealMac"
			case "windows":
				key = "usageWbProjectRevealWindows"
			}
			look := s.Of(quiet, s.NoShrink(true), s.Width(20), s.Height(20), s.Opacity(.65), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.1))))
			copyKey := "path:" + id
			ui.ButtonBase().Label(a.T("usageWbProjectCopyPath")).Tooltip(a.T("usageWbProjectCopyPath")).Style(look).OnClick(func() { a.feedbackCopy(copyKey, item.path) }).Children(func() {
				ui.Show(func() bool { return a.copied.Get() == copyKey }, func() { kit.Icon("check", 12).Style(s.TextColor(success)) }, func() { kit.Icon("copy", 12) })
			})
			ui.ButtonBase().Label(a.T(key)).Tooltip(a.T(key)).Style(look).OnClick(func() {
				svc := a.Svc
				a.Do("activity.reveal", func() error { return svc.RevealInFileManager(item.path) }, nil)
			}).Children(func() { kit.Icon("folder-open", 12) })
		})
	})
}

// 只读已经存在的账号与额度快照，不触发刷新，不向第三方通道推断套餐。
func (a *screen) readPlans() {
	svc := a.Svc
	var plans kit.AccountTiers
	var emails map[string]string
	a.Load("activity.plans", func() error {
		accounts := svc.GetAccounts()
		plans = kit.IndexAccountTiers(accounts, svc.GetQuotas())
		emails = make(map[string]string, len(accounts))
		for _, acc := range accounts {
			emails[acc.ID] = acc.Profile.Email
		}
		return nil
	}, func(err error) {
		if err == nil {
			a.plans.Set(plans)
			a.traceEmails.Set(emails)
		}
	})
}

func (a *screen) logRowData(row listRow, width float32) kit.LogRowData {
	r := row.record
	entry := r.entry
	id := r.root()
	if entry.Title == "" && id != "" {
		entry.Title = a.metadata.Get()[id].title
	}
	data := entry.Row(a.Page, row.layout, width, a.plans.Get, nil)
	data.Highlight = a.highlight
	// 换查询时列表先清空，新挂载的行再读取搜索词。不要让翻页先刷新即将回收的旧行。
	data.SearchTerm = a.query.Peek().Search
	if entry.Failed && !a.Private && text(r.ErrorMessage) != "" {
		data.Failure += " · " + short(clean(text(r.ErrorMessage)), 280)
	}
	if entry.Metrics.Context > 0 {
		data.ContextDetails = func() { a.contextBreakdown(r, entry.Metrics.Context, entry.Metrics.Limit) }
	}
	if id != "" {
		data.RenderSession = func() {
			ui.Text("·").Style(kit.MutedStyle)
			a.sessionTitle(id, text(r.SessionTitle), false)
		}
	}
	return data
}
