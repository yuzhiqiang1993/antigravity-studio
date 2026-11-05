package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestSessionMutationRejectsAmbiguityBeforeBatch(t *testing.T) {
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
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceIDE, ide}}}
	for _, op := range []func() error{
		func() error { return svc.TogglePinSession(id) },
		func() error { return svc.MoveSessionWorkspace(id, "/new") },
	} {
		if err := op(); err == nil || !strings.Contains(err.Error(), "歧义") {
			t.Fatalf("ambiguous mutation = %v", err)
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
	if count, err := svc.DeleteSessions([]string{good, id}); count != 0 || err == nil || !strings.Contains(err.Error(), "歧义") {
		t.Fatalf("batch = %d, %v", count, err)
	}
	if _, err := os.Stat(filepath.Join(app, "conversations", good+".pb")); err != nil {
		t.Fatalf("batch changed unrelated session: %v", err)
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

func TestConfirmedSessionRenameHost(t *testing.T) {
	id := "session-1234"
	for _, tc := range []struct {
		name             string
		refs, structured sessionReferences
		want             model.HostType
	}{
		{"unknown", sessionReferences{}, sessionReferences{}, ""},
		{"explicit App", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceStandaloneApp: true}}}, sessionReferences{}, model.HostTypeApp},
		{"shared IDE", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true}}}, sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true}}}, model.HostTypeIDE},
		{"VS Code", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceVSCode: true}}}, sessionReferences{}, model.HostTypeExtension},
		{"CLI", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceCLI: true}}}, sessionReferences{}, model.HostTypeCLI},
		{"conflict", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true, model.SessionSourceVSCode: true}}}, sessionReferences{}, ""},
		{"changed references", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true}}}, sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceVSCode: true}}}, ""},
		{"incomplete", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true}}, incomplete: true}, sessionReferences{}, ""},
		{"second scan incomplete", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true}}}, sessionReferences{incomplete: true}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := confirmedSessionRenameHost(id, tc.refs, tc.structured); got != tc.want {
				t.Fatalf("notification host = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMultiRootNotificationHostRequiresUniqueReference(t *testing.T) {
	const id = "session-1234"
	for _, tc := range []struct {
		name       string
		structured sessionReferences
		source     model.SessionSourceType
		want       model.HostType
	}{
		{"no reference", sessionReferences{}, model.SessionSourceStandaloneApp, ""},
		{"incomplete scan", sessionReferences{incomplete: true}, model.SessionSourceStandaloneApp, ""},
		{"multiple references", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true, model.SessionSourceVSCode: true}}}, model.SessionSourceIDE, ""},
		{"unknown client", sessionReferences{byID: map[string]map[string]bool{id: {unknownSessionHostClient: true}}}, model.SessionSourceStandaloneApp, ""},
		{"incompatible physical root", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true}}}, model.SessionSourceCLI, ""},
		{"confirmed IDE", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceIDE: true}}}, model.SessionSourceIDE, model.HostTypeIDE},
		{"confirmed App", sessionReferences{byID: map[string]map[string]bool{id: {model.SessionSourceStandaloneApp: true}}}, model.SessionSourceStandaloneApp, model.HostTypeApp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := multiRootNotificationHost(id, tc.structured, tc.source); got != tc.want {
				t.Fatalf("notification host = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSessionMutationRejectsMultipleHostReferences(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root, id := filepath.Join(home, "app"), "multi-host-session"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeVSCode} {
		statePath, err := host.ResolveStateDbPath(hostType)
		if err != nil {
			t.Fatal(err)
		}
		workspace := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "test", "state.vscdb")
		sessionStateFixture(t, workspace, map[string]any{"lastConversationId": id})
	}
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	if err := svc.TogglePinSession(id); err == nil || !strings.Contains(err.Error(), "歧义") {
		t.Fatalf("multiple host references accepted: %v", err)
	}
	if count, err := svc.DeleteSessions([]string{id}); count != 0 || err == nil || !strings.Contains(err.Error(), "歧义") {
		t.Fatalf("multiple host references allowed deletion: %d, %v", count, err)
	}
	if _, err := os.Stat(filepath.Join(root, "conversations", id+".pb")); err != nil {
		t.Fatalf("ambiguous deletion changed physical data: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "brain", id, "custom-meta.json")); !os.IsNotExist(err) {
		t.Fatalf("ambiguous pin changed metadata: %v", err)
	}
}

func TestSessionMutationChecksAllMetadataRoots(t *testing.T) {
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
			statePath, err := host.ResolveStateDbPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			sessionStateFixture(t, filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "test", "state.vscdb"), map[string]any{"lastConversationId": id})
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceIDE, ide}}}
			for _, op := range []func() error{
				func() error { return svc.TogglePinSession(id) },
				func() error { return svc.RenameSession(id, "changed") },
				func() error { return svc.MoveSessionWorkspace(id, "/changed") },
				func() error { return svc.DeleteSession(id) },
			} {
				if err := op(); err == nil {
					t.Fatal("unsafe mutation accepted")
				}
			}
			if raw, err := os.ReadFile(meta); err != nil || string(raw) != `{"customTitle":"unchanged"}` {
				t.Fatalf("metadata changed: %s, %v", raw, err)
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
	codec := &host.ProtobufCodec{}
	workspace := codec.EncodeStringField(1, "file:///old")
	summary := append(codec.EncodeStringField(1, "old"), codec.EncodeLengthDelimited(9, workspace)...)
	entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...)
	appIndex := filepath.Join(app, "agyhub_summaries_proto.pb")
	writeSessionFixture(t, appIndex, string(codec.EncodeLengthDelimited(1, entry)))
	statePath, err := host.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	db := sessionStateFixture(t, statePath, map[string]any{})
	row := codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(summary))
	ideEntry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, row)...)
	if _, err := db.Exec(`INSERT INTO ItemTable VALUES ('custom.trajectorySummaries', ?)`, base64.StdEncoding.EncodeToString(codec.EncodeLengthDelimited(1, ideEntry))); err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceIDE, ide}}}
	_, scope, target, err := svc.safeSessionMutationTarget(id)
	if err != nil || scope == nil || target != model.HostTypeIDE {
		t.Fatalf("shared IDE target = %v, %q, %v", scope, target, err)
	}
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
	if err := svc.RenameSession(id, "partial-title"); err == nil || !strings.Contains(err.Error(), "本地标题已提交") {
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
	statePath, err := host.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	writeSessionFixture(t, statePath, "not sqlite")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	if err := svc.TogglePinSession(id); err != nil {
		t.Fatalf("unrelated broken index blocked pin: %v", err)
	}
	meta, _ := readSessionCustomMetaFromBrainDir(filepath.Join(root, "brain", id))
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
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{physicalSource, root}}}
			if err := svc.DeleteSession(id); err != nil {
				t.Fatalf("delete %s: %v", source, err)
			}
			if _, err := os.Stat(physical); !os.IsNotExist(err) {
				t.Fatalf("session remains: %v", err)
			}
		})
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
	codec := &host.ProtobufCodec{}
	summary := codec.EncodeStringField(1, "visible")
	entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...)
	index := codec.EncodeLengthDelimited(1, entry)
	writeSessionFixture(t, filepath.Join(visible, "agyhub_summaries_proto.pb"), string(index))
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceIDE, hidden}, {model.SessionSourceStandaloneApp, visible}}}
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
	root := sessionRoot{model.SessionSourceStandaloneApp, t.TempDir()}
	id := "host-session"
	if got := confirmedSessionDeleteHost(root, id, nil); got != "" {
		t.Fatalf("physical App root alone is not confirmation: %s", got)
	}
	if got := confirmedSessionDeleteHost(root, id, map[string]bool{model.SessionSourceVSCode: true}); got != model.HostTypeExtension {
		t.Fatalf("VS Code reference = %s", got)
	}
	if got := confirmedSessionDeleteHost(root, id, map[string]bool{model.SessionSourceCLI: true}); got != "" {
		t.Fatalf("incompatible CLI reference accepted: %s", got)
	}
	writeSessionFixture(t, filepath.Join(root.rootDir, "brain", id, "custom-meta.json"), `{"hostClient":"app"}`)
	if got := confirmedSessionDeleteHost(root, id, nil); got != model.HostTypeApp {
		t.Fatalf("explicit App metadata = %s", got)
	}
	if got := confirmedSessionDeleteHost(root, id, map[string]bool{model.SessionSourceVSCode: true}); got != "" {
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
			codec := &host.ProtobufCodec{}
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
			idePath, err := host.ResolveStateDbPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			db := sessionStateFixture(t, idePath, map[string]any{})
			ideEntries := entry(other, true)
			if scenario != "metadata only" {
				ideEntries = append(entry(id, true), ideEntries...)
			}
			encoded := base64.StdEncoding.EncodeToString(ideEntries)
			if _, err := db.Exec(`INSERT INTO ItemTable VALUES ('custom.trajectorySummaries', ?)`, encoded); err != nil {
				t.Fatal(err)
			}
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceIDE, ide}}}
			if refs := svc.collectSessionReferences(); refs.incomplete || (scenario != "metadata only" && (len(refs.byID[id]) != 1 || !refs.byID[id][model.SessionSourceIDE])) || (scenario == "metadata only" && len(refs.byID[id]) != 0) {
				t.Fatalf("unexpected IDE references: %+v", refs)
			}
			count, err := svc.DeleteSessions([]string{id})
			if scenario == "metadata only" || scenario == "tombstoned duplicate" {
				if count != 0 || err == nil {
					t.Fatalf("ambiguous shared IDE deletion = %d, %v", count, err)
				}
				if raw, err := os.ReadFile(physical); err != nil || string(raw) != "physical" {
					t.Fatalf("unsafe deletion changed App data: %q, %v", raw, err)
				}
				return
			}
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

