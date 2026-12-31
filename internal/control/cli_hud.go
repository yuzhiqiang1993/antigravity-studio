package control

import (
	"flag"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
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
