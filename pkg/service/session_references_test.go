package service

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	_ "modernc.org/sqlite"
)

func sessionStateFixture(t *testing.T, path string, value any) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ItemTable VALUES ('google.google-antigravity', ?)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSessionReferencesStructuredWALAndCatalog(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	id := "11111111-2222-3333-4444-555555555555"
	other := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	ghost := "bbbbbbbb-cccc-dddd-eeee-ffffffffffff"
	deleted := "cccccccc-dddd-eeee-ffff-000000000000"
	child := "dddddddd-eeee-ffff-0000-111111111111"
	idePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	vsPath, err := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	layout := map[string]any{"rootNode": map[string]any{"type": "split", "children": []any{
		map[string]any{"type": "pane", "id": other, "cascadeId": id},
		map[string]any{"type": "split", "children": []any{map[string]any{"type": "pane", "cascadeId": ghost}, map[string]any{"type": "pane", "cascadeId": deleted}, map[string]any{"type": "pane", "cascadeId": child}}},
	}}}
	encoded, _ := json.Marshal(layout)
	sessionStateFixture(t, idePath, map[string]any{"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": string(encoded), "unrelated": other}})
	workspace := filepath.Join(filepath.Dir(filepath.Dir(vsPath)), "workspaceStorage", "workspace", "state.vscdb")
	sessionStateFixture(t, workspace, map[string]any{"lastConversationId": id, "unrelated": other})
	appRoot, ideRoot := filepath.Join(home, "app"), filepath.Join(home, "ide")
	writeSessionFixture(t, filepath.Join(appRoot, "conversations", id+".pb"), "physical")
	writeSessionFixture(t, filepath.Join(ideRoot, "brain", id, ".system_generated", "logs", "transcript.jsonl"), "{\"type\":\"USER_INPUT\",\"content\":\"hello\"}\n")
	writeSessionFixture(t, filepath.Join(ideRoot, "brain", deleted, ".system_generated", "logs", "transcript.jsonl"), "x")
	writeSessionFixture(t, filepath.Join(ideRoot, ".trash", "deleted_sessions.txt"), deleted+"\n")
	writeSessionFixture(t, filepath.Join(ideRoot, "brain", child, ".system_generated", "logs", "transcript.jsonl"), "x")
	writeSessionFixture(t, filepath.Join(ideRoot, "brain", id, ".system_generated", "subagents", child+".json"), "{}")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, appRoot}, {model.SessionSourceIDE, ideRoot}}}
	refs := collectSessionReferences(svc)
	if refs.incomplete || refs.byID[other] != nil {
		t.Fatalf("bad references: %+v", refs)
	}
	items := buildSessionCatalog(svc)
	if len(items) != 1 || items[0].ID != id {
		t.Fatalf("catalog = %+v", items)
	}
	if !reflect.DeepEqual(items[0].SourceHosts, []string{"ide", "vscode"}) ||
		len(items[0].SourceInferredHosts) != 0 || items[0].SourceInferred || items[0].SourceDetectionIncomplete {
		t.Fatalf("sources = %+v", items[0])
	}
	app := model.SessionSourceStandaloneApp
	if filtered, err := svc.GetSessions(model.SessionFilter{SourceType: &app}); err != nil || len(filtered) != 0 {
		t.Fatalf("shared root must not match App filter when references exist: %+v, %v", filtered, err)
	}
	root, source, err := sessionMutationTarget(svc, id)
	if err != nil || root.rootDir != appRoot || source != items[0].SourceType {
		t.Fatalf("mutation changed: %+v %s %v", root, source, err)
	}
}

