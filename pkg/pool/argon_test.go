package pool

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const argonHigh = "gemini-4-argon-high"

var argonStrategies = []model.AccountSelectionStrategy{
	model.StrategyFailoverRelay, model.StrategyResetFirst, model.StrategyStickySession, model.StrategyRoundRobin,
}

func argonTestQuota(id string, remaining float64, resetAfter time.Duration) model.AccountQuotaSnapshot {
	snap := relayTestQuota(id, "gemini", .9, .9)
	family := "gemini"
	reset := time.Now().Add(resetAfter).Unix()
	weekly := model.ModelQuotaInfo{
		ID: "gemini-argon-wtu-weekly", Family: &family, Window: model.QuotaWindowWeekly,
		RemainingFraction: remaining, Percentage: int(remaining * 100), ResetTimeEpochSeconds: &reset,
	}
	snap.Groups = append(snap.Groups, model.QuotaGroup{
		ID: model.QuotaGroupGeminiArgon, Family: family, Buckets: []model.ModelQuotaInfo{weekly},
	})
	for _, id := range []string{argonHigh, "gemini-4-argon-medium", "gemini-4-argon-low"} {
		q := weekly
		q.ID = id
		// 模型权限证据不能掩盖 summary 桶的耗尽。
		q.RemainingFraction, q.Percentage = .8, 80
		snap.Models = append(snap.Models, q)
	}
	return snap
}

func TestArgonQuotaIsolation(t *testing.T) {
	for _, shape := range []string{"group ID", "legacy bucket ID", "legacy merged group", "models only", "reversed groups"} {
		t.Run(shape, func(t *testing.T) {
			snap := argonTestQuota("account", .17, time.Hour)
			switch shape {
			case "legacy bucket ID":
				snap.Groups[1].ID = ""
			case "legacy merged group":
				snap.Groups[0].Buckets = append(snap.Groups[0].Buckets, snap.Groups[1].Buckets...)
				snap.Groups = snap.Groups[:1]
			case "models only":
				snap.Models = append(snap.Models, snap.Groups[0].Buckets...)
				snap.Models[0] = snap.Groups[1].Buckets[0]
				snap.Groups = nil
			case "reversed groups":
				snap.Groups[0], snap.Groups[1] = snap.Groups[1], snap.Groups[0]
			}
			if q := FamilyWeeklyQuota(&snap, "gemini"); q == nil || q.RemainingFraction != .9 {
				t.Fatalf("ordinary weekly contaminated: %+v", q)
			}
			if qs := FamilyFiveHourQuotas(&snap, "gemini"); len(qs) != 1 || qs[0].RemainingFraction != .9 {
				t.Fatalf("ordinary 5h contaminated: %+v", qs)
			}
			if q := FamilyWeeklyQuota(&snap, model.QuotaGroupGeminiArgon); q == nil || q.RemainingFraction != .17 {
				t.Fatalf("independent weekly missing: %+v", q)
			}
			if qs := FamilyFiveHourQuotas(&snap, model.QuotaGroupGeminiArgon); len(qs) != 0 {
				t.Fatalf("invented Argon 5h: %+v", qs)
			}
		})
	}
	// ID 本身也是证据，即使老 bucket 名称没有 Argon 字样。
	snap := argonTestQuota("account", 0, time.Hour)
	snap.Groups[1].Buckets[0].ID = "weekly"
	if IsQuotaZero(&snap, "gemini") || IsAccountBelowThreshold(&snap, "gemini", 5) ||
		!IsEligibleForWeeklyResetSelection(&snap, "gemini", 5, time.Now().Unix()) {
		t.Fatal("exhausted independent Argon must not block ordinary Gemini")
	}
	// Models 的回退同样不能把 Argon 5h 或 disabled 条目混入普通 Gemini。
	snap = argonTestQuota("account", .8, time.Hour)
	snap.Models = append(snap.Models, snap.Groups[0].Buckets...)
	for i := 0; i < 3; i++ {
		snap.Models[i].Window = model.QuotaWindowFiveHour
		snap.Models[i].RemainingFraction = 0
		snap.Models[i].Disabled = true
	}
	snap.Groups = nil
	if q := FamilyWeeklyQuota(&snap, "gemini"); q == nil || q.RemainingFraction != .9 {
		t.Fatalf("models-only ordinary weekly = %+v", q)
	}
	if qs := FamilyFiveHourQuotas(&snap, "gemini"); len(qs) != 1 || qs[0].RemainingFraction != .9 {
		t.Fatalf("models-only ordinary 5h = %+v", qs)
	}
}

