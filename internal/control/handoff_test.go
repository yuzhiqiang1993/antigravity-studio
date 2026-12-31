package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	handoffSource = "11111111-1111-1111-1111-111111111111"
	handoffCopy   = "22222222-2222-2222-2222-222222222222"
)

type fakeHandoff struct {
	fakeSessionEditor
	options []model.SessionHandoffProjectOption
	calls   []model.SessionHandoffRequest
	result  *model.SessionHandoffResult
}

func (f *fakeHandoff) ListSessionHandoffProjects() []model.SessionHandoffProjectOption {
	return f.options
}

func (f *fakeHandoff) HandoffSession(req model.SessionHandoffRequest) (*model.SessionHandoffResult, error) {
	f.calls = append(f.calls, req)
	if f.result == nil {
		return nil, errors.New("/private/secret")
	}
	out := *f.result
	if out.ProjectID == "" {
		out.ProjectID = req.TargetProjectID
	}
	if out.NewSessionID == "" {
		out.NewSessionID = f.catalog.Items[len(f.calls)].ID
	}
	return &out, nil
}

func handoffItem(id, source string) model.SessionItem {
	return model.SessionItem{ID: id, SourceType: source, SourceHosts: []string{source}, Title: "private-title", WorkspacePath: "/private/folder"}
}

func TestHandoffCLIAndMCP(t *testing.T) {
	f := &fakeHandoff{
		options: []model.SessionHandoffProjectOption{
			{ProjectID: "one", ProjectName: "应用", Folders: []string{"/private/folder"}},
			{ProjectID: "two", ProjectName: "/private/folder"},
			{ProjectID: "three", ProjectName: "Bearer private-token"},
			{ProjectID: "sk-private-token"}, {ProjectID: "duplicate"}, {ProjectID: "duplicate"},
		},
		result: &model.SessionHandoffResult{Target: model.SessionHandoffTargetSharedApp, ProjectID: "one", NewSessionID: handoffCopy,
			NeedsHostReload: true, Title: "private-title", ProjectName: "private-name", CLICommand: "private-command"},
	}
	f.catalog.Items = []model.SessionItem{handoffItem(handoffSource, model.SessionSourceCLI)}
	srv := &Server{}
	root := t.TempDir()
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", root)
	state := filepath.Join(root, "control.json")
	if err := WriteStateFile(state, wire.StateFile{Port: 1, Token: "fixture"}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+wire.PathPing, func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(wire.PingResponse{Protocol: wire.Version})})
	})
	mux.HandleFunc("GET "+wire.PathSessionProjects, func(w http.ResponseWriter, r *http.Request) { sessionProjects(w, r, f) })
	mux.HandleFunc("POST "+wire.PathSessionHandoff, func(w http.ResponseWriter, r *http.Request) { srv.handoffSession(w, r, f) })
	opts := []ClientOption{WithStatePath(state), WithAutoStart(false), func(c *Client) { c.httpClient.Transport = modelsListTransport{mux} }}
	cli := func(args ...string) handoffResponse {
		t.Helper()
		var buf bytes.Buffer
		var env Envelope
		var out handoffResponse
		code := RunCLI(append([]string{"session", "--json"}, args...), &buf, &buf, nil, opts...)
		if code != 0 || json.Unmarshal(buf.Bytes(), &env) != nil || !env.OK || json.Unmarshal(env.Data, &out) != nil || strings.Contains(buf.String(), "private") {
			t.Fatalf("接力失败或泄露敏感信息 %s", &buf)
		}
		return out
	}
	if projects := cli("projects").Projects; len(projects) != 3 || projects[0].Name != "应用" || projects[1].Name != "[已隐藏]" {
		t.Fatalf("项目未正确脱敏 %v", projects)
	}
	if got := cli("handoff", handoffSource, "--to", "app"); !got.Preview || len(got.Projects) != 3 || got.Project != nil {
		t.Fatalf("预览应列出可选项目，不能自动选择 %+v", got)
	}
	if got := cli("handoff", handoffSource, "--to", "app", "--project", "one"); !got.Preview || got.Project == nil || got.Project.ID != "one" || len(f.calls) != 0 {
		t.Fatal("预览不应创建副本")
	}
	args := map[string]json.RawMessage{"id": json.RawMessage(`"` + handoffSource + `"`), "to": json.RawMessage(`"app"`), "confirm": json.RawMessage(`true`)}
	for _, project := range []string{"", "duplicate", "missing", "应用", "one"} {
		if project != "" {
			args["project"], _ = json.Marshal(project)
		}
		env, found := executeMCPTool(t.Context(), NewClient(opts...), "studio_session_handoff", args)
		if !found || env.OK || strings.Contains(string(env.Data), "private") {
			t.Fatalf("项目无效或副本尚不可见，不应成功 %+v", env)
		}
		if project != "one" && len(f.calls) != 0 {
			t.Fatal("项目未选、重复或失效时不得克隆")
		}
	}
	f.catalog.Items = append(f.catalog.Items, handoffItem(handoffCopy, model.SessionSourceStandaloneApp))
	for range 2 {
		got := cli("handoff", handoffSource, "--to", "app", "--project", "one", "--confirm")
		if !got.Reused || got.NewSessionID != handoffCopy || got.Verified == nil || !*got.Verified || got.NeedsHostReload == nil || !*got.NeedsHostReload {
			t.Fatalf("确认重试应复验先前副本 %+v", got)
		}
	}
	want := model.SessionHandoffRequest{SessionID: handoffSource, Target: model.SessionHandoffTargetSharedApp, TargetProjectID: "one"}
	if len(f.calls) != 1 || f.calls[0] != want {
		t.Fatalf("接力目标错误或重复执行 %+v", f.calls)
	}
}

