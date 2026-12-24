package sessions

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestSessionMutationUpdatesMultipleRootsAndReportsPartialFailure(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	app, ide := filepath.Join(home, "app"), filepath.Join(home, "ide")
	id, good := "duplicate-session", "unique-session"
	for _, root := range []string{app, ide} {
		writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	}
	writeSessionFixture(t, filepath.Join(app, "conversations", good+".pb"), "good")
	svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: app}, {SourceType: model.SessionSourceIDE, RootDir: ide}}})
	for _, op := range []func() error{
		func() error { return svc.TogglePinSession(id) },
		func() error { return svc.MoveSessionWorkspace(id, filepath.Join(home, "new")) },
	} {
		if err := op(); err != nil {
			t.Fatalf("multi-root mutation failed: %v", err)
		}
	}
	// 重命名不阻止多物理根歧义会话，而是将所有存在的位置都更新
	if err := svc.RenameSession(id, "new"); err != nil {
		t.Fatalf("rename ambiguous session failed: %v", err)
	}
	for _, root := range []string{app, ide} {
		metaPath := filepath.Join(root, "brain", id, "custom-meta.json")
		raw, err := os.ReadFile(metaPath)
		if err != nil || !strings.Contains(string(raw), `"new"`) {
			t.Fatalf("root %s custom-meta not updated: %s, %v", root, raw, err)
		}
	}

	writeSessionFixture(t, filepath.Join(app, "conversation_summaries.db"), "not sqlite")
	annotation := filepath.Join(ide, "annotations", id+".pbtxt")
	if err := os.Remove(annotation); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(annotation, 0700); err != nil {
		t.Fatal(err)
	}
	err := svc.RenameSession(id, "partial-title")
	for _, want := range []string{"本地标题已提交", "汇总库更新失败", "宿主索引更新失败", app, ide} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("partial rename missing %q: %v", want, err)
		}
	}
	for _, root := range []string{app, ide} {
		raw, err := os.ReadFile(filepath.Join(root, "brain", id, "custom-meta.json"))
		if err != nil || !strings.Contains(string(raw), `"partial-title"`) {
			t.Fatalf("root %s metadata not committed: %s, %v", root, raw, err)
		}
	}
}

func TestSessionMutationAllowsMultipleHostReferences(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root, id := filepath.Join(home, "app"), "multi-host-session"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeVSCode} {
		statePath, err := statedb.ResolveStateDbPath(hostType)
		if err != nil {
			t.Fatal(err)
		}
		workspace := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "test", "state.vscdb")
		sessionStateFixture(t, workspace, extensionState{LastID: id})
	}
	svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}})
	if err := svc.TogglePinSession(id); err != nil {
		t.Fatalf("TogglePinSession with multiple host references failed: %v", err)
	}
	if count, err := svc.DeleteSessions([]string{id}); count != 1 || err != nil {
		t.Fatalf("DeleteSessions with multiple host references = %d, %v", count, err)
	}
	if _, err := os.Stat(filepath.Join(root, "conversations", id+".pb")); !os.IsNotExist(err) {
		t.Fatalf("deleted session still exists: %v", err)
	}
}

func TestSessionMutationDoesNotRejectOtherRootMetadata(t *testing.T) {
	for _, later := range []string{`{"hostClient":"vscode"}`, `{broken`} {
		t.Run(later, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			app, ide := filepath.Join(home, "app"), filepath.Join(home, "ide")
			id := "metadata-roots-session"
			writeSessionFixture(t, filepath.Join(app, "conversations", id+".pb"), "physical")
			meta := filepath.Join(app, "brain", id, "custom-meta.json")
			writeSessionFixture(t, meta, `{"customTitle":"unchanged"}`)
			writeSessionFixture(t, filepath.Join(ide, "brain", id, "custom-meta.json"), later)
			statePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			sessionStateFixture(t, filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "test", "state.vscdb"), extensionState{LastID: id})
			svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: app}, {SourceType: model.SessionSourceIDE, RootDir: ide}}})
			for _, op := range []func() error{
				func() error { return svc.TogglePinSession(id) },
				func() error { return svc.RenameSession(id, "changed") },
				func() error { return svc.MoveSessionWorkspace(id, filepath.Join(home, "changed")) },
				func() error { return svc.DeleteSession(id) },
			} {
				if err := op(); err != nil {
					t.Fatalf("mutation failed: %v", err)
				}
			}
		})
	}
}

