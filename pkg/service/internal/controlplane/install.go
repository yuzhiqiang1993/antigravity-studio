package controlplane

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

//go:embed SKILL.md
var embeddedControlSkillMD []byte

const (
	controlCLIWrapperMarker = "ANTIGRAVITY_STUDIO_CTL_WRAPPER_V1"
	controlSkillDirName     = "antigravity-studio"
)

// defaultControlCLIPath 返回推荐的 studioctl 安装路径（与 agy-studio 共用用户本地 bin 目录）。
func defaultControlCLIPath() string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, "agy", "bin", "studioctl.cmd")
	}
	return filepath.Join(home, ".local", "bin", "studioctl")
}

// GetLocalControlInfo 返回本地 AI 控制面状态、CLI/Skill 安装状态与快捷引导语（不含访问令牌明文）。
func (s *Service) GetLocalControlInfo() model.LocalControlInfo {
	enabled := true
	lang := "zh-CN"
	if s.Config != nil {
		cfg := s.Config.ReadOnlySnapshot()
		enabled = cfg.IsLocalControlEnabled()
		lang = cfg.Language
	}
	running := false
	port := 0
	if fn := s.Hooks().LocalControlStatus; fn != nil {
		running, port = fn()
	}
	cliPath := defaultControlCLIPath()
	cliInstalled := isControlCLIInstalled(cliPath)
	_, lookErr := exec.LookPath("studioctl")
	cliInPath := lookErr == nil
	cliCmd := resolveDisplayedControlCLICommand(cliPath, cliInstalled, cliInPath)
	return model.LocalControlInfo{
		Enabled:         enabled,
		Running:         running,
		Port:            port,
		StateFilePath:   controlStateFilePath(s),
		CLIPath:         cliPath,
		CLIInstalled:    cliInstalled,
		CLIInPath:       cliInPath,
		CLICommand:      cliCmd,
		MCPConfigJSON:   buildControlMCPConfigJSON(cliPath, cliInstalled, cliInPath),
		SkillTargets:    detectControlSkillTargets(),
		PromptTemplates: buildControlPromptTemplates(cliCmd, model.IsEnglishLanguage(lang)),
	}
}

// SetLocalControlEnabled 启用或关闭本机 AI / CLI 控制面并立即启停监听。
func (s *Service) SetLocalControlEnabled(enabled bool) (model.LocalControlInfo, error) {
	if s.Config == nil {
		return model.LocalControlInfo{}, fmt.Errorf("配置存储未初始化")
	}
	val := enabled
	if _, err := s.UpdateConfig(func(cfg *model.AppConfig) error {
		cfg.LocalControlEnabled = &val
		return nil
	}); err != nil {
		return model.LocalControlInfo{}, err
	}
	if hook := s.Hooks().SetLocalControlEnabled; hook != nil {
		if err := hook(enabled); err != nil {
			return s.GetLocalControlInfo(), err
		}
	}
	return s.GetLocalControlInfo(), nil
}

// RotateLocalControlToken 轮换本地控制面访问令牌并原子刷新 control.json（旧令牌立即失效）。
func (s *Service) RotateLocalControlToken() (model.LocalControlInfo, error) {
	hook := s.Hooks().RotateLocalControlToken
	if hook == nil {
		return s.GetLocalControlInfo(), fmt.Errorf("本地控制面尚未初始化")
	}
	if err := hook(); err != nil {
		return s.GetLocalControlInfo(), err
	}
	return s.GetLocalControlInfo(), nil
}

// InstallLocalControlCLI 将 studioctl 包装脚本安装到用户本地可执行目录。
func (s *Service) InstallLocalControlCLI() (model.LocalControlInfo, error) {
	exePath, err := os.Executable()
	if err != nil || strings.TrimSpace(exePath) == "" {
		return s.GetLocalControlInfo(), fmt.Errorf("无法解析 Studio 可执行文件路径: %w", err)
	}
	if resolved, rErr := filepath.EvalSymlinks(exePath); rErr == nil && resolved != "" {
		exePath = resolved
	}
	target := defaultControlCLIPath()
	if err := writeControlCLIWrapper(target, exePath); err != nil {
		return s.GetLocalControlInfo(), err
	}
	return s.GetLocalControlInfo(), nil
}

