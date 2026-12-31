package control

import (
	"flag"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type hudExtraFlags struct {
	optModel, optPrompt, optShortcut, predModel    *string
	optWorkspace, optRules, optHistory, prediction *bool
	poolQuota, sbEnabled, sbExpanded, sbPool       *bool
	sbFamily, sbWindow                             *string
	sbMembers, sbAccount, sbAccountQuota           *bool
}

func bindHUDExtraFlags(fs *flag.FlagSet) *hudExtraFlags {
	return &hudExtraFlags{
		optModel:       fs.String("optimize-model", "", ""),
		optPrompt:      fs.String("optimize-prompt", "", ""),
		optShortcut:    fs.String("optimize-shortcut", "", ""),
		optWorkspace:   fs.Bool("optimize-workspace", false, ""),
		optRules:       fs.Bool("optimize-rules", false, ""),
		optHistory:     fs.Bool("optimize-history", false, ""),
		prediction:     fs.Bool("prediction", false, ""),
		predModel:      fs.String("prediction-model", "", ""),
		poolQuota:      fs.Bool("pool-quota", false, ""),
		sbEnabled:      fs.Bool("sidebar-enabled", false, ""),
		sbExpanded:     fs.Bool("sidebar-expanded", false, ""),
		sbPool:         fs.Bool("sidebar-pool", false, ""),
		sbFamily:       fs.String("sidebar-family", "", ""),
		sbWindow:       fs.String("sidebar-window", "", ""),
		sbMembers:      fs.Bool("sidebar-members", false, ""),
		sbAccount:      fs.Bool("sidebar-account", false, ""),
		sbAccountQuota: fs.Bool("sidebar-account-quota", false, ""),
	}
}

func (f *hudExtraFlags) apply(req *wire.EnableHUDRequest, seen map[string]bool) {
	if seen["optimize-model"] {
		req.OptimizeModel = f.optModel
	}
	if seen["optimize-prompt"] {
		req.OptimizeCustomPrompt = f.optPrompt
	}
	if seen["optimize-shortcut"] {
		req.OptimizeShortcut = f.optShortcut
	}
	if seen["optimize-workspace"] {
		req.OptimizeWorkspace = f.optWorkspace
	}
	if seen["optimize-rules"] {
		req.OptimizeRules = f.optRules
	}
	if seen["optimize-history"] {
		req.OptimizeHistory = f.optHistory
	}
	if seen["prediction"] {
		req.PromptPrediction = f.prediction
	}
	if seen["prediction-model"] {
		req.PredictionModel = f.predModel
	}
	if seen["pool-quota"] {
		req.ShowPoolQuota = f.poolQuota
	}
	sbKeys := []string{"sidebar-enabled", "sidebar-expanded", "sidebar-pool", "sidebar-family", "sidebar-window", "sidebar-members", "sidebar-account", "sidebar-account-quota"}
	hasSidebar := false
	for _, k := range sbKeys {
		if seen[k] {
			hasSidebar = true
			break
		}
	}
	if !hasSidebar {
		return
	}
	p := &wire.HUDSidebarPatch{}
	if seen["sidebar-enabled"] {
		p.Enabled = f.sbEnabled
	}
	if seen["sidebar-expanded"] {
		p.Expanded = f.sbExpanded
	}
	if seen["sidebar-pool"] {
		p.ShowPoolQuota = f.sbPool
	}
	if seen["sidebar-family"] {
		p.PoolFamily = f.sbFamily
	}
	if seen["sidebar-window"] {
		p.PoolWindow = f.sbWindow
	}
	if seen["sidebar-members"] {
		p.ShowPoolMembers = f.sbMembers
	}
	if seen["sidebar-account"] {
		p.ShowHostAccount = f.sbAccount
	}
	if seen["sidebar-account-quota"] {
		p.ShowAccountQuota = f.sbAccountQuota
	}
	req.PoolSidebar = p
}

func tunesNonPetPrefs(req wire.EnableHUDRequest) bool {
	return req.ShowFileActions != nil || req.OptimizeModel != nil || req.OptimizeCustomPrompt != nil ||
		req.OptimizeShortcut != nil || req.OptimizeWorkspace != nil || req.OptimizeRules != nil ||
		req.OptimizeHistory != nil || req.PromptPrediction != nil || req.PredictionModel != nil ||
		req.ShowPoolQuota != nil || req.PoolSidebar != nil
}

func applyHUDExtraPrefs(cfg *model.ComposerHUDConfig, req wire.EnableHUDRequest) error {
	if req.OptimizeModel != nil {
		cfg.OptimizeModel = strings.TrimSpace(*req.OptimizeModel)
	}
	if req.OptimizeCustomPrompt != nil {
		text := strings.TrimSpace(*req.OptimizeCustomPrompt)
		if utf8.RuneCountInString(text) > model.PromptOptimizeCustomPromptMaxRunes {
			return fmt.Errorf("提示词优化自定义指令不能超过 %d 个字符", model.PromptOptimizeCustomPromptMaxRunes)
		}
		cfg.OptimizeCustomPrompt = text
	}
	if req.OptimizeShortcut != nil {
		raw := strings.TrimSpace(*req.OptimizeShortcut)
		if raw == "" || strings.EqualFold(raw, "default") {
			cfg.OptimizeShortcut = ""
		} else {
			norm := model.NormalizePromptOptimizeShortcut(raw)
			if norm == "" && !strings.EqualFold(raw, model.DefaultPromptOptimizeShortcut) {
				return fmt.Errorf("无效或受系统保护的快捷键 %q（例如 Alt+KeyP、Mod+Shift+KeyP 或 none 禁用）", raw)
			}
			cfg.OptimizeShortcut = norm
		}
	}
	if req.OptimizeWorkspace != nil {
		cfg.OptimizeDisableWorkspace = !*req.OptimizeWorkspace
	}
	if req.OptimizeRules != nil {
		cfg.OptimizeIncludeRules = *req.OptimizeRules
	}
	if req.OptimizeHistory != nil {
		cfg.OptimizeDisableHistory = !*req.OptimizeHistory
	}
	if req.PromptPrediction != nil {
		cfg.DisablePromptPrediction = !*req.PromptPrediction
	}
	if req.PredictionModel != nil {
		cfg.PredictionModel = strings.TrimSpace(*req.PredictionModel)
	}
	if req.ShowPoolQuota != nil {
		cfg.HidePoolQuota = !*req.ShowPoolQuota
	}
	if req.PoolSidebar != nil {
		if err := applyHUDSidebarPatch(cfg, *req.PoolSidebar); err != nil {
			return err
		}
	}
	return nil
}

func applyHUDSidebarPatch(cfg *model.ComposerHUDConfig, patch wire.HUDSidebarPatch) error {
	sidebar := cfg.EffectivePoolSidebar()
	if patch.Enabled != nil {
		sidebar.Enabled = *patch.Enabled
	}
	if patch.Expanded != nil {
		sidebar.Expanded = *patch.Expanded
	}
	if patch.ShowPoolQuota != nil {
		sidebar.ShowPoolQuota = *patch.ShowPoolQuota
	}
	if patch.PoolFamily != nil {
		switch f := strings.ToLower(strings.TrimSpace(*patch.PoolFamily)); f {
		case "", "auto":
			sidebar.PoolFamily = ""
		case "both", "gemini", "claude":
			sidebar.PoolFamily = f
		default:
			return fmt.Errorf("侧栏模型族 pool_family 仅支持 auto、both、gemini 或 claude")
		}
	}
	if patch.PoolWindow != nil {
		switch w := strings.ToLower(strings.TrimSpace(*patch.PoolWindow)); w {
		case "", "both":
			sidebar.PoolWindow = ""
		case "5h", "weekly":
			sidebar.PoolWindow = w
		default:
			return fmt.Errorf("侧栏窗口 pool_window 仅支持 both、5h 或 weekly")
		}
	}
	if patch.ShowPoolMembers != nil {
		sidebar.ShowPoolMembers = *patch.ShowPoolMembers
	}
	if patch.ShowHostAccount != nil {
		sidebar.ShowHostAccount = *patch.ShowHostAccount
	}
	if patch.ShowAccountQuota != nil {
		sidebar.ShowAccountQuota = *patch.ShowAccountQuota
	}
	cfg.PoolSidebar = &sidebar
	return nil
}
