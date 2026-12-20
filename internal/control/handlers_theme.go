package control

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (s *Server) handleThemesList(w http.ResponseWriter, _ *http.Request) {
	cfg := s.studioService.GetConfig()
	catalog := s.studioService.ListThemes()
	// 控制面输出面向外部 AI 与 CLI，剥离 base64 内联封面避免污染上下文窗口。
	for i := range catalog.Packs {
		catalog.Packs[i].CoverDataURL = ""
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: responseData(themesListResponse{
			ThemeMode:    cfg.ThemeMode,
			ThemePalette: cfg.ThemePalette,
			ThemeProfile: cfg.ThemeProfile,
			Catalog:      catalog,
		}),
		Warnings: catalog.Warnings,
	})
}

func (s *Server) handleThemesCommunityList(w http.ResponseWriter, r *http.Request) {
	force := strings.EqualFold(r.URL.Query().Get("force"), "true") || r.URL.Query().Get("force") == "1"
	catalog := s.studioService.ListCommunityThemes(force)
	var warnings []string
	if strings.TrimSpace(catalog.Error) != "" {
		warnings = append(warnings, catalog.Error)
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:       len(catalog.Themes) > 0 || strings.TrimSpace(catalog.Error) == "",
		Data:     responseData(catalog),
		Warnings: warnings,
		Error:    catalog.Error,
	})
}

func (s *Server) handleThemesCommunityInstall(w http.ResponseWriter, r *http.Request) {
	var req themeCommunityInstallRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ThemeID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供社区主题 ID 或唯一 UID（如 yuzhiqiang1993/sakura-washi）")
		return
	}
	mode, ok := normalizeHostActivateMode(req.Mode)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "mode 仅支持留空、light 或 dark")
		return
	}
	installed, err := s.studioService.InstallCommunityTheme(strings.TrimSpace(req.ThemeID))
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_COMMUNITY_INSTALL_FAILED", err.Error())
		return
	}
	out := themeInstallResponse{ThemePackActionResult: installed}
	var nextActions []string
	if req.Activate {
		act, actErr := s.studioService.ActivateHostTheme(model.ThemeSourceAntigravityPlugin, installed.PackID, mode)
		if actErr != nil {
			out.Warnings = append(out.Warnings, "安装成功但自动激活宿主主题失败: "+actErr.Error())
		} else {
			out.Activated = &act
			nextActions = append(nextActions, hostThemeReloadHint(act.DisplayName, act.PackID))
		}
	} else {
		nextActions = append(nextActions, fmt.Sprintf("可运行 studioctl theme activate %s 立即设为 Antigravity 宿主当前主题", installed.PackID))
	}
	service.EmitExternalControlAction(s.studioService, "theme_community_install", fmt.Sprintf("外部 AI 已安装社区主题 %s", installed.PackID), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(out),
		Warnings:    out.Warnings,
		NextActions: nextActions,
	})
}

func (s *Server) handleThemesActivateHost(w http.ResponseWriter, r *http.Request) {
	var req themeActivateHostRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.PackID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要激活的主题 pack_id")
		return
	}
	mode, ok := normalizeHostActivateMode(req.Mode)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "mode 仅支持留空、light 或 dark")
		return
	}
	packID := strings.TrimSpace(req.PackID)
	source := resolveThemeSourceForActivate(s.studioService, req.Source, packID)
	res, err := s.studioService.ActivateHostTheme(source, packID, mode)
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_ACTIVATE_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "theme_activate_host", fmt.Sprintf("外部 AI 已切换 Antigravity 宿主主题为 %s", res.PackID), res.AppliedThemeMode)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(res),
		NextActions: []string{hostThemeReloadHint(res.DisplayName, res.PackID)},
	})
}