func TestSessionReferencesPartialFailureKeepsAllEvidence(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	id := "11111111-2222-3333-4444-555555555555"
	second := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	sessionStateFixture(t, idePath, map[string]any{"antigravity-storage": map[string]any{
		statedb.LayoutKeyPrefix + "broken": "{bad json",
		statedb.LayoutKeyPrefix + "mixed": map[string]any{"rootNode": map[string]any{"type": "split", "children": []any{
			map[string]any{"type": "pane", "cascadeId": id},
			map[string]any{"type": "unexpected"},
			map[string]any{"type": "pane", "cascadeId": second},
		}}},
	}})
	vsPath, _ := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	workspace := filepath.Join(filepath.Dir(filepath.Dir(vsPath)), "workspaceStorage", "workspace", "state.vscdb")
	sessionStateFixture(t, workspace, map[string]any{"lastConversationId": id})
	appRoot, cliRoot := filepath.Join(home, "app"), filepath.Join(home, "cli")
	writeSessionFixture(t, filepath.Join(appRoot, "conversations", id+".pb"), "physical")
	writeSessionFixture(t, filepath.Join(appRoot, "brain", id, "custom-meta.json"), `{"hostClient":"vscode"}`)
	writeSessionFixture(t, filepath.Join(cliRoot, "conversations", id+".pb"), "physical")
	writeSessionFixture(t, filepath.Join(cliRoot, "brain", id, ".system_generated", "logs", "transcript.jsonl"), "{\"type\":\"USER_INPUT\",\"content\":\"hello\"}\n")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, appRoot}, {model.SessionSourceCLI, cliRoot}}}
	refs := collectSessionReferences(svc)
	if !refs.incomplete || !refs.byID[id]["ide"] || !refs.byID[second]["ide"] || !refs.byID[id]["vscode"] {
		t.Fatalf("partial read lost valid references: %+v", refs)
	}
	items := buildSessionCatalog(svc)
	if len(items) != 1 || items[0].SourceType != "vscode" ||
		!reflect.DeepEqual(items[0].SourceHosts, []string{"ide", "cli", "vscode"}) ||
		!reflect.DeepEqual(items[0].SourceInferredHosts, []string{"cli"}) ||
		!items[0].SourceInferred || !items[0].SourceDetectionIncomplete {
		t.Fatalf("mixed evidence = %+v", items)
	}
	root, source, err := sessionMutationTarget(svc, id)
	if err != nil || root.rootDir != appRoot || source != "vscode" {
		t.Fatalf("mutation target changed: %+v, %s, %v", root, source, err)
	}
}

func TestSessionReferencesVSCodeStableAndInsiders(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	stableID := "11111111-2222-3333-4444-555555555555"
	insidersID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	workspaceID := "bbbbbbbb-cccc-dddd-eeee-ffffffffffff"
	fallbackID := "cccccccc-dddd-eeee-ffff-000000000000"
	stable, _ := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	codeDir := filepath.Dir(filepath.Dir(filepath.Dir(stable)))
	insiders := filepath.Join(filepath.Dir(codeDir), "Code - Insiders", "User", "globalStorage", "state.vscdb")
	layout := func(id string) map[string]any {
		return map[string]any{"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": map[string]any{"rootNode": map[string]any{"type": "pane", "cascadeId": id}}}}
	}
	stableDB := sessionStateFixture(t, stable, layout(stableID))
	sessionStateFixture(t, insiders, layout(insidersID))
	workspace := filepath.Join(filepath.Dir(filepath.Dir(insiders)), "workspaceStorage")
	sessionStateFixture(t, filepath.Join(workspace, "valid", "state.vscdb"), map[string]any{"lastConversationId": workspaceID})
	writeSessionFixture(t, filepath.Join(workspace, "broken", "state.vscdb"), "not sqlite")
	root := filepath.Join(home, "app")
	for _, id := range []string{stableID, insidersID, workspaceID, fallbackID} {
		writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	}
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	items, incomplete := buildSessionCatalogWithStatus(svc)
	if !incomplete || len(items) != 4 {
		t.Fatalf("catalog = %+v, incomplete=%v", items, incomplete)
	}
	app := model.SessionSourceStandaloneApp
	filtered, err := svc.GetSessionsWithStatus(model.SessionFilter{SourceType: &app})
	if err != nil || len(filtered.Items) != 1 || filtered.Items[0].ID != fallbackID || !filtered.SourceDetectionIncomplete {
		t.Fatalf("App filter = %+v, %v", filtered, err)
	}
	for _, item := range items {
		if item.ID == fallbackID {
			if !reflect.DeepEqual(item.SourceHosts, []string{"standalone_app"}) || !reflect.DeepEqual(item.SourceInferredHosts, []string{"standalone_app"}) {
				t.Fatalf("fallback = %+v", item)
			}
		} else if !reflect.DeepEqual(item.SourceHosts, []string{"vscode"}) || len(item.SourceInferredHosts) != 0 {
			t.Fatalf("explicit reference = %+v", item)
		}
		if !item.SourceDetectionIncomplete {
			t.Fatalf("missing incomplete flag: %+v", item)
		}
	}
	if err := stableDB.Close(); err != nil {
		t.Fatal(err)
	}
	writeSessionFixture(t, stable, "not sqlite")
	refs := collectSessionReferences(svc)
	if !refs.incomplete || !refs.byID[insidersID]["vscode"] || !refs.byID[workspaceID]["vscode"] {
		t.Fatalf("broken global database lost other references: %+v", refs)
	}
}

