package control

import (
	"cmp"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 预览快照含精灵图和主题自定义内容，控制面只返回能力和偏好。
type hudPetSummary struct {
	Status              string `json:"status"`
	HostThemeMode       string `json:"host_theme_mode,omitempty"`
	Supported           bool   `json:"supported"`
	LightForms          int    `json:"light_forms"`
	DarkForms           int    `json:"dark_forms"`
	ThreeStageSupported bool   `json:"three_stage_supported"`
	StageBasis          string `json:"stage_basis"`
	SizePercent         int    `json:"size_percent"`
	SpeedPercent        int    `json:"speed_percent"`
	Hidden              bool   `json:"hidden"`
}

func summarizeHUDPet(cfg model.ComposerHUDConfig, preview model.HostComposerPetPreview) *hudPetSummary {
	p := &hudPetSummary{
		Status: preview.Status, HostThemeMode: preview.HostThemeMode, Hidden: cfg.HideOctopus,
		SizePercent: cmp.Or(cfg.PetSizeScale, 100), SpeedPercent: cmp.Or(cfg.PetSpeedScale, 100),
		StageBasis: "theme",
	}
	if len(cfg.PetStageThresholds) != 0 {
		p.StageBasis = "context_used_percent"
	}
	if preview.Status != "supported" || preview.Pet == nil {
		return p
	}
	if slot := preview.Pet.Light; slot != nil {
		p.LightForms = 1 + len(slot.Stages)
	}
	if slot := preview.Pet.Dark; slot != nil {
		p.DarkForms = 1 + len(slot.Stages)
	}
	// 跟随系统时无法从配置确定当前窗口的明暗，单侧支持需另行提示。
	forms := max(p.LightForms, p.DarkForms)
	switch p.HostThemeMode {
	case "light":
		forms = p.LightForms
	case "dark":
		forms = p.DarkForms
	}
	p.Supported = forms > 0
	p.ThreeStageSupported = forms >= 3
	return p
}

func resolveCDPHosts(target string) []model.HostType {
	if target == "" || strings.EqualFold(strings.TrimSpace(target), "all") {
		return []model.HostType{model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension}
	}
	if ht := model.NormalizeCoreHostType(target); ht != "" && ht != model.HostTypeCLI {
		return []model.HostType{ht}
	}
	return nil
}

func (s *Server) handleHUDStatus(w http.ResponseWriter, _ *http.Request) {
	s.writeHUDStatus(w, resolveCDPHosts("all"), "hud_status", true, Envelope{})
}

func (s *Server) handleHUDTune(w http.ResponseWriter, r *http.Request) {
	s.updateHUD(w, r, "hud_tune")
}

func (s *Server) handleHUDEnable(w http.ResponseWriter, r *http.Request) {
	s.updateHUD(w, r, "hud_enable")
}

func (s *Server) handleHUDDisable(w http.ResponseWriter, r *http.Request) {
	s.updateHUD(w, r, "hud_disable")
}

func (req enableHUDRequest) tunesPet() bool {
	return req.ResetPet || req.ShowPet != nil || req.PetSize != nil || req.PetSpeed != nil || req.PetStages != nil
}

func applyPetTuning(cfg *model.ComposerHUDConfig, req enableHUDRequest) error {
	if size := req.PetSize; size != nil && *size != 0 && (*size < 75 || *size > 150) {
		return fmt.Errorf("精灵大小需在 75 到 150 之间，100 表示默认")
	}
	if speed := req.PetSpeed; speed != nil && *speed != 0 && (*speed < 50 || *speed > 200) {
		return fmt.Errorf("精灵速度需在 50 到 200 之间，100 表示默认")
	}
	if req.PetStages != nil {
		stages := *req.PetStages
		if len(stages) != 0 && (len(stages) != 2 || stages[0] < 1 || stages[1] > 99 || stages[0] >= stages[1]) {
			return fmt.Errorf("三阶段需要两个递增的上下文使用率分界，范围为 1 到 99，例如 30,70")
		}
	}
	if req.ResetPet {
		cfg.PetSizeScale, cfg.PetSpeedScale, cfg.PetStageThresholds = 0, 0, nil
		cfg.HideOctopus = false
	}
	if req.ShowPet != nil {
		cfg.HideOctopus = !*req.ShowPet
	}
	if req.ShowFileActions != nil {
		cfg.HideFileActions = !*req.ShowFileActions
	}
	if req.PetSize != nil {
		cfg.PetSizeScale = *req.PetSize
	}
	if req.PetSpeed != nil {
		cfg.PetSpeedScale = *req.PetSpeed
	}
	if req.PetStages != nil {
		cfg.PetStageThresholds = append([]int(nil), (*req.PetStages)...)
	}
	return nil
}

func (s *Server) updateHUD(w http.ResponseWriter, r *http.Request, action string) {
	var req enableHUDRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "HUD 请求参数格式无效")
		return
	}
	targets := resolveCDPHosts(req.Host)
	if len(targets) == 0 || (action != "hud_tune" && req.Host == "") {
		writeError(w, http.StatusBadRequest, "INVALID_HOST", "HUD 仅支持 app / ide / vscode(extension) / all")
		return
	}
	if action == "hud_tune" && !req.tunesPet() && !req.tunesNonPetPrefs() {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定至少一项 HUD 精灵、提示词优化、下一句预测、侧栏额度或文件操作偏好")
		return
	}
	cfg, err := s.studioService.GetComposerConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HUD_STATUS_FAILED", "读取 HUD 配置失败")
		return
	}
	if action != "hud_disable" {
		if err := applyPetTuning(&cfg, req); err != nil {
			writeError(w, http.StatusBadRequest, "HUD_PET_INVALID", err.Error())
			return
		}
		if err := applyHUDExtraPrefs(&cfg, req); err != nil {
			writeError(w, http.StatusBadRequest, "HUD_PREF_INVALID", err.Error())
			return
		}
		if req.PetStages != nil && len(*req.PetStages) > 0 {
			pet := summarizeHUDPet(cfg, s.studioService.GetActiveComposerPet())
			if !pet.ThreeStageSupported {
				writeError(w, http.StatusBadRequest, "HUD_PET_INVALID", pet.stageWarning(), pet.stageAction())
				return
			}
		}
	}
	var hosts []model.HostCDPStatus
	if action != "hud_tune" {
		statuses, err := s.studioService.GetHostCDPStatus()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "HUD_STATUS_FAILED", "无法核实目标宿主，未更改 HUD 设置", "运行 studioctl hud status --json 复查")
			return
		}
		hosts = installedHUDHosts(statuses, targets)
		if len(hosts) == 0 {
			writeError(w, http.StatusBadRequest, "INVALID_HOST", "未检测到已安装的目标宿主，未更改 HUD 设置", "运行 studioctl host status --fresh 检查安装状态")
			return
		}
		cfg.AutoInject = action == "hud_enable"
		if cfg.AutoInject && req.OptimizeModel != nil {
			cfg.OptimizeModel = strings.TrimSpace(*req.OptimizeModel)
		}
	}
	if err := s.studioService.SaveComposerConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, "HUD_SAVE_FAILED", "无法保存 HUD 配置，请检查所选模型和配置写入权限")
		return
	}
	var env Envelope
	checkPet := req.tunesPet() && action != "hud_disable"
	if checkPet && !slices.Contains(targets, model.HostTypeApp) {
		env.Warnings = append(env.Warnings, "精灵偏好已保存，输入框精灵仅支持 Antigravity App")
		env.NextActions = append(env.NextActions, "运行 studioctl hud status --json 检查 App 注入和主题状态")
	} else if action == "hud_tune" && !req.tunesNonPetPrefs() {
		targets = []model.HostType{model.HostTypeApp}
	}
	if action != "hud_tune" {
		s.toggleHUDInjection(&env, targets, hosts, cfg.AutoInject)
		checkPet = checkPet || cfg.AutoInject && slices.Contains(targets, model.HostTypeApp)
	}
	service.EmitExternalControlAction(s.studioService, action, "外部 AI 已保存 Composer HUD 设置", "")
	s.writeHUDStatus(w, targets, action, checkPet, env)
}