func (s *Server) handleThemesSaveDraft(w http.ResponseWriter, r *http.Request) {
	var req model.SaveThemePackDraftRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.PackID) == "" || len(req.Variants) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供有效的主题草稿 JSON（至少包含 pack_id 与 1 个 variants 变体）")
		return
	}
	if strings.TrimSpace(req.Target) == "" {
		req.Target = model.ThemeSourceAntigravityPlugin
	}
	res, err := s.studioService.SaveThemePackDraft(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_SAVE_FAILED", err.Error())
		return
	}
	out := themeInstallResponse{ThemePackActionResult: res}
	var nextActions []string
	if req.Apply && strings.EqualFold(strings.TrimSpace(req.Target), model.ThemeSourceAntigravityPlugin) {
		preferredMode := resolveDraftPreferredMode(req)
		act, actErr := s.studioService.ActivateHostTheme(model.ThemeSourceAntigravityPlugin, res.PackID, preferredMode)
		if actErr != nil {
			out.Warnings = append(out.Warnings, "主题已保存，但自动激活宿主主题失败: "+actErr.Error())
		} else {
			out.Activated = &act
			nextActions = append(nextActions, hostThemeReloadHint(act.DisplayName, act.PackID))
		}
	}
	service.EmitExternalControlAction(s.studioService, "theme_save", fmt.Sprintf("外部 AI 已保存自定义主题 %s", res.PackID), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(out),
		Warnings:    out.Warnings,
		NextActions: nextActions,
	})
}

func (s *Server) handleThemesValidate(w http.ResponseWriter, r *http.Request) {
	var req themePathRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要校验的主题目录或 .agtheme 文件路径")
		return
	}
	report := s.studioService.ValidateThemePath(req.Path)
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:       report.Valid,
		Data:     responseData(report),
		Warnings: report.Warnings,
		Error:    strings.Join(report.Errors, "; "),
	})
}

func (s *Server) handleThemesInstall(w http.ResponseWriter, r *http.Request) {
	var req themeInstallRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供要安装的主题目录或 .agtheme 文件路径")
		return
	}
	mode, ok := normalizeHostActivateMode(req.Mode)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "mode 仅支持留空、light 或 dark")
		return
	}
	target := strings.ToLower(strings.TrimSpace(req.Target))
	installToHost := target == "host" || target == model.ThemeSourceAntigravityPlugin || req.Activate

	var (
		res model.ThemePackActionResult
		err error
	)
	if installToHost {
		res, err = s.studioService.InstallHostThemeFromPath(req.Path)
	} else {
		res, err = s.studioService.InstallThemeFromPath(req.Path)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_INSTALL_FAILED", err.Error())
		return
	}

	out := themeInstallResponse{ThemePackActionResult: res}
	var nextActions []string
	if req.Activate {
		act, actErr := s.studioService.ActivateHostTheme(model.ThemeSourceAntigravityPlugin, res.PackID, mode)
		if actErr != nil {
			out.Warnings = append(out.Warnings, "安装成功但自动激活宿主主题失败: "+actErr.Error())
		} else {
			out.Activated = &act
			nextActions = append(nextActions, hostThemeReloadHint(act.DisplayName, act.PackID))
		}
	} else if req.Apply && !installToHost {
		src := model.ThemeSourcePack
		packID := res.PackID
		if _, applyErr := s.studioService.ApplyTheme(model.ApplyThemeRequest{
			Source: &src,
			PackID: &packID,
		}); applyErr != nil {
			out.Warnings = append(out.Warnings, "安装成功但自动应用失败: "+applyErr.Error())
		}
	}
	service.EmitExternalControlAction(s.studioService, "theme_install", fmt.Sprintf("外部 AI 已安装主题 %s", res.PackID), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:          true,
		Data:        responseData(out),
		Warnings:    out.Warnings,
		NextActions: nextActions,
	})
}

func (s *Server) handleThemesPack(w http.ResponseWriter, r *http.Request) {
	var req themePackRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.Dir) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请提供待打包的主题目录路径")
		return
	}
	res, err := s.studioService.PackThemeDirectory(req.Dir, req.Output)
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_PACK_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:       true,
		Data:     responseData(res),
		Warnings: res.Warnings,
	})
}

func (s *Server) handleThemesApply(w http.ResponseWriter, r *http.Request) {
	var req model.ApplyThemeRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式无效: "+err.Error())
		return
	}
	cfg, err := s.studioService.ApplyTheme(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_APPLY_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "theme_apply", fmt.Sprintf("外部 AI 已更新 Studio 外观 (%s / %s)", cfg.ThemeMode, cfg.ThemePalette), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK: true,
		Data: responseData(themeApplyResponse{
			ThemeMode:    cfg.ThemeMode,
			ThemePalette: cfg.ThemePalette,
			ThemeProfile: cfg.ThemeProfile,
		}),
	})
}