func TestSessionCatalogDirectoryErrorsAreIncomplete(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, "app")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	result, err := svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || result.SourceDetectionIncomplete || len(result.Items) != 0 {
		t.Fatalf("missing root = %+v, %v", result, err)
	}
	writeSessionFixture(t, root, "not a directory")
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || !result.SourceDetectionIncomplete || len(result.Items) != 0 {
		t.Fatalf("invalid root = %+v, %v", result, err)
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	writeSessionFixture(t, filepath.Join(root, "conversations"), "not a directory")
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || !result.SourceDetectionIncomplete || len(result.Items) != 0 {
		t.Fatalf("invalid conversations directory = %+v, %v", result, err)
	}
	otherRoot := filepath.Join(home, "ide")
	id := "partial-catalog-session"
	writeSessionFixture(t, filepath.Join(otherRoot, "conversations", id+".pb"), "physical")
	svc.sessionRootsOverride = append(svc.sessionRootsOverride, sessionRoot{model.SessionSourceIDE, otherRoot})
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || !result.SourceDetectionIncomplete || len(result.Items) != 1 || !result.Items[0].SourceDetectionIncomplete {
		t.Fatalf("partial catalog = %+v, %v", result, err)
	}
	svc.sessionRootsOverride = svc.sessionRootsOverride[:1]
	if err := os.Remove(filepath.Join(root, "conversations")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0700) })
	if _, err := os.ReadDir(root); err == nil {
		t.Log("permissions do not deny directory access for this user")
		return
	}
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || !result.SourceDetectionIncomplete || len(result.Items) != 0 {
		t.Fatalf("unreadable root = %+v, %v", result, err)
	}
}

func TestSessionReferenceOnlyDiscoveryPreservesMutationPriority(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	first := "11111111-2222-3333-4444-555555555555"
	second := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	sessionStateFixture(t, idePath, map[string]any{"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": map[string]any{"rootNode": map[string]any{"type": "split", "children": []any{map[string]any{"type": "pane", "cascadeId": first}, map[string]any{"type": "pane", "cascadeId": second}}}}}})
	appRoot, ideRoot := filepath.Join(home, "app"), filepath.Join(home, "ide")
	for _, id := range []string{first, second} {
		writeSessionFixture(t, filepath.Join(appRoot, "brain", id, ".system_generated", "logs", "transcript.jsonl"), "{\"type\":\"USER_INPUT\",\"content\":\"hello\"}\n")
	}
	writeSessionFixture(t, filepath.Join(ideRoot, "conversations", first+".pb"), "physical")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, appRoot}, {model.SessionSourceIDE, ideRoot}}}
	items := buildSessionCatalog(svc)
	if len(items) != 2 {
		t.Fatalf("index-only discovery: %+v", items)
	}
	root, _, err := sessionMutationTarget(svc, first)
	if err != nil || root.rootDir != ideRoot {
		t.Fatalf("existing target changed: %+v %v", root, err)
	}
	root, _, err = sessionMutationTarget(svc, second)
	if err != nil || root.rootDir != appRoot {
		t.Fatalf("new target missing: %+v %v", root, err)
	}
}

func TestSessionReferencesMalformedLayoutIsIncomplete(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, filepath.Join(home, "app")}}}
	if refs := collectSessionReferences(svc); refs.incomplete {
		t.Fatal("absent hosts must not be treated as errors")
	}
	path, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	sessionStateFixture(t, path, map[string]any{"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": `{"rootNode":{"type":"split","children":42}}`}})
	if refs := collectSessionReferences(svc); !refs.incomplete {
		t.Fatal("malformed layout reported as complete")
	}
}