func installedHUDHosts(statuses []model.HostCDPStatus, targets []model.HostType) []model.HostCDPStatus {
	var hosts []model.HostCDPStatus
	for _, st := range statuses {
		st.HostType = model.NormalizeCoreHostType(st.HostType)
		if (st.IsInstalled || st.IsInjected) && slices.Contains(targets, st.HostType) {
			hosts = append(hosts, st)
		}
	}
	return hosts
}

func (s *Server) toggleHUDInjection(env *Envelope, targets []model.HostType, hosts []model.HostCDPStatus, enable bool) {
	target := "all"
	if len(targets) == 1 {
		target = targets[0]
		env.Warnings = append(env.Warnings, "HUD 自动注入开关全局共享，本次即时操作仅针对"+model.HostDisplayName(target))
	}
	if !enable {
		if err := s.studioService.StopHostComposer(target); err != nil {
			env.Warnings = append(env.Warnings, "已保存关闭设置，卸载 HUD 时出错")
			env.NextActions = append(env.NextActions, "运行 studioctl hud status --json 复查是否仍有注入")
		}
		return
	}
	for _, st := range hosts {
		if st.HostType != model.HostTypeApp && !st.ArgvConfigured {
			if err := s.studioService.EnableHostCDPDebug(st.HostType); err != nil {
				env.Warnings = append(env.Warnings, model.HostDisplayName(st.HostType)+" 调试端口配置写入失败")
				env.NextActions = append(env.NextActions, "检查调试配置写入权限后重试 studioctl hud enable --host "+st.HostType)
			}
		}
	}
	if err := s.studioService.InjectHostComposer(target); err != nil {
		env.Warnings = append(env.Warnings, "已保存自动注入设置，本次 HUD 注入遇到错误")
		env.NextActions = append(env.NextActions, "打开目标宿主的会话输入框后运行 studioctl hud status --json 复查")
	}
}