func (s *Server) handleThemesExportApp(w http.ResponseWriter, r *http.Request) {
	var req themeExportAppRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.PackID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要导出的主题包 ID")
		return
	}
	res, err := s.studioService.ExportThemeToAntigravity(req.Source, req.PackID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_EXPORT_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "theme_export_app", fmt.Sprintf("外部 AI 已导出主题 %s 到宿主插件目录", res.PackID), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(res),
		NextActions: []string{
			fmt.Sprintf("已复制到 Antigravity 插件目录 %s；可运行 studioctl theme activate %s 立即在宿主生效", res.TargetDir, res.PackID),
		},
	})
}

func (s *Server) handleThemesUninstall(w http.ResponseWriter, r *http.Request) {
	var req themeUninstallRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.PackID) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定要卸载的主题包 ID")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusBadRequest, "CONFIRMATION_REQUIRED", "卸载主题需要用户确认后传入 confirm=true",
			fmt.Sprintf("确认删除主题 %q 后，请补充 --confirm 重试", req.PackID))
		return
	}
	packID := strings.TrimSpace(req.PackID)
	target := resolveThemeUninstallTarget(s.studioService, req.Target, packID)
	var err error
	if target == "host" {
		err = s.studioService.UninstallHostThemePlugin(packID)
	} else {
		err = s.studioService.UninstallThemePack(packID)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_UNINSTALL_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "theme_uninstall", fmt.Sprintf("外部 AI 已卸载主题 %s (%s)", packID, target), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(themeUninstallResponse{PackID: packID, Target: target, Removed: true}),
	})
}

func normalizeHostActivateMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", true
	case "light", "dark":
		return strings.ToLower(strings.TrimSpace(raw)), true
	default:
		return "", false
	}
}

func resolveThemeSourceForActivate(svc *service.StudioService, explicit, packID string) string {
	if s := strings.ToLower(strings.TrimSpace(explicit)); s != "" {
		if s == "host" {
			return model.ThemeSourceAntigravityPlugin
		}
		return s
	}
	if svc == nil {
		return model.ThemeSourceAntigravityPlugin
	}
	catalog := svc.ListThemes()
	lowerID := strings.ToLower(strings.TrimSpace(packID))
	matchedSource := ""
	for _, p := range catalog.Packs {
		if strings.ToLower(strings.TrimSpace(p.PackID)) != lowerID {
			continue
		}
		if p.Source == model.ThemeSourceAntigravityPlugin {
			return model.ThemeSourceAntigravityPlugin
		}
		if p.Source == model.ThemeSourcePreset && matchedSource == "" {
			matchedSource = model.ThemeSourcePreset
		} else if matchedSource == "" {
			matchedSource = p.Source
		}
	}
	if matchedSource != "" {
		return matchedSource
	}
	return model.ThemeSourceAntigravityPlugin
}

func resolveThemeUninstallTarget(svc *service.StudioService, explicit, packID string) string {
	switch strings.ToLower(strings.TrimSpace(explicit)) {
	case "host", model.ThemeSourceAntigravityPlugin:
		return "host"
	case "studio", model.ThemeSourcePack:
		return "studio"
	}
	if svc != nil {
		catalog := svc.ListThemes()
		lowerID := strings.ToLower(strings.TrimSpace(packID))
		for _, p := range catalog.Packs {
			if strings.ToLower(strings.TrimSpace(p.PackID)) == lowerID && p.Source == model.ThemeSourceAntigravityPlugin {
				return "host"
			}
		}
	}
	return "studio"
}

func resolveDraftPreferredMode(req model.SaveThemePackDraftRequest) string {
	if activeID := strings.TrimSpace(req.ActiveThemeID); activeID != "" {
		for _, v := range req.Variants {
			if strings.TrimSpace(v.ID) == activeID {
				if m, ok := normalizeHostActivateMode(v.Mode); ok && m != "" {
					return m
				}
			}
		}
	}
	if len(req.Variants) == 1 {
		if m, ok := normalizeHostActivateMode(req.Variants[0].Mode); ok && m != "" {
			return m
		}
	}
	return ""
}

func hostThemeReloadHint(displayName, packID string) string {
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = packID
	}
	return fmt.Sprintf("宿主主题 %q 已写入 Antigravity 配置；若 Antigravity App 正在运行，按 ⌘R 重载窗口即可生效", name)
}
