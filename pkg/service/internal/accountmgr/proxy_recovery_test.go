package accountmgr

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestProxyRecoveryPlanAndApplySyncsBrowserAndClearsRisk(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	acc := model.AccountInfo{
		ID:       "acc-risk",
		IsActive: true,
		Profile:  model.AccountProfile{Email: "risk@example.org"},
		Tokens:   model.OAuthTokens{RefreshToken: "rt"},
		ProxyConfig: &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     "127.0.0.1",
			Port:     7890,
		},
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{acc}); err != nil {
		t.Fatal(err)
	}

	ap := pool.NewAccountPool(accounts, nil, nil, nil)
	telemetry := ap.GetTelemetry()
	for range 3 {
		telemetry.RecordFailureSignal(acc.ID, "transport")
	}

	var syncedAccount, syncedRegion string
	s := Service{
		Accounts:     accounts,
		Pool:         ap,
		GatewayPort:  func() int { return 8321 },
		EnforceRelay: func() {},
		ScanProxyHints: func() []model.LocalProxyHint {
			return []model.LocalProxyHint{
				{Label: "7890 · Old Node", Source: "clash_listener", Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890, Region: "US", Reachable: true},
				{Label: "7891 · Tokyo Fast", Source: "clash_listener", Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7891, Region: "JP", Reachable: true},
			}
		},
		NodeCheckSnapshot: func() model.NodeCheckSnapshot {
			return model.NodeCheckSnapshot{
				Stage: "done",
				Results: []model.NodeCheckResult{
					{Name: "Tokyo Fast", Region: "JP", Status: "ok", Rank: 1, LatencyMS: 88},
				},
			}
		},
		BoundBrowserSummary: func(accountID string) (string, string) {
			if accountID == acc.ID {
				return "mp-1", "Tokyo Chrome"
			}
			return "", ""
		},
		SyncBoundBrowser: func(accountID, region string) (bool, string, error) {
			syncedAccount = accountID
			syncedRegion = region
			return true, "Tokyo Chrome", nil
		},
	}

	risks := s.GetProxyRiskAccounts()
	if risks[acc.ID] != 3 {
		t.Fatalf("expected proxy risk count 3, got %+v", risks)
	}

	plan, err := s.GetAccountProxyRecoveryPlan(acc.ID)
	if err != nil {
		t.Fatalf("GetAccountProxyRecoveryPlan failed: %v", err)
	}
	if plan.ConsecutiveFailures != 3 || !plan.HasNodeCheckResult || plan.BoundBrowserProfileID != "mp-1" {
		t.Fatalf("unexpected recovery plan header: %+v", plan)
	}
	if len(plan.Candidates) != 2 || plan.Candidates[0].Port != 7891 || !plan.Candidates[0].Recommended || plan.Candidates[0].LatencyMs != 88 {
		t.Fatalf("expected port 7891 Tokyo Fast recommended first, got %+v", plan.Candidates)
	}

	res, err := s.ApplyAccountProxyFix(model.ApplyAccountProxyFixRequest{
		AccountID:          acc.ID,
		Protocol:           model.OutboundProxyProtocolHTTP,
		Host:               "127.0.0.1",
		Port:               7891,
		Region:             "JP",
		SyncBrowserProfile: true,
	})
	if err != nil {
		t.Fatalf("ApplyAccountProxyFix failed: %v", err)
	}
	if !res.ProxyApplied || !res.BrowserSynced || res.BrowserProfileName != "Tokyo Chrome" {
		t.Fatalf("unexpected fix result: %+v", res)
	}
	if syncedAccount != acc.ID || syncedRegion != "JP" {
		t.Fatalf("expected browser sync for (%s, JP), got (%s, %s)", acc.ID, syncedAccount, syncedRegion)
	}
	if after := s.GetProxyRiskAccounts(); len(after) != 0 {
		t.Fatalf("expected proxy risk cleared after fix, got %+v", after)
	}
	saved := accounts.AccountsSnapshotReadOnly()
	if len(saved) != 1 || saved[0].ProxyConfig == nil || saved[0].ProxyConfig.Port != 7891 {
		t.Fatalf("expected account proxy persisted to 7891, got %+v", saved)
	}
}