func TestDeleteRejectsConflictingMetadataBeforeBatch(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(map[bool]string{false: "target metadata", true: "legacy fallback metadata"}[fallback], func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			app, ide := filepath.Join(home, "app"), filepath.Join(home, "ide")
			id, good := "conflicted-session", "unrelated-session"
			root := app
			if fallback {
				root = ide
			}
			physical := filepath.Join(root, "conversations", id+".pb")
			goodPath := filepath.Join(app, "conversations", good+".pb")
			writeSessionFixture(t, physical, "physical")
			writeSessionFixture(t, goodPath, "unrelated")
			meta := filepath.Join(app, "brain", id, "custom-meta.json")
			writeSessionFixture(t, meta, `{"hostClient":"vscode"}`)
			statePath, err := host.ResolveStateDbPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			workspace := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "test", "state.vscdb")
			sessionStateFixture(t, workspace, map[string]any{"lastConversationId": id})
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceIDE, ide}}}
			if count, err := svc.DeleteSessions([]string{good, id}); count != 0 || err == nil || !strings.Contains(err.Error(), "歧义") {
				t.Fatalf("conflicting host evidence accepted: %d, %v", count, err)
			}
			for _, path := range []string{physical, goodPath, meta} {
				if _, err := os.Stat(path); err != nil {
					t.Fatalf("batch modified %s: %v", path, err)
				}
			}
			for _, root := range []string{app, ide} {
				if _, err := os.Stat(filepath.Join(root, ".trash", "deleted_sessions.txt")); !os.IsNotExist(err) {
					t.Fatalf("batch created a tombstone: %v", err)
				}
			}
		})
	}
}