func TestUrgencyScoresUseRemainingQuota(t *testing.T) {
	const now int64 = 1800000000
	for _, tc := range []struct {
		name       string
		family     string
		shape      string
		remaining  float64
		shortReset bool
		wantWeekly float64
		wantFive   float64
	}{
		{"ordinary high balance", "gemini", "ordinary", .8, false, 80, 80},
		{"ordinary low balance", "gemini", "ordinary", .2, false, 20, 20},
		{"ordinary rounded zero", "gemini", "ordinary", .001, false, 0, 0},
		{"minimum reset denominator", "gemini", "ordinary", .2, true, 28800, 1200},
		{"independent weekly only with enabled 5h models", model.QuotaGroupGeminiArgon, "independent", .2, false, 20, 0},
		{"independent below one percent", model.QuotaGroupGeminiArgon, "independent", .001, false, .1, 0},
		{"independent real 5h bucket", model.QuotaGroupGeminiArgon, "independent 5h", .2, false, 20, 20},
		{"independent missing weekly with enabled weekly model", model.QuotaGroupGeminiArgon, "missing weekly", .2, false, 0, 20},
		{"independent models only", model.QuotaGroupGeminiArgon, "models only", .2, false, 20, 20},
		{"ordinary missing windows fallback", "gemini", "fallback", .2, false, 20, 20},
		{"shared pool", model.QuotaGroupGeminiArgon, "shared", .2, false, 20, 20},
		{"shared below one percent", model.QuotaGroupGeminiArgon, "shared", .001, false, .1, .1},
		{"shared missing windows fallback", model.QuotaGroupGeminiArgon, "shared fallback", .2, false, 20, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := argonTestQuota("account", .9, time.Hour)
			modelReset := now + 3600
			for i := range snap.Models {
				snap.Models[i].Window = model.QuotaWindowFiveHour
				snap.Models[i].ResetTimeEpochSeconds = &modelReset
			}
			shared := tc.shape == "shared" || tc.shape == "shared fallback"
			if shared {
				snap.Groups = snap.Groups[:1]
			}
			targetGroup := 0
			if tc.family == model.QuotaGroupGeminiArgon && !shared {
				targetGroup = 1
			}
			for gi := range snap.Groups {
				for bi := range snap.Groups[gi].Buckets {
					q := &snap.Groups[gi].Buckets[bi]
					reset := now + 86400
					if q.Window == model.QuotaWindowFiveHour {
						reset = now + 3600
					}
					if tc.shortReset {
						reset = now + 30
					}
					q.ResetTimeEpochSeconds = &reset
					if gi == targetGroup {
						q.RemainingFraction, q.Percentage = tc.remaining, int(tc.remaining*100)
					}
				}
			}
			switch tc.shape {
			case "independent 5h", "missing weekly", "models only":
				weekly := snap.Groups[1].Buckets[0]
				five := weekly
				five.ID, five.Window = "gemini-argon-5h", model.QuotaWindowFiveHour
				five.ResetTimeEpochSeconds = &modelReset
				snap.Groups[1].Buckets = append(snap.Groups[1].Buckets, five)
				if tc.shape == "missing weekly" {
					snap.Models[0] = weekly
					snap.Models[0].ID = argonHigh
					snap.Groups[1].Buckets = snap.Groups[1].Buckets[1:]
				}
				if tc.shape == "models only" {
					snap.Models = snap.Groups[1].Buckets
					snap.Groups = nil
				}
				if got := eligibleArgonQuota(&snap, 5, now); got != (tc.shape != "missing weekly") {
					t.Errorf("independent quota eligibility = %v for %s", got, tc.shape)
				}
			case "fallback", "shared fallback":
				snap.Models = append(snap.Models, snap.Groups[0].Buckets...)
				snap.Groups[0].Buckets = nil
			}
			for _, score := range []struct {
				name string
				got  float64
				want float64
			}{
				{"weekly", WeeklyUrgencyScore(&snap, tc.family, now), tc.wantWeekly},
				{"5h", FiveHourUrgencyScore(&snap, tc.family, now), tc.wantFive},
				{"combined", CombinedUrgencyScore(&snap, tc.family, now), tc.wantFive + tc.wantWeekly*1.5},
			} {
				if math.IsNaN(score.got) || math.Abs(score.got-score.want) > 1e-9 {
					t.Errorf("%s score = %v, want %v", score.name, score.got, score.want)
				}
			}
		})
	}
}

func TestUrgencyScoresRejectInvalidQuota(t *testing.T) {
	const now int64 = 1800000000
	for _, shape := range []string{"ordinary", "independent", "shared"} {
		for _, invalid := range []string{
			"nil", "missing buckets", "forbidden", "error", "zero", "exhausted flag",
			"negative", "above one", "nan", "positive infinity", "negative infinity",
			"missing reset", "past reset", "reset now",
		} {
			t.Run(shape+"/"+invalid, func(t *testing.T) {
				value := argonTestQuota("account", .5, time.Hour)
				snap := &value
				family := model.QuotaGroupGeminiArgon
				if shape == "ordinary" {
					family = "gemini"
				} else if shape == "shared" {
					snap.Groups = snap.Groups[:1]
				}
				for gi := range snap.Groups {
					for bi := range snap.Groups[gi].Buckets {
						q := &snap.Groups[gi].Buckets[bi]
						reset := now + 3600
						q.ResetTimeEpochSeconds = &reset
						switch invalid {
						case "zero":
							q.RemainingFraction = 0
						case "exhausted flag":
							q.IsExhausted = true
						case "negative":
							q.RemainingFraction = -.1
						case "above one":
							q.RemainingFraction = 1.1
						case "nan":
							q.RemainingFraction = math.NaN()
						case "positive infinity":
							q.RemainingFraction = math.Inf(1)
						case "negative infinity":
							q.RemainingFraction = math.Inf(-1)
						case "missing reset":
							q.ResetTimeEpochSeconds = nil
						case "past reset":
							reset = now - 1
						case "reset now":
							reset = now
						}
					}
				}
				switch invalid {
				case "nil":
					snap = nil
				case "missing buckets":
					snap.Groups, snap.Models = nil, nil
				case "forbidden":
					snap.IsForbidden = true
				case "error":
					snap.IsError = true
				}
				if weekly, five, combined := WeeklyUrgencyScore(snap, family, now), FiveHourUrgencyScore(snap, family, now), CombinedUrgencyScore(snap, family, now); weekly != 0 || five != 0 || combined != 0 {
					t.Fatalf("invalid quota scores: weekly=%v, 5h=%v, combined=%v", weekly, five, combined)
				}
			})
		}
	}
}