func TestSharedIDEMutationsOffline(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	app, ide := filepath.Join(home, "app"), filepath.Join(home, "ide")
	id := "shared-offline-session"
	writeSessionFixture(t, filepath.Join(app, "conversations", id+".pb"), "physical")
	codec := &statedb.ProtobufCodec{}
	workspace := codec.EncodeStringField(1, "file:///old")
	summary := append(codec.EncodeStringField(1, "old"), codec.EncodeLengthDelimited(9, workspace)...)
	entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...)
	appIndex := filepath.Join(app, "agyhub_summaries_proto.pb")
	writeSessionFixture(t, appIndex, string(codec.EncodeLengthDelimited(1, entry)))
	statePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	db := sessionStateFixture(t, statePath, extensionState{})
	row := codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(summary))
	ideEntry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, row)...)
	if _, err := db.Exec(`INSERT INTO ItemTable VALUES ('custom.trajectorySummaries', ?)`, base64.StdEncoding.EncodeToString(codec.EncodeLengthDelimited(1, ideEntry))); err != nil {
		t.Fatal(err)
	}
	svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: app}, {SourceType: model.SessionSourceIDE, RootDir: ide}}})
	if err := svc.RenameSession(id, "new-title"); err != nil {
		t.Fatal(err)
	}
	newWorkspace := filepath.Join(t.TempDir(), "new-workspace")
	if err := os.MkdirAll(newWorkspace, 0700); err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveSessionWorkspace(id, newWorkspace); err != nil {
		t.Fatal(err)
	}
	appRaw, err := os.ReadFile(appIndex)
	if err != nil || !strings.Contains(string(appRaw), "new-title") || !strings.Contains(string(appRaw), "new-workspace") {
		t.Fatalf("App index: %q %v", appRaw, err)
	}
	var encoded string
	if err := db.QueryRow(`SELECT value FROM ItemTable WHERE key = 'custom.trajectorySummaries'`).Scan(&encoded); err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := codec.ReadFields(decoded)
	if err != nil || len(fields) != 1 {
		t.Fatalf("IDE entries: %v %v", fields, err)
	}
	fields, err = codec.ReadFields(fields[0].BytesValue)
	if err != nil || len(fields) != 2 || string(fields[0].BytesValue) != id {
		t.Fatalf("IDE entry: %v %v", fields, err)
	}
	fields, err = codec.ReadFields(fields[1].BytesValue)
	if err != nil || len(fields) == 0 {
		t.Fatalf("IDE row: %v %v", fields, err)
	}
	ideSummary, err := base64.StdEncoding.DecodeString(string(fields[0].BytesValue))
	if err != nil || !strings.Contains(string(ideSummary), "new-title") || !strings.Contains(string(ideSummary), "new-workspace") {
		t.Fatalf("IDE summary: %q %v", ideSummary, err)
	}
	for _, root := range []string{app, ide} {
		raw, err := os.ReadFile(filepath.Join(root, "annotations", id+".pbtxt"))
		if err != nil || !strings.Contains(string(raw), "new-title") {
			t.Fatalf("annotation %s: %q %v", root, raw, err)
		}
	}
	appAnnotation := filepath.Join(app, "annotations", id+".pbtxt")
	if err := os.Remove(appAnnotation); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(appAnnotation, 0700); err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameSession(id, "partial-title"); err == nil || !strings.Contains(err.Error(), "宿主索引更新失败") {
		t.Fatalf("partial rename: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(ide, "annotations", id+".pbtxt")); err != nil || !strings.Contains(string(raw), "partial-title") {
		t.Fatalf("IDE sync after App failure: %q %v", raw, err)
	}
}

func TestSessionPinIgnoresUnrelatedReferenceReadFailure(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root, id := filepath.Join(home, "app"), "ordinary-session"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	statePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	writeSessionFixture(t, statePath, "not sqlite")
	svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}})
	if err := svc.TogglePinSession(id); err != nil {
		t.Fatalf("unrelated broken index blocked pin: %v", err)
	}
	meta, _ := session.ReadCustomMetaFromBrainDir(filepath.Join(root, "brain", id))
	if !meta.IsPinned {
		t.Fatal("pin was not applied")
	}
}

