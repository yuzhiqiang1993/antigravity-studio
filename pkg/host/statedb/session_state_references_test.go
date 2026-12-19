package statedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/test/itemtable"
)

type layoutFixture struct {
	Storage          map[string]json.RawMessage `json:"antigravity-storage,omitempty"`
	LastConversation string                     `json:"lastConversationId,omitempty"`
}

type layoutNode struct {
	Kind     string       `json:"type"`
	ID       string       `json:"cascadeId,omitempty"`
	Children []layoutNode `json:"children,omitempty"`
}

func layoutWithPanes(t *testing.T, name string, ids ...string) layoutFixture {
	t.Helper()
	var children []layoutNode
	for _, id := range ids {
		children = append(children, layoutNode{Kind: "pane", ID: id})
	}
	node := layoutNode{Kind: "split", Children: children}
	if len(children) == 1 {
		node = children[0]
	}
	raw, err := json.Marshal(map[string]layoutNode{"rootNode": node})
	if err != nil {
		t.Fatal(err)
	}
	return layoutFixture{Storage: map[string]json.RawMessage{LayoutKeyPrefix + name: raw}}
}

func createHostStateDBFixture(t *testing.T, dbPath string, extState layoutFixture) *sql.DB {
	t.Helper()
	db := itemtable.Open(t, dbPath)
	itemtable.Exec(t, db, "PRAGMA journal_mode=WAL; "+itemtable.Schema)
	raw, err := json.Marshal(extState)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ItemTable VALUES ('google.google-antigravity', ?)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCollectHostStateReferencesIDEAndVSCodeInsiders(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}

	ideID := "11111111-2222-3333-4444-555555555555"
	stableID := "22222222-3333-4444-5555-666666666666"
	insidersID := "33333333-4444-5555-6666-777777777777"
	wsID := "44444444-5555-6666-7777-888888888888"

	idePath, err := ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	vsPath, err := ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	codeDir := filepath.Dir(filepath.Dir(filepath.Dir(vsPath)))
	insidersPath := filepath.Join(filepath.Dir(codeDir), "Code - Insiders", "User", "globalStorage", "state.vscdb")
	wsPath := filepath.Join(filepath.Dir(filepath.Dir(insidersPath)), "workspaceStorage", "ws-1", "state.vscdb")

	createHostStateDBFixture(t, idePath, layoutWithPanes(t, "main", "_new", ideID))
	createHostStateDBFixture(t, vsPath, layoutWithPanes(t, "main", "_new", stableID))
	createHostStateDBFixture(t, insidersPath, layoutWithPanes(t, "main", "_new", insidersID))
	createHostStateDBFixture(t, wsPath, layoutFixture{LastConversation: wsID})

	var cache StateRefCache
	res := CollectHostStateReferences(context.Background(), &cache)
	if res.Incomplete {
		t.Fatalf("unexpected incomplete result: %+v", res)
	}
	if !res.ByID[ideID][model.SessionSourceIDE] {
		t.Fatalf("missing IDE ref: %+v", res.ByID)
	}
	for _, id := range []string{stableID, insidersID, wsID} {
		if !res.ByID[id][model.SessionSourceVSCode] {
			t.Fatalf("missing VSCode ref for %s: %+v", id, res.ByID)
		}
	}

	// 再次扫描应命中缓存；清空缓存后仍可重建。
	cachedRes := CollectHostStateReferences(context.Background(), &cache)
	if cachedRes.Incomplete || !cachedRes.ByID[insidersID][model.SessionSourceVSCode] {
		t.Fatalf("cache hit failed: %+v", cachedRes)
	}
	cache.Clear()
	rebuilt := CollectHostStateReferences(context.Background(), &cache)
	if rebuilt.Incomplete || !rebuilt.ByID[ideID][model.SessionSourceIDE] {
		t.Fatalf("rebuild after clear failed: %+v", rebuilt)
	}
}

func TestCollectHostStateReferencesWALUpdateAndPartialErrors(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}

	idePath, err := ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	firstID := "aaaaaaaa-1111-2222-3333-bbbbbbbbbbbb"
	secondID := "cccccccc-1111-2222-3333-dddddddddddd"

	layout := layoutWithPanes(t, "ok", firstID)
	layout.Storage[LayoutKeyPrefix+"broken"] = json.RawMessage(`"{not json"`)
	db := createHostStateDBFixture(t, idePath, layout)

	vsPath, err := ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	brokenWS := filepath.Join(filepath.Dir(filepath.Dir(vsPath)), "workspaceStorage", "broken", "state.vscdb")
	if err := os.MkdirAll(filepath.Dir(brokenWS), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(brokenWS, []byte("not-sqlite"), 0644); err != nil {
		t.Fatal(err)
	}

	var cache StateRefCache
	res := CollectHostStateReferences(context.Background(), &cache)
	if !res.Incomplete || !res.ByID[firstID][model.SessionSourceIDE] {
		t.Fatalf("expected incomplete=true with valid ref kept, got %+v", res)
	}

	updatedRaw, err := json.Marshal(layoutWithPanes(t, "ok", firstID, secondID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT OR REPLACE INTO ItemTable VALUES ('google.google-antigravity', ?)`, string(updatedRaw)); err != nil {
		t.Fatal(err)
	}

	resAfterWAL := CollectHostStateReferences(context.Background(), &cache)
	if !resAfterWAL.ByID[secondID][model.SessionSourceIDE] {
		t.Fatalf("expected WAL update to invalidate cache and expose %s, got %+v", secondID, resAfterWAL)
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	canceledRes := CollectHostStateReferences(canceledCtx, &cache)
	if !canceledRes.Incomplete {
		t.Fatalf("expected canceled context to mark incomplete")
	}
}

func TestCollectHostStateReferencesWarmCacheCanceledCtxGlobalStorageOnly(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}

	vsPath, err := ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	sid := "11111111-1111-4111-8111-111111111111"
	createHostStateDBFixture(t, vsPath, layoutWithPanes(t, "main", sid))

	var cache StateRefCache
	warm := CollectHostStateReferences(context.Background(), &cache)
	if warm.Incomplete || !warm.ByID[sid][model.SessionSourceVSCode] {
		t.Fatalf("expected warm scan success, got %+v", warm)
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	res := CollectHostStateReferences(canceledCtx, &cache)
	if !res.Incomplete {
		t.Fatalf("expected canceled context with warm cache and globalStorage-only to mark Incomplete=true, got %+v", res)
	}
}