func TestSessionReferencesCLIHistoryJSONValues(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, "cli")
	id := "11111111-2222-3333-4444-555555555555"
	fallback, emptyFallback, nullFallback, ignored := "session-only-id", "empty-fallback-id", "null-fallback-id", "ignored-session-id"
	path := filepath.Join(root, "history.jsonl")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceCLI, root}}}
	history := fmt.Sprintf("\ufeff[1,2]\nnull\n123\ntrue\n\"text\"\n{}\n"+
		`{"conversationId":%q,"sessionId":%q}`+"\n"+
		`{"sessionId":%q}`+"\n"+
		`{"conversationId":"","sessionId":%q}`+"\n"+
		`{"conversationId":null,"sessionId":%q}`+"\n", id, ignored, fallback, emptyFallback, nullFallback)
	writeSessionFixture(t, path, history)
	refs := collectSessionReferences(svc)
	if refs.incomplete || !refs.byID[id]["cli"] || !refs.byID[fallback]["cli"] ||
		!refs.byID[emptyFallback]["cli"] || !refs.byID[nullFallback]["cli"] || refs.byID[ignored] != nil {
		t.Fatalf("valid CLI references = %+v", refs)
	}
	for _, bad := range []string{"{broken", `{"conversationId":42}`, `{"sessionId":42}`} {
		writeSessionFixture(t, path, "[1,2]\n{\"conversationId\":\""+id+"\"}\n"+bad+"\n")
		refs = collectSessionReferences(svc)
		if !refs.incomplete || !refs.byID[id]["cli"] {
			t.Fatalf("invalid history %q = %+v", bad, refs)
		}
	}

	writeSessionFixture(t, path, fmt.Sprintf(`{"sessionId":%q}`+"\n", fallback))
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	workspace := filepath.Join(filepath.Dir(filepath.Dir(idePath)), "workspaceStorage", "test", "state.vscdb")
	sessionStateFixture(t, workspace, map[string]any{"lastConversationId": fallback})
	app := filepath.Join(home, "app")
	physical := filepath.Join(app, "conversations", fallback+".pb")
	writeSessionFixture(t, physical, "physical")
	svc.sessionRootsOverride = append([]sessionRoot{{model.SessionSourceStandaloneApp, app}}, svc.sessionRootsOverride...)
	refs = collectSessionReferences(svc)
	if !refs.byID[fallback][model.SessionSourceCLI] || !refs.byID[fallback][model.SessionSourceIDE] {
		t.Fatalf("expected both CLI and IDE references for fallback: %+v", refs.byID[fallback])
	}
	if err := svc.DeleteSession(fallback); err != nil {
		t.Fatalf("multi-reference session deletion failed: %v", err)
	}
	if _, err := os.Stat(physical); !os.IsNotExist(err) {
		t.Fatalf("deleted session still exists: %v", err)
	}
}

func TestSessionReferencesIgnoreWeakVSCodeFingerprint(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, home)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	appID := "11111111-2222-3333-4444-555555555555"
	ideID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	vsID := "bbbbbbbb-cccc-dddd-eeee-ffffffffffff"
	vsPath, _ := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	sessionStateFixture(t, vsPath, map[string]any{
		"unrelated":           []string{appID, ideID},
		"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": map[string]any{"rootNode": map[string]any{"type": "pane", "cascadeId": vsID}}},
	})
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	sessionStateFixture(t, idePath, map[string]any{"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": map[string]any{"rootNode": map[string]any{"type": "pane", "cascadeId": ideID}}}})
	root := filepath.Join(home, "app")
	for _, id := range []string{appID, ideID, vsID} {
		writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	}
	// The legacy helper really does match unrelated UUIDs; it must not affect source_hosts.
	helper := &host.VsCodeSessionStorageHelper{}
	if source, _ := resolveSessionSource(sessionRoot{model.SessionSourceStandaloneApp, root}, sessionCustomMeta{}, appID, helper); source != model.SessionSourceVSCode {
		t.Fatalf("fixture did not exercise legacy fingerprint: %s", source)
	}
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	items := buildSessionCatalog(svc)
	if len(items) != 3 {
		t.Fatalf("catalog = %+v", items)
	}
	for _, item := range items {
		want := []string{"vscode"}
		switch item.ID {
		case appID:
			want = []string{"standalone_app"}
		case ideID:
			want = []string{"ide"}
		}
		if !reflect.DeepEqual(item.SourceHosts, want) {
			t.Fatalf("source evidence = %+v", item)
		}
	}
}

