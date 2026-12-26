package controlplane

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func tempControlService(t *testing.T) *Service {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "Local"))
	t.Setenv("PATH", home)
	return &Service{Paths: store.NewAppDataPaths(filepath.Join(home, "studio"))}
}

func TestControlInstallSelectionAndProtection(t *testing.T) {
	s := tempControlService(t)
	home, _ := os.UserHomeDir()
	for _, id := range []string{"codex", "claude"} {
		if err := os.Mkdir(filepath.Join(home, "."+id), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, ids := range [][]string{{""}, {"  "}, {"unknown"}, {"codex", "unknown"}} {
		if _, err := s.InstallLocalControlSkills(ids); err == nil {
			t.Fatalf("accepted invalid targets %q", ids)
		}
	}
	for _, target := range s.GetLocalControlInfo().SkillTargets {
		if target.Status != "missing" {
			t.Fatalf("unexpected write to %s", target.ID)
		}
	}
	info, err := s.InstallLocalControlSkills([]string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	var codex string
	for _, target := range info.SkillTargets {
		if target.ID == "codex" {
			codex = target.SkillFile
		}
		if (target.Status == "current") != (target.ID == "codex") {
			t.Fatalf("unexpected install state: %+v", target)
		}
	}
	custom := append(bytes.Clone(embeddedControlSkillMD), []byte("\n# My custom instruction\n")...)
	if err := os.WriteFile(codex, custom, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]string{{"codex"}, {"claude", "codex"}, nil} {
		info, err = s.InstallLocalControlSkills(ids)
		if err == nil {
			t.Fatalf("accepted custom guide for %q", ids)
		}
		for _, target := range info.SkillTargets {
			if target.ID == "codex" && target.Status != "custom" || target.ID != "codex" && target.Installed {
				t.Fatalf("batch partially wrote a protected selection: %+v", target)
			}
		}
	}
	if data, err := os.ReadFile(codex); err != nil || !bytes.Equal(data, custom) {
		t.Fatalf("custom guide changed: %v", err)
	}
}

func TestControlInstallBatchAndNextVersion(t *testing.T) {
	s := tempControlService(t)
	home, _ := os.UserHomeDir()
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	original := embeddedControlSkillMD
	t.Cleanup(func() { embeddedControlSkillMD = original })
	embeddedControlSkillMD = []byte("previous Studio guide")
	info, err := s.InstallLocalControlSkills(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range info.SkillTargets {
		if target.Installed != (target.ID == "agents" || target.ID == "claude") {
			t.Fatalf("unexpected batch target: %+v", target)
		}
	}
	embeddedControlSkillMD = original
	info, err = s.InstallLocalControlSkills([]string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range info.SkillTargets {
		if target.ID == "agents" && target.Status != "outdated" || target.ID == "claude" && target.Status != "current" {
			t.Fatalf("unexpected update state: %+v", target)
		}
	}
}

func TestControlInstallRejectsLinkedGuideDirectory(t *testing.T) {
	s := tempControlService(t)
	home, _ := os.UserHomeDir()
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(home, ".codex")); err != nil {
		t.Skip(err)
	}
	if _, err := s.InstallLocalControlSkills([]string{"codex"}); err == nil {
		t.Fatal("followed a linked assistant directory")
	}
	if entries, err := os.ReadDir(other); err != nil || len(entries) > 0 {
		t.Fatalf("wrote through link: %v %v", entries, err)
	}
}

func TestControlInstallCLIIndependentOfControl(t *testing.T) {
	s := tempControlService(t)
	cfg, err := store.NewConfigStore(s.Paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.LocalControlEnabled = new(false)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.Config = cfg
	info, err := s.InstallLocalControlCLI()
	if err != nil || info.Enabled || info.Running || !info.CLIInstalled || info.CLIInPath || info.CLICommand == "studioctl" {
		t.Fatalf("unexpected CLI state: %v %+v", err, info)
	}
	if runtime.GOOS == "windows" {
		err = os.Remove(info.CLIPath + ".ps1")
	} else {
		err = os.Chmod(info.CLIPath, 0o600)
	}
	if err != nil || s.GetLocalControlInfo().CLIStatus != "outdated" {
		t.Fatalf("missing companion or execute permission was ignored: %v", err)
	}
	t.Setenv("PATH", filepath.Dir(info.CLIPath))
	if next, err := s.InstallLocalControlCLI(); err != nil || !next.CLIInPath || next.CLICommand != "studioctl" {
		t.Fatalf("CLI repair failed: %v", err)
	}
	// 用户在原脚本上追加内容时，文件头与安装标记都还在。
	customPath := info.CLIPath
	if runtime.GOOS == "windows" {
		customPath += ".ps1"
	}
	original, err := os.ReadFile(customPath)
	if err != nil {
		t.Fatal(err)
	}
	custom := append(original, []byte("# user edit\n")...)
	if err := os.WriteFile(customPath, custom, 0o700); err != nil {
		t.Fatal(err)
	}
	if next, err := s.InstallLocalControlCLI(); err == nil || next.CLIStatus != "custom" {
		t.Fatal("带原始标记的手改脚本不能自动修复")
	}
	if data, err := os.ReadFile(customPath); err != nil || !bytes.Equal(data, custom) {
		t.Fatal("手改脚本已被覆盖")
	}
	foreign := []byte("custom script\n# " + controlCLIWrapperMarker)
	if err := os.WriteFile(info.CLIPath, foreign, 0o700); err != nil {
		t.Fatal(err)
	}
	if next, err := s.InstallLocalControlCLI(); err == nil || next.CLIInstalled || next.CLIInPath {
		t.Fatal("foreign CLI accepted")
	}
	if data, err := os.ReadFile(info.CLIPath); err != nil || !bytes.Equal(data, foreign) {
		t.Fatalf("foreign CLI changed: %v", err)
	}
}

func TestControlPromptCommands(t *testing.T) {
	for _, language := range []string{"zh-CN", "en-US"} {
		prompts := map[string]string{}
		for _, p := range buildControlPromptTemplates("~/bin/studioctl", language) {
			prompts[p.ID] = p.Prompt
			if !strings.Contains(p.Prompt, "`~/bin/studioctl status --json`") {
				t.Fatalf("%s missing read-only status", p.ID)
			}
		}
		for id, command := range map[string]string{
			"models": "models list --query NAME --json", "hud": "hud status --json",
			"failure": "failure --json", "issue": "issue --id ID --json",
			"usage": "usage --json", "sessions": "session list --json", "maintenance": "maintenance --json",
			"account": "account check ACCOUNT --json", "verify": "verify --host HOST --json",
			"browser": "browser list --json",
		} {
			if !strings.Contains(prompts[id], "`~/bin/studioctl "+command+"`") {
				t.Fatalf("%s missing command: %s", id, command)
			}
		}
	}
}