func TestArgonWeeklyOnlyThresholds(t *testing.T) {
	for _, tc := range []struct {
		name      string
		remaining float64
		strict    bool
		relaxed   bool
	}{
		{"healthy", .17, true, true}, {"fractional above", .055, true, true},
		{"at threshold", .05, false, true}, {"low", .01, false, true},
		{"fraction rounds to zero", .001, false, true}, {"exhausted", 0, false, false},
		{"negative", -.1, false, false}, {"out of range", 1.1, false, false},
		{"nan", math.NaN(), false, false}, {"infinity", math.Inf(1), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := argonTestQuota("account", tc.remaining, time.Hour)
			// 普通 Gemini 已耗尽也不能阻挡独立 Argon。
			snap.Groups[0].Buckets[0].RemainingFraction = 0
			snap.Groups[0].Buckets[1].RemainingFraction = 0
			for _, threshold := range []int{0, 5} {
				if got := IsEligibleForWeeklyResetSelection(&snap, model.QuotaGroupGeminiArgon, threshold, time.Now().Unix()); got != tc.strict {
					t.Fatalf("strict=%t, want %t (threshold=%d)", got, tc.strict, threshold)
				}
				if got := isEligibleForHealthyRoutingPool(&snap, model.QuotaGroupGeminiArgon, threshold, time.Now().Unix()); got != tc.strict {
					t.Fatalf("healthy=%t, want %t", got, tc.strict)
				}
			}
			if got := HasFiveHourQuotaRemaining(&snap, model.QuotaGroupGeminiArgon, false); got != tc.relaxed {
				t.Fatalf("relaxed=%t, want %t", got, tc.relaxed)
			}
			if HasFiveHourQuotaRemaining(&snap, model.QuotaGroupGeminiArgon, true) {
				t.Fatal("rate limit bypassed")
			}
		})
	}
}

func TestArgonExactModelEvidence(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-4-argon-low", RuntimeModelID: "MODEL_PLACEHOLDER_M417", CanonicalModelID: "gemini-4-argon-low"},
		{CatalogModelID: "gemini-4-argon-medium", RuntimeModelID: "MODEL_PLACEHOLDER_M418", CanonicalModelID: "gemini-4-argon-medium"},
		{CatalogModelID: argonHigh, RuntimeModelID: "MODEL_PLACEHOLDER_M419", CanonicalModelID: argonHigh},
	})
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	for _, id := range []string{argonHigh, "gemini-4-argon-medium", "gemini-4-argon-low", "MODEL_PLACEHOLDER_M417", "MODEL_PLACEHOLDER_M418", "MODEL_PLACEHOLDER_M419"} {
		t.Run(id, func(t *testing.T) {
			if ResolveModelFamily(id) != "gemini" || ResolveQuotaFamily(id) != model.QuotaGroupGeminiArgon {
				t.Fatal("model family and quota family must stay separate")
			}
			snap := argonTestQuota("account", .8, time.Hour)
			if strings.HasPrefix(id, "MODEL_PLACEHOLDER_") {
				if passArgonModelSupport(&snap, id) {
					t.Fatal("placeholder without explicit mapping must not borrow sibling permissions")
				}
				snap.Models[0].RuntimeModelID = id
			}
			if !passArgonModelSupport(&snap, id) {
				t.Fatal("fully supported model rejected")
			}
			// 同名 disabled 必须胜过其它可用档位。
			snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: id, Disabled: true})
			if passArgonModelSupport(&snap, id) {
				t.Fatal("exact disabled model bypassed")
			}
		})
	}
	snap := argonTestQuota("account", .8, time.Hour)
	snap.Models[0].Disabled = true
	if passArgonModelSupport(&snap, argonHigh) || !passArgonModelSupport(&snap, "gemini-4-argon-low") {
		t.Fatal("permissions must be exact, not borrowed from siblings")
	}
	if passArgonModelSupport(&snap, "MODEL_PLACEHOLDER_M417") {
		t.Fatal("unknown placeholder mapping must not guess around a disabled variant")
	}
	snap.Models = snap.Models[1:]
	if passArgonModelSupport(&snap, argonHigh) || passArgonModelSupport(&snap, "MODEL_PLACEHOLDER_M418") {
		t.Fatal("missing exact evidence must not borrow sibling permission")
	}
	snap.Models[0].ID = "MODEL_PLACEHOLDER_M418"
	if !passArgonModelSupport(&snap, "MODEL_PLACEHOLDER_M418") {
		t.Fatal("explicit placeholder evidence should work without guessed mapping")
	}
	if ResolveModelFamily("claude-sonnet") != "claude" || ResolveQuotaFamily("gemini-2.5-pro") != "gemini" {
		t.Fatal("ordinary model classification changed")
	}
}

func TestArgonSharedGeminiPool(t *testing.T) {
	acc := relayTestAccount("ultra", true)
	snap := argonTestQuota(acc.ID, .8, time.Hour)
	snap.Tier = model.TierUltra
	snap.Groups = snap.Groups[:1]
	for i := range snap.Models {
		snap.Models[i].Window = model.QuotaWindowFiveHour
	}
	cfg := model.AccountPoolRelayConfig{CandidateMinPercent: 5}
	dCtx := model.AccountDecisionContext{ModelID: argonHigh}
	selectable := func() bool {
		return len(filterEligibleCandidates([]model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: snap}, dCtx, cfg, nil, nil, false, false)) == 1
	}
	if !selectable() {
		t.Fatal("explicitly supported shared-pool Argon rejected")
	}
	if q := FamilyWeeklyQuota(&snap, model.QuotaGroupGeminiArgon); q == nil || q.RemainingFraction != .9 {
		t.Fatalf("shared weekly = %+v", q)
	}
	if qs := FamilyFiveHourQuotas(&snap, model.QuotaGroupGeminiArgon); len(qs) != 1 || qs[0].RemainingFraction != .9 {
		t.Fatalf("shared 5h = %+v", qs)
	}
	snap.Groups[0].Buckets[1].RemainingFraction = 0
	if selectable() || HasFiveHourQuotaRemaining(&snap, model.QuotaGroupGeminiArgon, false) {
		t.Fatal("shared Gemini exhaustion bypassed")
	}
	snap.Groups[0].Buckets[1].RemainingFraction = .9
	snap.Models = snap.Models[1:]
	if selectable() {
		t.Fatal("shared quota must not borrow model permission from another Argon variant")
	}
	snap.Models = nil
	if selectable() {
		t.Fatal("Ultra tier alone must not grant Argon")
	}
}

