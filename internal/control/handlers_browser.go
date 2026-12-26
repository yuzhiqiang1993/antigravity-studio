package control

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (s *Server) resolveBrowserAccountID(rawTarget string) (string, error) {
	trimmed := strings.TrimSpace(rawTarget)
	if trimmed == "" {
		return "", nil
	}
	for _, acc := range s.studioService.GetAccounts() {
		if acc.ID == trimmed || strings.EqualFold(strings.TrimSpace(acc.Profile.Email), trimmed) {
			return acc.ID, nil
		}
	}
	return "", fmt.Errorf("未找到账号 %q，请先运行 studioctl account list --json 核对账号 ID 或邮箱", trimmed)
}

func (s *Server) handleBrowserList(w http.ResponseWriter, _ *http.Request) {
	snap := s.studioService.ListBrowserEnvironment()
	var warnings []string
	for _, mp := range snap.ManagedProfiles {
		if mp.EffectiveProxyStatus != model.BrowserProxyStatusOK && mp.EffectiveProxyStatus != model.BrowserProxyStatusSystem {
			warnings = append(warnings, fmt.Sprintf("环境 %s(%s) 代理异常：%s", mp.Name, mp.ID, mp.EffectiveProxyNote))
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:       true,
		Data:     responseData(snap),
		Warnings: warnings,
	})
}

func (s *Server) handleBrowserDefaultSet(w http.ResponseWriter, r *http.Request) {
	var target model.BrowserLaunchTarget
	if err := decodeJSONBody(w, r, &target); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "无效的浏览器目标参数")
		return
	}
	if err := s.studioService.SetDefaultExternalBrowser(target); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_DEFAULT_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_default", "外部 AI 已更新全局默认外链浏览器", string(target.Mode))
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(s.studioService.ListBrowserEnvironment())})
}

func (s *Server) handleBrowserBind(w http.ResponseWriter, r *http.Request) {
	var req browserBindRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Target) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要绑定的账号 target（ID 或邮箱）及目标浏览器模式 mode")
		return
	}
	accID, err := s.resolveBrowserAccountID(req.Target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_NOT_FOUND", err.Error())
		return
	}
	target := model.BrowserLaunchTarget{
		Mode:             req.Mode,
		ProfileID:        req.ProfileID,
		BrowserID:        req.BrowserID,
		ProfileDirectory: req.ProfileDirectory,
	}
	if err := s.studioService.BindAccountBrowserProfile(accID, target); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_BIND_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_bind", "外部 AI 已更新账号的浏览器绑定", accID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(s.studioService.ListBrowserEnvironment())})
}

func (s *Server) handleBrowserProfileCreate(w http.ResponseWriter, r *http.Request) {
	var req browserProfileCreateRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.BrowserID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供环境名称 name 和浏览器标识 browser_id（如 chrome / edge / brave）")
		return
	}
	bindAccID, err := s.resolveBrowserAccountID(req.BindAccount)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_NOT_FOUND", err.Error())
		return
	}
	tzMode, tz, lang := req.TimezoneMode, req.Timezone, req.Language
	if strings.TrimSpace(req.Region) != "" {
		preset, rErr := model.ResolveBrowserRegionPreset(req.Region)
		if rErr != nil {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", rErr.Error())
			return
		}
		if strings.TrimSpace(tzMode) == "" || strings.EqualFold(strings.TrimSpace(tzMode), model.BrowserTimezoneModeAuto) {
			tzMode = model.BrowserTimezoneModeCustom
		}
		if strings.TrimSpace(tz) == "" {
			tz = preset.Timezone
		}
		if strings.TrimSpace(lang) == "" {
			lang = preset.Language
		}
	}
	created, err := s.studioService.CreateManagedBrowserProfile(model.CreateManagedBrowserProfileRequest{
		Name:                req.Name,
		BrowserID:           req.BrowserID,
		ProxyMode:           req.ProxyMode,
		CustomProxy:         req.CustomProxy,
		TimezoneMode:        tzMode,
		Timezone:            tz,
		Language:            lang,
		FingerprintMode:     req.FingerprintMode,
		FingerprintSeed:     req.FingerprintSeed,
		FingerprintOverride: req.FingerprintOverride,
		ExtraArgs:           req.ExtraArgs,
		DirectoryPath:       req.DirectoryPath,
		Note:                req.Note,
		BindAccountID:       bindAccID,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_CREATE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_profile_create", fmt.Sprintf("外部 AI 已创建浏览器环境 %s", created.Name), created.ID)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(created),
		NextActions: []string{"运行 studioctl browser list --json 核对 effective_proxy_status 与 effective_timezone"},
	})
}