func TestDeleteOrdinarySessionSources(t *testing.T) {
	for _, source := range []model.SessionSourceType{model.SessionSourceStandaloneApp, model.SessionSourceCLI, model.SessionSourceVSCode} {
		t.Run(source, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			root, id := filepath.Join(home, "runtime"), "ordinary-session"
			physicalSource := source
			if source == model.SessionSourceVSCode {
				physicalSource = model.SessionSourceStandaloneApp
				writeSessionFixture(t, filepath.Join(root, "brain", id, "custom-meta.json"), `{"hostClient":"vscode"}`)
			}
			physical := filepath.Join(root, "conversations", id+".pb")
			writeSessionFixture(t, physical, "physical")
			if source == model.SessionSourceCLI {
				writeSessionFixture(t, filepath.Join(root, "history.jsonl"), `{"conversationId":"ordinary-session","display":"hello"}`+"\n")
				writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"hello"}`+"\n")
			}
			svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: physicalSource, RootDir: root}}})
			if err := svc.DeleteSession(id); err != nil {
				t.Fatalf("delete %s: %v", source, err)
			}
			if _, err := os.Stat(physical); !os.IsNotExist(err) {
				t.Fatalf("session remains: %v", err)
			}
		})
	}
}

func TestCLISessionWithoutHistoryJSONLCatalogAndDelete(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	cliRoot := filepath.Join(home, "antigravity-cli")
	id := "790da8ac-913f-422b-b65c-c27f2baaa0d1"
	writeSessionFixture(t, filepath.Join(cliRoot, "conversations", id+".db"), "")
	writeSessionFixture(t, filepath.Join(cliRoot, "brain", id, ".system_generated", "logs", "transcript.jsonl"),
		`{"type":"USER_INPUT","content":"You are running as a chat assistant for a Multica workspace..."}`+"\n")
	writeSessionFixture(t, filepath.Join(cliRoot, "annotations", id+".pbtxt"), `title: "Mika 自我介绍与功能说明"`)
	writeSessionFixture(t, filepath.Join(cliRoot, "presence", id+".lock"), "lock")

	db, err := sql.Open("sqlite", filepath.Join(cliRoot, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT);
		INSERT INTO conversation_summaries VALUES (?, 'Mika 自我介绍与功能说明', '', 11, '2026-11-06 01:44:20.815062+00:00', '["file:///Users/test/workdir"]', '')`, id); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceCLI, RootDir: cliRoot}},
		Hosts:         host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir())),
	})
	isolateTestHostProcesses(svc.Hosts)

	items, err := svc.GetSessions(model.SessionFilter{})
	if err != nil || len(items) != 1 {
		t.Fatalf("GetSessions = %+v, %v", items, err)
	}
	if items[0].Title != "Mika 自我介绍与功能说明" || items[0].StepCount <= 0 || items[0].IsAbnormal {
		t.Fatalf("unexpected CLI session item: %+v", items[0])
	}

	if err := svc.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession for headless CLI session failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cliRoot, "conversations", id+".db")); !os.IsNotExist(err) {
		t.Fatalf("CLI conversation db remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cliRoot, "annotations", id+".pbtxt")); !os.IsNotExist(err) {
		t.Fatalf("CLI annotation remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cliRoot, "presence", id+".lock")); !os.IsNotExist(err) {
		t.Fatalf("CLI presence lock remains: %v", err)
	}
}

func TestHandoffSessionFromIndependentIDERoot(t *testing.T) {
	home := t.TempDir()
	app, ide, cli := filepath.Join(home, "app"), filepath.Join(home, "ide"), filepath.Join(home, "cli")
	svc := testService(Service{
		Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{
			{SourceType: model.SessionSourceStandaloneApp, RootDir: app}, {SourceType: model.SessionSourceIDE, RootDir: ide}, {SourceType: model.SessionSourceCLI, RootDir: cli},
		}})
	id := "11111111-1111-4111-8111-111111111111"
	writeSessionFixture(t, session.ConversationDBPath(app, id), "deleted copy")
	writeSessionFixture(t, filepath.Join(app, ".trash", "deleted_sessions.txt"), id+"\n")
	src := session.ConversationDBPath(ide, id)
	writeSessionFixture(t, src, "")
	db, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE trajectory_meta (trajectory_id TEXT, cascade_id TEXT, source INTEGER);
		INSERT INTO trajectory_meta VALUES ('22222222-2222-4222-8222-222222222222', ?, 1);
		CREATE TABLE steps (idx INTEGER, step_type INTEGER, metadata BLOB, error_details BLOB, permissions BLOB, task_details BLOB, render_info BLOB, step_payload BLOB);
		INSERT INTO steps (idx, step_type) VALUES (0, 14)`, id)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.HandoffSession(model.SessionHandoffRequest{SessionID: id, Target: model.SessionHandoffTargetSharedApp, TargetProjectID: "removed"}); err == nil || !strings.Contains(err.Error(), "项目已不可用") {
		t.Fatalf("失效的指定项目不能回落到默认项目 %v", err)
	}
	if copies, err := filepath.Glob(filepath.Join(app, "conversations", "*.db")); err != nil || len(copies) != 1 {
		t.Fatal("失效的项目不应生成会话副本")
	}
	res, err := svc.HandoffSession(model.SessionHandoffRequest{SessionID: id, Target: model.SessionHandoffTargetCLI})
	if err != nil {
		t.Fatal(err)
	}
	if res.NewSessionID == id || !session.FileExists(session.ConversationDBPath(cli, res.NewSessionID)) || !session.FileExists(src) {
		t.Fatal("IDE conversation was not cloned into a new CLI session")
	}
}

func TestDeleteUsesVisibleCandidateInsteadOfTombstonedPhysicalRoot(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	id := "visible-session"
	hidden, visible := filepath.Join(home, "ide"), filepath.Join(home, "app")
	stale := filepath.Join(hidden, "conversations", id+".pb")
	writeSessionFixture(t, stale, "tombstoned physical data")
	writeSessionFixture(t, filepath.Join(hidden, ".trash", "deleted_sessions.txt"), id+"\n")
	writeSessionFixture(t, filepath.Join(visible, "brain", id, "custom-meta.json"), `{"hostClient":"app"}`)
	codec := &statedb.ProtobufCodec{}
	summary := codec.EncodeStringField(1, "visible")
	entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...)
	index := codec.EncodeLengthDelimited(1, entry)
	writeSessionFixture(t, filepath.Join(visible, "agyhub_summaries_proto.pb"), string(index))
	svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceIDE, RootDir: hidden}, {SourceType: model.SessionSourceStandaloneApp, RootDir: visible}}})
	items, err := svc.GetSessions(model.SessionFilter{})
	if err != nil || len(items) != 1 || items[0].ID != id || items[0].SourceType != model.SessionSourceStandaloneApp {
		t.Fatalf("visible catalog = %+v, %v", items, err)
	}
	if count, err := svc.DeleteSessions([]string{id}); count != 1 || err != nil {
		t.Fatalf("delete visible candidate = %d, %v", count, err)
	}
	if raw, err := os.ReadFile(stale); err != nil || string(raw) != "tombstoned physical data" {
		t.Fatalf("tombstoned root changed: %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(visible, "brain", id)); !os.IsNotExist(err) {
		t.Fatalf("visible candidate remains: %v", err)
	}
	if err := svc.DeleteSession(id); err == nil || !strings.Contains(err.Error(), "无可确定的列表目标") {
		t.Fatalf("tombstoned-only session accepted: %v", err)
	}
	if count, err := svc.DeleteSessions([]string{"../invalid"}); count != 0 || err == nil {
		t.Fatalf("invalid-only batch accepted: %d, %v", count, err)
	}
}

func TestConfirmedSessionDeleteHost(t *testing.T) {
	root := session.Root{SourceType: model.SessionSourceStandaloneApp, RootDir: t.TempDir()}
	id := "host-session"
	reader := session.NewReader()
	target := func(evidence map[string]bool) model.HostType {
		batch := deleteEvidence{refs: sessionReferences{byID: map[string]map[string]bool{id: evidence}}, reader: reader, wanted: map[string]struct{}{id: {}}}
		return batch.targetHost(root, id)
	}
	if got := target(nil); got != "" {
		t.Fatalf("physical App root alone is not confirmation: %s", got)
	}
	if got := target(map[string]bool{model.SessionSourceVSCode: true}); got != model.HostTypeExtension {
		t.Fatalf("VS Code reference = %s", got)
	}
	if got := target(map[string]bool{model.SessionSourceCLI: true}); got != "" {
		t.Fatalf("incompatible CLI reference accepted: %s", got)
	}
	writeSessionFixture(t, filepath.Join(root.RootDir, "brain", id, "custom-meta.json"), `{"hostClient":"app"}`)
	if got := target(nil); got != model.HostTypeApp {
		t.Fatalf("explicit App metadata = %s", got)
	}
	if got := target(map[string]bool{model.SessionSourceVSCode: true}); got != "" {
		t.Fatalf("conflicting host evidence accepted: %s", got)
	}
}

func TestDeleteSharedIDESession(t *testing.T) {
	for _, scenario := range []string{"success", "App index partial failure", "IDE index partial failure", "metadata only", "tombstoned duplicate"} {
		t.Run(scenario, func(t *testing.T) {
			appFailure := scenario == "App index partial failure"
			ideFailure := scenario == "IDE index partial failure"
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			app, ide := filepath.Join(home, "app"), filepath.Join(home, "ide")
			id, other := "shared-ide-session", "other-ide-session"
			physical := filepath.Join(app, "conversations", id+".pb")
			writeSessionFixture(t, physical, "physical")
			if scenario == "metadata only" {
				writeSessionFixture(t, filepath.Join(app, "brain", id, "custom-meta.json"), `{"hostClient":"ide"}`)
			}
			if scenario == "tombstoned duplicate" {
				writeSessionFixture(t, filepath.Join(ide, "conversations", id+".pb"), "other physical copy")
				writeSessionFixture(t, filepath.Join(ide, ".trash", "deleted_sessions.txt"), id+"\n")
			}
			codec := &statedb.ProtobufCodec{}
			entry := func(id string, ide bool) []byte {
				summary := codec.EncodeStringField(1, "title")
				if ide {
					summary = codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(summary))
				}
				return codec.EncodeLengthDelimited(1, append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...))
			}
			appIndex := filepath.Join(app, "agyhub_summaries_proto.pb")
			writeSessionFixture(t, appIndex, string(append(entry(id, false), entry(other, false)...)))
			appAnnotation := filepath.Join(app, "annotations", id+".pbtxt")
			ideAnnotation := filepath.Join(ide, "annotations", id+".pbtxt")
			if appFailure {
				if err := os.MkdirAll(appAnnotation, 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				writeSessionFixture(t, appAnnotation, `title: "shared"`)
			}
			if ideFailure {
				if err := os.MkdirAll(ideAnnotation, 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				writeSessionFixture(t, ideAnnotation, `title: "shared"`)
			}
			idePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			db := sessionStateFixture(t, idePath, extensionState{})
			ideEntries := entry(other, true)
			if scenario != "metadata only" {
				ideEntries = append(entry(id, true), ideEntries...)
			}
			encoded := base64.StdEncoding.EncodeToString(ideEntries)
			if _, err := db.Exec(`INSERT INTO ItemTable VALUES ('custom.trajectorySummaries', ?)`, encoded); err != nil {
				t.Fatal(err)
			}
			svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: app}, {SourceType: model.SessionSourceIDE, RootDir: ide}}})
			if refs := collectSessionReferences(svc); refs.incomplete || (scenario != "metadata only" && (len(refs.byID[id]) != 1 || !refs.byID[id][model.SessionSourceIDE])) || (scenario == "metadata only" && len(refs.byID[id]) != 0) {
				t.Fatalf("unexpected IDE references: %+v", refs)
			}
			count, err := svc.DeleteSessions([]string{id})
			if count != 1 || (!appFailure && !ideFailure && err != nil) || ((appFailure || ideFailure) && (err == nil || !strings.Contains(err.Error(), "本地已删除") || !strings.Contains(err.Error(), "宿主索引更新失败"))) {
				t.Fatalf("shared IDE deletion = %d, %v", count, err)
			}
			if _, err := os.Stat(physical); !os.IsNotExist(err) {
				t.Fatalf("physical App data remains: %v", err)
			}
			if _, err := os.Stat(appAnnotation); (!appFailure && !os.IsNotExist(err)) || (appFailure && err != nil) {
				t.Fatalf("App annotation outcome: %v", err)
			}
			if raw, err := os.ReadFile(appIndex); err != nil || strings.Contains(string(raw), id) || !strings.Contains(string(raw), other) {
				t.Fatalf("shared App index = %q, %v", raw, err)
			}
			if err := db.QueryRow(`SELECT value FROM ItemTable WHERE key = 'custom.trajectorySummaries'`).Scan(&encoded); err != nil {
				t.Fatal(err)
			}
			ids, err := session.DecodeTrajectorySummaryIDs(encoded)
			if err != nil || len(ids) != 1 || ids[0] != other {
				t.Fatalf("IDE summaries = %v, %v", ids, err)
			}
			if _, err := os.Stat(ideAnnotation); (!ideFailure && !os.IsNotExist(err)) || (ideFailure && err != nil) {
				t.Fatalf("IDE annotation outcome: %v", err)
			}
		})
	}
}

func TestAppSummaryNotificationEvidence(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root, id, vscode := filepath.Join(home, "app"), "app-index-session", "vscode-index-session"
	for _, sessionID := range []string{id, vscode} {
		writeSessionFixture(t, filepath.Join(root, "conversations", sessionID+".pb"), "physical")
	}
	statePath, err := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "test", "state.vscdb")
	workspaceDB := sessionStateFixture(t, workspace, extensionState{LastID: vscode})
	codec := &statedb.ProtobufCodec{}
	entry := func(sessionID string) []byte {
		summary := codec.EncodeStringField(1, "old title")
		return codec.EncodeLengthDelimited(1, append(codec.EncodeStringField(1, sessionID), codec.EncodeLengthDelimited(2, summary)...))
	}
	indexPath := filepath.Join(root, "agyhub_summaries_proto.pb")
	writeSessionFixture(t, indexPath, string(append(entry(id), entry(vscode)...)))
	svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}})
	items, err := svc.GetSessions(model.SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range items {
		if item.ID == id {
			found = true
			if !item.SourceInferred || len(item.SourceInferredHosts) != 1 || item.SourceInferredHosts[0] != model.SessionSourceStandaloneApp {
				t.Fatalf("App summary changed UI source evidence: %+v", item)
			}
		}
	}
	if !found {
		t.Fatal("App session missing from catalog")
	}
	if err := svc.RenameSession(id, "new title"); err != nil {
		t.Fatalf("rename App session: %v", err)
	}
	if raw, err := os.ReadFile(indexPath); err != nil || !strings.Contains(string(raw), "new title") {
		t.Fatalf("App summary was not renamed: %q, %v", raw, err)
	}
	svc.Hosts = host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	isolateTestHostProcesses(svc.Hosts)
	var mu sync.Mutex
	var calls []string
	svc.Hosts.GetConnectRPCHandler().SetTestTransportHooks(
		func(context.Context) ([]host.ProcessSnapshot, error) {
			return []host.ProcessSnapshot{
				{PID: 11, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture`},
				{PID: 12, CommandLine: `/opt/ide/extensions/antigravity/bin/language_server --csrf_token=fixture`},
			}, nil
		},
		func(_ context.Context, pid int) ([]int, error) { return []int{10000 + pid}, nil },
		&http.Client{Transport: serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
				mu.Lock()
				calls = append(calls, r.URL.Port()+":"+filepath.Base(r.URL.Path))
				mu.Unlock()
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})},
	)
	count, err := svc.DeleteSessions([]string{id})
	if count != 1 || err != nil {
		t.Fatalf("App delete target = %d, %v", count, err)
	}
	if len(calls) != 1 || calls[0] != "10011:DeleteCascadeTrajectory" {
		t.Fatalf("App delete RPC calls = %v, want [10011:DeleteCascadeTrajectory]", calls)
	}
	if raw, err := os.ReadFile(indexPath); err != nil || strings.Contains(string(raw), id) || !strings.Contains(string(raw), vscode) {
		t.Fatalf("App scoped deletion = %q, %v", raw, err)
	}

	// 共享摘要仍含 VS Code 会话，但此时工作区索引不可读，不能把它改判给 App。
	if err := workspaceDB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workspace, []byte("incomplete SQLite index"), 0600); err != nil {
		t.Fatal(err)
	}
	if refs := collectSessionReferences(svc); !refs.incomplete || refs.byID[vscode][model.SessionSourceVSCode] {
		t.Fatalf("expected incomplete workspace evidence, got %+v", refs)
	}
	count, err = svc.DeleteSessions([]string{vscode})
	if count != 1 || err != nil || len(calls) != 1 {
		t.Fatalf("delete with incomplete index: count=%d err=%v notifications=%v", count, err, calls)
	}
	if _, err := os.Stat(filepath.Join(root, "conversations", vscode+".pb")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("physical session not removed: %v", err)
	}
}