func TestArgonSharedSummaryOverridesLegacyWeeklyModels(t *testing.T) {
	snap := argonTestQuota("ultra", .8, time.Hour)
	snap.Tier = model.TierUltra
	snap.Groups = snap.Groups[:1]
	// 旧 Models 的 weekly 标记不能覆盖现有 summary 对共用池的定义。
	if hasIndependentArgonQuota(&snap) {
		t.Fatal("legacy model windows invented an independent pool despite shared summary")
	}
	if q := FamilyWeeklyQuota(&snap, model.QuotaGroupGeminiArgon); q == nil || q.RemainingFraction != .9 {
		t.Fatalf("shared weekly = %+v", q)
	}
	if qs := FamilyFiveHourQuotas(&snap, model.QuotaGroupGeminiArgon); len(qs) != 1 || qs[0].RemainingFraction != .9 {
		t.Fatalf("shared 5h = %+v", qs)
	}
	if !eligibleArgonQuota(&snap, 5, time.Now().Unix()) || !passArgonModelSupport(&snap, argonHigh) {
		t.Fatal("shared quota with exact model evidence must remain usable")
	}
	snap.Groups[0].Buckets[1].RemainingFraction = 0
	if eligibleArgonQuota(&snap, 0, time.Now().Unix()) {
		t.Fatal("legacy model windows bypassed shared 5h exhaustion")
	}
}

func invalidArgonQuota(id, guard string) model.AccountQuotaSnapshot {
	snap := argonTestQuota(id, .8, time.Hour)
	switch guard {
	case "disabled":
		snap.Models[0] = model.ModelQuotaInfo{ID: argonHigh, Disabled: true}
	case "disabled sentinel":
		snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "gemini-4-argon-disabled", Disabled: true})
	case "no exact model":
		snap.Models = snap.Models[1:]
	case "group only":
		snap.Models = nil
	case "no quota evidence":
		snap.Models[0] = model.ModelQuotaInfo{ID: argonHigh}
	case "model exhausted":
		snap.Models[0].RemainingFraction = 0
	case "weekly exhausted":
		snap.Groups[1].Buckets[0].RemainingFraction = 0
	case "exhausted flag":
		snap.Groups[1].Buckets[0].IsExhausted = true
	case "missing reset":
		snap.Groups[1].Buckets[0].ResetTimeEpochSeconds = nil
	case "stale reset":
		past := time.Now().Add(-time.Hour).Unix()
		snap.Groups[1].Buckets[0].ResetTimeEpochSeconds = &past
	case "empty independent group":
		snap.Groups[1].Buckets = nil
		for i := range snap.Models {
			snap.Models[i].Window = model.QuotaWindowFiveHour
		}
	case "shared legacy weekly exhausted":
		snap.Tier = model.TierUltra
		snap.Groups = snap.Groups[:1]
		snap.Groups[0].Buckets[0].RemainingFraction = 0
	case "shared missing weekly":
		snap.Groups = snap.Groups[:1]
		snap.Groups[0].Buckets = snap.Groups[0].Buckets[1:]
		for i := range snap.Models {
			snap.Models[i].Window = model.QuotaWindowFiveHour
		}
	case "forbidden":
		snap.IsForbidden = true
	case "error":
		snap.IsError = true
	}
	return snap
}

func TestArgonGuardsAcrossSelectionPaths(t *testing.T) {
	for _, strategy := range argonStrategies {
		for _, guard := range []string{"disabled", "disabled sentinel", "no exact model", "group only", "no quota evidence", "model exhausted", "weekly exhausted", "exhausted flag", "missing reset", "stale reset", "empty independent group", "shared missing weekly", "shared legacy weekly exhausted", "forbidden", "error", "no snapshot"} {
			t.Run(string(strategy)+"/"+guard, func(t *testing.T) {
				host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
				accounts := []model.AccountInfo{host, backup}
				quotas := map[string]model.AccountQuotaSnapshot{}
				if guard != "no snapshot" {
					for _, acc := range accounts {
						quotas[acc.ID] = invalidArgonQuota(acc.ID, guard)
					}
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: argonHigh, SessionID: "session"}
				p.GetStickySelector().BindSession("session", "gemini", host.ID)
				if got, err := p.SelectAccountWithContext(context.Background(), dCtx); err != nil || got != nil {
					t.Fatalf("initial selection bypassed %s: %+v, %v", guard, got, err)
				}
				if got, err := p.SelectNextAfterFailure(context.Background(), host.ID, dCtx); err != nil || got != nil {
					t.Fatalf("reselection bypassed %s: %+v, %v", guard, got, err)
				}
				if got := p.selectLastGaspFallback(&host, accounts, quotas, "gemini", p.getRelayConfig(), dCtx); got != nil {
					t.Fatalf("last-gasp bypassed %s: %+v", guard, got)
				}
				if got := p.GetRankedBackupCandidates(host.ID, argonHigh); len(got) != 0 {
					t.Fatalf("backup ranking bypassed %s: %+v", guard, got)
				}
			})
		}
	}
}

