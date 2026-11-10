package service

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestSessionCatalogDeleteLifecycle(t *testing.T) {
	sandbox := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, sandbox)
	}

	root := filepath.Join(sandbox, "runtime")
	sessionID := "11111111-2222-3333-4444-555555555555"
	conversation := filepath.Join(root, "conversations", sessionID+".db")
	transcript := filepath.Join(root, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl")
	writeSessionFixture(t, conversation, "")
	writeSessionFixture(t, transcript, `{"type":"USER_INPUT","content":"hello"}`+"\n")

	svc := &StudioService{
		paths: store.NewAppDataPaths(sandbox),
		sessionRootsOverride: []sessionRoot{{
			sourceType: model.SessionSourceStandaloneApp,
			rootDir:    root,
		}},
	}

	sessions, err := svc.GetSessions(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
	if err != nil {
		t.Fatalf("GetSessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != sessionID || sessions[0].SourceType != model.SessionSourceStandaloneApp || sessions[0].StepCount != 1 {
		t.Fatalf("unexpected session catalog: %+v", sessions)
	}

	deleted, err := svc.DeleteSessions([]string{sessionID, sessionID, "../escape"})
	if err != nil {
		t.Fatalf("DeleteSessions: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	for _, path := range []string{conversation, filepath.Join(root, "brain", sessionID)} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("session path still exists: %s", path)
		}
	}
	marker, err := os.ReadFile(filepath.Join(root, ".trash", "deleted_sessions.txt"))
	if err != nil || !strings.Contains(string(marker), sessionID) {
		t.Fatalf("missing deletion tombstone: %q, %v", marker, err)
	}

	sessions, err = svc.GetSessions(model.SessionFilter{})
	if err != nil || len(sessions) != 0 {
		t.Fatalf("deleted session returned to catalog: %+v, %v", sessions, err)
	}
	deleted, err = svc.DeleteSessions([]string{sessionID, "missing-session"})
	if err == nil || deleted != 0 || !strings.Contains(err.Error(), "无可确定的列表目标") {
		t.Fatalf("absent sessions must not be reported as deleted: %d, %v", deleted, err)
	}
}

func TestSessionCatalogExcludesSubagentMetadata(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, "runtime")
	parentID, childID, nestedID, untitledID := "parent-session", "child-session", "nested-session", "untitled-session"
	for _, id := range []string{parentID, childID, nestedID, untitledID} {
		writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical session")
	}
	writeSessionFixture(t, filepath.Join(root, "brain", parentID, ".system_generated", "subagents", childID+".json"), "{}")
	writeSessionFixture(t, filepath.Join(root, "brain", childID, ".system_generated", "subagents", nestedID+".json"), "{}")
	// 有标题的子代理也应排除；没有标题的普通会话仍然保留。
	writeSessionFixture(t, filepath.Join(root, "brain", childID, "custom-meta.json"), `{"customTitle":"A meaningful child title"}`)
	svc := &StudioService{
		paths:                store.NewAppDataPaths(home),
		sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}},
	}
	items, err := svc.GetSessions(model.SessionFilter{})
	if err != nil || len(items) != 2 {
		t.Fatalf("expected only top-level sessions: %+v, %v", items, err)
	}
	for _, item := range items {
		if item.ID != parentID && item.ID != untitledID {
			t.Fatalf("subagent leaked into catalog: %+v", item)
		}
		if _, _, err := svc.sessionMutationTarget(item.ID); err != nil {
			t.Fatalf("top-level session not addressable: %v", err)
		}
	}
	for _, id := range []string{childID, nestedID} {
		if _, _, err := svc.sessionMutationTarget(id); err == nil {
			t.Fatalf("hidden subagent remains a mutation target: %s", id)
		}
		if err := svc.DeleteSession(id); err == nil || !strings.Contains(err.Error(), "无可确定的列表目标") {
			t.Fatalf("hidden subagent accepted for deletion: %s, %v", id, err)
		}
		if _, err := os.Stat(filepath.Join(root, "conversations", id+".pb")); err != nil {
			t.Fatalf("filter must not delete subagent data: %v", err)
		}
	}
}