// TestDeleteSharedRootVSCodeSessionDoesNotNotifyApp 验证共享在 App 根目录下的 VS Code 会话
// 仅靠 custom-meta.json 归属 extension 时，先删物理文件后绝不会退回向 App 假端点误发 DeleteCascadeTrajectory。
func TestDeleteSharedRootVSCodeSessionDoesNotNotifyApp(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	appRoot := filepath.Join(home, "app")
	id := "shared-root-vscode-session"
	writeSessionFixture(t, filepath.Join(appRoot, "conversations", id+".db"), "physical")
	writeSessionFixture(t, filepath.Join(appRoot, "brain", id, "custom-meta.json"), `{"hostClient":"vscode"}`)

	hm := host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	isolateTestHostProcesses(hm)
	var mu sync.Mutex
	var calls []string
	hm.GetConnectRPCHandler().SetTestTransportHooks(
		func(context.Context) ([]host.ProcessSnapshot, error) {
			return []host.ProcessSnapshot{
				{PID: 21, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture`},
			}, nil
		},
		func(_ context.Context, pid int) ([]int, error) { return []int{10000 + pid}, nil },
		&http.Client{Transport: serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
				mu.Lock()
				calls = append(calls, r.URL.Port()+":"+filepath.Base(r.URL.Path))
				mu.Unlock()
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})},
	)

	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: appRoot}},
		Hosts:         hm,
	})
	count, err := svc.DeleteSessions([]string{id})
	if count != 1 || err != nil {
		t.Fatalf("DeleteSessions(vscode in shared app root) = (%d, %v), want (1, nil)", count, err)
	}
	if _, statErr := os.Stat(filepath.Join(appRoot, "conversations", id+".db")); !os.IsNotExist(statErr) {
		t.Fatalf("session conversation file still exists: %v", statErr)
	}
	if len(calls) != 0 {
		t.Fatalf("VS Code session deletion misrouted RPC to App endpoint: %v", calls)
	}
}

// TestDeleteConflictingHostEvidenceDoesNotNotifyGuessedHost 验证共享 App 根目录存在归属冲突
// （VS Code 状态库引用 + App 元数据声明）时，本地物理数据可正常删除，但绝不向猜测宿主发送 DeleteCascadeTrajectory。
func TestDeleteConflictingHostEvidenceDoesNotNotifyGuessedHost(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	appRoot := filepath.Join(home, "app")
	id := "conflicting-host-evidence-session"
	writeSessionFixture(t, filepath.Join(appRoot, "conversations", id+".db"), "physical")
	writeSessionFixture(t, filepath.Join(appRoot, "brain", id, "custom-meta.json"), `{"hostClient":"app"}`)

	statePath, err := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "conflict", "state.vscdb")
	sessionStateFixture(t, workspace, extensionState{LastID: id})

	hm := host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	isolateTestHostProcesses(hm)
	var mu sync.Mutex
	var calls []string
	hm.GetConnectRPCHandler().SetTestTransportHooks(
		func(context.Context) ([]host.ProcessSnapshot, error) {
			return []host.ProcessSnapshot{
				{PID: 31, CommandLine: `/opt/antigravity/resources/bin/language_server --csrf_token=fixture`},
				{PID: 32, CommandLine: `/Users/test/.vscode/extensions/google.google-antigravity-1.0/bin/language_server --csrf_token=fixture`},
			}, nil
		},
		func(_ context.Context, pid int) ([]int, error) { return []int{10000 + pid}, nil },
		&http.Client{Transport: serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
				mu.Lock()
				calls = append(calls, r.URL.Port()+":"+filepath.Base(r.URL.Path))
				mu.Unlock()
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})},
	)

	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: appRoot}},
		Hosts:         hm,
	})
	count, err := svc.DeleteSessions([]string{id})
	if count != 1 || err != nil {
		t.Fatalf("DeleteSessions(conflicting host evidence) = (%d, %v), want (1, nil)", count, err)
	}
	if _, statErr := os.Stat(filepath.Join(appRoot, "conversations", id+".db")); !os.IsNotExist(statErr) {
		t.Fatalf("local physical session data should still be cleaned: %v", statErr)
	}
	if len(calls) != 0 {
		t.Fatalf("conflicting host evidence must not dispatch guessed delete RPC: %v", calls)
	}
}

// TestBatchDeleteIgnoresUnreachableHostRPCNotification 验证新版宿主缺少 --csrf_token
// 导致语言服务探活 HTTP 401 时，批量删除正常完成不误报错误，且仅探测一次端点。
func TestBatchDeleteIgnoresUnreachableHostRPCNotification(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, "app")
	id1, id2 := "batch-del-session-1", "batch-del-session-2"
	for _, sid := range []string{id1, id2} {
		writeSessionFixture(t, filepath.Join(root, "conversations", sid+".db"), "physical")
		writeSessionFixture(t, filepath.Join(root, "brain", sid, "custom-meta.json"), `{"hostClient":"app"}`)
	}

	var scanCalls, portCalls atomic.Int32
	hm := host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	isolateTestHostProcesses(hm)
	hm.GetConnectRPCHandler().SetTestTransportHooks(
		func(context.Context) ([]host.ProcessSnapshot, error) {
			scanCalls.Add(1)
			return []host.ProcessSnapshot{
				{PID: 35247, CommandLine: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --override_ide_version 2.35.1 --app_data_dir antigravity`},
			}, nil
		},
		func(_ context.Context, _ int) ([]int, error) {
			portCalls.Add(1)
			return []int{51511, 51512}, nil
		},
		&http.Client{Transport: serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})},
	)

	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}},
		Hosts:         hm,
	})
	count, err := svc.DeleteSessions([]string{id1, id2})
	if count != 2 || err != nil {
		t.Fatalf("DeleteSessions with unreachable host RPC = (%d, %v), want (2, nil)", count, err)
	}
	for _, sid := range []string{id1, id2} {
		if _, statErr := os.Stat(filepath.Join(root, "conversations", sid+".db")); !os.IsNotExist(statErr) {
			t.Fatalf("session %s still exists after batch delete: %v", sid, statErr)
		}
	}
	if scanCalls.Load() != 1 || portCalls.Load() != 1 {
		t.Fatalf("batch delete probed host RPC repeatedly: scanCalls=%d portCalls=%d, want 1/1", scanCalls.Load(), portCalls.Load())
	}
}

