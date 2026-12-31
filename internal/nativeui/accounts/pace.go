package accounts

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type paceInfo struct {
	service.QuotaPace
	valid bool
}

func (v *page) windowPace(e *entry, key activityKey, q *model.ModelQuotaInfo) *ui.Memo[paceInfo] {
	return ui.NewMemo(func() paceInfo {
		if q == nil || e.quota == nil || e.quota.IsError || e.quota.IsForbidden || q.ResetUnix() == 0 {
			return paceInfo{}
		}
		p, ok := service.WindowPace(q, e.quota.FetchedAt, v.clock.Get(), v.liveWindow(key, q))
		return paceInfo{p, ok}
	})
}

func (v *page) paceLabel(p paceInfo) (string, s.Color) {
	if p.Used == 1 {
		return v.T("accountsModelExhausted"), bad
	}
	if p.Fast {
		return v.T("accountsPaceFast"), warn
	}
	if p.Slow {
		return v.T("accountsPaceSlow"), s.Palette.Accent
	}
	return v.T("accountsPaceSteady"), good
}

func (v *page) paceProgress(p paceInfo) string {
	return v.T("accountsPaceProgress", "used", quotaPercent(p.Used), "elapsed", quotaPercent(p.Elapsed))
}

func (v *page) paceETA(p paceInfo) string {
	return v.T("accountsPaceETA", "time", time.Unix(p.ExhaustAt, 0).Format("01/02 15:04"))
}

func (v *page) paceText(p paceInfo) string {
	state, _ := v.paceLabel(p)
	text := state + " · " + v.paceProgress(p)
	if p.ExhaustAt > 0 {
		text += "\n" + v.paceETA(p)
	}
	return text
}

func (v *page) showPace(pace *ui.Memo[paceInfo]) {
	ui.DynamicOn(pace.Get, func(p paceInfo) {
		if !p.valid {
			return
		}
		name, color := v.paceLabel(p)
		ui.Row().Style(line, s.Gap(6), s.Wrap(true), s.FontSize(11)).Tooltip(v.T("accountsPaceHelp")).Children(func() {
			ui.Text(name).Style(s.Radius(5), s.FontWeight(s.Medium), s.Padding(2, 6), kit.StatusTone(color))
			ui.Text(v.paceProgress(p)).Style(secondary)
			if p.ExhaustAt > 0 {
				ui.Text(v.paceETA(p)).Style(s.TextColor(warn))
			}
		})
	})
}

// 只在卡片中提示最近一次重置，不改变候选顺序、登录状态或刷新时钟。
func (v *page) resetReminder(e *entry, tab int) {
	w := e.windows[tab]
	status := []string{e.GeminiStatus, e.ClaudeStatus}[tab]
	if !w.eligible || e.Disabled || e.issue != "" || e.quota == nil || status == model.ProviderStatusRestricted || status == model.ProviderStatusRateLimited {
		return
	}
	family := []string{gemini, claude}[tab]
	soon := ui.NewMemo(func() *model.ModelQuotaInfo {
		current := v.serving.Get().cooldown[e.ID]
		if slices.Contains(current, family) || slices.Contains(current, "*") || slices.Contains(current, "quota/"+family) {
			return nil
		}
		var next *model.ModelQuotaInfo
		for _, q := range []*model.ModelQuotaInfo{w.five, w.week} {
			if p, ok := service.WindowPace(q, e.quota.FetchedAt, v.clock.Get(), nil); ok && p.NearReset && (next == nil || q.ResetUnix() < next.ResetUnix()) {
				next = q
			}
		}
		return next
	})
	ui.DynamicOn(soon.Get, func(q *model.ModelQuotaInfo) {
		if q == nil {
			return
		}
		label := "accountsQuotaFiveHour"
		if q.Window == model.QuotaWindowWeekly {
			label = "accountsQuotaWeekly"
		}
		text := v.T("accountsPaceSoon", "window", v.T(label), "left", quotaPercent(q.DisplayRemaining()))
		ui.ButtonBase().Label(text).Tooltip(text+"\n"+v.T("accountsPaceSoonHint")).OnClick(func() { v.details(e, tab) }).
			Style(line, s.Width(s.Fill), s.Gap(5), s.Radius(6), s.Padding(4, 6), s.FontSize(11), kit.StatusTone(warn), s.Hover(s.Background(warn.Alpha(.14)))).Children(func() {
			kit.Icon("clock", 12)
			ui.Text(text).Style(stretch, s.SingleLine(true))
		})
	})
}