func TestArgonSelectAndReselect(t *testing.T) {
	for _, strategy := range argonStrategies {
		t.Run(string(strategy), func(t *testing.T) {
			host, first, second := relayTestAccount("host", true), relayTestAccount("first", false), relayTestAccount("second", false)
			accounts := []model.AccountInfo{host, first, second}
			quotas := map[string]model.AccountQuotaSnapshot{
				host.ID: invalidArgonQuota(host.ID, "disabled"), first.ID: argonTestQuota(first.ID, .8, time.Hour), second.ID: argonTestQuota(second.ID, .8, 2*time.Hour),
			}
			for _, id := range []string{first.ID, second.ID} {
				snap := quotas[id]
				snap.Models[0].RuntimeModelID = "MODEL_PLACEHOLDER_M419"
				quotas[id] = snap
			}
			p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
			p.GetStickySelector().BindSession("session", "gemini", host.ID)
			dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: "MODEL_PLACEHOLDER_M419", SessionID: "session"}
			// 使用同名 disabled 证据，避免假设 placeholder 与 high 的对应关系。
			s := quotas[host.ID]
			s.Models = append(s.Models, model.ModelQuotaInfo{ID: dCtx.ModelID, Disabled: true})
			if err := p.accountStore.SaveQuotaSnapshot(host.ID, s); err != nil {
				t.Fatal(err)
			}
			initial, err := p.SelectAccountWithContext(context.Background(), dCtx)
			if err != nil || initial == nil || initial.SelectedAccount == nil || initial.SelectedAccount.ID == host.ID {
				t.Fatalf("selection = %+v, %v", initial, err)
			}
			next, err := p.SelectNextAfterFailure(context.Background(), initial.SelectedAccount.ID, dCtx)
			if err != nil || next == nil || next.SelectedAccount == nil || next.SelectedAccount.ID == host.ID || next.SelectedAccount.ID == initial.SelectedAccount.ID {
				t.Fatalf("reselection = %+v, %v", next, err)
			}
			if p.GetCooldownTracker().IsCoolingDown(first.ID, "claude") {
				t.Fatal("Argon selection leaked to Claude state")
			}
		})
	}
}

func TestArgonRelaxationAndLastGasp(t *testing.T) {
	host, low, lower := relayTestAccount("host", true), relayTestAccount("low", false), relayTestAccount("lower", false)
	accounts := []model.AccountInfo{host, lower, low}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID: invalidArgonQuota(host.ID, "disabled"), low.ID: argonTestQuota(low.ID, .04, time.Hour), lower.ID: argonTestQuota(lower.ID, .02, time.Hour),
	}
	dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: argonHigh}
	for _, strategy := range argonStrategies {
		t.Run(string(strategy), func(t *testing.T) {
			p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
			got, err := p.SelectAccountWithContext(context.Background(), dCtx)
			want := strategy == model.StrategyStickySession || strategy == model.StrategyRoundRobin
			if err != nil || (got != nil) != want {
				t.Fatalf("low weekly selection = %+v, %v; want selectable=%t", got, err, want)
			}
			fallback := p.selectLastGaspFallback(&host, accounts, quotas, "gemini", p.getRelayConfig(), dCtx)
			if fallback == nil || fallback.SelectedAccount.ID != low.ID {
				t.Fatalf("weekly-only last-gasp must use Argon remaining: %+v", fallback)
			}
		})
	}
	// 失败号本身仍健康时，也不能阻止低水位备用号进入重选降级池。
	for _, strategy := range []model.AccountSelectionStrategy{model.StrategyStickySession, model.StrategyRoundRobin} {
		healthy := argonTestQuota(host.ID, .8, time.Hour)
		qs := map[string]model.AccountQuotaSnapshot{host.ID: healthy, low.ID: quotas[low.ID]}
		p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, low}, qs), WithStrategy(strategy))
		if got, err := p.SelectNextAfterFailure(context.Background(), host.ID, dCtx); err != nil || got == nil || got.SelectedAccount.ID != low.ID {
			t.Fatalf("failed healthy host blocked relaxed backup: %+v, %v", got, err)
		}
	}
}

func TestArgonDirectRoutingGuards(t *testing.T) {
	for _, relayDisabled := range []bool{false, true} {
		for _, guard := range []string{"disabled", "disabled sentinel", "no exact model", "weekly exhausted", "shared legacy weekly exhausted", "forbidden", "error", "no snapshot", "healthy"} {
			t.Run(guard+"/"+map[bool]string{true: "relay off", false: "single account"}[relayDisabled], func(t *testing.T) {
				host := relayTestAccount("host", true)
				accounts := []model.AccountInfo{host}
				if relayDisabled {
					accounts = append(accounts, relayTestAccount("backup", false))
				}
				quotas := map[string]model.AccountQuotaSnapshot{}
				if guard != "no snapshot" {
					quotas[host.ID] = invalidArgonQuota(host.ID, guard)
				}
				cs, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
				if err != nil {
					t.Fatal(err)
				}
				cfg := cs.Get()
				cfg.AccountPoolRelayConfig.Enabled = !relayDisabled
				if err := cs.Save(cfg); err != nil {
					t.Fatal(err)
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithConfigStore(cs))
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: argonHigh}
				if relayDisabled {
					got, err := p.SelectAccountWithContext(context.Background(), dCtx)
					if err != nil || got == nil || got.SelectedAccount.ID != host.ID || got.Strategy != "" || got.Reservation != nil {
						t.Fatalf("disabled scheduling did not pass through Argon host: %+v %v", got, err)
					}
					if next, err := p.SelectNextAfterFailure(context.Background(), "other", dCtx); next != nil || err != nil {
						t.Fatal("disabled scheduling reselected after failure")
					}
					if reservation, ok := p.AcquireRetryLease(host.ID, dCtx); !ok || reservation != nil {
						t.Fatal("disabled retry used Argon pool admission")
					}
					return
				}
				for _, retry := range []bool{false, true} {
					var got *model.AccountSelectionDecision
					if retry {
						got, err = p.SelectNextAfterFailure(context.Background(), "other", dCtx)
					} else {
						got, err = p.SelectAccountWithContext(context.Background(), dCtx)
					}
					wantDenied := guard != "healthy"
					if (err == ErrRoutingDenied) != wantDenied || (err != nil && err != ErrRoutingDenied) || (got != nil) == wantDenied {
						t.Fatalf("direct routing (retry=%t): %+v, %v", retry, got, err)
					}
				}
				dCtx.ModelID = "gemini"
				got, err := p.SelectAccountWithContext(context.Background(), dCtx)
				wantDenied := guard == "shared legacy weekly exhausted" || guard == "forbidden" || guard == "error" || guard == "no snapshot"
				if wantDenied {
					if got != nil || err != ErrRoutingDenied {
						t.Fatalf("ordinary direct admission bypassed %s: %+v, %v", guard, got, err)
					}
				} else if err != nil || got == nil || got.SelectedAccount.ID != host.ID {
					t.Fatalf("independent Argon denial blocked healthy ordinary quota: %+v, %v", got, err)
				}
			})
		}
	}
}

