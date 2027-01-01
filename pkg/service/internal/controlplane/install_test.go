package controlplane

import (
	"bytes"
	"crypto/sha256"
	"fmt"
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
		err = os.Remove(controlCLIPowerShellPath(info.CLIPath))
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
		customPath = controlCLIPowerShellPath(info.CLIPath)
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
			"intro":     "--help",
			"changelog": "update changelog --json",
			"settings":  "settings get --json", "experiments": "experiments get --json",
			"pricing": "pricing list --json", "sync": "sync status --json", "network": "network status --json",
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
		if got := PromptTemplateByID("studioctl", language, "pricing"); got.ID != "pricing" || !strings.Contains(got.Prompt, "`studioctl pricing list --json`") {
			t.Fatalf("PromptTemplateByID failed for pricing: %+v", got)
		}
		if got := PromptTemplateByID("studioctl", language, "unknown-fallback"); got.ID != "universal" {
			t.Fatalf("PromptTemplateByID unknown fallback = %q, want universal", got.ID)
		}
	}
}

func TestControlWindowsWrapperUsesSiblingPS1AndUpgradesV1(t *testing.T) {
	dir := t.TempDir()
	cmdPath := filepath.Join(dir, "studioctl.cmd")
	psPath := controlCLIPowerShellPath(cmdPath)
	if psPath != filepath.Join(dir, "studioctl.ps1") {
		t.Fatalf("unexpected sibling ps1 path: %s", psPath)
	}
	const exe = `C:\Program Files\Antigravity Studio\Antigravity Studio.exe`
	script, ps, legacyScript, legacyPS := controlCLIWrapperForOS("windows", exe)
	if !strings.Contains(script, `"%~dpn0.ps1"`) || !strings.Contains(ps, "ctl @args") {
		t.Fatalf("wrapper should delegate to sibling studioctl.ps1: cmd=%q ps=%q", script, ps)
	}

	// 旧版 V1（studioctl.cmd + studioctl.cmd.ps1）未手改时应识别为 outdated，可安全升级。
	if err := os.WriteFile(cmdPath, []byte(legacyScript), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cmdPath+".ps1", []byte(legacyPS), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := controlCLIStatusForOS("windows", cmdPath, exe); got != "outdated" {
		t.Fatalf("v1 wrapper status = %q, want outdated", got)
	}

	// 手改旧版 .cmd.ps1 必须保护为 custom。
	if err := os.WriteFile(cmdPath+".ps1", []byte(legacyPS+"# custom\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := controlCLIStatusForOS("windows", cmdPath, exe); got != "custom" {
		t.Fatalf("modified v1 ps1 status = %q, want custom", got)
	}
	_ = os.Remove(cmdPath + ".ps1")

	// 写入 V2（studioctl.cmd + studioctl.ps1）后为 current。
	if err := os.WriteFile(cmdPath, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(psPath, []byte(ps), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := controlCLIStatusForOS("windows", cmdPath, exe); got != "current" {
		t.Fatalf("v2 wrapper status = %q, want current", got)
	}
}

func TestWindowsCLIUpgradesUnmodifiedGUIWrapper(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Studio's 测试")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, model.AppName+".exe")
	path := filepath.Join(dir, "studioctl.cmd")
	oldCMD, oldPS, _, _ := controlCLIWrapperForOS("windows", exe)
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, oldCMD)
	write(controlCLIPowerShellPath(path), oldPS)
	write(filepath.Join(dir, "studioctl.exe"), "console fixture")
	if state := controlCLIStatusForOS("windows", path, exe); state != "outdated" {
		t.Fatalf("original GUI wrapper should be upgraded, got %s", state)
	}
	cmd, ps, _, _ := controlCLIWrapperForOS("windows", exe)
	if !strings.Contains(ps, "studioctl.exe' @args") || !strings.Contains(ps, "Studio''s 测试") || strings.Contains(ps, " ctl @args") {
		t.Fatalf("PowerShell should invoke the console binary directly: %s", ps)
	}
	write(path, cmd)
	write(controlCLIPowerShellPath(path), ps)
	if state := controlCLIStatusForOS("windows", path, exe); state != "current" {
		t.Fatalf("console wrapper status %s", state)
	}
	write(controlCLIPowerShellPath(path), oldPS+"# customized")
	if state := controlCLIStatusForOS("windows", path, exe); state != "custom" {
		t.Fatalf("custom wrapper status %s", state)
	}
}

func TestSyncOutdatedLocalControlAssets(t *testing.T) {
	s := tempControlService(t)
	home, _ := os.UserHomeDir()
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	info, err := s.InstallLocalControlCLI()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.InstallLocalControlSkills([]string{"agents"}); err != nil {
		t.Fatal(err)
	}
	// 将 agents 改为带旧版收据的过期文件，并让 CLI 过期
	var agentsFile string
	for _, target := range s.GetLocalControlInfo().SkillTargets {
		if target.ID == "agents" {
			agentsFile = target.SkillFile
		}
	}
	oldSkill := []byte("# old studio skill\n")
	if err := os.WriteFile(agentsFile, oldSkill, 0o600); err != nil {
		t.Fatal(err)
	}
	oldDigest := fmt.Sprintf("%x", sha256.Sum256(oldSkill))
	if err := os.WriteFile(s.skillReceipt("agents"), []byte(oldDigest), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(controlCLIPowerShellPath(info.CLIPath))
	} else if err := os.Chmod(info.CLIPath, 0o600); err != nil {
		t.Fatal(err)
	}
	// codex 放自定义内容，claude 保持 missing
	codexFile := filepath.Join(home, ".codex", "skills", "antigravity-studio", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(codexFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codexFile, []byte("custom-codex"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := s.SyncOutdatedLocalControlAssets()
	if err != nil {
		t.Fatalf("SyncOutdatedLocalControlAssets failed: %v", err)
	}
	if got.CLIStatus != "current" {
		t.Fatalf("CLIStatus = %q, want current", got.CLIStatus)
	}
	statusByID := make(map[string]string, len(got.SkillTargets))
	for _, target := range got.SkillTargets {
		statusByID[target.ID] = target.Status
	}
	if statusByID["agents"] != "current" || statusByID["codex"] != "custom" || statusByID["claude"] != "missing" {
		t.Fatalf("unexpected skill statuses after outdated sync: %+v", statusByID)
	}
}

func TestMovedAppWrapperMarkedOutdatedNotCustom(t *testing.T) {
	dir := t.TempDir()
	oldScript, _, _, _ := controlCLIWrapperForOS("darwin", "/Users/alice/Downloads/Antigravity Studio.app/Contents/MacOS/Antigravity Studio")
	wrapperPath := filepath.Join(dir, "studioctl")
	if err := os.WriteFile(wrapperPath, []byte(oldScript), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := controlCLIStatusForOS("darwin", wrapperPath, "/Applications/Antigravity Studio.app/Contents/MacOS/Antigravity Studio"); got != "outdated" {
		t.Fatalf("moved app POSIX wrapper status = %q, want outdated", got)
	}
	// 用户手改内容仍必须保护为 custom。
	if err := os.WriteFile(wrapperPath, []byte(oldScript+"# user note\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := controlCLIStatusForOS("darwin", wrapperPath, "/Applications/Antigravity Studio.app/Contents/MacOS/Antigravity Studio"); got != "custom" {
		t.Fatalf("hand-edited POSIX wrapper status = %q, want custom", got)
	}
}

func TestControlUninstallSkillsProtectionAndCleanup(t *testing.T) {
	s := tempControlService(t)
	home, _ := os.UserHomeDir()
	for _, id := range []string{"codex", "claude"} {
		if err := os.Mkdir(filepath.Join(home, "."+id), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, ids := range [][]string{nil, {}, {""}, {"unknown"}} {
		if _, err := s.UninstallLocalControlSkills(ids); err == nil {
			t.Fatalf("accepted invalid uninstall targets %q", ids)
		}
	}
	info, err := s.InstallLocalControlSkills([]string{"codex", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	var codexTarget, claudeTarget model.LocalControlSkillTarget
	for _, target := range info.SkillTargets {
		if target.ID == "codex" {
			codexTarget = target
		}
		if target.ID == "claude" {
			claudeTarget = target
		}
	}
	// codex 目录额外放置用户文件，卸载只删托管 SKILL.md，不删非空目录。
	extra := filepath.Join(codexTarget.Dir, "notes.txt")
	if err := os.WriteFile(extra, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err = s.UninstallLocalControlSkills([]string{"codex"})
	if err != nil {
		t.Fatalf("uninstall codex failed: %v", err)
	}
	if _, err := os.Stat(codexTarget.SkillFile); !os.IsNotExist(err) {
		t.Fatalf("SKILL.md should be removed: %v", err)
	}
	if data, err := os.ReadFile(extra); err != nil || string(data) != "keep" {
		t.Fatalf("extra file in skill dir was lost: %v %q", err, string(data))
	}
	if _, err := os.Stat(s.skillReceipt("codex")); !os.IsNotExist(err) {
		t.Fatalf("receipt should be removed: %v", err)
	}
	// 仅含 SKILL.md 的 claude 目录卸载后应连同空技能目录清理干净。
	if _, err := s.UninstallLocalControlSkills([]string{"claude"}); err != nil {
		t.Fatalf("uninstall claude failed: %v", err)
	}
	if _, err := os.Stat(claudeTarget.Dir); !os.IsNotExist(err) {
		t.Fatalf("empty skill dir should be removed: %v", err)
	}
	// 幂等卸载已 missing 目标应安全成功。
	if _, err := s.UninstallLocalControlSkills([]string{"claude"}); err != nil {
		t.Fatalf("idempotent uninstall failed: %v", err)
	}
	// 自定义 SKILL.md 必须受保护，且整批卸载不得误删同伴。
	if _, err := s.InstallLocalControlSkills([]string{"agents"}); err != nil {
		t.Fatal(err)
	}
	custom := append(bytes.Clone(embeddedControlSkillMD), []byte("\n# user edit\n")...)
	if err := os.MkdirAll(claudeTarget.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claudeTarget.SkillFile, custom, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UninstallLocalControlSkills([]string{"agents", "claude"}); err == nil {
		t.Fatal("accepted uninstall containing custom skill")
	}
	for _, target := range s.GetLocalControlInfo().SkillTargets {
		if target.ID == "agents" && target.Status != "current" {
			t.Fatalf("agents should remain intact on protected batch failure: %+v", target)
		}
		if target.ID == "claude" && target.Status != "custom" {
			t.Fatalf("claude should remain custom: %+v", target)
		}
	}
}
