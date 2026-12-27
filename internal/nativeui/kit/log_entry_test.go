package kit

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 历史日志只记录 PRO 时，按同一账号的额度快照恢复卡片上的细分标记。
func TestLogTierUsesAccountBadge(t *testing.T) {
	acc := model.AccountInfo{ID: "sample", Profile: model.AccountProfile{Email: "demo@example.invalid", Tier: model.TierPro}}
	for _, tc := range []struct {
		name, channel, want string
		advanced            bool
	}{
		{"advanced", model.ProChannelCommercialPaid, TierAdvancedPro, true},
		{"ordinary", model.ProChannelCommercialPaid, model.TierPro, false},
		{"promo", model.ProChannelPromoGemini, model.ProChannelPromoGemini, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := model.AccountQuotaSnapshot{Tier: model.TierPro, ProChannelTier: tc.channel, HasAdvancedModelsCohort: tc.advanced}
			tiers := IndexAccountTiers([]model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: snap})
			if got := tiers.ForLog("", " DEMO@example.invalid ", model.TierPro); got != tc.want {
				t.Fatalf("email fallback %s", got)
			}
			if got := tiers.ForLog(acc.ID, acc.Profile.Email, model.PlanTierUltra20x); got != model.PlanTierUltra20x {
				t.Fatal("历史档位被覆盖", got)
			}
			page := &Page{Lang: "zh-CN"}
			meta := LogMetadata{Plan: model.TierPro}
			log := model.ActivityLog{IsOfficialPassthrough: true, RoutedAccountID: &acc.ID, StatusCode: 200}
			e := meta.Entry(page, &log, &model.ActivityModelIdentity{})
			if e.Tier(tiers) != tc.want {
				t.Fatal(e.Tier(tiers))
			}
			log.IsOfficialPassthrough = false
			third := meta.Entry(page, &log, &model.ActivityModelIdentity{})
			if third.Tier(tiers) != "" {
				t.Fatal("第三方通道不应继承官方套餐")
			}
			tt := ui.NewTester(func() {
				ui.Effect(func() { ApplyTheme(model.AppConfig{ThemeMode: "system", ReduceMotion: true}) })
				ui.Column().Style(s.Gap(5), s.Padding(2), s.Align(s.Start)).Children(func() {
					DrawTierBadge(page, ResolveAccountTierKey(acc, &snap), true)
					LogTierBadge(page, func() string { return e.Tier(tiers) })
				})
			}, 90, 60)
			defer tt.Close()
			for _, dark := range []bool{false, true} {
				tt.SetDark(dark)
				tt.Frame()
				if !tt.HasExactText("Pro") {
					t.Fatal("套餐未显示")
				}
				frame := tt.Image()
				for y := 2; y < 21; y++ {
					for x := 2; x < 38; x++ {
						if frame.RGBAAt(x, y) != frame.RGBAAt(x, y+24) {
							t.Fatalf("dark=%t 套餐样式不一致 (%d, %d)", dark, x, y)
						}
					}
				}
			}
		})
	}
}

func TestLogProjectionKeepsRequestAndResponseSeparate(t *testing.T) {
	p := &Page{Lang: "zh-CN", Private: true}
	email := "demo@example.invalid"
	meta := LogMetadata{Plan: model.TierPro, Limit: 100000}
	ident := model.ActivityModelIdentity{RequestedModelID: new("gemini-4-neon-xhigh"), ResponseModelID: new("gemini-4-neon")}
	log := model.ActivityLog{IsOfficialPassthrough: true, IsRelayed: true, IsSubagent: true, RetryCount: 1, StatusCode: 200, RoutedAccountEmail: &email, SessionTitle: new("private title"), ToolCallName: new("run_command"), InputTokens: new(200), CacheReadTokens: new(800), FirstTextMs: new(int64(300))}
	e := meta.Entry(p, &log, &ident)
	if e.Model != "gemini-4-neon-xhigh" || e.Response != "gemini-4-neon" || !e.Subagent || !e.Relayed || e.Metrics.First != 300 || e.Metrics.Cache != 80 {
		t.Fatal(e)
	}
	row := e.Row(p, LogTableLayout{Cluster: true}, 1000, func() AccountTiers { return nil }, nil)
	sum := row.Summary(row.Metrics)
	if sum.Model != e.Model || sum.ActualModel != e.Response || strings.Contains(sum.SessionLine, "private title") || strings.Contains(sum.Target, email) || strings.Contains(sum.Decision, email) {
		t.Fatalf("悬停摘要异常 %+v", sum)
	}
}
