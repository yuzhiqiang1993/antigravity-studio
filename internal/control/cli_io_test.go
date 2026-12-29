package control

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIReportsBrokenOutput(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	defer writer.Close()
	for _, args := range [][]string{{"version", "--json"}, {"version"}} {
		var stderr bytes.Buffer
		if code := RunCLI(args, writer, &stderr, strings.NewReader("")); code == 0 || stderr.Len() == 0 {
			t.Errorf("%v: broken pipe returned %d, stderr=%q", args, code, stderr.String())
		}
	}
}

func TestControlInstallationStatusIsReadOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "Local"))
	h := newTestControlHarness(t)
	if err := os.Mkdir(filepath.Join(home, ".codex"), 0700); err != nil {
		t.Fatal(err)
	}
	check := func(env Envelope, status string) {
		t.Helper()
		if !env.OK {
			t.Fatal(env.Error)
		}
		if bytes.Contains(env.Data, []byte(filepath.Base(home))) || bytes.Contains(env.Data, []byte(h.server.Token())) {
			t.Fatal("installation query exposed a local path or control token")
		}
		var got struct {
			CLIStatus string            `json:"cli_status"`
			Skills    map[string]string `json:"skills"`
		}
		if err := json.Unmarshal(env.Data, &got); err != nil {
			t.Fatal(err)
		}
		if got.CLIStatus != status || got.Skills["codex"] != status {
			t.Fatalf("installation state = %+v, want %s", got, status)
		}
	}
	check(h.cliResult(t, "system", "install-status"), "missing")
	if _, err := h.svc.InstallLocalControlCLI(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.InstallLocalControlSkills([]string{"codex"}); err != nil {
		t.Fatal(err)
	}
	check(h.mcpResult(t, "studio_system", `{"action":"install_status"}`), "current")
}
