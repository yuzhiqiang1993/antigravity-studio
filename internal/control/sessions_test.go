package control

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestControlSessionCLIAndMCP(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	h := newTestControlHarness(t)
	root := h.paths.SharedRuntimeDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const id = "session-current"
	write(filepath.Join(root, "conversations", id+".pb"), "physical")
	write(filepath.Join(root, "brain", id, "custom-meta.json"), `{"customTitle":"查 A&B","workspacePath":"/private/project","hostDetail":"not-public"}`)
	write(filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"private-body"}`+"\n")
	old := filepath.Join(root, "conversations", "session-older.pb")
	write(old, "physical")
	if err := os.Chtimes(old, time.Now(), time.Now().Add(-72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(root, "brain", "session-older", "custom-meta.json"), `{"customTitle":"/Users/private/document","isPinned":true}`)
	read := func(env Envelope) sessionsResponse {
		t.Helper()
		var result sessionsResponse
		if !env.OK || json.Unmarshal(env.Data, &result) != nil || result.Items == nil {
			t.Fatalf("会话读取失败 %+v", env)
		}
		for _, private := range []string{"private", "not-public", "workspace_path", "brain_path", "context_breakdown"} {
			if strings.Contains(string(env.Data), private) {
				t.Fatal("泄露会话私有数据")
			}
		}
		return result
	}
	all := read(h.cliResult(t, "session", "list"))
	if len(all.Items) != 2 || all.Items[0].ID != id || all.Items[1].Title != "[已隐藏]" || !all.Items[1].Pinned {
		t.Fatalf("上次聊天应按最近更新时间判断 %+v", all)
	}
	filtered := read(h.cliResult(t, "session", "list", "--query", "A&B", "--host", "app", "--days", "1"))
	if len(filtered.Items) != 1 || filtered.Items[0].Title != "查 A&B" || len(filtered.Items[0].SourceInferredHosts) != 1 || filtered.Items[0].SourceInferredHosts[0] != "app" {
		t.Fatalf("来源或关键词筛选错误 %+v", filtered)
	}
	if got := read(h.mcpResult(t, "studio_sessions_list", `{"days":1}`)); len(got.Items) != 1 || got.Items[0].ID != id {
		t.Fatal("日期筛选错误")
	}
	if got := read(h.mcpResult(t, "studio_sessions_list", `{"host":"vscode"}`)); len(got.Items) != 0 {
		t.Fatal("客户端筛选错误")
	}
	for _, args := range [][]string{{"list", "--host", "other"}, {"list", "--days", "-1"}, {"set", "session-cur", "--pin"}, {"set", id, "--pin", "--unpin"}, {"set", id, "--pin", "--title", "abc"}, {"set", id, "--title", " "}} {
		if h.cliResult(t, append([]string{"session"}, args...)...).OK {
			t.Fatalf("应拒绝 %v", args)
		}
	}
	for _, payload := range []string{`{"id":"session-current","pinned":null}`, `{"id":"session-current","pinned":true,"title":"abc"}`, `{"id":"session-current","title":"a\nb"}`} {
		if h.mcpResult(t, "studio_session_set", payload).OK {
			t.Fatal("无效修改被接受")
		}
	}
	for _, changed := range []bool{true, false} {
		got := read(h.cliResult(t, "session", "set", id, "--pin"))
		if got.Changed == nil || *got.Changed != changed || len(got.Items) != 1 || !got.Items[0].Pinned {
			t.Fatalf("置顶应幂等 %+v", got)
		}
	}
	if got := read(h.mcpResult(t, "studio_session_set", `{"id":"session-current","pinned":false}`)); got.Items[0].Pinned {
		t.Fatal("未取消置顶")
	}
	write(filepath.Join(root, "conversations", "session-fallback.pb"), "physical")
	write(filepath.Join(root, "brain", "session-fallback", ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"private-body"}`+"\n")
	if got := read(h.cliResult(t, "session", "list", "--query", "session-fallback")); len(got.Items) != 1 || got.Items[0].Title != "[已隐藏]" {
		t.Fatal("首条消息不应作为会话标题返回")
	}
	if got := read(h.cliResult(t, "session", "list", "--query", "private-body")); len(got.Items) != 0 {
		t.Fatal("首条消息不应参与关键词匹配")
	}
	write(filepath.Join(root, "conversation_summaries.db"), "not sqlite")
	partial := h.cliResult(t, "session", "list", "--query", "missing")
	if got := read(partial); !got.SourceDetectionIncomplete || len(partial.Warnings) == 0 || len(got.Items) != 0 {
		t.Fatal("空结果丢失来源不完整标志")
	}
	if h.cliResult(t, "session", "set", id, "--pin").OK {
		t.Fatal("来源不完整时不应写入")
	}
}

type fakeSessionEditor struct {
	catalog       model.SessionCatalogResult
	reads, writes int
	fail, stale   bool
}

func (f *fakeSessionEditor) GetSessionsWithStatus(model.SessionFilter) (model.SessionCatalogResult, error) {
	f.reads++
	return f.catalog, nil
}

func (f *fakeSessionEditor) TogglePinSession(string) error { panic("意外翻转置顶") }
func (f *fakeSessionEditor) RenameSession(id, title string) error {
	f.writes++
	if !f.stale && id == f.catalog.Items[0].ID {
		f.catalog.Items[0].Title = title
	}
	if f.fail {
		return errors.New("/private/secret 部分失败")
	}
	return nil
}

func TestControlSessionRenameReadback(t *testing.T) {
	const id = "sample-session"
	title := "新标题"
	for _, mode := range []string{"ok", "stale", "partial", "multiple", "ambiguous"} {
		item := model.SessionItem{ID: id, Title: "旧标题", SourceType: model.SessionSourceIDE, SourceHosts: []string{model.SessionSourceIDE}}
		f := &fakeSessionEditor{stale: mode == "stale", fail: mode == "partial"}
		if mode == "multiple" {
			item.SourceHosts = append(item.SourceHosts, model.SessionSourceCLI)
		}
		f.catalog.Items = []model.SessionItem{item}
		if mode == "ambiguous" {
			f.catalog.Items = append(f.catalog.Items, item)
		}
		w := httptest.NewRecorder()
		updateSession(w, f, wire.SessionSetRequest{ID: id, Title: &title})
		var env Envelope
		if json.Unmarshal(w.Body.Bytes(), &env) != nil || env.OK != (mode == "ok") || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("改名结果异常 %s %s", mode, w.Body)
		}
		if mode == "multiple" || mode == "ambiguous" {
			if f.writes != 0 {
				t.Fatal("目标不唯一时不应写入")
			}
		} else if f.reads != 2 || f.writes != 1 {
			t.Fatal("修改前后应各读取一次")
		}
	}
}