func TestSessionReferencesTranscriptProbeErrors(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	id := "11111111-2222-3333-4444-555555555555"
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	sessionStateFixture(t, idePath, map[string]any{"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": map[string]any{"rootNode": map[string]any{"type": "pane", "cascadeId": id}}}})
	root := filepath.Join(home, "app")
	logs := filepath.Join(root, "brain", id, ".system_generated", "logs")
	writeSessionFixture(t, logs, "not a directory")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	result, err := svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || len(result.Items) != 0 || !result.SourceDetectionIncomplete {
		t.Fatalf("index-only probe error = %+v, %v", result, err)
	}
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || len(result.Items) != 1 || !result.SourceDetectionIncomplete || !result.Items[0].SourceDetectionIncomplete {
		t.Fatalf("physical candidate probe error = %+v, %v", result, err)
	}
	if err := os.Remove(logs); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "conversations", id+".pb")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(logs, 0700); err != nil {
		t.Fatal(err)
	}
	writeSessionFixture(t, filepath.Join(logs, "transcript.jsonl"), "hello")
	if err := os.Chmod(logs, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(logs, 0700) })
	if _, err := os.Stat(filepath.Join(logs, "transcript.jsonl")); err == nil {
		t.Log("permissions do not deny transcript access for this user")
		return
	}
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || len(result.Items) != 0 || !result.SourceDetectionIncomplete {
		t.Fatalf("inaccessible transcript = %+v, %v", result, err)
	}
}