func (s *Server) writeHUDStatus(w http.ResponseWriter, targets []model.HostType, action string, checkPet bool, env Envelope) {
	cfg, err := s.studioService.GetComposerConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HUD_STATUS_FAILED", "无法复核 HUD 配置", "运行 studioctl hud status --json 重试")
		return
	}
	out := hudResponse{Config: cfg, Pet: summarizeHUDPet(cfg, s.studioService.GetActiveComposerPet())}
	env.OK = true
	status := http.StatusOK
	hosts, err := s.studioService.GetHostCDPStatus()
	if err != nil {
		if action == "hud_status" {
			status = http.StatusInternalServerError
			env.OK, env.ErrorCode, env.Error = false, "HUD_STATUS_FAILED", "读取 HUD 注入状态失败"
		}
		env.Warnings = append(env.Warnings, "无法确认宿主 HUD 注入状态")
		env.NextActions = append(env.NextActions, "运行 studioctl hud status --json 重试")
	} else {
		out.Hosts = safeHUDHosts(hosts)
		out.addHostHints(&env, targets, action, checkPet)
	}
	if checkPet {
		out.Pet.addHints(&env)
	}
	env.Data = responseData(out)
	writeEnvelope(w, status, env)
}

var cdpMethodPrefixRe = regexp.MustCompile(`\b((?:Page|Runtime|Target|Browser|DOM|Network|Emulation)\.[A-Za-z][A-Za-z0-9]*)\b`)