// InstallLocalControlSkills 将内嵌的 antigravity-studio Skill 安装到指定（或全部已检测到）本机 AI 工具目录。
func (s *Service) InstallLocalControlSkills(targetIDs []string) (model.LocalControlInfo, error) {
	targets := detectControlSkillTargets()
	selected := make(map[string]bool, len(targetIDs))
	for _, id := range targetIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			selected[trimmed] = true
		}
	}
	installedAny := false
	for _, target := range targets {
		if len(selected) > 0 {
			if !selected[target.ID] {
				continue
			}
		} else if !target.Detected && target.ID != "agents" {
			continue
		}
		if err := store.WriteFileAtomically(target.SkillFile, embeddedControlSkillMD, true); err != nil {
			return s.GetLocalControlInfo(), fmt.Errorf("写入 Skill (%s) 失败: %w", target.Name, err)
		}
		installedAny = true
	}
	if !installedAny && len(targets) > 0 {
		// 若本机尚未创建任何工具目录，默认写入跨工具标准目录 ~/.agents/skills。
		fallback := targets[0]
		for _, t := range targets {
			if t.ID == "agents" {
				fallback = t
				break
			}
		}
		if err := store.WriteFileAtomically(fallback.SkillFile, embeddedControlSkillMD, true); err != nil {
			return s.GetLocalControlInfo(), fmt.Errorf("写入默认 Skill 失败: %w", err)
		}
	}
	return s.GetLocalControlInfo(), nil
}

func isControlCLIInstalled(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), controlCLIWrapperMarker)
}

func writeControlCLIWrapper(targetPath, studioExecutable string) error {
	if runtime.GOOS == "windows" {
		cmdBody := "@echo off\r\nrem " + controlCLIWrapperMarker + "\r\nsetlocal DisableDelayedExpansion\r\npowershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"%~f0.ps1\" %*\r\nexit /b %errorlevel%\r\n"
		psLiteral := "'" + strings.ReplaceAll(studioExecutable, "'", "''") + "'"
		psBody := "\ufeff# " + controlCLIWrapperMarker + "\n$ErrorActionPreference = 'Stop'\n& " + psLiteral + " ctl @args\nexit $LASTEXITCODE\n"
		if err := store.WriteFileAtomically(targetPath+".ps1", []byte(psBody), true); err != nil {
			return err
		}
		return store.WriteFileAtomically(targetPath, []byte(cmdBody), true)
	}
	quoted := "'" + strings.ReplaceAll(studioExecutable, "'", "'\"'\"'") + "'"
	script := fmt.Sprintf("#!/bin/sh\n# %s\nexec %s ctl \"$@\"\n", controlCLIWrapperMarker, quoted)
	if err := store.WriteFileAtomically(targetPath, []byte(script), true); err != nil {
		return err
	}
	return os.Chmod(targetPath, 0o700)
}

func resolveDisplayedControlCLICommand(cliPath string, installed, inPath bool) string {
	if inPath || !installed {
		return "studioctl"
	}
	if runtime.GOOS != "windows" {
		if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(cliPath, home+string(filepath.Separator)) {
			return "~" + strings.TrimPrefix(cliPath, home)
		}
	}
	return cliPath
}

func buildControlMCPConfigJSON(cliPath string, installed, inPath bool) string {
	command := "studioctl"
	args := []string{"mcp"}
	if !inPath {
		if installed {
			command = cliPath
		} else if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
			command = exe
			args = []string{"ctl", "mcp"}
		}
	}
	type mcpServer struct {
		Args    []string `json:"args"`
		Command string   `json:"command"`
	}
	cfg := map[string]map[string]mcpServer{"mcpServers": {"antigravity-studio": {Command: command, Args: args}}}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw)
}

func detectControlSkillTargets() []model.LocalControlSkillTarget {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return []model.LocalControlSkillTarget{}
	}
	specs := []struct {
		id         string
		name       string
		parentDir  string
		skillsRoot string
	}{
		{
			id:         "antigravity",
			name:       "Antigravity / Gemini",
			parentDir:  filepath.Join(home, model.GeminiDirName),
			skillsRoot: filepath.Join(home, model.GeminiDirName, "config", "skills"),
		},
		{
			id:         "agents",
			name:       "通用 Agent Skills (~/.agents)",
			parentDir:  filepath.Join(home, ".agents"),
			skillsRoot: filepath.Join(home, ".agents", "skills"),
		},
		{
			id:         "claude",
			name:       "Claude Code",
			parentDir:  filepath.Join(home, ".claude"),
			skillsRoot: filepath.Join(home, ".claude", "skills"),
		},
		{
			id:         "codex",
			name:       "Codex",
			parentDir:  filepath.Join(home, ".codex"),
			skillsRoot: filepath.Join(home, ".codex", "skills"),
		},
		{
			id:         "cursor",
			name:       "Cursor",
			parentDir:  filepath.Join(home, ".cursor"),
			skillsRoot: filepath.Join(home, ".cursor", "skills"),
		},
	}

	out := make([]model.LocalControlSkillTarget, 0, len(specs))
	for _, spec := range specs {
		_, parentErr := os.Stat(spec.parentDir)
		skillFile := filepath.Join(spec.skillsRoot, controlSkillDirName, "SKILL.md")
		_, skillErr := os.Stat(skillFile)
		out = append(out, model.LocalControlSkillTarget{
			ID:        spec.id,
			Name:      spec.name,
			Dir:       filepath.Join(spec.skillsRoot, controlSkillDirName),
			SkillFile: skillFile,
			Detected:  parentErr == nil,
			Installed: skillErr == nil,
		})
	}
	return out
}