func TestSessionReferencesIDETrajectorySummaries(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	id := "11111111-2222-3333-4444-555555555555"
	priorityID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	unrelated := "bbbbbbbb-cccc-dddd-eeee-ffffffffffff"
	partialID := "cccccccc-dddd-eeee-ffff-000000000000"
	idePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	db := sessionStateFixture(t, idePath, map[string]any{})
	if _, err := db.Exec(`DELETE FROM ItemTable WHERE key = 'google.google-antigravity'`); err != nil {
		t.Fatal(err)
	}
	codec := &statedb.ProtobufCodec{}
	entry := func(id string) []byte {
		row := codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(codec.EncodeStringField(1, unrelated)))
		return codec.EncodeLengthDelimited(1, append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, row)...))
	}
	raw := append(entry(id), codec.EncodeStringField(2, unrelated)...)
	raw = append(raw, codec.EncodeLengthDelimited(99, []byte{0xfc, 0xff})...)
	for key, value := range map[string]string{
		"custom.trajectorySummaries":          " \"" + base64.RawURLEncoding.EncodeToString(raw) + "\n\" ",
		"antigravity.prioritizedTrajectories": base64.StdEncoding.EncodeToString(entry(priorityID)),
		"unrelated":                           unrelated,
	} {
		if _, err := db.Exec(`INSERT INTO ItemTable VALUES (?, ?)`, key, value); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Join(home, "app")
	physical := filepath.Join(root, "conversations", id+".pb")
	writeSessionFixture(t, physical, "physical")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	refs := collectSessionReferences(svc)
	if refs.incomplete || !refs.byID[id]["ide"] || !refs.byID[priorityID]["ide"] || refs.byID[unrelated] != nil {
		t.Fatalf("structured IDE summaries = %+v", refs)
	}
	items, incomplete := buildSessionCatalogWithStatus(svc)
	if incomplete || len(items) != 1 || !reflect.DeepEqual(items[0].SourceHosts, []string{"ide"}) {
		t.Fatalf("IDE summary catalog = %+v, incomplete=%v", items, incomplete)
	}

	// A valid prefix, broken trailing tag, invalid base64 and an oversized row
	// must not hide references recovered from other rows.
	corrupt := base64.StdEncoding.EncodeToString(append(entry(partialID), 0x80))
	for key, value := range map[string]string{"broken.trajectorySummaries": corrupt, "bad.prioritizedTrajectories": "not base64!", "google.google-antigravity": "{bad"} {
		if _, err := db.Exec(`INSERT INTO ItemTable VALUES (?, ?)`, key, value); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO ItemTable VALUES ('large.trajectorySummaries', zeroblob(?))`, statedb.MaxSessionStateBytes+1); err != nil {
		t.Fatal(err)
	}
	refs = collectSessionReferences(svc)
	if !refs.incomplete || !refs.byID[id]["ide"] || !refs.byID[priorityID]["ide"] || !refs.byID[partialID]["ide"] {
		t.Fatalf("partial IDE summaries = %+v", refs)
	}
	if _, err := db.Exec(`DELETE FROM ItemTable WHERE key IN ('broken.trajectorySummaries', 'bad.prioritizedTrajectories', 'large.trajectorySummaries', 'google.google-antigravity')`); err != nil {
		t.Fatal(err)
	}
	vsPath, _ := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	workspace := filepath.Join(filepath.Dir(filepath.Dir(vsPath)), "workspaceStorage", "test", "state.vscdb")
	sessionStateFixture(t, workspace, map[string]any{"lastConversationId": id})
	if err := svc.DeleteSession(id); err != nil {
		t.Fatalf("deletion with IDE and VS Code references failed: %v", err)
	}
}

func TestSessionCatalogDeclaredHostSources(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, "app")
	tests := []struct {
		id, client string
		want       []string
		inferred   bool
	}{
		{"declared-vscode", "VS Code", []string{"ide", "vscode"}, false},
		{"declared-ide", "ide", []string{"ide"}, false},
		{"declared-app", "app", []string{"standalone_app", "ide"}, false},
		{"declared-cli", "cli", []string{"cli"}, false},
		{"unknown-source", "not-a-host", []string{"standalone_app"}, true},
	}
	for _, tc := range tests {
		writeSessionFixture(t, filepath.Join(root, "conversations", tc.id+".pb"), "physical")
		writeSessionFixture(t, filepath.Join(root, "brain", tc.id, "custom-meta.json"), fmt.Sprintf(`{"hostClient":%q}`, tc.client))
	}
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	sessionStateFixture(t, idePath, map[string]any{"antigravity-storage": map[string]any{statedb.LayoutKeyPrefix + "layout": map[string]any{"rootNode": map[string]any{"type": "split", "children": []any{
		map[string]any{"type": "pane", "cascadeId": "declared-vscode"},
		map[string]any{"type": "pane", "cascadeId": "declared-app"},
	}}}}})
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	items, incomplete := buildSessionCatalogWithStatus(svc)
	if incomplete || len(items) != len(tests) {
		t.Fatalf("catalog = %+v, incomplete=%v", items, incomplete)
	}
	for _, tc := range tests {
		matched := false
		for _, item := range items {
			if item.ID != tc.id {
				continue
			}
			matched = true
			if !reflect.DeepEqual(item.SourceHosts, tc.want) || item.SourceInferred != tc.inferred {
				t.Fatalf("declared source %s = %+v", tc.client, item)
			}
			if tc.inferred && !reflect.DeepEqual(item.SourceInferredHosts, tc.want) {
				t.Fatalf("inferred source %s = %+v", tc.client, item)
			}
			for _, source := range tc.want {
				filtered, err := svc.GetSessions(model.SessionFilter{SourceType: &source})
				found := false
				for _, result := range filtered {
					found = found || result.ID == tc.id
				}
				if err != nil || !found {
					t.Fatalf("source filter %s did not find %s: %v", source, tc.id, err)
				}
			}
		}
		if !matched {
			t.Fatalf("missing declared source session %s", tc.id)
		}
	}
}

func TestSessionCatalogAppSummaryErrors(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root, id := filepath.Join(home, "app"), "summary-session"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	check := func(wantIncomplete bool) {
		t.Helper()
		items, incomplete := buildSessionCatalogWithStatus(svc)
		if incomplete != wantIncomplete || len(items) != 1 || items[0].SourceDetectionIncomplete != wantIncomplete {
			t.Fatalf("summary status = %+v, incomplete=%v", items, incomplete)
		}
	}
	check(false) // Missing indexes are normal.
	dbPath := filepath.Join(root, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT);
		INSERT INTO conversation_summaries (conversation_id) VALUES (?)`, id); err != nil {
		t.Fatal(err)
	}
	check(false) // Optional NULL columns are not corrupt.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dbPath); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "agyhub_summaries_proto.pb")
	codec := &statedb.ProtobufCodec{}
	entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, codec.EncodeStringField(1, "title"))...)
	valid := codec.EncodeLengthDelimited(1, entry)
	if err := os.WriteFile(path, append(valid, 0x80), 0600); err != nil {
		t.Fatal(err)
	}
	check(true)
	items, _ := buildSessionCatalogWithStatus(svc)
	if items[0].Title != "title" {
		t.Fatalf("valid summary lost after truncated tag: %+v", items[0])
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(30<<20 + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(false)
	writeSessionFixture(t, dbPath, "not sqlite")
	check(true)
	if err := os.Remove(filepath.Join(root, "conversations", id+".pb")); err != nil {
		t.Fatal(err)
	}
	items, incomplete := buildSessionCatalogWithStatus(svc)
	if !incomplete || len(items) != 0 {
		t.Fatalf("empty catalog lost summary error: %+v, incomplete=%v", items, incomplete)
	}
}

func TestSessionReferencesLargeCLIHistory(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	app, cli := filepath.Join(home, "app"), filepath.Join(home, "cli")
	path := filepath.Join(cli, "history.jsonl")
	if err := os.MkdirAll(cli, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := bufio.NewWriter(f)
	line := `{"display":"` + strings.Repeat("x", 1<<20) + `"}` + "\n"
	for range 33 {
		if _, err := writer.WriteString(line); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := writer.WriteString(`{"conversationId":"cli-session-id","display":"hello"}` + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	physical := filepath.Join(app, "conversations", "app-session-id.pb")
	writeSessionFixture(t, physical, "physical")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceCLI, cli}}}
	refs := collectSessionReferences(svc)
	if refs.incomplete || !refs.byID["cli-session-id"]["cli"] {
		t.Fatalf("large history = %+v", refs)
	}
	if err := svc.DeleteSession("app-session-id"); err != nil {
		t.Fatalf("large unrelated history blocked deletion: %v", err)
	}
	if _, err := os.Stat(physical); !os.IsNotExist(err) {
		t.Fatalf("unrelated session was not deleted: %v", err)
	}
	writeSessionFixture(t, path, `{"conversationId":"cli-session-id"}`+"\n"+strings.Repeat("x", 4<<20+1))
	refs = collectSessionReferences(svc)
	if !refs.incomplete || !refs.byID["cli-session-id"]["cli"] {
		t.Fatalf("oversized history line = %+v", refs)
	}
}

func TestSessionReferencesIncompleteAndCLIFallback(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	writeSessionFixture(t, idePath, "not sqlite")
	root := filepath.Join(home, "cli")
	id := "11111111-2222-3333-4444-555555555555"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), "{\"type\":\"USER_INPUT\",\"content\":\"hello\"}\n")
	writeSessionFixture(t, filepath.Join(root, "history.jsonl"), "{\"display\":\"missing id\"}\n")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceCLI, root}}}
	items := buildSessionCatalog(svc)
	if len(items) != 1 || !reflect.DeepEqual(items[0].SourceHosts, []string{"cli"}) || !reflect.DeepEqual(items[0].SourceInferredHosts, []string{"cli"}) || !items[0].SourceInferred || !items[0].SourceDetectionIncomplete {
		t.Fatalf("fallback = %+v", items)
	}
	writeSessionFixture(t, filepath.Join(root, "history.jsonl"), "{\"conversationId\":\""+id+"\",\"display\":\"hello\"}\n")
	items = buildSessionCatalog(svc)
	if len(items) != 1 || items[0].SourceInferred || len(items[0].SourceInferredHosts) != 0 || !items[0].SourceDetectionIncomplete {
		t.Fatalf("explicit CLI = %+v", items)
	}
}