func TestSessionMutationPhysicalSource(t *testing.T) {
	for _, source := range []model.SessionSourceType{model.SessionSourceStandaloneApp, model.SessionSourceIDE, model.SessionSourceCLI, model.SessionSourceVSCode} {
		t.Run(source, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			id := "11111111-2222-3333-4444-555555555555"
			appRoot := filepath.Join(home, ".gemini", "antigravity")
			root := appRoot
			physicalSource := source
			switch source {
			case model.SessionSourceIDE:
				root = filepath.Join(home, ".gemini", "antigravity-ide")
			case model.SessionSourceCLI:
				root = filepath.Join(home, ".gemini", "antigravity-cli")
			case model.SessionSourceVSCode:
				physicalSource = model.SessionSourceStandaloneApp
			}

			writeSessionFixture(t, filepath.Join(root, "conversations", id+".db"), "")
			writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"hello"}`+"\n")
			metaPath := filepath.Join(root, "brain", id, "custom-meta.json")
			hostClient := ""
			if source == model.SessionSourceVSCode {
				hostClient = "vscode"
			}
			// 旧版固定写 App 根，IDE/CLI 物理根没有元数据，需继承而非从空对象开始。
			originalMeta := fmt.Sprintf(`{"hostClient":%q,"customTitle":"legacy title","workspacePath":"/legacy-workspace","unknown":{"large":9007199254740993},"isPinned":true}`, hostClient)
			writeSessionFixture(t, filepath.Join(appRoot, "brain", id, "custom-meta.json"), originalMeta)
			if source == model.SessionSourceCLI {
				writeSessionFixture(t, filepath.Join(root, "history.jsonl"), fmt.Sprintf(`{"conversationId":%q,"display":"old","workspace":"/old"}`+"\n", id))
			}
			db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			// 故意声明 CLI，修改来源应服从物理列表，而不是汇总库字段。
			if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, workspace_uris TEXT, source TEXT);
				INSERT INTO conversation_summaries VALUES (?, 'old', '[]', 'cli')`, id); err != nil {
				t.Fatal(err)
			}
			roots := []sessionRoot{{sourceType: physicalSource, rootDir: root}}
			if root != appRoot {
				roots = append([]sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: appRoot}}, roots...)
			}
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: roots}
			resolved, resolvedSource, err := svc.sessionMutationTarget(id)
			if err != nil || resolved.rootDir != root || resolvedSource != source {
				t.Fatalf("target = %+v, %s, %v", resolved, resolvedSource, err)
			}
			if svc.sessionCurrentTitle(id, resolved) != "legacy title" || svc.sessionWorkspaceName(id, resolved) != "legacy-workspace" {
				t.Fatal("AI helpers did not use effective legacy metadata")
			}
			if err := svc.TogglePinSession(id); err != nil {
				t.Fatal(err)
			}
			migrated, _ := readSessionCustomMetaFromBrainDir(filepath.Dir(metaPath))
			if migrated.IsPinned || migrated.Title != "legacy title" || migrated.Workspace != "/legacy-workspace" {
				t.Fatalf("legacy metadata not preserved while toggling true to false: %+v", migrated)
			}
			if err := svc.RenameSession(id, "renamed"); err != nil {
				t.Fatal(err)
			}
			if svc.sessionCurrentTitle(id, resolved) != "renamed" || svc.sessionWorkspaceName(id, resolved) != "legacy-workspace" {
				t.Fatal("rename lost workspace or helpers ignored physical metadata")
			}
			newWorkspace := filepath.Join(t.TempDir(), "new-workspace")
			if err := os.MkdirAll(newWorkspace, 0700); err != nil {
				t.Fatal(err)
			}
			if err := svc.MoveSessionWorkspace(id, newWorkspace); err != nil {
				t.Fatal(err)
			}
			items, _ := svc.GetSessions(model.SessionFilter{})
			if len(items) != 1 || items[0].Title != "renamed" || items[0].IsPinned || items[0].WorkspacePath != newWorkspace || items[0].SourceType != source {
				t.Fatalf("mutation not reflected in catalog: %+v", items)
			}
			raw, err := os.ReadFile(metaPath)
			if err != nil {
				t.Fatal(err)
			}
			var meta map[string]json.RawMessage
			if err := json.Unmarshal(raw, &meta); err != nil || !strings.Contains(string(meta["unknown"]), "9007199254740993") {
				t.Fatalf("unknown JSON changed: %s, %v", raw, err)
			}
			var title, workspace string
			expectedWorkspace, _ := json.Marshal([]string{workspaceFileURI(newWorkspace)})
			if err := db.QueryRow("SELECT title, workspace_uris FROM conversation_summaries WHERE conversation_id = ?", id).Scan(&title, &workspace); err != nil || title != "renamed" || workspace != string(expectedWorkspace) {
				t.Fatalf("physical summary not updated: %q, %q, %v", title, workspace, err)
			}
			if root != appRoot {
				raw, _ := os.ReadFile(filepath.Join(appRoot, "brain", id, "custom-meta.json"))
				if string(raw) != originalMeta {
					t.Fatalf("App residue was modified: %s", raw)
				}
			}
		})
	}
}

