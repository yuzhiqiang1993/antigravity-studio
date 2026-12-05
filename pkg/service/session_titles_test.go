package service

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/sessionstate"
)

func TestEnrichActivitySessionTitles(t *testing.T) {
	home := t.TempDir()
	appRoot := filepath.Join(home, "app")
	cliRoot := filepath.Join(home, "cli")

	const (
		dbSessionID     = "11111111-1111-1111-1111-111111111111"
		customSessionID = "22222222-2222-2222-2222-222222222222"
		cliSessionID    = "33333333-3333-3333-3333-333333333333"
		subagentID      = "44444444-4444-4444-4444-444444444444"
		unknownID       = "55555555-5555-5555-5555-555555555555"
	)

	// 1. SQLite conversation_summaries.db
	writeSessionFixture(t, filepath.Join(appRoot, "conversations", dbSessionID+".pb"), "physical")
	db, err := sql.Open("sqlite", filepath.Join(appRoot, "conversation_summaries.db"))
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, last_modified_time TEXT)`); err != nil {
		_ = db.Close()
		t.Fatalf("create summary table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO conversation_summaries VALUES (?, ?, '', '2026-11-12T00:00:00Z')`, dbSessionID, "<tag>优化调用日志标题</tag>\n第二行"); err != nil {
		_ = db.Close()
		t.Fatalf("insert summary row: %v", err)
	}
	_ = db.Close()

	// 2. custom-meta.json 覆盖标题
	writeSessionFixture(t, filepath.Join(appRoot, "brain", customSessionID, "custom-meta.json"), `{"customTitle":"自定义会话标题","titleUpdatedAt":9999999999999}`)

	// 3. CLI history.jsonl
	writeSessionFixture(t, filepath.Join(cliRoot, "history.jsonl"), `{"conversationId":"`+cliSessionID+`","display":"CLI 会话标题","timestamp":100}`+"\n")

	now := time.Unix(1_700_000_000, 0)
	svc := &StudioService{
		sessionRootsOverride: []sessionRoot{
			{sourceType: model.SessionSourceStandaloneApp, rootDir: appRoot},
			{sourceType: model.SessionSourceCLI, rootDir: cliRoot},
		},
		parentSessionResolver: func(id string) string {
			if id == subagentID {
				return dbSessionID
			}
			return ""
		},
		sessionMgr: sessionstate.SessionCoordinator{TitleNowFunc: func() time.Time { return now }},
	}

	strPtr := func(v string) *string { return &v }
	metaParent := `{"parent_session_id":"` + customSessionID + `"}`
	compoundID := customSessionID + "::sub1"

	logs := []model.ActivityLog{
		{ID: "1", SessionID: strPtr(dbSessionID)},
		{ID: "2", SessionID: strPtr(customSessionID)},
		{ID: "3", SessionID: strPtr(cliSessionID)},
		{ID: "4", SessionID: strPtr(subagentID)},
		{ID: "5", SessionID: strPtr("66666666-6666-6666-6666-666666666666"), ExtraMetadataJSON: &metaParent},
		{ID: "6", SessionID: strPtr(compoundID)},
		{ID: "7", SessionID: strPtr(unknownID)},
		{ID: "8", SessionID: nil},
	}

	enrichActivityLogsSessionTitles(svc, logs)

	checkTitle := func(idx int, want string) {
		t.Helper()
		got := ""
		if logs[idx].SessionTitle != nil {
			got = *logs[idx].SessionTitle
		}
		if got != want {
			t.Fatalf("logs[%d].SessionTitle = %q, want %q", idx, got, want)
		}
	}
	checkTitle(0, "优化调用日志标题")
	checkTitle(1, "自定义会话标题")
	checkTitle(2, "CLI 会话标题")
	checkTitle(3, "优化调用日志标题")
	checkTitle(4, "自定义会话标题")
	checkTitle(5, "自定义会话标题")
	checkTitle(6, "")
	checkTitle(7, "")

	// 验证在途会话同步富集
	active := []model.ActiveSessionNodeState{{SessionID: dbSessionID}, {SessionID: unknownID}}
	enrichActiveSessionsTitles(svc, active)
	if active[0].SessionTitle != "优化调用日志标题" || active[1].SessionTitle != "" {
		t.Fatalf("unexpected active titles: %+v", active)
	}

	// 验证缓存与失效：改写 custom-meta 后，TTL 内仍命中缓存；invalidate 后读取最新标题
	writeSessionFixture(t, filepath.Join(appRoot, "brain", customSessionID, "custom-meta.json"), `{"customTitle":"已重命名标题","titleUpdatedAt":9999999999999}`)
	cachedLogs := []model.ActivityLog{{ID: "9", SessionID: strPtr(customSessionID)}}
	enrichActivityLogsSessionTitles(svc, cachedLogs)
	if cachedLogs[0].SessionTitle == nil || *cachedLogs[0].SessionTitle != "自定义会话标题" {
		t.Fatalf("expected cached title within TTL, got %+v", cachedLogs[0].SessionTitle)
	}

	svc.sessionMgr.InvalidateTitles(customSessionID)
	freshLogs := []model.ActivityLog{{ID: "10", SessionID: strPtr(customSessionID)}}
	enrichActivityLogsSessionTitles(svc, freshLogs)
	if freshLogs[0].SessionTitle == nil || *freshLogs[0].SessionTitle != "已重命名标题" {
		t.Fatalf("expected refreshed title after invalidation, got %+v", freshLogs[0].SessionTitle)
	}
}
