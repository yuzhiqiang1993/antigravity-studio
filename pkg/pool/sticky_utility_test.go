package pool

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestStickyNewSessionsRespectUtilityAfterHistoricalBindings(t *testing.T) {
	for _, restored := range []bool{false, true} {
		t.Run(fmt.Sprintf("restored=%t", restored), func(t *testing.T) {
			accounts := []model.AccountInfo{relayTestAccount("a", false), relayTestAccount("b", false)}
			qa, qb := relayTestQuota("a", "gemini", .8, .8), relayTestQuota("b", "gemini", .8, .8)
			early, late := time.Now().Add(24*time.Hour).Unix(), time.Now().Add(6*24*time.Hour).Unix()
			qa.Groups[0].Buckets[0].ResetTimeEpochSeconds = &early
			qb.Groups[0].Buckets[0].ResetTimeEpochSeconds = &late
			quotas := map[string]model.AccountQuotaSnapshot{"a": qa, "b": qb}
			as := relayTestStore(t, accounts, quotas)
			statePath := filepath.Join(t.TempDir(), "runtime.json")
			p := NewAccountPool(as, WithStrategy(model.StrategyStickySession), WithRuntimeStatePath(statePath))
			for i := range 10 {
				p.GetStickySelector().BindSession(fmt.Sprintf("old-%d", i), "gemini", "a")
			}
			p.GetStickySelector().BindSession("continuing", "gemini", "b")
			if restored {
				p.Close()
				p = NewAccountPool(as, WithStrategy(model.StrategyStickySession), WithRuntimeStatePath(statePath))
			}
			defer p.Close()
			selectAccount := func(session, want string) {
				t.Helper()
				decision, err := p.SelectAccountWithContext(context.Background(), model.AccountDecisionContext{SessionID: session, ModelID: "gemini"})
				if err != nil || decision == nil || decision.SelectedAccount == nil {
					t.Fatalf("session %s: decision=%+v, err=%v", session, decision, err)
				}
				if got := decision.SelectedAccount.ID; got != want {
					t.Fatalf("session %s selected %s, want %s", session, got, want)
				}
			}
			selectAccount("continuing", "b")
			for i := range 3 {
				selectAccount(fmt.Sprintf("new-%d", i), "a")
			}
			selectAccount("old-0", "a")
			selectAccount("continuing", "b")
			p.MarkCooldown("a", time.Hour, "gemini")
			selectAccount("new-0", "b")
			p.ClearCooldown("a")
			selectAccount("after-recovery", "a")
		})
	}
}