func TestMoveSessionWorkspaceUnifiedHostPersistence(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}

	appRoot := filepath.Join(home, "app")
	id := "test-session-unified-1234"

	// 1. 构造真实 conversations/<id>.db，包含 trajectory_metadata_blob 与 outside-of-project 字段
	convDir := filepath.Join(appRoot, "conversations")
	if err := os.MkdirAll(convDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(convDir, id+".db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	codec := &statedb.ProtobufCodec{}
	oldBlob := append(
		codec.EncodeStringField(6, id),
		append(codec.EncodeStringField(18, "outside-of-project"), codec.EncodeStringField(7, "file:///old/workspace")...)...,
	)
	if _, err := db.Exec(`CREATE TABLE trajectory_metadata_blob (id text DEFAULT "main", data blob, PRIMARY KEY (id));
		CREATE TABLE steps (idx integer, step_type integer, PRIMARY KEY (idx));
		INSERT INTO trajectory_metadata_blob VALUES ('main', ?);
		INSERT INTO steps VALUES (1, 14);`, oldBlob); err != nil {
		t.Fatal(err)
	}
	db.Close()

	// 2. 构造 conversation_summaries.db，包含 raw_summary blob 和 outside-of-project
	summaryDBPath := filepath.Join(appRoot, "conversation_summaries.db")
	sdb, err := sql.Open("sqlite", summaryDBPath)
	if err != nil {
		t.Fatal(err)
	}
	rawSummary := append(
		codec.EncodeStringField(1, "Test Session"),
		codec.EncodeLengthDelimited(17, oldBlob)...,
	)
	if _, err := sdb.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT, project_id TEXT, raw_summary BLOB);
		INSERT INTO conversation_summaries VALUES (?, 'Test Session', '', 1, '2026-11-04T00:00:00Z', '[]', 'antigravity', 'outside-of-project', ?);`, id, rawSummary); err != nil {
		t.Fatal(err)
	}
	sdb.Close()

	// 3. 构造 agyhub_summaries_proto.pb
	pbEntry := codec.EncodeLengthDelimited(1, append(
		codec.EncodeStringField(1, id),
		codec.EncodeLengthDelimited(2, rawSummary)...,
	))
	if err := os.WriteFile(filepath.Join(appRoot, "agyhub_summaries_proto.pb"), pbEntry, 0644); err != nil {
		t.Fatal(err)
	}

	// 4. 执行 MoveSessionWorkspace
	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: appRoot}},
	})
	newWS := filepath.Join(home, "my-new-project")
	if err := os.MkdirAll(newWS, 0755); err != nil {
		t.Fatal(err)
	}
	if err := svc.MoveSessionWorkspace(id, newWS); err != nil {
		t.Fatalf("MoveSessionWorkspace failed: %v", err)
	}

	// 5. 校验物理库 conversations/<id>.db
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var updatedBlob []byte
	if err := db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").Scan(&updatedBlob); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if bytes.Contains(updatedBlob, []byte("outside-of-project")) {
		t.Fatal("conversations/<id>.db still contains outside-of-project")
	}
	if !bytes.Contains(updatedBlob, []byte("my-new-project")) {
		t.Fatal("conversations/<id>.db missing new workspace path")
	}

	// 6. 校验汇总库 conversation_summaries.db
	sdb, err = sql.Open("sqlite", summaryDBPath)
	if err != nil {
		t.Fatal(err)
	}
	var projectID string
	var updatedRaw []byte
	if err := sdb.QueryRow("SELECT project_id, raw_summary FROM conversation_summaries WHERE conversation_id = ?", id).Scan(&projectID, &updatedRaw); err != nil {
		t.Fatal(err)
	}
	sdb.Close()
	if projectID == "outside-of-project" {
		t.Fatalf("conversation_summaries.db project_id not cleared: %q", projectID)
	}
	if bytes.Contains(updatedRaw, []byte("outside-of-project")) {
		t.Fatal("raw_summary still contains outside-of-project")
	}
	if !bytes.Contains(updatedRaw, []byte("my-new-project")) {
		t.Fatal("raw_summary missing new workspace path")
	}

	// 7. 校验 pb 索引
	pbData, err := os.ReadFile(filepath.Join(appRoot, "agyhub_summaries_proto.pb"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(pbData, []byte("outside-of-project")) {
		t.Fatal("agyhub_summaries_proto.pb still contains outside-of-project")
	}
	if !bytes.Contains(pbData, []byte("my-new-project")) {
		t.Fatal("agyhub_summaries_proto.pb missing new workspace path")
	}
}

// TestMoveSessionWorkspaceSeamlessMultiHostReferences 验证无脑正常迁移：
// 当物理会话在 IDE、VS Code 等多个宿主的 state.vscdb 中均存在引用痕迹，且目标工作区为未在宿主打开过的新目录（无 projectID）时，
// 迁移应直接成功，绝不报“存在多个宿主引用或声明，归属有歧义”或“无法确认目标目录宿主项目 ID”。
func TestMoveSessionWorkspaceSeamlessMultiHostReferences(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	appRoot := filepath.Join(home, "app")
	ideRoot := filepath.Join(home, "ide")
	id := "test-session-multi-ref-seamless"

	// 1. 创建物理文件与汇总库
	convDir := filepath.Join(appRoot, "conversations")
	if err := os.MkdirAll(convDir, 0755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(convDir, id+".db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	codec := &statedb.ProtobufCodec{}
	oldBlob := append(codec.EncodeStringField(6, id), codec.EncodeStringField(7, "file:///old/project")...)
	if _, err := db.Exec(`CREATE TABLE trajectory_metadata_blob (id text DEFAULT "main", data blob, PRIMARY KEY (id));
		INSERT INTO trajectory_metadata_blob VALUES ('main', ?);`, oldBlob); err != nil {
		t.Fatal(err)
	}
	db.Close()

	summaryDBPath := filepath.Join(appRoot, "conversation_summaries.db")
	sdb, err := sql.Open("sqlite", summaryDBPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sdb.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT, project_id TEXT);
		INSERT INTO conversation_summaries VALUES (?, 'Multi Ref Session', '', 1, '2026-11-04T00:00:00Z', '["file:///old/project"]', 'antigravity', '');`, id); err != nil {
		t.Fatal(err)
	}
	sdb.Close()

	// 2. 模拟 IDE 与 VS Code 的 state.vscdb 中同时记录该会话引用（引发多宿主引用）
	ideStatePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	sessionStateFixture(t, filepath.Join(filepath.Dir(filepath.Dir(ideStatePath)), "workspaceStorage", "ws-ide", "state.vscdb"), extensionState{LastID: id})

	vscodeStatePath, err := statedb.ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	sessionStateFixture(t, filepath.Join(filepath.Dir(filepath.Dir(vscodeStatePath)), "workspaceStorage", "ws-vscode", "state.vscdb"), extensionState{LastID: id})

	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: appRoot}, {SourceType: model.SessionSourceIDE, RootDir: ideRoot}},
		Hosts:         host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir())),
	})
	isolateTestHostProcesses(svc.Hosts)

	// 3. 目标目录：全新目录，尚未被宿主打开，无 projectId
	targetWorkspace := filepath.Join(home, "my-brand-new-workspace")

	// 4. 执行 MoveSessionWorkspace
	if err := svc.MoveSessionWorkspace(id, targetWorkspace); err != nil {
		t.Fatalf("MoveSessionWorkspace failed: %v", err)
	}

	// 5. 校验物理库更新
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var updatedBlob []byte
	if err := db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").Scan(&updatedBlob); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if !bytes.Contains(updatedBlob, []byte("my-brand-new-workspace")) {
		t.Fatal("conversations/<id>.db missing new workspace path")
	}

	// 6. 校验汇总库更新
	sdb, err = sql.Open("sqlite", summaryDBPath)
	if err != nil {
		t.Fatal(err)
	}
	var uris string
	if err := sdb.QueryRow("SELECT workspace_uris FROM conversation_summaries WHERE conversation_id = ?", id).Scan(&uris); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(uris, "my-brand-new-workspace") {
		sdb.Close()
		t.Fatalf("conversation_summaries.db workspace_uris = %q, want new workspace", uris)
	}

	// 7. 验证存在历史多根目录工程与当前单目录活跃工程、且自身 custom-meta 带有旧错误 projectId 时，优先命中活跃单目录工程
	activeTarget := filepath.Join(home, "active-single-workspace")
	if err := os.MkdirAll(activeTarget, 0755); err != nil {
		sdb.Close()
		t.Fatal(err)
	}
	activeURI := session.WorkspaceFileURI(activeTarget)
	otherURI := session.WorkspaceFileURI(filepath.Join(home, "other-workspace"))
	multiURIsJSON, _ := json.Marshal([]string{activeURI, otherURI})
	singleURIsJSON, _ := json.Marshal([]string{activeURI})
	if _, err := sdb.Exec(`
		INSERT INTO conversation_summaries VALUES ('old-multi-session', 'Old Multi', '', 1, '2026-10-01T00:00:00Z', ?, 'antigravity', 'stale-multi-proj');
		INSERT INTO conversation_summaries VALUES ('new-single-session', 'New Single', '', 1, '2026-11-05T00:00:00Z', ?, 'antigravity', 'active-single-proj');
	`, string(multiURIsJSON), string(singleURIsJSON)); err != nil {
		sdb.Close()
		t.Fatal(err)
	}
	sdb.Close()

	writeSessionFixture(t, filepath.Join(appRoot, "brain", id, "custom-meta.json"),
		`{"workspacePath":`+strconv.Quote(activeTarget)+`,"workspaceProjectId":"stale-multi-proj"}`)

	res, err := svc.MoveSessionWorkspaceWithStatus(id, activeTarget)
	if err != nil {
		t.Fatalf("MoveSessionWorkspaceWithStatus to active single workspace failed: %v", err)
	}
	if res.ProjectID != "active-single-proj" {
		t.Fatalf("resolved ProjectID = %q, want active-single-proj", res.ProjectID)
	}
}

