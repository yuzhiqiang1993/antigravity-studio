package accounts

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (pref preferences) showUsage() bool {
	return pref.requests || pref.tokens || pref.cost
}

func (v *page) cardUsage(e *entry, tab int, pref preferences) {
	w := e.windows[tab]
	key := activityKey{e.ID, []string{gemini, claude}[tab]}
	for i, q := range []*model.ModelQuotaInfo{w.five, w.week} {
		if q == nil {
			continue
		}
		live := ui.NewMemo(func() *model.QuotaWindowLiveSnapshot {
			if v.clock.Get() >= q.ResetUnix() {
				return nil
			}
			return v.liveWindow(key, q)
		})
		label := v.T([]string{"accountsQuotaFiveHourShort", "accountsQuotaWeeklyShort"}[i])
		ui.DynamicOn(live.Get, func(sample *model.QuotaWindowLiveSnapshot) {
			if sample == nil {
				return
			}
			n := v.usageNumbers(sample)
			var parts []string
			if pref.requests && sample.ObservedRequests > 0 {
				parts = append(parts, v.T("accountsLocalRequestCount", "count", n.requests))
			}
			if pref.tokens && sample.ObservedTokens > 0 {
				parts = append(parts, n.tokens+" "+v.T("usageWbLedgerColTokens"))
			}
			if pref.cost && n.cost != "—" {
				parts = append(parts, n.cost)
			}
			if len(parts) == 0 {
				return
			}
			text := strings.Join(parts, "  ·  ")
			ui.Row().Style(line, s.Width(s.Fill), s.Padding(4, 8), s.Radius(6), s.Background(s.Palette.Text.Alpha(.035)), s.Gap(4), s.FontSize(11), s.When(pref.compact, s.FontSize(10.5))).
				Tooltip(label + "  " + text + "\n" + v.T("accountsLocalUsageHint")).Children(func() {
				ui.Text(label).Style(s.NoShrink(true), s.FontWeight(s.Medium), s.TextColor(kit.TitleColor))
				ui.Text(text).Style(stretch, s.TextAlign(s.End), s.SingleLine(true))
			})
		})
	}
}

// 只在启用统计的可见页面合并批量额度通知。复用页面时钟和本地台账，
// 不为单张卡片开定时器，也不触发上游额度刷新。
func (v *page) watchCardUsage(refresh func()) {
	initial, dirty := true, false
	v.OnEventOnly("account_quota_updated account_list_updated", func() {
		dirty = v.prefs.Peek().showUsage()
	})
	ui.Watch(func() int64 {
		if !v.prefs.Get().showUsage() {
			return 0
		}
		return v.clock.Get() / 10
	}, func(tick, prev int64) {
		if initial {
			initial = false
			return
		}
		if tick == 0 || tick == prev {
			return
		}
		if dirty || prev == 0 {
			dirty = false
			refresh()
		}
	})
}