func TestDeleteRejectsIncompleteCandidateScan(t *testing.T) {
	for _, broken := range []string{"index", "physical path", "stat failure", "permission", "broken root"} {
		t.Run(broken, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			app, ide, id := filepath.Join(home, "app"), filepath.Join(home, "ide"), "candidate-session"
			physical := filepath.Join(ide, "conversations", id+".pb")
			writeSessionFixture(t, physical, "keep")
			switch broken {
			case "index":
				writeSessionFixture(t, filepath.Join(app, "agyhub_summaries_proto.pb"), "broken protobuf")
			case "physical path":
				path := filepath.Join(app, "conversations", id+".pb")
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Base(path), path); err != nil {
					t.Skipf("cannot create symlink: %v", err)
				}
			case "stat failure":
				writeSessionFixture(t, filepath.Join(app, "conversations"), "not a directory")
			case "permission":
				dir := filepath.Join(app, "conversations")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(dir, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
				if _, err := os.Lstat(filepath.Join(dir, id+".pb")); !os.IsPermission(err) {
					t.Skipf("permissions do not deny access: %v", err)
				}
			case "broken root":
				if err := os.Symlink(filepath.Join(home, "missing"), app); err != nil {
					t.Skipf("cannot create symlink: %v", err)
				}
			}
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceIDE, ide}}}
			count, err := svc.DeleteSessions([]string{id})
			wantError := map[string]string{"index": "候选检查不完整", "physical path": "符号链接", "stat failure": "检查会话物理文件", "permission": "检查会话物理文件", "broken root": "检查会话物理根"}[broken]
			if count != 0 || err == nil || !strings.Contains(err.Error(), wantError) {
				t.Fatalf("incomplete scan accepted or misreported: %d, %v", count, err)
			}
			if raw, err := os.ReadFile(physical); err != nil || string(raw) != "keep" {
				t.Fatalf("incomplete scan deleted the other root: %q, %v", raw, err)
			}
		})
	}
}