func TestCollectSessionReferencesExternalContext(t *testing.T) {
	home := t.TempDir()
	svc := &StudioService{paths: store.NewAppDataPaths(home)}

	// 1. 正常无 context 调用
	refs := collectSessionReferences(svc)
	if refs.incomplete {
		t.Fatalf("expected complete references for empty paths, got incomplete")
	}

	// 2. 传入已取消的外部 context，应检测到取消并置 incomplete = true
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	refsCancelled := collectSessionReferences(svc, ctx)
	if !refsCancelled.incomplete {
		t.Fatalf("expected incomplete=true when cancelled context passed")
	}

	// 3. 验证传入 StudioService 取消的 operationContext 时被正确取消
	svcLifecycle := &StudioService{paths: store.NewAppDataPaths(home)}
	lCtx, lCancel := context.WithCancel(context.Background())
	svcLifecycle.lifecycle.ctx = lCtx
	lCancel()
	refsLifecycleCancelled := collectSessionReferences(svcLifecycle, svcLifecycle.operationContext())
	if !refsLifecycleCancelled.incomplete {
		t.Fatalf("expected incomplete=true when StudioService lifecycle context is cancelled")
	}

	// 4. 验证 ReadCLIHistoryRefs 接收已取消 context 时立即返回 context 取消错误
	cliFile := filepath.Join(home, "history.jsonl")
	writeSessionFixture(t, cliFile, "{\"conversationId\":\"c1\",\"display\":\"h1\"}\n")
	if _, err := session.ReadCLIHistoryRefs(ctx, cliFile, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from ReadCLIHistoryRefs with cancelled ctx, got %v", err)
	}
}