func TestArgonQuotaAndStateFamiliesStaySeparate(t *testing.T) {
	acc := relayTestAccount("account", true)
	snap := argonTestQuota(acc.ID, .8, time.Hour)
	quotas := map[string]model.AccountQuotaSnapshot{acc.ID: snap}
	cfg := model.AccountPoolRelayConfig{CandidateMinPercent: 5}
	dCtx := model.AccountDecisionContext{ModelID: argonHigh}
	tracker := NewCooldownTracker()
	tracker.MarkCooldown(acc.ID, time.Hour, "gemini")
	if got := FilterEligibleCandidates([]model.AccountInfo{acc}, quotas, dCtx, cfg, tracker, nil); len(got) != 1 {
		t.Fatal("independent Argon must not inherit Gemini temporary cooldown")
	}
	breaker := NewAccountCircuitBreaker()
	for range FailuresToTrip {
		breaker.RecordFailure(acc.ID, "gemini", 500)
	}
	if got := FilterEligibleCandidates([]model.AccountInfo{acc}, quotas, dCtx, cfg, nil, breaker); len(got) != 1 {
		t.Fatal("Argon must not inherit Gemini circuit breaker")
	}
	// 具体官方模型均要求权限证据，不能在缺少快照时按模型族放行。
	if got := FilterEligibleCandidates([]model.AccountInfo{acc}, nil, dCtx, cfg, nil, nil); len(got) != 0 {
		t.Fatal("Argon cannot route without evidence")
	}
	dCtx.ModelID = "gemini-2.5-pro"
	if got := FilterEligibleCandidates([]model.AccountInfo{acc}, nil, dCtx, cfg, nil, nil); len(got) != 0 {
		t.Fatal("ordinary model cannot route without exact support evidence")
	}
}

func TestArgonPreflightReasonUsesIndependentQuota(t *testing.T) {
	acc := relayTestAccount("account", true)
	snap := argonTestQuota(acc.ID, 0, time.Hour)
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, map[string]model.AccountQuotaSnapshot{acc.ID: snap}))
	if got := p.ResolvePreflightNoAccountReason("gemini", argonHigh); got != model.PreflightNoAccountReasonAllTrulyExhausted {
		t.Fatalf("exhausted Argon reason = %s", got)
	}
	for _, remaining := range []float64{.04, .001} {
		snap.Groups[1].Buckets[0].RemainingFraction = remaining
		snap.Groups[1].Buckets[0].Percentage = int(remaining * 100)
		if err := p.accountStore.SaveQuotaSnapshot(acc.ID, snap); err != nil {
			t.Fatal(err)
		}
		if got := p.ResolvePreflightNoAccountReason("gemini", argonHigh); got != model.PreflightNoAccountReasonAllBelowThreshold {
			t.Fatalf("low Argon reason (remaining=%g) = %s", remaining, got)
		}
		ordinary := relayTestQuota("ordinary", "gemini", remaining, .9)
		if IsQuotaZero(&ordinary, "gemini") != (ordinary.Groups[0].Buckets[0].Percentage == 0) {
			t.Fatal("ordinary Gemini percentage-based exhaustion semantics changed")
		}
	}
}

func TestArgonRevokedSupportCannotReuseBindings(t *testing.T) {
	for _, strategy := range argonStrategies {
		for _, mode := range []string{"session", "subagent", "auxiliary", "retry"} {
			for _, guard := range []string{"disabled", "no exact model"} {
				t.Run(string(strategy)+"/"+mode+"/"+guard, func(t *testing.T) {
					host, serving, next := relayTestAccount("host", true), relayTestAccount("serving", false), relayTestAccount("next", false)
					accounts := []model.AccountInfo{host, serving, next}
					quotas := map[string]model.AccountQuotaSnapshot{
						host.ID: invalidArgonQuota(host.ID, "disabled"), serving.ID: argonTestQuota(serving.ID, .8, time.Hour),
						next.ID: invalidArgonQuota(next.ID, "no exact model"),
					}
					p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
					dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: argonHigh, SessionID: "parent"}
					initial, err := p.SelectAccountWithContext(context.Background(), dCtx)
					if err != nil || initial == nil || initial.SelectedAccount == nil || initial.SelectedAccount.ID != serving.ID {
						t.Fatalf("initial serving account = %+v, %v", initial, err)
					}
					for id, snap := range map[string]model.AccountQuotaSnapshot{
						serving.ID: invalidArgonQuota(serving.ID, guard), next.ID: argonTestQuota(next.ID, .8, time.Hour),
					} {
						if err := p.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
							t.Fatal(err)
						}
					}
					if mode == "subagent" {
						dCtx.SessionID, dCtx.ParentSessionID, dCtx.IsSubagent = "child", "parent", true
					}
					dCtx.IsAuxiliaryTask = mode == "auxiliary"
					var got *model.AccountSelectionDecision
					if mode == "retry" {
						got, err = p.SelectNextAfterFailure(context.Background(), host.ID, dCtx)
					} else {
						got, err = p.SelectAccountWithContext(context.Background(), dCtx)
					}
					if err != nil || got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID != next.ID {
						t.Fatalf("revoked serving account reused (%s): %+v, %v", guard, got, err)
					}
				})
			}
		}
	}
}