func TestMoveSessionWorkspaceBroadcastsWithDaemonTokenAndChecksLiveSummary(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	appRoot := filepath.Join(home, ".gemini", "antigravity")
	id := "d56be595-e811-4052-aca7-270144c1e969"
	oldWS := filepath.Join(home, "KFC_Android")
	newWS := filepath.Join(home, "PH_Android")
	for _, dir := range []string{oldWS, newWS, filepath.Join(appRoot, "conversations"), filepath.Join(appRoot, "daemon")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}

	codec := &statedb.ProtobufCodec{}
	oldURI := session.WorkspaceFileURI(oldWS)
	newURI := session.WorkspaceFileURI(newWS)
	oldBlob := append(
		codec.EncodeStringField(6, id),
		append(codec.EncodeStringField(18, "old-proj"), codec.EncodeStringField(7, oldURI)...)...,
	)
	dbPath := filepath.Join(appRoot, "conversations", id+".db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE trajectory_metadata_blob (id text DEFAULT "main", data blob, PRIMARY KEY (id));
		INSERT INTO trajectory_metadata_blob VALUES ('main', ?);`, oldBlob); err != nil {
		t.Fatal(err)
	}
	db.Close()

	rawSummary := append(
		codec.EncodeStringField(1, "Move Test"),
		codec.EncodeLengthDelimited(17, oldBlob)...,
	)
	summaryDBPath := filepath.Join(appRoot, "conversation_summaries.db")
	sdb, err := sql.Open("sqlite", summaryDBPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sdb.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT, project_id TEXT, raw_summary BLOB);
		INSERT INTO conversation_summaries VALUES (?, 'Move Test', '', 1, '2026-12-24T00:00:00Z', ?, 'antigravity', 'old-proj', ?);
		INSERT INTO conversation_summaries VALUES ('other-ph', 'PH Ref', '', 1, '2026-12-24T01:00:00Z', ?, 'antigravity', 'new-proj', NULL);`,
		id, `["`+oldURI+`"]`, rawSummary, `["`+newURI+`"]`); err != nil {
		t.Fatal(err)
	}
	sdb.Close()

	var currentURI atomic.Value
	var currentProj atomic.Value
	currentURI.Store(oldURI)
	currentProj.Store("old-proj")
	var jetboxWrites atomic.Int32

	const daemonToken = "live-daemon-token"
	const lsPort = 54321
	if err := os.WriteFile(
		filepath.Join(appRoot, "daemon", "hub_54321.json"),
		[]byte(`{"pid":77889,"httpsPort":0,"httpPort":54321,"csrfToken":"`+daemonToken+`"}`),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	httpClient := &http.Client{Transport: serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-Codeium-Csrf-Token") != daemonToken {
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(`{"code":"unauthenticated"}`)), Header: make(http.Header)}, nil
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/Heartbeat"):
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`)), Header: make(http.Header)}, nil
		case strings.HasSuffix(r.URL.Path, "/JetboxWriteSummary"):
			body, _ := io.ReadAll(r.Body)
			if bytes.Contains(body, []byte(newURI)) && bytes.Contains(body, []byte("new-proj")) {
				jetboxWrites.Add(1)
				currentURI.Store(newURI)
				currentProj.Store("new-proj")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`)), Header: make(http.Header)}, nil
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"projectIds":["new-proj"]}`)), Header: make(http.Header)}, nil
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			payload := `{"projects":[{"id":"new-proj","projectResources":{"resources":[{"folderUri":"` + newURI + `"}]}}]}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
		case strings.HasSuffix(r.URL.Path, "/GetConversationMetadata"):
			payload := `{"metadata":{"workspaceUris":["` + currentURI.Load().(string) + `"],"projectId":"` + currentProj.Load().(string) + `"}}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			payload := `{"trajectorySummaries":{"` + id + `":{"summary":"Move Test","trajectoryMetadata":{"workspaceUris":["` + currentURI.Load().(string) + `"],"projectId":"` + currentProj.Load().(string) + `"}}}}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header)}, nil
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(`{}`)), Header: make(http.Header)}, nil
		}
	})}

	manager := host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	proc := host.ProcessSnapshot{
		PID:         77889,
		CommandLine: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --app_data_dir antigravity`,
	}
	manager.GetConnectRPCHandler().SetTestTransportHooks(
		func(context.Context) ([]host.ProcessSnapshot, error) { return []host.ProcessSnapshot{proc}, nil },
		func(context.Context, int) ([]int, error) { return []int{lsPort}, nil },
		httpClient,
	)

	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: appRoot}},
		Hosts:         manager,
	})
	res, err := svc.MoveSessionWorkspaceWithStatus(id, newWS)
	if err != nil {
		t.Fatalf("MoveSessionWorkspaceWithStatus failed: %v", err)
	}
	if jetboxWrites.Load() != 1 {
		t.Fatalf("expected 1 JetboxWriteSummary broadcast, got %d", jetboxWrites.Load())
	}
	if len(res.PendingHosts) != 0 || len(res.SyncedHosts) != 1 || res.SyncedHosts[0] != string(model.HostTypeApp) {
		t.Fatalf("sync status = (synced=%v, pending=%v, warnings=%v), want synced=[app] pending=[]", res.SyncedHosts, res.PendingHosts, res.Warnings)
	}
}

func isolateTestHostProcesses(manager *host.HostManager) {
	manager.SetProcessScanner(func(ctx context.Context) ([]host.ProcessSnapshot, error) { return nil, ctx.Err() })
}

type serviceRoundTripFunc func(*http.Request) (*http.Response, error)

func (f serviceRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
