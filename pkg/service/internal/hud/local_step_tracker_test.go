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
	if route := buildComposerHUDRoutingFromActivity(&Deps{Identities: reg}, row, row, nil, "", "en"); route.DisplayModel != current || route.RuntimeModelID != slot {
		t.Errorf("gateway routing lost model identity: %+v", route)
	}
}

func TestLocalStepDoesNotSearchHistoryForKnownFields(t *testing.T) {
	for _, tc := range []struct {
		name, model, storedModel string
		context, storedContext   int64
	}{
		{"need context", "current", "", 0, 150},
		{"need model", "", "current", 150, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "session.db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			chat := appendTestProtoBytes(nil, 19, []byte(tc.storedModel))
			chat = appendTestProtoBytes(chat, 4, appendTestProtoVarint(nil, 2, uint64(tc.storedContext)))
			// 旧行被读取就触发整数溢出。拿到缺少的字段后必须立刻停下。
			if _, err := db.Exec(`
				CREATE TABLE generations (idx INTEGER PRIMARY KEY, data BLOB);
				INSERT INTO generations VALUES (0, NULL), (1, ?);
				CREATE VIEW gen_metadata AS SELECT idx,
					CASE WHEN idx = 0 THEN abs(-9223372036854775808) ELSE data END AS data
					FROM generations`, appendTestProtoBytes(nil, 1, chat)); err != nil {
				t.Fatal(err)
			}
			deps := &Deps{Sessions: session.NewReader(), Identities: store.NewOfficialIdentityRegistry("")}
			cand := localSessionCandidate{isOfficial: true, isSubagent: true, modelID: tc.model, contextTokens: tc.context}
			node := localTopologyNode(deps, &cand, "app", "", path)
			if node.ContextTokens != 150 || node.RuntimeModelID != "current" {
				t.Fatalf("model = %q, context = %d", node.RuntimeModelID, node.ContextTokens)
			}
		})
	}
}

func TestLocalBYOKResponseDoesNotIdentifyCalledModel(t *testing.T) {
	const (
		requested = "byok-gpt-6-2-astra-db498837-max"
		runtimeID = "MODEL_PLACEHOLDER_M999"
		reported  = "provider-response-only"
	)
	for _, tc := range []struct {
		name, identity, extra                 string
		wantRequest, wantRuntime, wantDisplay string
	}{
		{
			name:        "internal request and runtime IDs",
			identity:    `{"requested_model_id":"byok-gpt-6-2-astra-db498837-max","runtime_model_id":"MODEL_PLACEHOLDER_M999","response_model_id":"provider-response-only"}`,
			wantRequest: requested, wantRuntime: runtimeID,
		},
		{
			name:     "response only",
			identity: `{"response_model_id":"provider-response-only"}`,
		},
		{
			name:     "provider target without a requested model",
			identity: `{"provider_model_id":"configured-target","response_model_id":"provider-response-only"}`,
		},
		{
			name:        "name without IDs",
			identity:    `{"display_name":"My model","response_model_id":"provider-response-only"}`,
			extra:       `{"response_model_id":"outdated-response"}`,
			wantDisplay: "My model",
		},
		{
			name:  "legacy response metadata",
			extra: `{"response_model_id":"provider-response-only"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ok, cand := parseLocalStepCandidateRow(store.LocalStepActivityRow{
				SessionID: "11111111-2222-3333-4444-555555555558", StatusCode: 200, ProviderName: "ThirdParty",
				ModelIdentityJSON: tc.identity, ExtraMetadataJSON: tc.extra,
			})
			if !ok {
				t.Fatal("expected local candidate")
			}
			node := buildLocalBackgroundTopologyNode(&Deps{}, &cand, backgroundTaskSummary{Count: 1}, "app", "", 0)
			if node.ModelName == reported || node.RequestedModelID != tc.wantRequest || node.RuntimeModelID != tc.wantRuntime ||
				node.UpstreamModelID != "" || node.ResponseModelID != reported {
				t.Errorf("name=%q, unexpected model attribution: %+v", node.ModelName, node.SessionAttribution)
			}
			route := BuildRoutingFromSession(nil, &node, "", "en")
			if route.DisplayModel != tc.wantDisplay || route.RequestedModelID != tc.wantRequest || route.RuntimeModelID != tc.wantRuntime ||
				route.UpstreamModelID != "" || route.ResponseModelID != reported {
				t.Errorf("unexpected BYOK routing: %+v", route)
			}
		})
	}
}