func TestArgonUnavailableDoesNotBlockOrdinaryModels(t *testing.T) {
	for _, strategy := range argonStrategies {
		for _, modelID := range []string{"gemini-2.5-pro", "claude-sonnet"} {
			t.Run(string(strategy)+"/"+modelID, func(t *testing.T) {
				host, backup := relayTestAccount("host", true), relayTestAccount("backup", false)
				accounts := []model.AccountInfo{host, backup}
				quotas := make(map[string]model.AccountQuotaSnapshot)
				for _, acc := range accounts {
					snap := argonTestQuota(acc.ID, 0, time.Hour)
					snap.Models[0].Disabled = true
					snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: modelID, Window: model.QuotaWindowUnknown})
					snap.Groups = append(snap.Groups, relayTestQuota(acc.ID, "claude", .9, .9).Groups...)
					quotas[acc.ID] = snap
				}
				p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
				dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: modelID, SessionID: "ordinary"}
				initial, err := p.SelectAccountWithContext(context.Background(), dCtx)
				if err != nil || initial == nil || initial.SelectedAccount == nil {
					t.Fatalf("ordinary initial selection blocked by Argon: %+v, %v", initial, err)
				}
				got, err := p.SelectNextAfterFailure(context.Background(), initial.SelectedAccount.ID, dCtx)
				if err != nil || got == nil || got.SelectedAccount == nil || got.SelectedAccount.ID == initial.SelectedAccount.ID {
					t.Fatalf("ordinary reselection blocked by Argon: %+v, %v", got, err)
				}
			})
		}
	}
}

func TestArgonStrategySortingUsesIndependentQuota(t *testing.T) {
	host, a, b := relayTestAccount("host", true), relayTestAccount("a", false), relayTestAccount("b", false)
	accounts := []model.AccountInfo{host, a, b}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID: invalidArgonQuota(host.ID, "disabled"),
		a.ID:    argonTestQuota(a.ID, .8, 48*time.Hour), b.ID: argonTestQuota(b.ID, .8, time.Hour),
	}
	// 普通 Gemini 的重置顺序恰好相反，误用该池会选 a。
	for id, after := range map[string]time.Duration{a.ID: time.Hour, b.ID: 48 * time.Hour} {
		s := quotas[id]
		reset := time.Now().Add(after).Unix()
		s.Groups[0].Buckets[0].ResetTimeEpochSeconds = &reset
		quotas[id] = s
	}
	for _, strategy := range argonStrategies {
		t.Run(string(strategy), func(t *testing.T) {
			p := NewAccountPool(relayTestStore(t, accounts, quotas), WithStrategy(strategy))
			if got := p.GetTopRelayBackupAccounts(host.ID, argonHigh); len(got) != 1 || got[0].ID != b.ID {
				t.Fatalf("backup preview used ordinary pool: %+v", got)
			}
			dCtx := model.AccountDecisionContext{HostAccountID: host.ID, ModelID: argonHigh, SessionID: "new"}
			got, err := p.SelectAccountWithContext(context.Background(), dCtx)
			if err != nil || got == nil || got.SelectedAccount.ID != b.ID {
				t.Fatalf("strategy used ordinary Gemini quota: %+v, %v", got, err)
			}
			if strategy == model.StrategyRoundRobin {
				selector := NewSWRRAccountSelector(nil, nil)
				got, err = selector.SelectNextAfterFailure(context.Background(), host.ID, []model.AccountInfo{a, b}, quotas, dCtx)
				if err != nil || got == nil || got.SelectedAccount.ID != b.ID {
					t.Fatalf("SWRR retry urgency used ordinary pool: %+v, %v", got, err)
				}
			}
			if got := p.GetRankedBackupCandidates(host.ID, argonHigh); len(got) != 2 || got[0].ID != b.ID {
				t.Fatalf("backup ranking used ordinary pool: %+v", got)
			}
		})
	}
}

func TestDynamicArgonVariantDiscoveryAndUnknownBoundary(t *testing.T) {
	emptyReg := store.NewOfficialIdentityRegistry("")
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(emptyReg))

	if got := ResolveQuotaFamily("MODEL_PLACEHOLDER_M999"); got != "gemini" {
		t.Fatalf("unregistered placeholder classified as %q, want gemini", got)
	}
	groupOnly := argonTestQuota("group-only", .8, time.Hour)
	groupOnly.Models = nil
	if passArgonModelSupport(&groupOnly, model.QuotaGroupGeminiArgon) {
		t.Fatal("empty known variants allowed ambiguous group-only Argon query")
	}
	if passModelSupport(&groupOnly, "MODEL_PLACEHOLDER_M999") {
		t.Fatal("unregistered placeholder passed model support")
	}

	emptyReg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-5-argon-pro", CanonicalModelID: "gemini-5-argon-pro", RuntimeModelID: "MODEL_PLACEHOLDER_M801"},
	})
	if got := ResolveQuotaFamily("MODEL_PLACEHOLDER_M801"); got != model.QuotaGroupGeminiArgon {
		t.Fatalf("registered Argon placeholder classified as %q, want %s", got, model.QuotaGroupGeminiArgon)
	}
	poolSnap := argonTestQuota("peer", .8, time.Hour)
	poolSnap.Models = []model.ModelQuotaInfo{
		{ID: "gemini-5-argon-lite", Window: model.QuotaWindowWeekly, RemainingFraction: .8},
		{ID: "gemini-5-argon-disabled", Disabled: true},
	}
	variants := ResolveKnownArgonVariantIDs(map[string]model.AccountQuotaSnapshot{"peer": poolSnap})
	want := []string{"gemini-5-argon-lite", "gemini-5-argon-pro"}
	if strings.Join(variants, ",") != strings.Join(want, ",") {
		t.Fatalf("ResolveKnownArgonVariantIDs = %v, want %v", variants, want)
	}
}