func (s *Server) handleBrowserProfileUpdate(w http.ResponseWriter, r *http.Request) {
	var req browserProfileUpdateRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要更新的托管环境 id（或已绑定账号邮箱/ID）")
		return
	}
	snap := s.studioService.ListBrowserEnvironment()
	existing, ok := s.resolveManagedProfileTarget(snap, strings.TrimSpace(req.ID))
	if !ok {
		writeError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", fmt.Sprintf("未找到托管环境 %q", req.ID))
		return
	}
	merged, err := s.mergeBrowserProfileUpdate(existing, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	updated, err := s.studioService.UpdateManagedBrowserProfile(merged)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_UPDATE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_profile_update", fmt.Sprintf("外部 AI 已更新浏览器环境 %s", updated.Name), updated.ID)
	var warnings []string
	if existing.IsRunning {
		warnings = append(warnings, "该环境窗口正在运行，新的代理或指纹配置将在关闭并重新打开浏览器后生效")
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(updated), Warnings: warnings})
}

func (s *Server) resolveManagedProfileTarget(
	snap model.BrowserEnvironmentSnapshot,
	rawTarget string,
) (model.ManagedBrowserProfileView, bool) {
	if found, ok := findManagedProfileView(snap.ManagedProfiles, rawTarget); ok {
		return found, true
	}
	if accID, err := s.resolveBrowserAccountID(rawTarget); err == nil && accID != "" {
		if bound, ok := snap.AccountBindings[accID]; ok && bound.Mode == model.BrowserTargetManagedProfile {
			return findManagedProfileView(snap.ManagedProfiles, bound.ProfileID)
		}
	}
	return model.ManagedBrowserProfileView{}, false
}

func (s *Server) mergeBrowserProfileUpdate(
	cur model.ManagedBrowserProfileView,
	req browserProfileUpdateRequest,
) (model.UpdateManagedBrowserProfileRequest, error) {
	out := model.UpdateManagedBrowserProfileRequest{
		ID:                  cur.ID,
		BrowserID:           strings.TrimSpace(req.BrowserID),
		Name:                cur.Name,
		ProxyMode:           cur.ProxyMode,
		CustomProxy:         cur.CustomProxy,
		TimezoneMode:        cur.TimezoneMode,
		Timezone:            cur.Timezone,
		Language:            cur.Language,
		FingerprintMode:     cur.FingerprintMode,
		FingerprintSeed:     cur.FingerprintSeed,
		FingerprintOverride: cur.FingerprintOverride,
		ExtraArgs:           cur.ExtraArgs,
		Note:                cur.Note,
		UpdateBinding:       req.UpdateBinding,
	}
	if strings.TrimSpace(req.Name) != "" {
		out.Name = strings.TrimSpace(req.Name)
	}
	if strings.TrimSpace(req.ProxyMode) != "" {
		out.ProxyMode = req.ProxyMode
	}
	if req.CustomProxy != nil {
		out.CustomProxy = req.CustomProxy
	}
	if strings.TrimSpace(req.Region) != "" {
		preset, err := model.ResolveBrowserRegionPreset(req.Region)
		if err != nil {
			return model.UpdateManagedBrowserProfileRequest{}, err
		}
		out.TimezoneMode = model.BrowserTimezoneModeCustom
		out.Timezone = preset.Timezone
		out.Language = preset.Language
	}
	if strings.TrimSpace(req.TimezoneMode) != "" {
		out.TimezoneMode = req.TimezoneMode
	}
	if req.Timezone != nil {
		out.Timezone = *req.Timezone
	}
	if req.Language != nil {
		out.Language = *req.Language
	}
	if strings.TrimSpace(req.FingerprintMode) != "" {
		out.FingerprintMode = req.FingerprintMode
	}
	if req.FingerprintSeed != nil {
		out.FingerprintSeed = *req.FingerprintSeed
	}
	if req.ResetFingerprintOverride {
		out.FingerprintOverride = nil
		if req.FingerprintSeed == nil {
			out.FingerprintSeed = ""
		}
	} else if req.FingerprintOverride != nil {
		out.FingerprintOverride = mergeFingerprintOverridePatch(out.FingerprintOverride, req.FingerprintOverride)
	}
	if req.ExtraArgs != nil {
		out.ExtraArgs = *req.ExtraArgs
	}
	if req.Note != nil {
		out.Note = *req.Note
	}
	if req.UpdateBinding && strings.TrimSpace(req.BindAccount) != "" {
		accID, err := s.resolveBrowserAccountID(req.BindAccount)
		if err != nil {
			return model.UpdateManagedBrowserProfileRequest{}, err
		}
		out.BindAccountID = accID
	}
	return out, nil
}