func TestHandoffRejectsAmbiguousConfirmation(t *testing.T) {
	for _, field := range []string{`"project_id":"wrong"`, `"confirm":true`, `"to":"cli"`} {
		raw := `{"id":"` + handoffSource + `","to":"app","confirm":true,` + field + `}`
		w := httptest.NewRecorder()
		(&Server{}).handleSessionHandoff(w, httptest.NewRequest(http.MethodPost, wire.PathSessionHandoff, strings.NewReader(raw)))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("应拒绝重复或未知字段 %s", field)
		}
	}
}

func TestHandoffConcurrentProjects(t *testing.T) {
	s := &Server{}
	f := &fakeHandoff{options: []model.SessionHandoffProjectOption{{ProjectID: "one"}, {ProjectID: "two"}},
		result: &model.SessionHandoffResult{Target: model.SessionHandoffTargetSharedApp}}
	f.catalog.Items = []model.SessionItem{handoffItem(handoffSource, model.SessionSourceCLI), handoffItem(handoffCopy, model.SessionSourceStandaloneApp),
		handoffItem("33333333-3333-3333-3333-333333333333", model.SessionSourceStandaloneApp)}
	var wg sync.WaitGroup
	for _, project := range []string{"one", "two", "one", "two"} {
		wg.Go(func() {
			body, _ := json.Marshal(wire.HandoffRequest{ID: handoffSource, To: "app", Project: project, Confirm: true})
			w := httptest.NewRecorder()
			s.handoffSession(w, httptest.NewRequest(http.MethodPost, wire.PathSessionHandoff, bytes.NewReader(body)), f)
			if w.Code != http.StatusOK {
				t.Errorf("确认失败 %s", w.Body)
			}
		})
	}
	wg.Wait()
	if len(f.calls) != 2 || f.calls[0].TargetProjectID == f.calls[1].TargetProjectID {
		t.Fatalf("应为两个项目各创建一条副本 %+v", f.calls)
	}
}

func TestHandoffTargetAndReadback(t *testing.T) {
	for _, mode := range []string{"cli", "same-pool", "ambiguous", "incomplete", "invalid-id", "cli-project", "wrong-pool", "failed", "project-fallback"} {
		t.Run(mode, func(t *testing.T) {
			req := wire.HandoffRequest{ID: handoffSource, To: "cli", Confirm: true}
			f := &fakeHandoff{result: &model.SessionHandoffResult{Target: model.SessionHandoffTargetCLI, NewSessionID: handoffCopy}}
			f.catalog.Items = []model.SessionItem{handoffItem(handoffSource, model.SessionSourceIDE), handoffItem(handoffCopy, model.SessionSourceCLI)}
			writes := 0
			switch mode {
			case "cli":
				writes = 1
			case "same-pool":
				req.To = "app"
			case "ambiguous":
				f.catalog.Items = append(f.catalog.Items, f.catalog.Items[0])
			case "incomplete":
				f.catalog.SourceDetectionIncomplete = true
			case "invalid-id":
				req.ID = "11111111"
			case "cli-project":
				req.Project = "one"
			case "wrong-pool":
				writes = 1
				f.catalog.Items[1] = handoffItem(handoffCopy, model.SessionSourceVSCode)
			case "failed":
				writes, f.result = 1, nil
			case "project-fallback":
				writes, req.To, req.Project = 1, "app", "one"
				f.options = []model.SessionHandoffProjectOption{{ProjectID: "one"}}
				f.catalog.Items = []model.SessionItem{handoffItem(handoffSource, model.SessionSourceCLI), handoffItem(handoffCopy, model.SessionSourceStandaloneApp)}
				f.result.Target, f.result.ProjectID = model.SessionHandoffTargetSharedApp, "another"
			}
			s := &Server{}
			body, _ := json.Marshal(req)
			for range 2 {
				w := httptest.NewRecorder()
				s.handoffSession(w, httptest.NewRequest(http.MethodPost, wire.PathSessionHandoff, bytes.NewReader(body)), f)
				if (w.Code == 200) != (mode == "cli") || strings.Contains(w.Body.String(), "private") || len(f.calls) != writes {
					t.Fatalf("写入 %d 次，响应 %s", len(f.calls), w.Body)
				}
				if mode == "failed" {
					break
				}
			}
		})
	}
}