func TestArgonPostSunsetOrchestratorFallbackLocationCooldownAndPreflight(t *testing.T) {
	cachePath := t.TempDir() + "/identity_cache.json"
	preSunsetReg := store.NewOfficialIdentityRegistry(cachePath)
	preSunsetReg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-4-argon-thinking", CanonicalModelID: "gemini-4-argon-thinking", RuntimeModelID: "MODEL_PLACEHOLDER_M417"},
		{CatalogModelID: "gemini-pro-orchestrator-argon", CanonicalModelID: "gemini-pro-orchestrator-argon", RuntimeModelID: "MODEL_PLACEHOLDER_M888"},
	})
	// 模拟重启加载停供前的磁盘缓存（含旧 gemini-4-argon-thinking）
	reg := store.NewOfficialIdentityRegistry(cachePath)
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	// 1. 基础 gemini-4-argon-* 完全缺席（无 -disabled 哨兵）或保留 disabled 哨兵时，
	//    ResolveKnownArgonVariantIDs 均忽略陈旧磁盘缓存并回退纳入活跃编排器，且目录刷新后自动清除陈旧基础变体。
	reset := time.Now().Add(24 * time.Hour).Unix()
	fam := "gemini"
	absentSnap := model.AccountQuotaSnapshot{
		AccountID: "post-sunset-absent",
		Groups: []model.QuotaGroup{{
			ID: model.QuotaGroupGeminiArgon, Family: "gemini",
			Buckets: []model.ModelQuotaInfo{{ID: "gemini-argon-weekly", Family: &fam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, Percentage: 85, ResetTimeEpochSeconds: &reset}},
		}},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-pro-orchestrator-g1-pro", DisplayName: "Orchestrator (Argon)", RuntimeModelID: "MODEL_PLACEHOLDER_M668", Family: &fam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, Percentage: 85, ResetTimeEpochSeconds: &reset},
		},
	}
	absentQuotas := map[string]model.AccountQuotaSnapshot{"post-sunset-absent": absentSnap}
	if got := ResolveKnownArgonVariantIDs(absentQuotas); !passArgonModelSupport(&absentSnap, model.QuotaGroupGeminiArgon, absentQuotas) || len(got) == 0 {
		t.Fatalf("stale persisted gemini-4-argon-thinking poisoned post-sunset absent snapshot: variants=%v", got)
	}

	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-pro-orchestrator-argon", CanonicalModelID: "gemini-pro-orchestrator-argon", RuntimeModelID: "MODEL_PLACEHOLDER_M888"},
	})
	if got := ResolveKnownArgonVariantIDs(); strings.Join(got, ",") != "gemini-pro-orchestrator-argon" {
		t.Fatalf("catalog refresh did not prune sunset base Argon variants: got %v", got)
	}

	sunsetSnap := model.AccountQuotaSnapshot{
		AccountID: "post-sunset",
		Groups: []model.QuotaGroup{{
			ID: model.QuotaGroupGeminiArgon, Family: "gemini",
			Buckets: []model.ModelQuotaInfo{{ID: "gemini-argon-weekly", Family: &fam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, Percentage: 85, ResetTimeEpochSeconds: &reset}},
		}},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-disabled", Disabled: true},
			{ID: "gemini-pro-orchestrator-argon", RuntimeModelID: "MODEL_PLACEHOLDER_M888", Family: &fam, Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, Percentage: 85, ResetTimeEpochSeconds: &reset},
		},
	}
	quotas := map[string]model.AccountQuotaSnapshot{"post-sunset": sunsetSnap}
	if got := ResolveKnownArgonVariantIDs(quotas); strings.Join(got, ",") != "gemini-pro-orchestrator-argon" {
		t.Fatalf("post-sunset ResolveKnownArgonVariantIDs = %v, want [gemini-pro-orchestrator-argon]", got)
	}
	if !passArgonModelSupport(&sunsetSnap, "gemini-pro-orchestrator-argon", quotas) || !passArgonModelSupport(&sunsetSnap, model.QuotaGroupGeminiArgon, quotas) {
		t.Fatal("post-sunset active gemini-pro-orchestrator-argon rejected by stale gemini-4-argon-disabled")
	}

	// 2. location_unsupported 施加短时全账号级冷却并清理粘性会话绑定，不写永久封禁。
	acc := relayTestAccount("loc-acc", true)
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{acc}, quotas))
	p.GetStickySelector().BindSession("sess-loc", "gemini", acc.ID)
	p.BeginRelayAttempt(acc.ID, "gemini-pro-orchestrator-argon").Complete(&model.RelayResult{
		StatusCode:  400,
		FailureKind: "location_unsupported",
	})
	if !p.cooldownTracker.IsCoolingDown(acc.ID, "gemini") || !p.cooldownTracker.IsCoolingDown(acc.ID, "claude") {
		t.Fatal("expected account-wide short cooldown on location_unsupported")
	}
	if _, bound := p.GetStickySelector().GetBoundAccount("sess-loc", "gemini"); bound {
		t.Fatal("expected sticky session binding invalidated on location_unsupported")
	}
	if p.accountStore.GetAccounts()[0].IsSuspended() {
		t.Fatal("location_unsupported must not mark account suspended")
	}

	// 3. [P3-2] 无可恢复账号时，AdmissionRejectedProviderOrModel（如 GeminiStatus=RESTRICTED）准确归入 MODEL_UNSUPPORTED。
	restricted := relayTestAccount("gem-restricted", true)
	restricted.GeminiStatus = model.ProviderStatusRestricted
	ordSnap := relayTestQuota(restricted.ID, "gemini", 0.9, 0.9)
	ordSnap.Models = []model.ModelQuotaInfo{{ID: "gemini-2.5-pro", Window: model.QuotaWindowUnknown}}
	p2 := NewAccountPool(relayTestStore(t, []model.AccountInfo{restricted}, map[string]model.AccountQuotaSnapshot{restricted.ID: ordSnap}))
	if got := p2.ResolvePreflightNoAccountReason("gemini", "gemini-2.5-pro"); got != model.PreflightNoAccountReasonModelUnsupported {
		t.Fatalf("preflight reason for GeminiStatus=RESTRICTED = %q, want %q", got, model.PreflightNoAccountReasonModelUnsupported)
	}
}