func mergeFingerprintOverridePatch(
	cur *model.BrowserFingerprintOverride,
	patch *model.BrowserFingerprintOverride,
) *model.BrowserFingerprintOverride {
	if patch == nil {
		return cur
	}
	// 全零值空对象 {} 表示显式清空硬件覆写，回到自动派生。
	if patch.HardwareConcurrency == 0 && patch.DeviceMemory == 0 &&
		strings.TrimSpace(patch.WebGLVendor) == "" && strings.TrimSpace(patch.WebGLRenderer) == "" &&
		patch.WindowWidth == 0 && patch.WindowHeight == 0 {
		return nil
	}
	var merged model.BrowserFingerprintOverride
	if cur != nil {
		merged = *cur
	}
	if patch.HardwareConcurrency != 0 {
		merged.HardwareConcurrency = patch.HardwareConcurrency
	}
	if patch.DeviceMemory != 0 {
		merged.DeviceMemory = patch.DeviceMemory
	}
	if strings.TrimSpace(patch.WebGLVendor) != "" {
		merged.WebGLVendor = strings.TrimSpace(patch.WebGLVendor)
	}
	if strings.TrimSpace(patch.WebGLRenderer) != "" {
		merged.WebGLRenderer = strings.TrimSpace(patch.WebGLRenderer)
		// 仅更换显卡型号而未显式给 vendor 时清空旧 vendor，交由预设自动匹配。
		if strings.TrimSpace(patch.WebGLVendor) == "" {
			merged.WebGLVendor = ""
		}
	}
	if patch.WindowWidth != 0 {
		merged.WindowWidth = patch.WindowWidth
	}
	if patch.WindowHeight != 0 {
		merged.WindowHeight = patch.WindowHeight
	}
	return &merged
}

func findManagedProfileView(list []model.ManagedBrowserProfileView, id string) (model.ManagedBrowserProfileView, bool) {
	for _, item := range list {
		if item.ID == id {
			return item, true
		}
	}
	return model.ManagedBrowserProfileView{}, false
}

func (s *Server) handleBrowserProfileDelete(w http.ResponseWriter, r *http.Request) {
	var req browserProfileDeleteRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ProfileID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要删除的 profile_id（或已绑定账号邮箱/ID）")
		return
	}
	snap := s.studioService.ListBrowserEnvironment()
	target, ok := s.resolveManagedProfileTarget(snap, strings.TrimSpace(req.ProfileID))
	if !ok {
		writeError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", fmt.Sprintf("未找到托管环境 %q", req.ProfileID))
		return
	}
	if !req.Confirm {
		scopeDesc := "托管目录将被同步从磁盘删除"
		if target.IsExternalDir {
			scopeDesc = "属于外部挂载目录，仅移除 Studio 引用，不删除原磁盘目录"
		}
		writeError(
			w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			fmt.Sprintf("即将移除浏览器环境「%s」(%s)，%s；请向用户确认后传入 confirm=true", target.Name, target.ID, scopeDesc),
			fmt.Sprintf("确认后运行: studioctl browser delete %s --confirm --json", target.ID),
		)
		return
	}
	if err := s.studioService.DeleteManagedBrowserProfile(target.ID); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_DELETE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_profile_delete", fmt.Sprintf("外部 AI 已移除浏览器环境 %s", target.Name), target.ID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(map[string]string{"deleted_profile_id": target.ID})})
}

func (s *Server) handleBrowserProfileClose(w http.ResponseWriter, r *http.Request) {
	var req browserProfileCloseRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "无效的关闭参数")
		return
	}
	if req.All {
		closed, err := s.studioService.CloseAllManagedBrowserProfiles()
		if err != nil {
			writeError(w, http.StatusBadRequest, "BROWSER_CLOSE_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "browser_profile_close", fmt.Sprintf("外部 AI 已关闭全部 %d 个浏览器实例", closed), "")
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(browserCloseResponse{ClosedCount: closed})})
		return
	}
	if strings.TrimSpace(req.ProfileID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供 profile_id（或已绑定账号邮箱/ID），或设置 all=true")
		return
	}
	snap := s.studioService.ListBrowserEnvironment()
	target, ok := s.resolveManagedProfileTarget(snap, strings.TrimSpace(req.ProfileID))
	if !ok {
		writeError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", fmt.Sprintf("未找到托管环境 %q", req.ProfileID))
		return
	}
	if err := s.studioService.CloseManagedBrowserProfile(target.ID); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_CLOSE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_profile_close", fmt.Sprintf("外部 AI 已关闭浏览器环境 %s", target.Name), target.ID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(browserCloseResponse{ProfileID: target.ID, ClosedCount: 1})})
}

