package pool

import (
	"fmt"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 32 个账号、两种真实窗口和精确的模型权限。1/8 账号恰在准入阈值，另有其他宿主独占的账号。
// 计时只覆盖生产选号链路和租约分配。断路器始终关闭，不产生半开探针。
func BenchmarkAccountSelection(b *testing.B) {
	const modelID = "gemini-2.5-pro"
	now := time.Now()
	accounts := make([]model.AccountInfo, 32)
	quotas := make(map[string]model.AccountQuotaSnapshot, len(accounts))
	for i := range accounts {
		id := fmt.Sprintf("candidate-%02d", i)
		accounts[i] = relayTestAccount(id, i == 0)
		fraction := 0.25 + float64(i%6)/10
		if i%8 == 7 {
			fraction = 0.05
		}
		snap := relayTestQuota(id, "gemini", fraction, 0.8)
		snap.Models = []model.ModelQuotaInfo{{ID: modelID, Window: model.QuotaWindowUnknown}}
		reset := now.Add(time.Duration(48-i) * time.Hour).Unix()
		snap.Groups[0].Buckets[0].ResetTimeEpochSeconds = &reset
		quotas[id] = snap
	}
	as := relayTestStore(b, accounts, quotas)
	var sessions [64]string
	for i := range sessions {
		sessions[i] = fmt.Sprintf("session-%02d", i)
	}
	for _, strategy := range allPoolStrategies {
		b.Run(string(strategy), func(b *testing.B) {
			cs, err := store.NewConfigStore(store.NewAppDataPaths(b.TempDir()))
			if err != nil {
				b.Fatal(err)
			}
			cfg := cs.Get()
			cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: true, Strategy: strategy, CandidateMinPercent: 5}
			if err := cs.Save(cfg); err != nil {
				b.Fatal(err)
			}
			p := NewAccountPool(as, WithStrategy(strategy), WithConfigStore(cs), WithQuotaStore(store.NewAccountQuotaStore(as)))
			b.Cleanup(p.Close)
			ctx := b.Context()
			req := model.AccountDecisionContext{HostAccountID: accounts[0].ID, ModelID: modelID, ActiveHostIDs: []string{accounts[0].ID, accounts[2].ID}}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				req.SessionID = sessions[i%len(sessions)]
				decision, err := p.SelectAccountWithContext(ctx, req)
				if err != nil || decision == nil || decision.SelectedAccount == nil || decision.Reservation == nil || decision.Strategy != strategy {
					b.Fatalf("invalid selection (%s): %v", strategy, err)
				}
				i++
			}
		})
	}
}