func sanitizeHUDHostError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	method := ""
	if match := cdpMethodPrefixRe.FindStringSubmatch(trimmed); len(match) == 2 {
		method = match[1]
	}
	lower := strings.ToLower(trimmed)
	reason := ""
	switch {
	case strings.Contains(lower, "deadline exceeded"), strings.Contains(lower, "i/o timeout"), strings.Contains(lower, "timed out"), strings.Contains(lower, "timeout"):
		reason = "context deadline exceeded"
	case strings.Contains(lower, "context canceled"), strings.Contains(lower, "context cancelled"):
		reason = "context canceled"
	case strings.Contains(lower, "connection refused"):
		reason = "connection refused"
	case strings.Contains(lower, "target closed"), strings.Contains(lower, "no such target"), strings.Contains(lower, "session closed"), strings.Contains(lower, "detached"):
		reason = "target closed"
	case strings.Contains(lower, "connection reset"), strings.Contains(lower, "broken pipe"), strings.Contains(lower, "unexpected eof"), strings.Contains(lower, "use of closed network connection"):
		reason = "connection closed"
	case strings.Contains(lower, "permission denied"), strings.Contains(lower, "access is denied"):
		reason = "permission denied"
	case strings.Contains(lower, "no such file or directory"), strings.Contains(lower, "cannot find the file"):
		reason = "file not found"
	case strings.Contains(lower, "websocket"), strings.Contains(lower, "bad handshake"):
		reason = "cdp websocket error"
	}
	switch {
	case method != "" && reason != "":
		return method + ": " + reason
	case method != "":
		return method + ": 宿主调试或注入异常"
	case reason != "":
		return "宿主调试或注入异常 (" + reason + ")"
	default:
		return "宿主调试或注入异常"
	}
}

func safeHUDHosts(hosts []model.HostCDPStatus) []model.HostCDPStatus {
	out := make([]model.HostCDPStatus, 0, len(hosts))
	for _, st := range hosts {
		// argv 路径和底层错误可能含本机目录、WebSocket 地址等信息，仅保留白名单脱敏原因。
		st.ArgvPath = ""
		st.LastError = sanitizeHUDHostError(st.LastError)
		out = append(out, st)
	}
	return out
}

func (out *hudResponse) addHostHints(env *Envelope, targets []model.HostType, action string, checkPet bool) {
	hosts := installedHUDHosts(out.Hosts, targets)
	if (action == "hud_enable" && !out.Config.AutoInject) || (action == "hud_disable" && out.Config.AutoInject) {
		env.Warnings = append(env.Warnings, "复查时 HUD 自动注入开关与请求不一致")
		env.NextActions = append(env.NextActions, "运行 studioctl hud status --json 确认当前设置")
	}
	if len(hosts) == 0 {
		env.Warnings = append(env.Warnings, "未检测到目标宿主，无法确认 HUD 注入状态")
		env.NextActions = append(env.NextActions, "运行 studioctl host status --fresh 检查目标宿主安装状态")
		return
	}
	if checkPet && len(targets) > 1 && !slices.ContainsFunc(hosts, func(st model.HostCDPStatus) bool { return st.HostType == model.HostTypeApp }) {
		env.Warnings = append(env.Warnings, "未检测到 Antigravity App，其他宿主不显示输入框精灵")
		env.NextActions = append(env.NextActions, "运行 studioctl host status --fresh 检查 App 安装状态")
	}
	pending := []string{}
	for _, st := range hosts {
		ht, name := st.HostType, model.HostDisplayName(st.HostType)
		if action == "hud_disable" {
			if st.IsInjected {
				env.Warnings = append(env.Warnings, name+" 仍有 HUD 注入，尚未卸载完成")
				env.NextActions = append(env.NextActions, "复查后如仍需卸载，运行 studioctl hud disable --host "+ht)
			}
			continue
		}
		if st.IsInjected {
			if !out.Config.AutoInject {
				env.Warnings = append(env.Warnings, name+" 仍有 HUD 注入，自动注入开关已关闭")
				env.NextActions = append(env.NextActions, "如需卸载当前注入，运行 studioctl hud disable --host "+ht)
			}
			if st.InjectedCount < st.TargetCount {
				env.Warnings = append(env.Warnings, fmt.Sprintf("%s 仅 %d/%d 个目标已注入 HUD", name, st.InjectedCount, st.TargetCount))
				env.NextActions = append(env.NextActions, "打开未注入的会话输入框后运行 studioctl hud status --json 复查")
			}
			continue
		}
		switch {
		case !out.Config.AutoInject:
			env.Warnings = append(env.Warnings, name+" 未注入 HUD，自动注入已关闭")
			env.NextActions = append(env.NextActions, "如需显示，运行 studioctl hud enable --host "+ht)
		case !st.IsRunning && !st.NeedsRestart:
			env.Warnings = append(env.Warnings, name+" 未运行，HUD 尚未注入")
			env.NextActions = append(env.NextActions, "通过 Studio 启动宿主并打开会话输入框，命令为 studioctl host start "+ht)
		case st.NeedsRestart || (!st.DebugEnabled && st.DebugPort == 0 && (ht == model.HostTypeApp || st.ArgvConfigured)):
			pending = append(pending, ht)
			env.Warnings = append(env.Warnings, name+" 调试端口未就绪，HUD 尚未注入")
			env.NextActions = append(env.NextActions, "请用户保存工作并确认后通过 Studio 重启，命令为 studioctl host restart "+ht+" --confirm")
		case !st.DebugEnabled && st.DebugPort == 0:
			env.Warnings = append(env.Warnings, name+" 调试端口未配置，HUD 尚未注入")
			env.NextActions = append(env.NextActions, "检查调试配置写入权限后重试 studioctl hud enable --host "+ht)
		default:
			env.Warnings = append(env.Warnings, name+" 调试端口已就绪，尚未确认 HUD 注入")
			env.NextActions = append(env.NextActions, "打开 "+name+" 的会话输入框后运行 studioctl hud status --json 复查")
		}
	}
	if len(pending) > 0 || action == "hud_enable" {
		out.PendingRestart = &pending
	}
}