func (s *Server) handleBrowserProfileClearCache(w http.ResponseWriter, r *http.Request) {
	var req browserProfileClearCacheRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ProfileID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要清理缓存的 profile_id（或已绑定账号邮箱/ID）")
		return
	}
	snap := s.studioService.ListBrowserEnvironment()
	target, ok := s.resolveManagedProfileTarget(snap, strings.TrimSpace(req.ProfileID))
	if !ok {
		writeError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", fmt.Sprintf("未找到托管环境 %q", req.ProfileID))
		return
	}
	freed, err := s.studioService.ClearManagedBrowserProfileCache(target.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_CLEAR_CACHE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_profile_clear_cache", fmt.Sprintf("外部 AI 已清理浏览器环境 %s 缓存（已保留登录态）", target.Name), target.ID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(browserClearCacheResponse{ProfileID: target.ID, FreedBytes: freed})})
}

func (s *Server) handleBrowserCustomAdd(w http.ResponseWriter, r *http.Request) {
	var req model.AddCustomBrowserRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.ExecutablePath) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供浏览器名称 name 和可执行文件路径 executable_path")
		return
	}
	entry, err := s.studioService.AddCustomBrowser(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_CUSTOM_ADD_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_custom_add", fmt.Sprintf("外部 AI 已登记自定义浏览器 %s", entry.Name), entry.ID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(entry)})
}

func (s *Server) handleBrowserCustomRemove(w http.ResponseWriter, r *http.Request) {
	var req browserCustomRemoveRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.BrowserID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要移除的自定义浏览器 browser_id")
		return
	}
	if err := s.studioService.RemoveCustomBrowser(strings.TrimSpace(req.BrowserID)); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_CUSTOM_REMOVE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_custom_remove", fmt.Sprintf("外部 AI 已移除自定义浏览器 %s", req.BrowserID), req.BrowserID)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(map[string]string{"removed_browser_id": strings.TrimSpace(req.BrowserID)})})
}

func (s *Server) handleBrowserOpen(w http.ResponseWriter, r *http.Request) {
	var req browserOpenRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "无效的打开链接参数")
		return
	}
	accID, err := s.resolveBrowserAccountID(req.Target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ACCOUNT_NOT_FOUND", err.Error())
		return
	}
	rawURLs := make([]string, 0, len(req.URLs)+1)
	if trimmed := strings.TrimSpace(req.URL); trimmed != "" {
		rawURLs = append(rawURLs, trimmed)
	}
	rawURLs = append(rawURLs, req.URLs...)
	var res model.ExternalURLOpenResult
	if len(rawURLs) == 0 {
		res, err = s.studioService.LaunchBrowserProfileSession(accID, req.OverrideTarget, "")
	} else {
		urls, normErr := model.NormalizeBrowserLaunchURLs(rawURLs)
		if normErr != nil {
			writeError(w, http.StatusBadRequest, "INVALID_REQUEST", normErr.Error())
			return
		}
		res, err = s.studioService.OpenExternalURLsForAccount(urls, accID, req.OverrideTarget)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_OPEN_BLOCKED", err.Error())
		return
	}
	var warnings []string
	if res.UsedFallback {
		warnings = append(warnings, "原配置不可用已回退系统默认浏览器: "+res.FallbackReason)
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(res), Warnings: warnings})
}

func (s *Server) handleBrowserRootSet(w http.ResponseWriter, r *http.Request) {
	var req browserRootRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "无效的存储目录参数")
		return
	}
	dir := strings.TrimSpace(req.Dir)
	if req.Reset {
		dir = ""
	}
	if err := s.studioService.SetBrowserProfilesRootDir(dir); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_ROOT_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_root", "外部 AI 已更新独立浏览器 Profile 存储目录", dir)
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(s.studioService.ListBrowserEnvironment())})
}

func (s *Server) handleBrowserLaunchURLsSet(w http.ResponseWriter, r *http.Request) {
	var req browserLaunchURLsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "无效的启动网址参数")
		return
	}
	urls := req.URLs
	if req.Reset {
		urls = nil
	}
	if err := s.studioService.SetBrowserLaunchURLs(urls); err != nil {
		writeError(w, http.StatusBadRequest, "BROWSER_LAUNCH_URLS_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "browser_launch_urls", "外部 AI 已更新浏览器启动默认打开网址", "")
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(s.studioService.ListBrowserEnvironment())})
}
