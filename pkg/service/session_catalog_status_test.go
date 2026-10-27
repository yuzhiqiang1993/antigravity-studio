package service

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestSessionSourceFilterUsesAllHostReferences(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root, id := filepath.Join(home, "app"), "filter-session"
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
	for _, source := range []model.SessionSourceType{model.SessionSourceIDE, model.SessionSourceVSCode} {
		filter := model.SessionFilter{SourceType: &source}
		items, err := svc.GetSessions(filter)
		result, statusErr := svc.GetSessionsWithStatus(filter)
		if err != nil || statusErr != nil || len(items) != 1 || items[0].ID != id || !reflect.DeepEqual(items, result.Items) {
			t.Fatalf("source %s = %+v, %+v, %v, %v", source, items, result, err, statusErr)
		}
	}
}

func TestSessionCatalogStatusWithEmptyResults(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, "runtime")
	svc := &StudioService{paths: store.NewAppDataPaths(home), sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}}}

	result, err := svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || result.Items == nil || len(result.Items) != 0 || result.SourceDetectionIncomplete {
		t.Fatalf("empty catalog = %+v, %v", result, err)
	}
	legacy, err := svc.GetSessions(model.SessionFilter{})
	if err != nil || legacy != nil {
		t.Fatalf("legacy empty catalog = %+v, %v", legacy, err)
	}

	statePath, err := host.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	writeSessionFixture(t, statePath, "not sqlite")
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || result.Items == nil || len(result.Items) != 0 || !result.SourceDetectionIncomplete {
		t.Fatalf("empty catalog with broken index = %+v, %v", result, err)
	}
	encoded, err := json.Marshal(result)
	if err != nil || string(encoded) != `{"items":[],"source_detection_incomplete":true}` {
		t.Fatalf("result JSON = %s, %v", encoded, err)
	}
	legacy, err = svc.GetSessions(model.SessionFilter{})
	if err != nil || legacy != nil {
		t.Fatalf("legacy broken-index catalog = %+v, %v", legacy, err)
	}

	id := "catalog-status-session"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical")
	result, err = svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || len(result.Items) != 1 || result.Items[0].ID != id || !result.SourceDetectionIncomplete || !result.Items[0].SourceDetectionIncomplete {
		t.Fatalf("partial catalog = %+v, %v", result, err)
	}
	legacy, err = svc.GetSessions(model.SessionFilter{})
	if err != nil || !reflect.DeepEqual(result.Items, legacy) {
		t.Fatalf("legacy differs from status items: %+v, %+v, %v", result.Items, legacy, err)
	}

	filter := model.SessionFilter{Query: "does-not-match"}
	result, err = svc.GetSessionsWithStatus(filter)
	if err != nil || result.Items == nil || len(result.Items) != 0 || !result.SourceDetectionIncomplete {
		t.Fatalf("filtered catalog = %+v, %v", result, err)
	}
	legacy, err = svc.GetSessions(filter)
	if err != nil || legacy != nil {
		t.Fatalf("legacy filtered catalog = %+v, %v", legacy, err)
	}
	encoded, err = json.Marshal(result)
	if err != nil || !strings.Contains(string(encoded), `"items":[]`) {
		t.Fatalf("filtered result JSON = %s, %v", encoded, err)
	}
}