func (p *hudPetSummary) stageWarning() string {
	reason := "按上下文使用率切换三阶段需要主题提供至少 3 种形态"
	if !p.Supported {
		return p.unavailableReason() + "，" + reason
	}
	return fmt.Sprintf("%s，当前浅色 %d 种、深色 %d 种", reason, p.LightForms, p.DarkForms)
}

func (p *hudPetSummary) unavailableReason() string {
	switch p.Status {
	case "discovery_disabled":
		return "App 主题插件发现已关闭，无法加载精灵"
	case "no_theme":
		return "未检测到 App 当前激活的插件主题"
	case "no_pet":
		return "当前 App 主题未提供可用精灵"
	default:
		return "当前 App 明暗模式下没有可用的主题精灵"
	}
}

func (p *hudPetSummary) stageAction() string {
	if p.Status == "discovery_disabled" {
		return "在 Studio 开启 App 主题插件发现，再运行 studioctl hud status --json 检查形态数"
	}
	return "在 App 选择当前模式下至少有 3 种精灵形态的主题，运行 studioctl hud status --json 复查"
}

func (p *hudPetSummary) addHints(env *Envelope) {
	if p.Hidden {
		env.Warnings = append(env.Warnings, "App 输入框精灵已设为隐藏")
		env.NextActions = append(env.NextActions, "如需显示精灵，运行 studioctl hud tune --show")
	}
	switch {
	case !p.Supported:
		env.Warnings = append(env.Warnings, p.unavailableReason())
		if p.Status == "discovery_disabled" {
			env.NextActions = append(env.NextActions, p.stageAction())
		} else {
			env.NextActions = append(env.NextActions, "在 App 激活带精灵的主题后运行 studioctl hud status --json 复查")
		}
	case p.StageBasis == "context_used_percent" && !p.ThreeStageSupported:
		env.Warnings = append(env.Warnings, p.stageWarning())
		env.NextActions = append(env.NextActions, p.stageAction())
	case p.HostThemeMode == "system" && (min(p.LightForms, p.DarkForms) == 0 || (p.StageBasis == "context_used_percent" && min(p.LightForms, p.DarkForms) < 3)):
		env.Warnings = append(env.Warnings, fmt.Sprintf("App 跟随系统，浅色有 %d 种形态、深色有 %d 种，精灵可用性取决于当前模式", p.LightForms, p.DarkForms))
		env.NextActions = append(env.NextActions, "确认 App 当前明暗模式，并为该模式选择提供所需形态的主题")
	}
}