func TestDeleteRejectsUnconfirmedHostBeforeBatch(t *testing.T) {
	for _, scenario := range []string{"missing ID", "no summary", "unknown hostClient", "incomplete scan"} {
		t.Run(scenario, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			root, good, bad := filepath.Join(home, "app"), "confirmed-session", "unconfirmed-session"
			goodPath := filepath.Join(root, "conversations", good+".pb")
			badPath := filepath.Join(root, "conversations", bad+".pb")
			writeSessionFixture(t, goodPath, "good")
			if scenario != "missing ID" {
				writeSessionFixture(t, badPath, "physical")
			}
			codec := &host.ProtobufCodec{}
			entry := func(id string, field int) []byte {
				summary := codec.EncodeStringField(1, "title")
				return codec.EncodeLengthDelimited(field, append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...))
			}
			index := entry(good, 1)
			if scenario == "unknown hostClient" {
				index = append(index, entry(bad, 1)...)
			}
			indexPath := filepath.Join(root, "agyhub_summaries_proto.pb")
			writeSessionFixture(t, indexPath, string(index))
			db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT);
				INSERT INTO conversation_summaries (conversation_id) VALUES (?), (?)`, good, bad); err != nil {
				t.Fatal(err)
			}
			meta := filepath.Join(root, "brain", bad, "custom-meta.json")
			roots := []sessionRoot{{model.SessionSourceStandaloneApp, root}}
			switch scenario {
			case "unknown hostClient":
				writeSessionFixture(t, meta, `{"hostClient":"unknown-editor"}`)
			case "incomplete scan":
				path, err := host.ResolveStateDbPath(model.HostTypeIDE)
				if err != nil {
					t.Fatal(err)
				}
				writeSessionFixture(t, path, "not sqlite")
			}
			marker := filepath.Join(root, ".trash", "deleted_sessions.txt")
			writeSessionFixture(t, marker, "previous-session\n")
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: roots, hostManager: host.NewHostManager()}
			if scenario != "missing ID" {
				_, _, target, err := svc.safeSessionMutationTarget(bad)
				if err != nil || target != "" {
					t.Fatalf("unconfirmed rename target = %q, %v", target, err)
				}
			}
			count, err := svc.DeleteSessions([]string{good, bad})
			wantError := "删除通知目标未确认"
			if scenario == "missing ID" {
				wantError = "无可确定的列表目标"
			} else if scenario == "incomplete scan" {
				wantError = "宿主引用检查不完整"
			}
			if count != 0 || err == nil || !strings.Contains(err.Error(), wantError) || strings.Contains(err.Error(), "本地已删除") {
				t.Fatalf("unsafe batch = %d, %v", count, err)
			}
			if raw, err := os.ReadFile(goodPath); err != nil || string(raw) != "good" {
				t.Fatalf("confirmed session changed: %q, %v", raw, err)
			}
			if raw, err := os.ReadFile(indexPath); err != nil || string(raw) != string(index) {
				t.Fatalf("index changed: %q, %v", raw, err)
			}
			if raw, err := os.ReadFile(marker); err != nil || string(raw) != "previous-session\n" {
				t.Fatalf("tombstone changed: %q, %v", raw, err)
			}
			if scenario == "unknown hostClient" {
				if raw, err := os.ReadFile(meta); err != nil || string(raw) != `{"hostClient":"unknown-editor"}` {
					t.Fatalf("unconfirmed metadata changed: %q, %v", raw, err)
				}
			}
			var rows int
			if err := db.QueryRow(`SELECT COUNT(*) FROM conversation_summaries`).Scan(&rows); err != nil || rows != 2 {
				t.Fatalf("summary database changed: %d, %v", rows, err)
			}
			if scenario != "missing ID" {
				if raw, err := os.ReadFile(badPath); err != nil || string(raw) != "physical" {
					t.Fatalf("unconfirmed session changed: %q, %v", raw, err)
				}
			}
			if scenario == "unknown hostClient" {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				svc.lifecycleCtx = ctx
				if err := svc.RenameSession(bad, "local title"); err != nil {
					t.Fatalf("unconfirmed local rename: %v", err)
				}
				if raw, err := os.ReadFile(meta); err != nil || !strings.Contains(string(raw), `"customTitle": "local title"`) || !strings.Contains(string(raw), `"hostClient": "unknown-editor"`) {
					t.Fatalf("unconfirmed rename metadata = %q, %v", raw, err)
				}
				if _, _, target, err := svc.safeSessionMutationTarget(bad); err != nil || target != "" {
					t.Fatalf("rename guessed an unknown host = %q, %v", target, err)
				}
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
	statePath, err := host.ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage", "test", "state.vscdb")
	sessionStateFixture(t, workspace, map[string]any{"lastConversationId": vscode})
	codec := &host.ProtobufCodec{}
	entry := func(sessionID string) []byte {
		summary := codec.EncodeStringField(1, "old title")
		return codec.EncodeLengthDelimited(1, append(codec.EncodeStringField(1, sessionID), codec.EncodeLengthDelimited(2, summary)...))
	}
	indexPath := filepath.Join(root, "agyhub_summaries_proto.pb")
	writeSessionFixture(t, indexPath, string(append(entry(id), entry(vscode)...)))
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, root}}}
	_, _, target, err := svc.safeSessionMutationTarget(id)
	if err != nil || target != model.HostTypeApp {
		t.Fatalf("App summary target = %q, %v", target, err)
	}
	_, _, target, err = svc.safeSessionMutationTarget(vscode)
	if err != nil || target != model.HostTypeExtension {
		t.Fatalf("structured VS Code target = %q, %v", target, err)
	}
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
	// A cancelled context verifies the real manager path without inspecting host processes.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc.lifecycleCtx = ctx
	svc.hostManager = host.NewHostManager()
	count, err := svc.DeleteSessions([]string{id})
	if count != 1 || err == nil || !strings.Contains(err.Error(), "context canceled") || strings.Contains(err.Error(), "删除通知目标未确认") {
		t.Fatalf("App delete target = %d, %v", count, err)
	}
	if raw, err := os.ReadFile(indexPath); err != nil || strings.Contains(string(raw), id) || !strings.Contains(string(raw), vscode) {
		t.Fatalf("App scoped deletion = %q, %v", raw, err)
	}
}

func TestDeleteDoesNotPurgeOtherHostIndex(t *testing.T) {
	for _, content := range []string{
		`{"conversationId":"unique-session","display":"other"}` + "\n",
		`{"sessionId":"unique-session","display":"other"}` + "\n",
		`{"conversationId":"","sessionId":"unique-session","display":"other"}` + "\n",
	} {
		t.Run(content, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			app, cli, id := filepath.Join(home, "app"), filepath.Join(home, "cli"), "unique-session"
			path := filepath.Join(app, "conversations", id+".pb")
			goodPath := filepath.Join(app, "conversations", "unrelated-session.pb")
			writeSessionFixture(t, path, "physical")
			writeSessionFixture(t, goodPath, "unrelated")
			codec := &host.ProtobufCodec{}
			summary := codec.EncodeStringField(1, "title")
			entry := append(codec.EncodeStringField(1, id), codec.EncodeLengthDelimited(2, summary)...)
			appIndex := filepath.Join(app, "agyhub_summaries_proto.pb")
			writeSessionFixture(t, appIndex, string(codec.EncodeLengthDelimited(1, entry)))
			history := filepath.Join(cli, "history.jsonl")
			writeSessionFixture(t, history, content)
			svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceCLI, cli}}}
			if count, err := svc.DeleteSessions([]string{"unrelated-session", id}); count != 0 || err == nil || !strings.Contains(err.Error(), "不兼容") {
				t.Fatalf("incompatible CLI reference accepted: %d, %v", count, err)
			}
			if raw, err := os.ReadFile(goodPath); err != nil || string(raw) != "unrelated" {
				t.Fatalf("incompatible evidence allowed a partial batch: %q, %v", raw, err)
			}
			if raw, err := os.ReadFile(path); err != nil || string(raw) != "physical" {
				t.Fatalf("incompatible evidence allowed local deletion: %q, %v", raw, err)
			}
			if raw, err := os.ReadFile(history); err != nil || string(raw) != content {
				t.Fatalf("other host index changed: %q, %v", raw, err)
			}
			if raw, err := os.ReadFile(appIndex); err != nil || string(raw) != string(codec.EncodeLengthDelimited(1, entry)) {
				t.Fatalf("App index changed despite incompatible reference: %q, %v", raw, err)
			}
			if _, err := os.Stat(filepath.Join(cli, ".trash", "deleted_sessions.txt")); !os.IsNotExist(err) {
				t.Fatalf("other host tombstone created: %v", err)
			}
		})
	}
	t.Run("conversationId takes precedence", func(t *testing.T) {
		home := t.TempDir()
		for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
			t.Setenv(key, home)
		}
		app, cli, id := filepath.Join(home, "app"), filepath.Join(home, "cli"), "unique-session"
		path := filepath.Join(app, "conversations", id+".pb")
		writeSessionFixture(t, path, "physical")
		history := filepath.Join(cli, "history.jsonl")
		content := `{"conversationId":"another-session","sessionId":"unique-session","display":"other"}` + "\n"
		writeSessionFixture(t, history, content)
		svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, app}, {model.SessionSourceCLI, cli}}}
		if err := svc.DeleteSession(id); err != nil {
			t.Fatalf("unrelated fallback blocked deletion: %v", err)
		}
		if raw, err := os.ReadFile(history); err != nil || string(raw) != content {
			t.Fatalf("unrelated history changed: %q, %v", raw, err)
		}
	})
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
	codec := &host.ProtobufCodec{}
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
	svc := &StudioService{
		paths:                store.NewAppDataPaths(home),
		sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, appRoot}},
	}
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
	codec := &host.ProtobufCodec{}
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
	ideStatePath, err := host.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	sessionStateFixture(t, filepath.Join(filepath.Dir(filepath.Dir(ideStatePath)), "workspaceStorage", "ws-ide", "state.vscdb"), map[string]any{"lastConversationId": id})

	vscodeStatePath, err := host.ResolveStateDbPath(model.HostTypeVSCode)
	if err != nil {
		t.Fatal(err)
	}
	sessionStateFixture(t, filepath.Join(filepath.Dir(filepath.Dir(vscodeStatePath)), "workspaceStorage", "ws-vscode", "state.vscdb"), map[string]any{"lastConversationId": id})

	svc := &StudioService{
		paths:                store.NewAppDataPaths(home),
		sessionRootsOverride: []sessionRoot{{model.SessionSourceStandaloneApp, appRoot}, {model.SessionSourceIDE, ideRoot}},
		hostManager:          host.NewHostManager(),
	}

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
	activeURI := workspaceFileURI(activeTarget)
	otherURI := workspaceFileURI(filepath.Join(home, "other-workspace"))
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
