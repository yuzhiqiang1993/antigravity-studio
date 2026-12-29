package hud

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestLocalToolQuotaUsesOfficialModelID(t *testing.T) {
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveQuotaSnapshot("acct", model.AccountQuotaSnapshot{
		AccountID: "acct",
		Groups: []model.QuotaGroup{
			{Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-5h", Window: "5h", RemainingFraction: .82}}},
			{Family: "claude", Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: "5h", RemainingFraction: .16}}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	server := proxy.NewServer(nil, accounts, nil, nil, nil, nil)
	defer server.Stop()
	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{{
		CanonicalModelID: "claude-sonnet-4-6", RuntimeModelID: "MODEL_PLACEHOLDER_M403",
	}})
	deps := &Deps{ProxyServer: server, Identities: reg}
	step := &session.SessionDBLiveStep{StepType: 132, ToolName: "run_command"}
	for _, tc := range []struct{ id, want string }{
		{"MODEL_PLACEHOLDER_M403", "5h 16.00%"},
		{"MODEL_PLACEHOLDER_M404", ""},
		{"gemini-3-pro", "5h 82.00%"},
	} {
		cand := localSessionCandidate{accountID: "acct", isOfficial: true, modelID: tc.id}
		node := buildLocalRunningTopologyNode(deps, &cand, step, "app", "", "", 0)
		if node.QuotaBadgeText != tc.want {
			t.Errorf("%s quota = %q, want %q", tc.id, node.QuotaBadgeText, tc.want)
		}
	}
}