func buildControlPromptTemplates(cliCmd string, isEnglish bool) []model.LocalControlPromptTemplate {
	if isEnglish {
		return []model.LocalControlPromptTemplate{
			{
				ID:     "universal",
				Title:  "Universal guide",
				Prompt: fmt.Sprintf("I have Antigravity Studio installed locally. Run `%s --help` and `%s status --json` first to learn its commands and current state, then ask what I want to do (sign in, connect hosts, enable HUD, customize themes, add BYOK models, or troubleshoot) and handle it for me. Ask before restarting any editor.", cliCmd, cliCmd),
			},
			{
				ID:     "onboarding",
				Title:  "Quick setup",
				Prompt: fmt.Sprintf("Run `%s status --json` first, then help me sign in to Google, connect my Antigravity clients, and enable Composer HUD. Ask before restarting any editor.", cliCmd),
			},
			{
				ID:     "theme",
				Title:  "Customize themes",
				Prompt: fmt.Sprintf("Use `%s theme list --json` and `%s theme community --json` to browse or customize Antigravity host themes (or Studio palette), then install and activate the one I pick.", cliCmd, cliCmd),
			},
			{
				ID:     "byok",
				Title:  "Add BYOK",
				Prompt: fmt.Sprintf("Use `%s byok presets --json` and `%s byok add` to add a custom model provider (e.g. DeepSeek, OpenRouter, or Ollama) to Antigravity Studio and test it.", cliCmd, cliCmd),
			},
			{
				ID:     "doctor",
				Title:  "Troubleshoot",
				Prompt: fmt.Sprintf("Run `%s status --json` and `%s doctor --json` to find why Antigravity Studio fails, explain the cause simply, and ask before restarting anything.", cliCmd, cliCmd),
			},
		}
	}
	return []model.LocalControlPromptTemplate{
		{
			ID:     "universal",
			Title:  "通用引导",
			Prompt: fmt.Sprintf("我本机装了 Antigravity Studio。请先运行 `%s --help` 和 `%s status --json` 熟悉命令与当前状态，再问我想做什么（登录账号、接入客户端、开界面增强、定制主题、加第三方模型或排查报错等），按我的需求直接帮我操作；涉及重启编辑器前先问我。", cliCmd, cliCmd),
		},
		{
			ID:     "onboarding",
			Title:  "首次上手",
			Prompt: fmt.Sprintf("请先运行 `%s status --json` 了解当前状态，再帮我完成账号登录、把客户端接入中枢并开启界面增强。涉及重启编辑器前先问我。", cliCmd),
		},
		{
			ID:     "theme",
			Title:  "定制主题",
			Prompt: fmt.Sprintf("请用 `%s theme list --json` 和 `%s theme community --json` 查看当前主题和社区主题广场，帮我挑一款安装并立即应用到 Antigravity，或按我的配色想法直接生成一套自定义主题。", cliCmd, cliCmd),
		},
		{
			ID:     "byok",
			Title:  "接第三方模型",
			Prompt: fmt.Sprintf("请用 `%s byok presets --json` 和 `%s byok add` 帮我添加一个自定义模型服务商（如 DeepSeek、OpenRouter 或本地 Ollama）并测试连通。", cliCmd, cliCmd),
		},
		{
			ID:     "doctor",
			Title:  "排查报错",
			Prompt: fmt.Sprintf("请先运行 `%s status --json` 和 `%s doctor --json` 排查连不上或报错的原因，用大白话说明，征得我同意后再修复。", cliCmd, cliCmd),
		},
	}
}
