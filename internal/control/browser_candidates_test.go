package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/zalando/go-keyring"
)

func candidateResults(t *testing.T, env Envelope) []service.ControlCandidateResult {
	t.Helper()
	var rows []service.ControlCandidateResult
	if !env.OK || json.Unmarshal(env.Data, &rows) != nil {
		t.Fatalf("expected candidates, got %s", env.ErrorCode)
	}
	return rows
}

func TestBrowserCandidatesCLIAndMCP(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	h := fixtureControls(t)
	before := h.svc.GetConfig()
	book := service.DesktopPasswordBook(h.svc)
	list := func() Envelope {
		return h.mcpResult(t, "studio_browser_proxy_candidates_list", `{"accounts":["a","b"]}`)
	}
	rows := candidateResults(t, list())
	if len(rows) != 2 || rows[0].Candidates == nil || len(rows[1].Candidates) != 0 {
		t.Fatal("unexpected empty list")
	}
	if exists, err := book.Exists(); err != nil || exists {
		t.Fatal("list created a password book")
	}

	args := []string{"browser", "proxy-candidates", "add", "--account", "a", "--account", "A@example.invalid", "--account", "b", "--proxy", "7900", "--proxy", "http://127.0.0.1:7900", "--proxy", "socks5://[::1]:7898"}
	rows = candidateResults(t, h.cliResult(t, args...))
	if len(rows) != 2 || rows[0].AccountID != "a" || rows[1].AccountID != "b" {
		t.Fatal("targets not deduplicated")
	}
	for _, r := range rows {
		if !r.Changed || len(r.Candidates) != 2 || r.Candidates[0].Port != 7900 || r.Candidates[1].Host != "::1" || r.Candidates[1].Protocol != "socks5" {
			t.Fatal("invalid batch")
		}
	}
	file := func() []byte {
		t.Helper()
		b, err := os.ReadFile(h.paths.PasswordBookFile())
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	raw := file()
	if candidateResults(t, h.cliResult(t, args...))[0].Changed || !bytes.Equal(raw, file()) {
		t.Fatal("repeated add rewrote book")
	}
	candidateResults(t, h.mcpResult(t, "studio_browser_proxy_candidates_manage", `{"action":"update","accounts":["a"],"from":"7900","proxies":["7897"],"confirm":true}`))
	raw = file()
	for _, env := range []Envelope{
		h.cliResult(t, "browser", "proxy-candidates", "delete", "--account", "a", "--proxy", "7897"),
		h.mcpResult(t, "studio_browser_proxy_candidates_manage", `{"action":"update","accounts":["b"],"from":"7900","proxies":["7897"]}`),
	} {
		if env.ErrorCode != "CONFIRMATION_REQUIRED" {
			t.Fatal("destructive action accepted without confirmation")
		}
	}
	for _, env := range []Envelope{
		h.mcpResult(t, "studio_browser_proxy_candidates_manage", `{"action":"delete","accounts":["a","b"],"proxies":["7897"],"confirm":true}`),
		h.cliResult(t, "browser", "proxy-candidates", "update", "--account", "b", "--from", "7900", "--proxy", "socks5://[::1]:7898", "--confirm"),
	} {
		if env.ErrorCode != "CANDIDATE_CONFLICT" {
			t.Fatal("missing old address or duplicate replacement accepted")
		}
	}
	if !bytes.Equal(raw, file()) {
		t.Fatal("failed batch modified book")
	}
	rows = candidateResults(t, list())
	if rows[0].Candidates[0].Port != 7897 || rows[0].Candidates[1].Port != 7898 || rows[1].Candidates[0].Port != 7900 {
		t.Fatal("order or other account changed")
	}
	candidateResults(t, h.cliResult(t, "browser", "proxy-candidates", "update", "--account", "b", "--from", "7900", "--proxy", "7897", "--confirm"))
	candidateResults(t, h.cliResult(t, "browser", "proxy-candidates", "delete", "--account", "a", "--proxy", "7897", "--confirm"))
	rows = candidateResults(t, h.mcpResult(t, "studio_browser_proxy_candidates_manage", `{"action":"delete","accounts":["a","b"],"proxies":["socks5://[::1]:7898"],"confirm":true}`))
	if len(rows[0].Candidates) != 0 || len(rows[1].Candidates) != 1 || !reflect.DeepEqual(before, h.svc.GetConfig()) {
		t.Fatal("unexpected account, profile or global side effect")
	}
	if err := book.OpenLocal(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	defer book.Lock()
	entries, err := book.List()
	if err != nil || len(entries) != 1 || entries[0].AccountID != "b" {
		t.Fatal("unexpected vault entries")
	}
}

func TestBrowserCandidatesProtectedBook(t *testing.T) {
	h := fixtureControls(t)
	book := service.DesktopPasswordBook(h.svc)
	const master = "private-book-test-value"
	if err := book.Unlock(t.Context(), master, true); err != nil {
		t.Fatal(err)
	}
	e, err := book.Save(service.PasswordEntry{Email: "a@example.invalid", Note: "private-note"}, "fixture-password", "", false)
	if err != nil {
		t.Fatal(err)
	}
	remote := model.BrowserCustomProxy{Host: "private-host.example", Protocol: "http", Port: 3111}
	if err = book.SetProxyCandidates(e.ID, []model.BrowserCustomProxy{remote}); err != nil {
		t.Fatal(err)
	}
	book.Lock()
	t.Setenv("STUDIO_SYNC_BOOK_TEST", master)
	add := func() Envelope {
		return h.mcpResult(t, "studio_browser_proxy_candidates_manage", `{"action":"add","accounts":["a"],"proxies":["7900"],"book_password_env":"STUDIO_SYNC_BOOK_TEST"}`)
	}
	if env := h.cliResult(t, "browser", "proxy-candidates", "list", "--account", "a"); env.ErrorCode != "PASSWORD_BOOK_LOCKED" {
		t.Fatal("protected book opened without user secret")
	}
	rows := candidateResults(t, add())
	if len(rows) != 1 || rows[0].OtherCount != 1 || len(rows[0].Candidates) != 1 {
		t.Fatal("non-local entry not isolated")
	}
	got := h.cliResult(t, "browser", "proxy-candidates", "list", "--account", "a", "--book-password-env", "STUDIO_SYNC_BOOK_TEST")
	if !reflect.DeepEqual(candidateResults(t, got), candidateResults(t, add())) {
		t.Fatal("MCP and CLI disagree")
	}
	rejected := h.mcpResult(t, "studio_browser_proxy_candidates_list", `{"accounts":["a"],"password_book_master":"private-book-test-value"}`)
	if rejected.OK || rejected.ErrorCode != "INVALID_ARGUMENTS" {
		t.Fatal("accepted a plaintext password")
	}
	for _, env := range []Envelope{got, add(), rejected} {
		raw, _ := json.Marshal(env)
		for _, s := range []string{master, e.Email, e.Note, remote.Host, "fixture-password", "fixture-refresh"} {
			if bytes.Contains(raw, []byte(s)) {
				t.Fatal("private field escaped into response")
			}
		}
	}
	candidateResults(t, h.cliResult(t, "browser", "proxy-candidates", "delete", "--account", "a", "--proxy", "7900", "--confirm", "--book-password-env", "STUDIO_SYNC_BOOK_TEST"))
	if err = book.Unlock(t.Context(), master, false); err != nil {
		t.Fatal(err)
	}
	defer book.Lock()
	remaining, err := book.ProxyCandidates(e.ID)
	if err != nil || !slices.Equal(remaining, []model.BrowserCustomProxy{remote}) {
		t.Fatal("other candidates changed")
	}
	if password, err := book.Password(e.ID); err != nil || password != "fixture-password" {
		t.Fatal("other vault fields lost")
	}
}

func TestBrowserCandidatesValidation(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	h := fixtureControls(t)
	for _, addr := range []string{"", "0", "65536", "8321", "http://u:private-value@localhost:80", "http://127.0.0.1:80/?private-value", "http://remote.example:80", "https://localhost:80", "socks4://localhost:80"} {
		env := h.cliResult(t, "browser", "proxy-candidates", "add", "--account", "a", "--proxy", addr)
		if env.OK || strings.Contains(env.Error, "private-value") {
			t.Fatal("unsafe endpoint accepted or disclosed")
		}
	}
	if h.mcpResult(t, "studio_browser_proxy_candidates_list", `{"accounts":["a"],"action":"add","proxies":["7891"]}`).OK {
		t.Fatal("list accepted write parameters")
	}
	for _, args := range []string{
		`{"action":"add","accounts":["a","missing"],"proxies":["7891"]}`,
		`{"action":"add","accounts":[],"proxies":["7891"]}`,
		`{"action":"add","accounts":["a"],"proxies":["7891"],"password":"secret"}`,
		`{"action":"add","accounts":["a"],"proxies":["7891"],"book_password_env":"HOME"}`,
	} {
		if h.mcpResult(t, "studio_browser_proxy_candidates_manage", args).OK {
			t.Fatal("unsafe request accepted")
		}
	}
	if ok, err := service.DesktopPasswordBook(h.svc).Exists(); ok || err != nil {
		t.Fatal("rejected request touched the book")
	}
	args := []string{"browser", "proxy-candidates", "add", "--account", "b"}
	for i := 0; i < 64; i++ {
		args = append(args, "--proxy", fmt.Sprint(9000+i))
	}
	candidateResults(t, h.cliResult(t, args...))
	if h.mcpResult(t, "studio_browser_proxy_candidates_manage", `{"action":"add","accounts":["a","b"],"proxies":["7891"]}`).OK {
		t.Fatal("capacity limit bypassed")
	}
	rows := candidateResults(t, h.mcpResult(t, "studio_browser_proxy_candidates_list", `{"accounts":["a","b"]}`))
	if len(rows[0].Candidates) != 0 || len(rows[1].Candidates) != 64 {
		t.Fatal("partial write at capacity")
	}
}
