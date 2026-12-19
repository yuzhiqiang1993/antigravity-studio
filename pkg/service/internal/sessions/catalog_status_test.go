package sessions

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestSessionSourceFilterUsesAllHostReferences(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root, id := filepath.Join(home, "app"), "filter-session"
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
	svc := testService(Service{Paths: store.NewAppDataPaths(home), RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}})

	result, err := svc.GetSessionsWithStatus(model.SessionFilter{})
	if err != nil || result.Items == nil || len(result.Items) != 0 || result.SourceDetectionIncomplete {
		t.Fatalf("empty catalog = %+v, %v", result, err)
	}
	legacy, err := svc.GetSessions(model.SessionFilter{})
	if err != nil || legacy != nil {
		t.Fatalf("legacy empty catalog = %+v, %v", legacy, err)
	}

	statePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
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

func TestSessionCatalogFiltersWorkflowAndSwarmSubagentsWithoutDroppingMainSessions(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(home, "app")
	mainID := "main-coord-session"
	workflowChildID := "workflow-child-session"
	swarmWorkerID := "swarm-worker-session"

	// 1. 主会话（同时也是 swarm coordinator，且在后续轮次引用过 workflow 提示词，绝不能被误判过滤）
	writeSessionFixture(t, filepath.Join(root, "conversations", mainID+".pb"), "physical")
	writeSessionFixture(
		t,
		filepath.Join(root, "brain", mainID, ".system_generated", "logs", "transcript.jsonl"),
		"{\"step_index\":0,\"type\":\"USER_INPUT\",\"content\":\"<USER_REQUEST>\\n排查会话重复问题\\n</USER_REQUEST>\"}\n"+
			"{\"step_index\":1,\"type\":\"GENERIC\",\"content\":\"read line: When you are done, call the finish tool with your result.\\n</USER_REQUEST>\"}\n",
	)
	writeSessionFixture(
		t,
		filepath.Join(root, "brain", mainID, ".system_generated", "swarm", "members.json"),
		`{"members":{"coordinator":{"conversation_id":"`+mainID+`","role":"coordinator"},"auditor":{"conversation_id":"`+swarmWorkerID+`","role":"worker"}}}`,
	)

	// 2. run_workflow 派生的子代理会话（首行 step 0 末尾带官方 finish 指令）
	writeSessionFixture(t, filepath.Join(root, "conversations", workflowChildID+".pb"), "physical")
	writeSessionFixture(
		t,
		filepath.Join(root, "brain", workflowChildID, ".system_generated", "logs", "transcript.jsonl"),
		"{\"step_index\":0,\"type\":\"USER_INPUT\",\"content\":\"<USER_REQUEST>\\n只读审查仓库子范围\\n\\nWhen you are done, call the finish tool with your result.\\n</USER_REQUEST>\"}\n",
	)

	// 3. swarm worker 子会话（尚未落入摘要索引，仅存在于父会话 swarm/members.json）
	writeSessionFixture(t, filepath.Join(root, "conversations", swarmWorkerID+".pb"), "physical")

	svc := testService(Service{
		Paths:         store.NewAppDataPaths(home),
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}},
	})
	items, err := svc.GetSessions(model.SessionFilter{})
	if err != nil {
		t.Fatalf("GetSessions failed: %v", err)
	}
	if len(items) != 1 || items[0].ID != mainID {
		t.Fatalf("expected only main session %q, got %+v", mainID, items)
	}
}