func TestSessionMutationRejectsBrokenMetadata(t *testing.T) {
	for _, broken := range []string{"invalid-json", "null", "directory", "brain-file", "symlink"} {
		t.Run(broken, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			id := "11111111-2222-3333-4444-555555555555"
			root := filepath.Join(home, "runtime")
			writeSessionFixture(t, filepath.Join(root, "conversations", id+".db"), "")
			path := filepath.Join(root, "brain", id, "custom-meta.json")
			switch broken {
			case "directory":
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
			case "brain-file":
				writeSessionFixture(t, filepath.Join(root, "brain"), "blocked")
			case "symlink":
				outside := filepath.Join(home, "outside")
				writeSessionFixture(t, outside, `{"unknown":true}`)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, path); err != nil {
					t.Fatal(err)
				}
			default:
				writeSessionFixture(t, path, broken)
			}
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}}}
			if broken == "invalid-json" || broken == "null" {
				if err := svc.TogglePinSession(id); err != nil {
					t.Fatalf("TogglePinSession with %s failed: %v", broken, err)
				}
				if err := svc.RenameSession(id, "new"); err != nil {
					t.Fatalf("RenameSession with %s failed: %v", broken, err)
				}
				if err := svc.MoveSessionWorkspace(id, filepath.Join(home, "new")); err != nil {
					t.Fatalf("MoveSessionWorkspace with %s failed: %v", broken, err)
				}
				if err := svc.DeleteSession(id); err != nil {
					t.Fatalf("DeleteSession with %s failed: %v", broken, err)
				}
				return
			}
			for _, mutate := range []func() error{
				func() error { return svc.TogglePinSession(id) },
				func() error { return svc.RenameSession(id, "new") },
				func() error { return svc.MoveSessionWorkspace(id, filepath.Join(home, "new")) },
			} {
				if err := mutate(); err == nil || strings.Contains(err.Error(), "已提交") {
					t.Fatalf("metadata path failure not propagated: %v", err)
				}
			}
			if broken == "symlink" {
				raw, _ := os.ReadFile(filepath.Join(home, "outside"))
				if string(raw) != `{"unknown":true}` {
					t.Fatalf("symlink target modified: %s", raw)
				}
			}
			if err := svc.TogglePinSession(".."); err == nil {
				t.Fatal("unsafe ID accepted")
			}
		})
	}
}

