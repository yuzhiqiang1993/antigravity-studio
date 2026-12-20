package control

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (s *Server) handleThemesList(w http.ResponseWriter, _ *http.Request) {
	cfg := s.studioService.GetConfig()
	catalog := s.studioService.ListThemes()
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
	res, err := s.studioService.InstallThemeFromPath(req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, "THEME_INSTALL_FAILED", err.Error())
		return
	}
	if req.Apply {
		src := model.ThemeSourcePack
		packID := res.PackID
		if _, applyErr := s.studioService.ApplyTheme(model.ApplyThemeRequest{
			Source: &src,
			PackID: &packID,
		}); applyErr != nil {
			res.Warnings = append(res.Warnings, "安装成功但自动应用失败: "+applyErr.Error())
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:       true,
		Data:     responseData(res),
		Warnings: res.Warnings,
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
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(res),
		NextActions: []string{
			fmt.Sprintf("已复制到 Antigravity 插件目录 %s；请在 Antigravity 的 Plugins / Appearance 中启用该主题", res.TargetDir),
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
		writeError(w, http.StatusBadRequest, "CONFIRM_REQUIRED", "卸载本地主题包需要显式确认（confirm=true）",
			fmt.Sprintf("确认删除 Studio 主题包 %q 后，请补充 --confirm 重试", req.PackID))
		return
	}
	if err := s.studioService.UninstallThemePack(req.PackID); err != nil {
		writeError(w, http.StatusBadRequest, "THEME_UNINSTALL_FAILED", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(themeUninstallResponse{PackID: req.PackID, Removed: true}),
	})
}
