package browsermgr

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetBoundManagedProfileSummary 只读查询指定账号是否绑定了 Studio 托管独立浏览器环境。
func (s *Service) GetBoundManagedProfileSummary(accountID string) (profileID, profileName string) {
	id := strings.TrimSpace(accountID)
	if s == nil || s.Config == nil || id == "" {
		return "", ""
	}
	cfg := s.currentBrowserConfig()
	target, ok := cfg.AccountBindings[id]
	if !ok || target.Mode != model.BrowserTargetManagedProfile || target.NeedsConfirmation {
		return "", ""
	}
	idx := findManagedProfileIndex(cfg.ManagedProfiles, target.ProfileID)
	if idx < 0 {
		return "", ""
	}
	return cfg.ManagedProfiles[idx].ID, cfg.ManagedProfiles[idx].Name
}

// SyncBoundProfileProxy 将账号已绑定的托管独立浏览器环境切为“跟随账号代理”，并在提供地区时自动对齐地域时区。
// 若账号未绑定托管环境，静默返回 synced=false，不自动创建新环境。
func (s *Service) SyncBoundProfileProxy(accountID, region string) (synced bool, profileName string, err error) {
	id := strings.TrimSpace(accountID)
	if s == nil || s.Config == nil || id == "" {
		return false, "", nil
	}
	var preset model.BrowserRegionPreset
	hasRegion := false
	if trimmed := strings.TrimSpace(region); trimmed != "" {
		if resolved, resolveErr := model.ResolveBrowserRegionPreset(trimmed); resolveErr == nil {
			preset = resolved
			hasRegion = true
		}
	}
	err = s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		target, ok := cfg.AccountBindings[id]
		if !ok || target.Mode != model.BrowserTargetManagedProfile || target.NeedsConfirmation {
			return nil
		}
		idx := findManagedProfileIndex(cfg.ManagedProfiles, target.ProfileID)
		if idx < 0 {
			return nil
		}
		mp := cfg.ManagedProfiles[idx]
		mp.ProxyMode = model.BrowserProxyModeAccount
		mp.CustomProxy = nil
		if hasRegion {
			mp.TimezoneMode = model.BrowserTimezoneModeCustom
			mp.Timezone = preset.Timezone
			if strings.TrimSpace(mp.Language) == "" {
				mp.Language = preset.Language
			}
		} else if mp.TimezoneMode == "" {
			mp.TimezoneMode = model.BrowserTimezoneModeAuto
		}
		mp.UpdatedAt = nowMillis()
		cfg.ManagedProfiles[idx] = mp
		synced = true
		profileName = mp.Name
		return nil
	})
	return synced, profileName, err
}
