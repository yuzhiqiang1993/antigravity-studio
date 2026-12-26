//go:build windows

package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"golang.org/x/sys/windows/registry"
)

func TestHostPathsWindowsExpandValue(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "中文 ! % ' &")
	t.Setenv("STUDIO_APP_PATH_FIXTURE", dir)
	value, err := normalizeWindowsAppPath(`"%STUDIO_APP_PATH_FIXTURE%\Antigravity.exe"`, registry.EXPAND_SZ)
	if err != nil || value != filepath.Join(dir, "Antigravity.exe") {
		t.Fatalf("REG_EXPAND_SZ: %q %v", value, err)
	}
	literal := `%STUDIO_APP_PATH_FIXTURE%\Antigravity.exe`
	value, err = normalizeWindowsAppPath(literal, registry.SZ)
	if err != nil || value != literal {
		t.Fatalf("REG_SZ expanded unexpectedly: %q %v", value, err)
	}
}

func TestHostLauncherWindowsChild(t *testing.T) {
	if os.Getenv("STUDIO_LAUNCHER_CHILD_FIXTURE") != "1" {
		return
	}
	args := os.Args
	for i, arg := range args {
		if arg == "--" {
			args = args[i+1:]
			break
		}
	}
	cwd, _ := os.Getwd()
	relative, err := os.ReadFile("workspace.txt")
	if err != nil {
		os.Exit(24)
	}
	data, _ := json.Marshal(struct {
		Endpoint string
		Args     []string
		Stale    string
		Cwd      string
		Relative string
	}{os.Getenv("CLOUD_CODE_URL"), args, os.Getenv("ANTIGRAVITY_LS_ADDRESS") + os.Getenv("ANTIGRAVITY_CSRF_TOKEN") + os.Getenv("ANTIGRAVITY_AGENT") + os.Getenv("ANTIGRAVITY_AGENTAPI_EXE"), cwd, string(relative)})
	fmt.Println(string(data))
	os.Exit(23)
}

func TestHostLauncherWindowsNative(t *testing.T) {
	dir := t.TempDir()
	workspace := filepath.Join(dir, "workspace 中文")
	pathFixture(t, filepath.Join(workspace, "workspace.txt"), []byte("caller workspace"), 0600)
	special := filepath.Join(dir, "中文 ! %PATH% ' &")
	child := filepath.Join(special, "real agy.exe")
	if err := os.MkdirAll(special, 0700); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(executable)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	target, err := os.Create(child)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(target, source)
	closeErr := target.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatalf("copy fixture: %v %v", copyErr, closeErr)
	}
	ownershipStore := ownership.NewHostOwnershipStore(filepath.Join(special, "receipts"))
	if err := ownershipStore.EnableLaunchIntegration(model.HostTypeCLI, 8321); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"exe", "cmd"} {
		t.Run(kind, func(t *testing.T) {
			entry := child
			if kind == "cmd" {
				entry = filepath.Join(special, "real agy.cmd")
				pathFixture(t, entry, []byte("@echo off\r\n\"%~dp0real agy.exe\" %*\r\nexit /b %errorlevel%\r\n"), 0700)
			}
			content, err := buildCliLauncher("windows", entry, ownershipStore.LaunchFile(), 8321)
			if err != nil {
				t.Fatal(err)
			}
			launcher := filepath.Join(dir, "launcher.cmd")
			pathFixture(t, launcher, []byte(content), 0700)
			pathFixture(t, launcher+".ps1", []byte(buildWindowsCliLauncherHelper(entry, ownershipStore.LaunchFile(), 8321)), 0700)
			runner := filepath.Join(dir, "runner.cmd")
			// CALL is only in the test's parent, to verify setlocal is unwound.
			// CALL expands percent signs twice, so four deliver one literal % to the launcher.
			parent := "@echo off\r\nsetlocal DisableDelayedExpansion\r\nset \"CLOUD_CODE_URL=parent\"\r\ncall \"" + strings.ReplaceAll(launcher, "%", "%%%%") + "\" -test.run=^TestHostLauncherWindowsChild$ -- \"space arg\" \"!\" \"literal%%%%\" \"x'&y\" \"%STUDIO_TEST_UNICODE%\"\r\nset \"RESULT=%errorlevel%\"\r\nif not \"%CLOUD_CODE_URL%\"==\"parent\" exit /b 88\r\nexit /b %RESULT%\r\n"
			pathFixture(t, runner, []byte(parent), 0700)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "cmd.exe", "/d", "/v:off", "/c", runner)
			cmd.Dir = workspace
			cmd.Env = append(os.Environ(), "STUDIO_LAUNCHER_CHILD_FIXTURE=1", "STUDIO_TEST_UNICODE=中文", "ANTIGRAVITY_LS_ADDRESS=stale", "ANTIGRAVITY_CSRF_TOKEN=stale", "ANTIGRAVITY_AGENT=stale", "ANTIGRAVITY_AGENTAPI_EXE=stale")
			out, err := cmd.CombinedOutput()
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 23 {
				t.Fatalf("native launcher exit/environment: %v %s", err, out)
			}
			var result struct {
				Endpoint string
				Args     []string
				Stale    string
				Cwd      string
				Relative string
			}
			if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &result); err != nil {
				t.Fatalf("fixture output: %v %s", err, out)
			}
			expected := []string{"space arg", "!", "literal%", "x'&y", "中文"}
			if result.Endpoint != "http://127.0.0.1:8321" || result.Stale != "" || strings.Join(result.Args, "\n") != strings.Join(expected, "\n") || !strings.EqualFold(result.Cwd, workspace) || result.Relative != "caller workspace" {
				t.Fatalf("native launcher corruption: %+v", result)
			}
		})
	}
}
