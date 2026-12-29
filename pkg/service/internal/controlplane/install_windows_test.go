package controlplane

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只运行本次编译的控制台程序。version 和 MCP ping 均不连接本机 Studio。
func TestWindowsControlWrappersWithPipes(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "studioctl.exe")
	build := exec.Command("go", "build", "-tags=mygo_nowebview", "-o", cli, "github.com/yuzhiqiang1993/antigravity-studio/cmd/studioctl")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v %s", err, out)
	}
	script, ps, _, _ := controlCLIWrapperForOS("windows", filepath.Join(dir, model.AppName+".exe"))
	for name, content := range map[string]string{"studioctl.cmd": script, "studioctl.ps1": ps} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, cmd := range []*exec.Cmd{
		exec.Command(cli, "version", "--json"),
		exec.Command("cmd.exe", "/d", "/c", "studioctl.cmd version --json"),
		exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", "studioctl.ps1", "version", "--json"),
	} {
		cmd.Dir = dir
		out, err := cmd.Output()
		var reply struct {
			OK bool `json:"ok"`
		}
		if err != nil || json.Unmarshal(out, &reply) != nil || !reply.OK {
			t.Errorf("%s: %v, stdout=%q", cmd, err, out)
		}
	}
	mcp := exec.Command(cli, "mcp")
	mcp.Stdin = strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n")
	out, err := mcp.Output()
	if err != nil || !json.Valid(out) || !strings.Contains(string(out), `"result"`) {
		t.Fatalf("MCP ping: %v, stdout=%q", err, out)
	}
}
