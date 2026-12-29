package hud

import (
	"database/sql"
	"path/filepath"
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

func TestLocalStepContextFallbackKeepsCurrentModel(t *testing.T) {
	const (
		previous = "gemini-3-pro"
		current  = "claude-sonnet-4-6"
		slot     = "MODEL_PLACEHOLDER_M403"
	)
	dbPath := filepath.Join(t.TempDir(), "conversation.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB)"); err != nil {
		t.Fatal(err)
	}
	usage := appendTestProtoVarint(nil, 2, 150)
	chat := appendTestProtoBytes(nil, 19, []byte(previous))
	chat = appendTestProtoBytes(chat, 4, usage)
	if _, err := db.Exec("INSERT INTO gen_metadata VALUES (1, ?)", appendTestProtoBytes(nil, 1, chat)); err != nil {
		t.Fatal(err)
	}

	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{{CanonicalModelID: current, RuntimeModelID: slot}})
	deps := &Deps{Sessions: session.NewReader(), Identities: reg}
	step := &session.SessionDBLiveStep{StepType: 132, ToolName: "run_command"}
	bg := backgroundTaskSummary{Count: 1, DBPath: dbPath}
	for _, tc := range []struct {
		id, wantName, wantID string
		tokens, wantTokens   int64
	}{
		{slot, current, slot, 420, 420},
		{slot, current, slot, 0, 150},
		{"", previous, previous, 420, 420},
	} {
		cand := localSessionCandidate{isOfficial: true, modelID: tc.id, contextTokens: tc.tokens}
		for _, node := range []model.ActiveSessionNodeState{
			buildLocalRunningTopologyNode(deps, &cand, step, "app", "", dbPath, 0),
			buildLocalBackgroundTopologyNode(deps, &cand, bg, "app", "", 0),
		} {
			if node.ModelName != tc.wantName || node.RuntimeModelID != tc.wantID || node.ContextTokens != tc.wantTokens {
				t.Errorf("%s with model=%q tokens=%d: got name=%q runtime=%q tokens=%d, want %q %q %d",
					node.ActionKind, tc.id, tc.tokens, node.ModelName, node.RuntimeModelID, node.ContextTokens, tc.wantName, tc.wantID, tc.wantTokens)
			}
			if route := BuildRoutingFromSession(reg, &node, "", "en"); route.DisplayModel != tc.wantName || route.RuntimeModelID != tc.wantID {
				t.Errorf("%s routing lost model identity: %+v", node.ActionKind, route)
			}
		}
	}
	row := model.ActivityLog{ModelID: new(slot), IsOfficialPassthrough: true}
	if route := buildComposerHUDRoutingFromActivity(reg, nil, row, row, nil, "", "en"); route.DisplayModel != current || route.RuntimeModelID != slot {
		t.Errorf("gateway routing lost model identity: %+v", route)
	}
}
