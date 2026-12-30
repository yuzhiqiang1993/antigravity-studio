package controlplane

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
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
	legacyControlCLIWrapperMarkerV1 = "ANTIGRAVITY_STUDIO_CTL_WRAPPER_V1"
	controlCLIWrapperMarker         = "ANTIGRAVITY_STUDIO_CTL_WRAPPER_V2"
	controlSkillDirName             = "antigravity-studio"
)

// defaultControlCLIPath 返回推荐的 studioctl 安装路径（与 agy-studio 共用用户本地 bin 目录）。
func defaultControlCLIPath() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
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
	var language string
	if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
		enabled = cfg.IsLocalControlEnabled()
		language = cfg.Language
	}
	running := false
	port := 0
	if s.Hooks != nil {
		if fn := s.Hooks().LocalControlStatus; fn != nil {
			running, port = fn()
		}
	}
	cliPath := defaultControlCLIPath()
	cliStatus := controlCLIStatus(cliPath)
	cliInstalled := cliStatus == "current"
	resolved, lookErr := exec.LookPath("studioctl")
	cliInPath := cliInstalled && lookErr == nil && filepath.Clean(resolved) == cliPath
	cliCmd := resolveDisplayedControlCLICommand(cliPath, cliInstalled, cliInPath)
	return model.LocalControlInfo{
		Enabled:         enabled,
		Running:         running,
		Port:            port,
		StateFilePath:   controlStateFilePath(s),
		CLIPath:         cliPath,
		CLIInstalled:    cliInstalled,
		CLIStatus:       cliStatus,
		CLIInPath:       cliInPath,
		CLICommand:      cliCmd,
		MCPConfigJSON:   buildControlMCPConfigJSON(cliPath, cliInstalled, cliInPath),
		SkillTargets:    s.detectControlSkillTargets(),
		PromptTemplates: buildControlPromptTemplates(cliCmd, language),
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

// 只检查本地常规文件，不执行用户目录下的脚本，也不读取链接、管道或超大文件。
func readControlFile(path string) ([]byte, string) {
	if !filepath.IsAbs(path) {
		return nil, "blocked"
	}
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, "missing"
	}
	const maxSize = 1 << 20
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxSize {
		return nil, "blocked"
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, "blocked"
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil || len(data) > maxSize {
		return nil, "blocked"
	}
	return data, ""
}

func controlCLIPowerShellPath(cliPath string) string {
	if strings.HasSuffix(strings.ToLower(cliPath), ".cmd") {
		return cliPath[:len(cliPath)-4] + ".ps1"
	}
	return cliPath + ".ps1"
}

func bundledWindowsCLI(exe string) string {
	if !strings.EqualFold(filepath.Base(exe), model.AppName+".exe") {
		return ""
	}
	path := filepath.Join(filepath.Dir(exe), "studioctl.exe")
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() {
		return path
	}
	return ""
}

func controlPowerShellScript(marker, exe, args string) string {
	literal := "'" + strings.ReplaceAll(exe, "'", "''") + "'"
	return "\ufeff# " + marker + "\n$ErrorActionPreference = 'Stop'\n& " + literal + args + " @args\nexit $LASTEXITCODE\n"
}

func controlCLIWrapperForOS(goos, exe string) (script, ps, legacyScript, legacyPS string) {
	if goos == "windows" {
		script = "@echo off\r\nrem " + controlCLIWrapperMarker + "\r\nsetlocal DisableDelayedExpansion\r\npowershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"%~dpn0.ps1\" %*\r\nexit /b %errorlevel%\r\n"
		ps = controlPowerShellScript(controlCLIWrapperMarker, exe, " ctl")
		if cli := bundledWindowsCLI(exe); cli != "" {
			ps = controlPowerShellScript(controlCLIWrapperMarker, cli, "")
		}
		legacyScript = "@echo off\r\nrem " + legacyControlCLIWrapperMarkerV1 + "\r\nsetlocal DisableDelayedExpansion\r\npowershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"%~f0.ps1\" %*\r\nexit /b %errorlevel%\r\n"
		legacyPS = controlPowerShellScript(legacyControlCLIWrapperMarkerV1, exe, " ctl")
		return script, ps, legacyScript, legacyPS
	}
	quoted := "'" + strings.ReplaceAll(exe, "'", "'\"'\"'") + "'"
	script = fmt.Sprintf("#!/bin/sh\n# %s\nexec %s ctl \"$@\"\n", controlCLIWrapperMarker, quoted)
	legacyScript = fmt.Sprintf("#!/bin/sh\n# %s\nexec %s ctl \"$@\"\n", legacyControlCLIWrapperMarkerV1, quoted)
	return script, "", legacyScript, ""
}

func controlCLIWrapper() (script, ps, legacyScript, legacyPS string, err error) {
	exe, err := os.Executable()
	if err != nil {
		return "", "", "", "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	script, ps, legacyScript, legacyPS = controlCLIWrapperForOS(runtime.GOOS, exe)
	return script, ps, legacyScript, legacyPS, nil
}

func controlCLIStatusForOS(goos, path, exe string) string {
	script, ps, legacyScript, legacyPS := controlCLIWrapperForOS(goos, exe)
	data, status := readControlFile(path)
	if status == "blocked" {
		return status
	}
	isLegacyScript := status != "missing" && legacyScript != "" && string(data) == legacyScript
	// 标记只能辨认脚本来源。内容有差异且非已知旧版原样时保留原文件，避免覆盖用户修改。
	if status != "missing" && string(data) != script && !isLegacyScript {
		return "custom"
	}
	if ps != "" {
		companion, state := readControlFile(controlCLIPowerShellPath(path))
		if state == "blocked" {
			return state
		}
		if state != "missing" && string(companion) != ps {
			if string(companion) != controlPowerShellScript(controlCLIWrapperMarker, exe, " ctl") {
				return "custom"
			}
			isLegacyScript = true
		}
		if legacyData, legacyState := readControlFile(path + ".ps1"); legacyState == "blocked" {
			return legacyState
		} else if legacyState != "missing" && string(legacyData) != legacyPS {
			return "custom"
		}
		if isLegacyScript || (status != "missing" && state == "missing") {
			return "outdated"
		}
	} else if isLegacyScript {
		return "outdated"
	}
	if status == "missing" {
		return status
	}
	if goos == runtime.GOOS {
		if _, err := exec.LookPath(path); err != nil {
			return "outdated"
		}
	}
	return "current"
}

func controlCLIStatus(path string) string {
	exe, err := os.Executable()
	if err != nil {
		return "blocked"
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return controlCLIStatusForOS(runtime.GOOS, path, exe)
}

// InstallLocalControlCLI 只创建或修复 Studio 自己的包装脚本。
func (s *Service) InstallLocalControlCLI() (model.LocalControlInfo, error) {
	target := defaultControlCLIPath()
	switch controlCLIStatus(target) {
	case "current":
		return s.GetLocalControlInfo(), nil
	case "missing", "outdated":
	default:
		return s.GetLocalControlInfo(), fmt.Errorf("无法安全覆盖 studioctl，请检查 %s", target)
	}
	script, ps, _, legacyPS, err := controlCLIWrapper()
	if err == nil && ps != "" {
		err = store.WriteFileAtomically(controlCLIPowerShellPath(target), []byte(ps), true)
	}
	if err == nil {
		err = store.WriteFileAtomically(target, []byte(script), true)
	}
	if err == nil && runtime.GOOS != "windows" {
		err = os.Chmod(target, 0o700)
	}
	if err == nil && legacyPS != "" {
		if legacyData, state := readControlFile(target + ".ps1"); state == "" && string(legacyData) == legacyPS {
			_ = os.Remove(target + ".ps1")
		}
	}
	info := s.GetLocalControlInfo()
	if err == nil && !info.CLIInstalled {
		err = fmt.Errorf("studioctl 写入后检查未通过，请检查 %s", target)
	}
	return info, err
}

func resolveDisplayedControlCLICommand(cliPath string, installed, inPath bool) string {
	if inPath || !installed {
		return "studioctl"
	}
	if runtime.GOOS == "windows" {
		return "& '" + strings.ReplaceAll(controlCLIPowerShellPath(cliPath), "'", "''") + "'"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(cliPath, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(cliPath, home)
	}
	return cliPath
}

func buildControlMCPConfigJSON(cliPath string, installed, inPath bool) string {
	command := "studioctl"
	args := []string{"mcp"}
	exe, _ := os.Executable()
	if cli := bundledWindowsCLI(exe); runtime.GOOS == "windows" && cli != "" {
		command = cli
	} else if !inPath {
		if installed {
			command = cliPath
		} else if strings.TrimSpace(exe) != "" {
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

// 引入安装收据前的已知原版 SKILL.md。后续版本按目标保存摘要，手改后不会匹配。
func releasedControlSkill(digest string) bool {
	switch digest {
	case "ee15d65019c148cf67fbfc5af238a2087fbfa911342734d663094318bb63f003", // v1.24.0
		"54149e57cae30b0ebd1ef31ce5aee2e7ab6220d340bee9a9e5a1e6448e5129f7", // v1.25.0
		"1945917c295989432695958ea829bcfd479cf2f108566b1578d1c3668f67bd42", // v1.25.1 (1995932c)
		"faa0472f16ba9079ad8072a2be891b77d1a5c54fe1470d73ea34388aaa70d7af", // v1.26.0
		"4bac72905894d7937634f912c7b78e98f58c188d86a75b19c468fc724a7c773c", // f32223c3
		"623b3b11bd21a3f3cc4c5531d990224701563a6b1fa8fea431434168984a669f", // pre-v3 control expansion
		"a351a2b53896944ec6b7d135d239814221654ade0aee041bcb5695d2f056c4cd", // v3 control before changelog
		"1260e3fa1ca57b6b83464238cf39dd0f47762fcdefae539dc2cb041588b18ccd", // v3 control before shortcuts & network assessment
		"877939f5ae4d2cc445a6ebd8bef7bc052a97d5e474c1e328f385ac376c401443", // v3 control before password book & browser archive sync
		"295fb9fcca1965b96f7349a2603b8aa5ef3aa869b05faeb038bfeb59b67f038f": // v2.0.0
		return true
	}
	return false
}

func (s *Service) skillReceipt(id string) string {
	if s.Paths == nil {
		return ""
	}
	return filepath.Join(s.Paths.RootDir(), "control-skills", id+".sha256")
}

func (s *Service) skillStatus(target model.LocalControlSkillTarget) string {
	// 共享目录可能是指向另一个助手的软链，不能把一次单选安装变成跨目录覆盖。
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "blocked"
	}
	for dir := target.Dir; dir != filepath.Clean(home); dir = filepath.Dir(dir) {
		fi, err := os.Lstat(dir)
		if dir == filepath.Dir(dir) || (!os.IsNotExist(err) && (err != nil || !fi.IsDir())) {
			return "blocked"
		}
	}
	data, status := readControlFile(target.SkillFile)
	if status != "" {
		return status
	}
	if bytes.Equal(data, embeddedControlSkillMD) {
		return "current"
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	receipt, _ := readControlFile(s.skillReceipt(target.ID))
	if digest == string(receipt) || releasedControlSkill(digest) {
		return "outdated"
	}
	return "custom"
}

func (s *Service) detectControlSkillTargets() []model.LocalControlSkillTarget {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return []model.LocalControlSkillTarget{}
	}
	specs := []struct{ id, name, parent, skills string }{
		{"antigravity", "Antigravity / Gemini", model.GeminiDirName, "config/skills"},
		{"agents", "Agent Skills (~/.agents)", ".agents", "skills"},
		{"claude", "Claude Code", ".claude", "skills"},
		{"codex", "Codex", ".codex", "skills"},
		{"cursor", "Cursor", ".cursor", "skills"},
	}
	out := make([]model.LocalControlSkillTarget, 0, len(specs))
	for _, spec := range specs {
		parent := filepath.Join(home, spec.parent)
		fi, err := os.Lstat(parent)
		dir := filepath.Join(parent, spec.skills, controlSkillDirName)
		target := model.LocalControlSkillTarget{
			ID: spec.id, Name: spec.name, Dir: dir, SkillFile: filepath.Join(dir, "SKILL.md"),
			Detected: err == nil && fi.IsDir(),
		}
		target.Status = s.skillStatus(target)
		target.Installed = target.Status == "current" || target.Status == "outdated" || target.Status == "custom"
		out = append(out, target)
	}
	return out
}

// 只有空列表沿用批量安装语义。先校验全部目标，拼错或空白 ID 不得回退到通用目录。
func (s *Service) InstallLocalControlSkills(targetIDs []string) (model.LocalControlInfo, error) {
	info := s.GetLocalControlInfo()
	selected := make(map[string]bool)
	for _, id := range targetIDs {
		selected[strings.TrimSpace(id)] = true
	}
	var targets []model.LocalControlSkillTarget
	for _, target := range info.SkillTargets {
		if (len(targetIDs) == 0 && (target.Detected || target.ID == "agents")) || selected[target.ID] {
			delete(selected, target.ID)
			if target.Status == "custom" || target.Status == "blocked" {
				return info, fmt.Errorf("已保护 %s 指南，请先备份并移走 %s", target.Name, target.SkillFile)
			}
			targets = append(targets, target)
		}
	}
	if len(selected) > 0 || len(targets) == 0 {
		return info, fmt.Errorf("未找到指定的助手目录，请重新选择")
	}
	for _, target := range targets {
		if err := s.installControlSkill(target); err != nil {
			return s.GetLocalControlInfo(), fmt.Errorf("%s 指南安装失败: %w", target.Name, err)
		}
	}
	return s.GetLocalControlInfo(), nil
}

func (s *Service) installControlSkill(target model.LocalControlSkillTarget) error {
	switch s.skillStatus(target) {
	case "missing", "outdated":
		if err := store.WriteFileAtomically(target.SkillFile, embeddedControlSkillMD, true); err != nil {
			return err
		}
	case "current":
	default:
		return fmt.Errorf("目标已变更，已停止写入")
	}
	if s.skillStatus(target) != "current" {
		return fmt.Errorf("写入后复核失败")
	}
	if path := s.skillReceipt(target.ID); path != "" {
		digest := fmt.Sprintf("%x", sha256.Sum256(embeddedControlSkillMD))
		return store.WriteFileAtomically(path, []byte(digest), true)
	}
	return nil
}

// SyncOutdatedLocalControlAssets 静默更新由 Studio 托管且已过期的 studioctl 与本机助手指南。
// 仅更新状态为 outdated 的资源；未安装（missing）以及用户自定义/受保护（custom/blocked）文件保持不动。
func (s *Service) SyncOutdatedLocalControlAssets() (model.LocalControlInfo, error) {
	info := s.GetLocalControlInfo()
	var firstErr error
	if info.CLIStatus == "outdated" {
		if _, err := s.InstallLocalControlCLI(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	var outdatedIDs []string
	for _, target := range info.SkillTargets {
		if target.Status == "outdated" && strings.TrimSpace(target.ID) != "" {
			outdatedIDs = append(outdatedIDs, target.ID)
		}
	}
	if len(outdatedIDs) > 0 {
		if _, err := s.InstallLocalControlSkills(outdatedIDs); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return s.GetLocalControlInfo(), firstErr
}

func BrowserPrompt(cliCmd, language string) model.LocalControlPromptTemplate {
	text := msgPromptPrefix.Text(language) + "\n" + msgBrowserPrompt.Text(language) + "\n" + msgPromptSuffix.Text(language)
	return model.LocalControlPromptTemplate{
		ID: "browser", Title: msgBrowserTitle.Text(language), Prompt: strings.ReplaceAll(text, "studioctl", cliCmd),
	}
}

func PromptTemplateByID(cliCmd, language, id string) model.LocalControlPromptTemplate {
	all := buildControlPromptTemplates(cliCmd, language)
	var fallback model.LocalControlPromptTemplate
	for _, item := range all {
		if item.ID == id {
			return item
		}
		if item.ID == "universal" {
			fallback = item
		}
	}
	if fallback.ID != "" {
		return fallback
	}
	if len(all) > 0 {
		return all[0]
	}
	return model.LocalControlPromptTemplate{}
}

func buildControlPromptTemplates(cliCmd, language string) []model.LocalControlPromptTemplate {
	start, end := msgPromptPrefix.Text(language), msgPromptSuffix.Text(language)
	template := func(id string, title, prompt model.LocalizedMessage) model.LocalControlPromptTemplate {
		text := prompt.Text(language)
		if id != "universal" && id != "intro" {
			text = start + text + end
		}
		return model.LocalControlPromptTemplate{
			ID:     id,
			Title:  title.Text(language),
			Prompt: strings.ReplaceAll(text, "studioctl", cliCmd),
		}
	}
	return []model.LocalControlPromptTemplate{
		template("intro", msgIntroTitle, msgIntroPrompt),
		template("universal", msgUniversalTitle, msgUniversalPrompt),
		template("onboarding", msgOnboardingTitle, msgOnboardingPrompt),
		template("changelog", msgChangelogTitle, msgChangelogPrompt),
		template("settings", msgSettingsTitle, msgSettingsPrompt),
		template("models", msgModelsTitle, msgModelsPrompt),
		template("byok", msgBYOKTitle, msgBYOKPrompt),
		template("pricing", msgPricingTitle, msgPricingPrompt),
		template("hud", msgHUDTitle, msgHUDPrompt),
		template("experiments", msgExperimentsTitle, msgExperimentsPrompt),
		template("theme", msgThemeTitle, msgThemePrompt),
		template("account", msgAccountTitle, msgAccountPrompt),
		template("proxy", msgProxyTitle, msgProxyPrompt),
		template("network", msgNetworkTitle, msgNetworkPrompt),
		BrowserPrompt(cliCmd, language),
		template("proxy_candidates", msgCandidateTitle, msgCandidatePrompt),
		template("sync", msgSyncTitle, msgSyncPrompt),
		template("usage", msgUsageTitle, msgUsagePrompt),
		template("sessions", msgSessionsTitle, msgSessionsPrompt),
		template("failure", msgFailureTitle, msgFailurePrompt),
		template("doctor", msgDoctorTitle, msgDoctorPrompt),
		template("verify", msgVerifyTitle, msgVerifyPrompt),
		template("maintenance", msgMaintenanceTitle, msgMaintenancePrompt),
		template("issue", msgIssueTitle, msgIssuePrompt),
	}
}
