package accounts

import (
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
