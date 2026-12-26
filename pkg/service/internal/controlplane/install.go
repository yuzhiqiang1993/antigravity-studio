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
	controlCLIWrapperMarker = "ANTIGRAVITY_STUDIO_CTL_WRAPPER_V1"
	controlSkillDirName     = "antigravity-studio"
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
	lang := "zh-CN"
	if s.Config != nil {
		cfg := s.Config.ReadOnlySnapshot()
		enabled = cfg.IsLocalControlEnabled()
		lang = cfg.Language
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

func controlCLIWrapper() (script, ps string, err error) {
	exe, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if runtime.GOOS == "windows" {
		script = "@echo off\r\nrem " + controlCLIWrapperMarker + "\r\nsetlocal DisableDelayedExpansion\r\npowershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"%~f0.ps1\" %*\r\nexit /b %errorlevel%\r\n"
		psLiteral := "'" + strings.ReplaceAll(exe, "'", "''") + "'"
		ps = "\ufeff# " + controlCLIWrapperMarker + "\n$ErrorActionPreference = 'Stop'\n& " + psLiteral + " ctl @args\nexit $LASTEXITCODE\n"
		return script, ps, nil
	}
	quoted := "'" + strings.ReplaceAll(exe, "'", "'\"'\"'") + "'"
	return fmt.Sprintf("#!/bin/sh\n# %s\nexec %s ctl \"$@\"\n", controlCLIWrapperMarker, quoted), "", nil
}

func controlCLIStatus(path string) string {
	script, ps, err := controlCLIWrapper()
	if err != nil {
		return "blocked"
	}
	data, status := readControlFile(path)
	if status == "blocked" {
		return status
	}
	// 标记只能辨认脚本来源。内容有差异时保留原文件，避免覆盖用户修改。
	if status != "missing" && string(data) != script {
		return "custom"
	}
	if ps != "" {
		companion, state := readControlFile(path + ".ps1")
		if state == "blocked" {
			return state
		}
		if state != "missing" && string(companion) != ps {
			return "custom"
		}
		if status != "missing" && state == "missing" {
			return "outdated"
		}
	}
	if status == "missing" {
		return status
	}
	if _, err := exec.LookPath(path); err != nil {
		return "outdated"
	}
	return "current"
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
	script, ps, err := controlCLIWrapper()
	if err == nil && ps != "" {
		err = store.WriteFileAtomically(target+".ps1", []byte(ps), true)
	}
	if err == nil {
		err = store.WriteFileAtomically(target, []byte(script), true)
	}
	if err == nil && runtime.GOOS != "windows" {
		err = os.Chmod(target, 0o700)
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
		return "& '" + strings.ReplaceAll(cliPath, "'", "''") + "'"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(cliPath, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(cliPath, home)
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

// 引入安装收据前的已知原版 SKILL.md。后续版本按目标保存摘要，手改后不会匹配。
func releasedControlSkill(digest string) bool {
	switch digest {
	case "ee15d65019c148cf67fbfc5af238a2087fbfa911342734d663094318bb63f003", // v1.24.0
		"54149e57cae30b0ebd1ef31ce5aee2e7ab6220d340bee9a9e5a1e6448e5129f7", // v1.25.0
		"1945917c295989432695958ea829bcfd479cf2f108566b1578d1c3668f67bd42", // v1.25.1 (1995932c)
		"faa0472f16ba9079ad8072a2be891b77d1a5c54fe1470d73ea34388aaa70d7af", // v1.26.0
		"4bac72905894d7937634f912c7b78e98f58c188d86a75b19c468fc724a7c773c": // f32223c3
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

func buildControlPromptTemplates(cliCmd string, isEnglish bool) []model.LocalControlPromptTemplate {
	start := "先只读运行 `studioctl status --json`，也可用对应的 Studio MCP 工具。目标不明确时再问我。"
	end := "只改我同意的范围，操作后复查。重启、覆盖、计费测试和公开发送前单独确认。"
	if isEnglish {
		start = "Start with `studioctl status --json` or equivalent Studio MCP tools. Ask only if the target is unclear. "
		end = " Change only what I approve and verify the result. Confirm restarts, overwrites, paid tests and public posts separately."
	}
	var out []model.LocalControlPromptTemplate
	add := func(id, zhTitle, enTitle, zh, en string) {
		title, text := zhTitle, zh
		if isEnglish {
			title, text = enTitle, en
		}
		out = append(out, model.LocalControlPromptTemplate{
			ID: id, Title: title, Prompt: strings.ReplaceAll(start+text+end, "studioctl", cliCmd),
		})
	}
	universalTitle, universalPrompt := "开始使用 Studio", "我本机装了 Antigravity Studio。请先只读运行 `studioctl status --json` 和 `studioctl --help`（也可用对应的 Studio MCP 工具）了解当前状态和可用命令，告诉我现在还缺什么，再问我想先做什么（如接入客户端、登录或排查账号额度、配置多账号独立浏览器与防关联代理、添加第三方模型、调整精灵/主题或排查报错）并帮我完成。只改我同意的范围，操作后复查；重启、覆盖、计费测试和公开发送前单独确认，不要索取密钥。"
	if isEnglish {
		universalTitle = "Get started with Studio"
		universalPrompt = "I have Antigravity Studio installed locally. Start read-only with `studioctl status --json` and `studioctl --help` (or equivalent Studio MCP tools) to check the current setup and commands, tell me what is missing, then ask what I want to do next (connect a client, sign in or check quota, configure isolated multi-account browsers & proxies, add BYOK models, customize the sprite/theme, or troubleshoot) and handle it for me. Change only what I approve and verify the result; confirm restarts, overwrites, paid tests and public posts separately, and never request keys in chat."
	}
	out = append(out, model.LocalControlPromptTemplate{
		ID:     "universal",
		Title:  universalTitle,
		Prompt: strings.ReplaceAll(universalPrompt, "studioctl", cliCmd),
	})
	add("onboarding", "首次接入", "Set up a client",
		"帮我接入正在用的客户端。沿用可用账号或第三方模型，缺登录时帮我打开授权页。接入后等我正常发一条消息，按接入时间用 verify 核对成功记录。",
		"Connect my client. Reuse an available account or provider. If sign-in is needed, open the authorization page for me. After my next message, use verify from the setup time to confirm success.")
	add("models", "找不到模型", "Missing model",
		"运行 `studioctl models list --query NAME --json`（用实际名称替换 NAME），核对来源、启用状态和客户端目录，帮我修好缺的那一步。",
		"Substitute the model name for NAME in `studioctl models list --query NAME --json`, then check its source, visibility and routing. Fix the missing step.")
	add("hud", "接入 HUD 或调整精灵", "Set up HUD or adjust the sprite",
		"运行 `studioctl hud status --json`，检查客户端实际注入和主题支持。按我的要求接入或调整精灵显隐、大小、速度和三阶段阈值。说明哪些设置影响其他客户端。",
		"Run `studioctl hud status --json`. Check injection and theme support. Set up the HUD or adjust sprite visibility, size, speed and growth thresholds as requested. Explain any shared settings.")
	add("failure", "最近一次失败", "Latest failure",
		"运行 `studioctl failure --json`，按实际客户端指定 `--host`，可加 `--id ID` 或 `--model ID` 筛选。核对记录再解释原因和下一步。",
		"Run `studioctl failure --json` with `--host` set to the confirmed client. Filter by request (`--id ID`) or model (`--model ID`) as needed. Verify the match and explain the next step.")
	add("issue", "准备问题反馈", "Draft feedback",
		"用 `studioctl failure --json` 和我核对失败记录。经我同意，用记录的实际 ID 运行 `studioctl issue --id ID --json`，只预览脱敏草稿，不打开链接或提交。",
		"Use `studioctl failure --json` to identify the record with me. With my approval, substitute its ID in `studioctl issue --id ID --json`. Preview the redacted draft only. Do not open links or submit.")
	add("theme", "定制主题", "Customize themes",
		"运行 `studioctl theme list --json`，先列出本机主题，让我选择要应用的主题和范围。",
		"Use `studioctl theme list --json` to list local themes. Ask which theme to apply and where.")
	add("byok", "接第三方模型", "Add BYOK",
		"用 `studioctl byok presets --json` 查看预设，帮我添加服务商和模型。密钥由我在 Studio 本机填写，不要在聊天里索取。",
		"List `studioctl byok presets --json` and add my provider and models. I will enter credentials locally in Studio. Never request keys in chat.")
	add("doctor", "排查连接", "Troubleshoot",
		"先解释本机看到的异常。`studioctl doctor --json` 会联网探测，先问我是否同意，再按结果帮我处理并验证。",
		"Explain local warnings first. Ask before running the network probes in `studioctl doctor --json`, then help me fix and verify the connection.")
	add("verify", "确认消息走了哪个账号", "Verify which account replied",
		"用 `studioctl verify --host HOST --json` 查最近成功的主对话，用实际客户端替换 HOST。区分登录账号、实际执行账号和第三方线路，说明对应时间。",
		"Run `studioctl verify --host HOST --json` for my actual client. Report when the last main chat succeeded and distinguish the signed-in account, serving account and third-party routes.")
	add("account", "有额度却用不了", "Investigate unused quota",
		"从账号列表定位目标，用 `studioctl account check ACCOUNT --json` 检查实际账号，按需指定模型。核对授权、5 小时和周额度、排除名单与冷却，帮我处理原因。",
		"Look up my account and substitute its ID in `studioctl account check ACCOUNT --json`. Check model access, authorization, both quota windows, exclusions and cooldowns. Help me resolve the cause.")
	add("proxy", "给一个账号配代理", "Set a proxy for one account",
		"先核对目标账号和已有线路。帮我给这个账号单独配代理，使用 account proxy set 的 --test 选项，测试通过才保存。不要改全局代理或让我发送密码。",
		"Check the account and its current route. Set a dedicated proxy with account proxy set and --test so failed verification preserves the old route. Leave global settings alone and never request passwords in chat.")
	add("browser", "配多账号独立浏览器", "Set up isolated browsers",
		"运行 `studioctl browser list --json` 和 `studioctl account list --json`，看看本机有哪些浏览器、可用代理端口（local_proxy_hints）和还没绑定的账号，再按代理地区给我一套配置方案（独立浏览器、代理、区域时区/语言、指纹和启动网址；我有现成目录就挂载不复制）。我确认后再动手配，配完核对一遍。",
		"Run `studioctl browser list --json` and `studioctl account list --json` to check installed browsers, reachable proxy ports (local_proxy_hints), and unbound accounts. Propose a per-account setup plan (proxy, region timezone/locale, fingerprint, and startup URLs; mount existing folders without copying if I have them). Wait for my approval before applying, then verify.")
	add("usage", "查费用和响应速度", "Review cost and latency",
		"用 `studioctl usage --json` 查近七天的用量。找出费用高或响应慢的模型，注明样本数、缺失价格和估算范围。",
		"Run `studioctl usage --json` for the last seven days. Identify costly or slow models. Include sample counts, missing prices and the scope of estimates.")
	add("sessions", "找回会话或换端续聊", "Find or continue a conversation",
		"用 `studioctl session list --json` 帮我按标题或项目找会话。换端时先预览目标项目，等我确认再复制会话和附件，保留原件。",
		"Use `studioctl session list --json` to find a conversation by title or project. Preview the destination and wait for approval before copying it with attachments. Keep the original.")
	add("maintenance", "换机前检查备份", "Check backups before migrating",
		"用 `studioctl maintenance --json` 检查已有备份范围。先问我再读取同步目标预览差异。说明哪些数据需要另行迁移，不要执行同步或清理。",
		"Use `studioctl maintenance --json` to check backup coverage. Ask before reading the sync target to preview differences. List what needs separate migration. Do not sync or delete anything.")
	return out
}