func TestSessionDeletePartialFailures(t *testing.T) {
	for _, failure := range []string{"remove", "database", "tombstone"} {
		t.Run(failure, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			root := filepath.Join(home, "runtime")
			goodID, badID := "good-session", "bad-session"
			writeSessionFixture(t, filepath.Join(root, "conversations", goodID+".db"), "")
			writeSessionFixture(t, filepath.Join(root, "conversations", badID+".db"), "")
			wantCount := 0
			if failure != "database" {
				db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT);
					INSERT INTO conversation_summaries (conversation_id) VALUES (?), (?)`, goodID, badID); err != nil {
					t.Fatal(err)
				}
			}
			switch failure {
			case "remove":
				// 非空目录保证 remove 失败，不依赖执行测试的用户权限。
				writeSessionFixture(t, filepath.Join(root, "conversations", badID+".pb", "blocked"), "")
				wantCount = 1
				writeSessionFixture(t, filepath.Join(root, ".trash", "deleted_sessions.txt"), "previous-session\n")
			case "database":
				writeSessionFixture(t, filepath.Join(root, "conversation_summaries.db"), "not sqlite")
			case "tombstone":
				if err := os.MkdirAll(filepath.Join(root, ".trash", "deleted_sessions.txt"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}}}
			count, err := svc.DeleteSessions([]string{badID, goodID, goodID, "..", "../escape"})
			if failure == "tombstone" {
				if count != 0 || err == nil || !strings.Contains(err.Error(), "墓碑") {
					t.Fatalf("invalid tombstone not rejected before deletion: %d, %v", count, err)
				}
				if _, err := os.Stat(filepath.Join(root, "conversations", goodID+".db")); err != nil {
					t.Fatalf("invalid tombstone allowed deletion: %v", err)
				}
				return
			}
			if failure == "database" {
				if count != 2 || err != nil {
					t.Fatalf("broken summary database should not block physical deletion: %d, %v", count, err)
				}
				if _, err := os.Stat(filepath.Join(root, "conversations", goodID+".db")); !os.IsNotExist(err) {
					t.Fatalf("physical session not deleted when summary db is broken: %v", err)
				}
				return
			}
			if count != wantCount || err == nil || !strings.Contains(err.Error(), "本地删除未完成") || !strings.Contains(err.Error(), fmt.Sprintf("本地确认成功 %d/2", wantCount)) {
				t.Fatalf("DeleteSessions = %d, %v", count, err)
			}
			if failure == "remove" {
				if _, err := os.Stat(filepath.Join(root, "conversations", goodID+".db")); !os.IsNotExist(err) {
					t.Fatalf("successful local deletion was rolled back: %v", err)
				}
				marker, err := os.ReadFile(filepath.Join(root, ".trash", "deleted_sessions.txt"))
				if err != nil || !strings.Contains(string(marker), goodID) || !strings.Contains(string(marker), "previous-session") || strings.Contains(string(marker), badID) {
					t.Fatalf("tombstone must merge only completed IDs: %s, %v", marker, err)
				}
			}
		})
	}
}

func TestSessionCatalogReflectsHostRenameAfterStudioRename(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, ".gemini", "antigravity")
	id := "6b738d0e-61ff-4a0e-b937-2661ae7ca4a7"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".db"), "")
	writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"hello"}`+"\n")

	db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT);
		INSERT INTO conversation_summaries VALUES (?, '初始标题', '', 5, '2026-11-10 08:31:29+00:00', '[]', '')`, id); err != nil {
		t.Fatal(err)
	}

	appRoot := sessionRoot{sourceType: model.SessionSourceStandaloneApp, rootDir: root}
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{appRoot}}

	if err := svc.RenameSession(id, "修改ccswitch模型统计用量"); err != nil {
		t.Fatalf("studio rename failed: %v", err)
	}
	items, err := svc.GetSessions(model.SessionFilter{})
	if err != nil || len(items) != 1 || items[0].Title != "修改ccswitch模型统计用量" {
		t.Fatalf("after studio rename = %+v, %v", items, err)
	}

	// 模拟宿主端修改标题：先实时写 annotations/<id>.pbtxt（汇总库尚未异步落盘）
	annPath := filepath.Join(root, "annotations", id+".pbtxt")
	writeSessionFixture(t, annPath, `title:"Token 上报"  last_user_view_time:{seconds:1794301150  nanos:554000000}`)
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(annPath, future, future); err != nil {
		t.Fatal(err)
	}

	items, err = svc.GetSessions(model.SessionFilter{})
	if err != nil || len(items) != 1 || items[0].Title != "Token 上报" {
		t.Fatalf("after host annotation rename = %+v, %v", items, err)
	}
	if got := svc.sessionCurrentTitle(id, appRoot); got != "Token 上报" {
		t.Fatalf("sessionCurrentTitle = %q, want Token 上报", got)
	}

	// 置顶不应刷新 titleUpdatedAt 导致旧 customTitle 重新盖过宿主标题
	if err := svc.TogglePinSession(id); err != nil {
		t.Fatalf("TogglePinSession failed: %v", err)
	}
	items, err = svc.GetSessions(model.SessionFilter{})
	if err != nil || len(items) != 1 || items[0].Title != "Token 上报" || !items[0].IsPinned {
		t.Fatalf("after pin = %+v, %v", items, err)
	}
}

func writeSessionFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
