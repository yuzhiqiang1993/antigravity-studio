package syncmgr

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

// applyBrowserBundleToLocal 合并恢复完整浏览器配置（所有托管环境含未绑定环境、全局默认目标、启动网址和按邮箱匹配的账号绑定）。
func (s *Coordinator) applyBrowserBundleToLocal(bundle syncvault.BrowserBundlePayload) (int, error) {
	if s.Config == nil || s.UpdateConfig == nil {
		return 0, errors.New("本机浏览器配置不可用")
	}
	if err := syncvault.ValidateBrowserBundle(bundle); err != nil {
		return 0, err
	}
	var created []string
	cleanup := func() {
		for _, dir := range created {
			_ = os.Remove(dir)
		}
	}
	restoredProfiles := 0
	if _, err := s.UpdateConfig(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		eb := &cfg.ExternalBrowser
		keyToID, count, err := s.mergeBundleProfiles(eb, bundle.ManagedProfiles, &created)
		if err != nil {
			return err
		}
		restoredProfiles = count
		if err := s.mergeBundleBindings(eb, accounts, bundle.AccountBindings, keyToID, &created); err != nil {
			return err
		}
		if bundle.DefaultTarget != nil {
			applyBundleDefaultTarget(eb, *bundle.DefaultTarget, keyToID)
		}
		if len(bundle.LaunchURLs) > 0 {
			if norm, err := model.NormalizeBrowserLaunchURLs(bundle.LaunchURLs); err == nil && len(norm) > 0 {
				eb.LaunchURLs = norm
			}
		}
		return nil
	}); err != nil {
		cleanup()
		return 0, err
	}
	return restoredProfiles, nil
}

func (s *Coordinator) mergeBundleProfiles(
	eb *model.ExternalBrowserConfig,
	profiles []syncvault.BrowserBundleProfile,
	created *[]string,
) (map[string]string, int, error) {
	keyToID := make(map[string]string, len(eb.ManagedProfiles)+len(profiles))
	for _, mp := range eb.ManagedProfiles {
		keyToID[syncvault.BrowserProfileKey(mp)] = mp.ID
	}
	count := 0
	for _, item := range profiles {
		ab := syncvault.AccountBrowser{
			Mode:          model.BrowserTargetManagedProfile,
			BrowserID:     item.BrowserID,
			BrowserEngine: item.BrowserEngine,
			Profile:       &item.Profile,
		}
		idx, err := s.restoreBrowserProfile(eb, ab, created)
		if err != nil {
			return nil, 0, err
		}
		keyToID[item.Profile.Key] = eb.ManagedProfiles[idx].ID
		count++
	}
	return keyToID, count, nil
}

func (s *Coordinator) mergeBundleBindings(
	eb *model.ExternalBrowserConfig,
	accounts []model.AccountInfo,
	bindings map[string]syncvault.AccountBrowser,
	keyToID map[string]string,
	created *[]string,
) error {
	if len(bindings) == 0 {
		return nil
	}
	accByKey := make(map[string]string, len(accounts))
	for _, acc := range accounts {
		if email := strings.TrimSpace(acc.Profile.Email); model.IsValidAccountEmail(email) {
			accByKey[syncvault.AccountKeyForEmail(email)] = acc.ID
		}
	}
	if eb.AccountBindings == nil {
		eb.AccountBindings = make(map[string]model.BrowserLaunchTarget)
	}
	for _, key := range slices.Sorted(maps.Keys(bindings)) {
		accID := accByKey[key]
		if accID == "" {
			continue
		}
		b := bindings[key]
		if b.Mode == model.BrowserTargetSystemDefault {
			delete(eb.AccountBindings, accID)
			continue
		}
		if b.Profile == nil {
			target := model.BrowserLaunchTarget{Mode: b.Mode, BrowserID: b.BrowserID, ProfileDirectory: b.ProfileDirectory}
			target.NeedsConfirmation = eb.AccountBindings[accID] != target
			eb.AccountBindings[accID] = target
			continue
		}
		pid := keyToID[b.Profile.Key]
		if pid == "" {
			idx, err := s.restoreBrowserProfile(eb, b, created)
			if err != nil {
				return err
			}
			pid = eb.ManagedProfiles[idx].ID
			keyToID[b.Profile.Key] = pid
		}
		eb.AccountBindings[accID] = model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: pid}
	}
	return nil
}

func applyBundleDefaultTarget(eb *model.ExternalBrowserConfig, target model.BrowserLaunchTarget, keyToID map[string]string) {
	switch target.Mode {
	case model.BrowserTargetManagedProfile:
		if pid := keyToID[strings.TrimSpace(target.ProfileID)]; pid != "" {
			eb.DefaultTarget = &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: pid}
		}
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		if strings.TrimSpace(target.BrowserID) != "" {
			next := model.BrowserLaunchTarget{
				Mode:             target.Mode,
				BrowserID:        strings.TrimSpace(target.BrowserID),
				ProfileDirectory: strings.TrimSpace(target.ProfileDirectory),
			}
			eb.DefaultTarget = &next
		}
	}
}