func TestSessionReferencesIgnoreCrossRootSummaryMirrors(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	appRoot, cliRoot := filepath.Join(home, "antigravity"), filepath.Join(home, "antigravity-cli")
	appID := "11111111-2222-3333-4444-555555555555"
	cliID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	legacyCLIID := "bbbbbbbb-cccc-dddd-eeee-ffffffffffff"

	writeSessionFixture(t, filepath.Join(appRoot, "conversations", appID+".pb"), "physical")
	writeSessionFixture(t, filepath.Join(cliRoot, "conversations", cliID+".pb"), "physical")
	writeSessionFixture(t, filepath.Join(cliRoot, "conversations", legacyCLIID+".pb"), "physical")

	createSummaryDB := func(path string, rows [][]any) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(`CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			title TEXT,
			preview TEXT,
			step_count INTEGER,
			last_modified_time TEXT,
			workspace_uris TEXT,
			source TEXT,
			app_data_dir TEXT
		)`); err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if _, err := db.Exec(`INSERT INTO conversation_summaries VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r...); err != nil {
				t.Fatal(err)
			}
		}
	}

	// CLI 摘要库中包含 App 的镜像缓存行（app_data_dir="antigravity"）、真 CLI 行和无 app_data_dir 的旧版 CLI 行。
	createSummaryDB(filepath.Join(cliRoot, "conversation_summaries.db"), [][]any{
		{appID, "App 会话", "", 5, "", "[]", "", "antigravity"},
		{cliID, "CLI 会话", "", 3, "", "[]", "", "antigravity-cli"},
		{legacyCLIID, "旧 CLI 会话", "", 2, "", "[]", "", ""},
	})
	// App 共享库中包含 CLI 的镜像缓存行（app_data_dir="antigravity-cli", source="CORTEX_TRAJECTORY_SOURCE_CLI"）。
	createSummaryDB(filepath.Join(appRoot, "conversation_summaries.db"), [][]any{
		{appID, "App 会话", "", 5, "", "[]", "", "antigravity"},
		{cliID, "CLI 会话", "", 3, "", "[]", "CORTEX_TRAJECTORY_SOURCE_CLI", "antigravity-cli"},
	})

	svc := &StudioService{
		paths: store.NewAppDataPaths(home),
		sessionRootsOverride: []sessionRoot{
			{model.SessionSourceStandaloneApp, appRoot},
			{model.SessionSourceCLI, cliRoot},
		},
	}

	refs := collectSessionReferences(svc)
	if refs.byID[appID][model.SessionSourceCLI] {
		t.Fatalf("App mirrored row in CLI summary DB must not mark session as CLI: %+v", refs.byID[appID])
	}
	if !refs.byID[cliID][model.SessionSourceCLI] || !refs.byID[legacyCLIID][model.SessionSourceCLI] {
		t.Fatalf("native/legacy CLI rows must keep CLI reference: %+v", refs.byID)
	}

	items := buildSessionCatalog(svc)
	byID := make(map[string]model.SessionItem, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	if got := byID[appID].SourceHosts; !reflect.DeepEqual(got, []string{model.SessionSourceStandaloneApp}) {
		t.Fatalf("app session SourceHosts = %+v, want [standalone_app]", got)
	}
	if got := byID[cliID].SourceHosts; !reflect.DeepEqual(got, []string{model.SessionSourceCLI}) {
		t.Fatalf("cli session SourceHosts = %+v, want [cli]", got)
	}
	if got := byID[legacyCLIID].SourceHosts; !reflect.DeepEqual(got, []string{model.SessionSourceCLI}) {
		t.Fatalf("legacy cli session SourceHosts = %+v, want [cli]", got)
	}
}
