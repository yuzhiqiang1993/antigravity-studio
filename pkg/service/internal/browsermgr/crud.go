package browsermgr

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CreateManagedProfile 创建新的独立 Profile（支持自定义代理、邮箱目录对齐与外部已有目录挂载）。
func (s *Service) CreateManagedProfile(req model.CreateManagedBrowserProfileRequest) (model.ManagedBrowserProfile, error) {
	name := strings.TrimSpace(req.Name)
	browserID := strings.TrimSpace(req.BrowserID)
	if name == "" || browserID == "" {
		return model.ManagedBrowserProfile{}, fmt.Errorf("profile name and browser id are required")
	}

	settings, err := normalizeProfileSettings(model.ManagedBrowserProfile{
		ProxyMode: req.ProxyMode, CustomProxy: req.CustomProxy,
		TimezoneMode: req.TimezoneMode, Timezone: req.Timezone, Language: req.Language, ExtraArgs: req.ExtraArgs,
		FingerprintMode: req.FingerprintMode, FingerprintSeed: req.FingerprintSeed, FingerprintOverride: req.FingerprintOverride,
	})
	if err != nil {
		return model.ManagedBrowserProfile{}, err
	}
	cfgSnapshot := s.currentBrowserConfig()
	if err := ensureProfileBrowserAvailable(cfgSnapshot.CustomBrowsers, browserID); err != nil {
		return model.ManagedBrowserProfile{}, err
	}

	rootDir := s.profilesRoot()
	bindAccID := strings.TrimSpace(req.BindAccountID)
	profileID, dirField, absDir, isExternal, err := s.allocateProfileLocation(cfgSnapshot, rootDir, bindAccID, req.DirectoryPath)
	if err != nil {
		return model.ManagedBrowserProfile{}, err
	}
	mountExisting := strings.TrimSpace(req.DirectoryPath) != ""
	if err := browser.EnsureManagedProfileDirAt(absDir, mountExisting); err != nil {
		return model.ManagedBrowserProfile{}, err
	}
	if !isExternal {
		_ = browser.WriteProfileMeta(absDir, browser.SharedProfileMeta{
			Version:     1,
			BrowserID:   browserID,
			DisplayName: name,
			CreatedBy:   "antigravity-studio",
		})
	}

	created := settings
	created.ID, created.Name, created.BrowserID = profileID, name, browserID
	created.DirectoryPath, created.Note = dirField, strings.TrimSpace(req.Note)
	created.CreatedAt = nowMillis()
	created.UpdatedAt = created.CreatedAt
	if err := s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		cfg.ManagedProfiles = append(cfg.ManagedProfiles, created)
		if bindAccID != "" {
			if cfg.AccountBindings == nil {
				cfg.AccountBindings = make(map[string]model.BrowserLaunchTarget)
			}
			cfg.AccountBindings[bindAccID] = model.BrowserLaunchTarget{
				Mode:      model.BrowserTargetManagedProfile,
				ProfileID: created.ID,
			}
		}
		return nil
	}); err != nil {
		if !mountExisting {
			_ = browser.DeleteManagedProfileDirAt(rootDir, absDir)
		}
		return model.ManagedBrowserProfile{}, err
	}
	return created, nil
}

func (s *Service) allocateProfileLocation(
	cfg model.ExternalBrowserConfig,
	rootDir string,
	bindAccID string,
	requestedDir string,
) (profileID, dirField, absDir string, isExternal bool, err error) {
	trimmedDir := strings.TrimSpace(requestedDir)
	if trimmedDir != "" {
		if !filepath.IsAbs(trimmedDir) {
			return "", "", "", false, fmt.Errorf("请选择已有浏览器数据目录的绝对路径")
		}
		cleaned := filepath.Clean(trimmedDir)
		if cleaned == filepath.Dir(cleaned) {
			return "", "", "", false, fmt.Errorf("refusing to mount filesystem root")
		}
		profileID = browser.GenerateManagedProfileID()
		resolved, ext, resolveErr := browser.ResolveManagedProfileDir(rootDir, model.ManagedBrowserProfile{
			ID:            profileID,
			DirectoryPath: cleaned,
		})
		return profileID, cleaned, resolved, ext, resolveErr
	}

	usedIDs := indexManagedProfileIDs(cfg.ManagedProfiles)
	usedDirs := make(map[string]bool, len(cfg.ManagedProfiles))
	for _, mp := range cfg.ManagedProfiles {
		if p, _, rErr := browser.ResolveManagedProfileDir(rootDir, mp); rErr == nil {
			usedDirs[browser.NormalizeProfilePathKey(p)] = true
		}
	}

	if emailDir := s.resolveBindAccountEmailDir(bindAccID); emailDir != "" && !usedIDs[emailDir] {
		if candidatePath, sErr := browser.SafeManagedProfileDir(rootDir, emailDir); sErr == nil && !usedDirs[browser.NormalizeProfilePathKey(candidatePath)] {
			return emailDir, emailDir, candidatePath, false, nil
		}
	}

	profileID = browser.GenerateManagedProfileID()
	targetPath, safeErr := browser.SafeManagedProfileDir(rootDir, profileID)
	return profileID, profileID, targetPath, false, safeErr
}

func (s *Service) resolveBindAccountEmailDir(accountID string) string {
	if accountID == "" || s.Accounts == nil {
		return ""
	}
	for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
		if acc.ID == accountID {
			return browser.NormalizeManagedEmailDir(acc.Profile.Email)
		}
	}
	return ""
}

func ensureProfileBrowserAvailable(custom []model.CustomBrowserEntry, browserID string) error {
	browsers := browser.DetectBrowsers(custom)
	for i := range browsers {
		if browsers[i].ID == browserID {
			if !browsers[i].Available {
				return fmt.Errorf("browser %q is unavailable", browserID)
			}
			if !browsers[i].SupportsProfiles {
				return fmt.Errorf("browser %q does not support isolated profiles", browsers[i].Name)
			}
			return nil
		}
	}
	return fmt.Errorf("browser %q is unavailable", browserID)
}

// 创建和更新共用一组输入校验。目录、账号绑定和跨设备身份在调用方单独处理。
func normalizeProfileSettings(p model.ManagedBrowserProfile) (model.ManagedBrowserProfile, error) {
	var err error
	p.ProxyMode, p.CustomProxy, err = normalizeProxyInput(p.ProxyMode, p.CustomProxy)
	if err != nil {
		return model.ManagedBrowserProfile{}, err
	}
	p.TimezoneMode, p.Timezone, p.Language, p.ExtraArgs, err = normalizeEnvGuardInput(p.TimezoneMode, p.Timezone, p.Language, p.ExtraArgs)
	if err != nil {
		return model.ManagedBrowserProfile{}, err
	}
	p.FingerprintMode = model.NormalizeBrowserFingerprintMode(p.FingerprintMode)
	p.FingerprintSeed, err = model.ValidateBrowserFingerprintSeed(p.FingerprintSeed)
	if err != nil {
		return model.ManagedBrowserProfile{}, err
	}
	p.FingerprintOverride, err = normalizeFingerprintOverrideInput(p.FingerprintOverride)
	return p, err
}

func normalizeProxyInput(rawMode model.BrowserProxyMode, rawCustom *model.BrowserCustomProxy) (model.BrowserProxyMode, *model.BrowserCustomProxy, error) {
	mode := model.NormalizeBrowserProxyMode(rawMode)
	if mode != model.BrowserProxyModeCustom {
		return mode, nil, nil
	}
	norm, err := model.NormalizeBrowserCustomProxy(rawCustom)
	if err != nil {
		return "", nil, err
	}
	return mode, norm, nil
}

func normalizeFingerprintOverrideInput(raw *model.BrowserFingerprintOverride) (*model.BrowserFingerprintOverride, error) {
	if raw == nil {
		return nil, nil
	}
	cp := *raw
	cp.WebGLVendor, cp.WebGLRenderer = browser.ResolveFingerprintGPU(cp.WebGLVendor, cp.WebGLRenderer)
	return model.NormalizeBrowserFingerprintOverride(&cp)
}

func normalizeEnvGuardInput(
	rawTZMode model.BrowserTimezoneMode,
	rawTZ string,
	rawLang string,
	rawExtraArgs string,
) (model.BrowserTimezoneMode, string, string, string, error) {
	tzMode := model.NormalizeBrowserTimezoneMode(rawTZMode)
	tzVal := ""
	if tzMode == model.BrowserTimezoneModeCustom {
		v, err := model.ValidateBrowserTimezone(rawTZ)
		if err != nil {
			return "", "", "", "", err
		}
		tzVal = v
	}
	langVal, err := model.ValidateBrowserLanguage(rawLang)
	if err != nil {
		return "", "", "", "", err
	}
	trimmedExtra := strings.TrimSpace(rawExtraArgs)
	if _, err := model.ParseHostLaunchArgs(trimmedExtra); err != nil {
		return "", "", "", "", fmt.Errorf("invalid extra launch args: %w", err)
	}
	return tzMode, tzVal, langVal, trimmedExtra, nil
}

// 只允许为换机恢复且尚无浏览器数据的独立环境指定本机程序。
func canRelinkBrowser(p model.ManagedBrowserProfile, dir string) bool {
	if p.SyncID == "" || (p.SyncBrowserID == "" && !strings.HasPrefix(p.BrowserID, "custom_")) ||
		p.DirectoryPath != p.ID || browser.CheckManagedProfileDir(dir) != nil {
		return false
	}
	entries, err := os.ReadDir(dir)
	return err == nil && (len(entries) == 0 || (len(entries) == 1 && entries[0].Name() == browser.SharedProfileMetaFileName && entries[0].Type().IsRegular()))
}

func (s *Service) relinkBrowser(cfg model.ExternalBrowserConfig, p *model.ManagedBrowserProfile, browserID string) error {
	root := strings.TrimSpace(cfg.ProfilesRootDir)
	if root == "" {
		root = s.defaultProfilesRoot()
	}
	dir, external, err := browser.ResolveManagedProfileDir(root, *p)
	if err != nil || external || !canRelinkBrowser(*p, dir) || browser.IsProfileDirRunning(browser.RunningManagedProfileDirs(root, nil), dir) {
		return fmt.Errorf("只能为恢复后尚未使用的空环境关联浏览器")
	}
	var selected model.DetectedBrowser
	for _, b := range browser.DetectBrowsers(cfg.CustomBrowsers) {
		if b.ID == p.BrowserID && b.Available {
			return fmt.Errorf("该环境已关联可用浏览器")
		}
		if b.ID == browserID {
			selected = b
		}
	}
	if !selected.Available || !selected.SupportsProfiles || (p.SyncBrowserEngine != "" && p.SyncBrowserEngine != selected.Engine) {
		return fmt.Errorf("请选择本机可用且内核与备份一致的浏览器")
	}
	if p.SyncBrowserID == "" {
		p.SyncBrowserID = p.BrowserID
	}
	p.BrowserID = selected.ID
	return nil
}

// UpdateManagedProfile 更新托管环境及可选的账号绑定。已使用的环境始终锁定浏览器。
func (s *Service) UpdateManagedProfile(req model.UpdateManagedBrowserProfileRequest) (model.ManagedBrowserProfile, error) {
	id := strings.TrimSpace(req.ID)
	name := strings.TrimSpace(req.Name)
	if id == "" || name == "" {
		return model.ManagedBrowserProfile{}, fmt.Errorf("profile id and name are required")
	}
	settings, err := normalizeProfileSettings(model.ManagedBrowserProfile{
		ProxyMode: req.ProxyMode, CustomProxy: req.CustomProxy,
		TimezoneMode: req.TimezoneMode, Timezone: req.Timezone, Language: req.Language, ExtraArgs: req.ExtraArgs,
		FingerprintMode: req.FingerprintMode, FingerprintSeed: req.FingerprintSeed, FingerprintOverride: req.FingerprintOverride,
	})
	if err != nil {
		return model.ManagedBrowserProfile{}, err
	}
	browserID := strings.TrimSpace(req.BrowserID)
	var snapshot model.ExternalBrowserConfig
	var relinked model.ManagedBrowserProfile
	if browserID != "" {
		snapshot = s.currentBrowserConfig()
		idx := findManagedProfileIndex(snapshot.ManagedProfiles, id)
		if idx < 0 {
			return model.ManagedBrowserProfile{}, fmt.Errorf("未找到浏览器环境")
		}
		relinked = snapshot.ManagedProfiles[idx]
		if browserID != relinked.BrowserID {
			if err := s.relinkBrowser(snapshot, &relinked, browserID); err != nil {
				return model.ManagedBrowserProfile{}, err
			}
		}
	}
	var updated model.ManagedBrowserProfile
	err = s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		idx := findManagedProfileIndex(cfg.ManagedProfiles, id)
		if idx < 0 {
			return fmt.Errorf("managed browser profile %q not found", id)
		}
		mp := cfg.ManagedProfiles[idx]
		if browserID != "" {
			if !reflect.DeepEqual(snapshot, *cfg) {
				return fmt.Errorf("浏览器配置已变化，请重新选择")
			}
			mp = relinked
		}
		mp.Name = name
		mp.ProxyMode, mp.CustomProxy = settings.ProxyMode, settings.CustomProxy
		mp.TimezoneMode, mp.Timezone = settings.TimezoneMode, settings.Timezone
		mp.Language, mp.ExtraArgs = settings.Language, settings.ExtraArgs
		mp.FingerprintMode, mp.FingerprintSeed = settings.FingerprintMode, settings.FingerprintSeed
		mp.FingerprintOverride = settings.FingerprintOverride
		mp.Note = strings.TrimSpace(req.Note)
		mp.UpdatedAt = nowMillis()
		cfg.ManagedProfiles[idx] = mp
		updated = mp

		if req.UpdateBinding {
			applyProfileBindingUpdate(cfg, id, strings.TrimSpace(req.BindAccountID))
		}
		return nil
	})
	if err == nil && updated.BrowserID != "" {
		if dirPath, isExternal, rErr := browser.ResolveManagedProfileDir(s.profilesRoot(), updated); rErr == nil && !isExternal {
			_ = browser.WriteProfileMeta(dirPath, browser.SharedProfileMeta{
				Version:     1,
				BrowserID:   updated.BrowserID,
				DisplayName: updated.Name,
				CreatedBy:   "antigravity-studio",
			})
		}
	}
	return updated, err
}

func applyProfileBindingUpdate(cfg *model.ExternalBrowserConfig, profileID, bindAccID string) {
	for accID, target := range cfg.AccountBindings {
		if target.Mode == model.BrowserTargetManagedProfile && target.ProfileID == profileID && accID != bindAccID {
			delete(cfg.AccountBindings, accID)
		}
	}
	if bindAccID != "" {
		if cfg.AccountBindings == nil {
			cfg.AccountBindings = make(map[string]model.BrowserLaunchTarget)
		}
		cfg.AccountBindings[bindAccID] = model.BrowserLaunchTarget{
			Mode:      model.BrowserTargetManagedProfile,
			ProfileID: profileID,
		}
	}
}

func findManagedProfileIndex(items []model.ManagedBrowserProfile, id string) int {
	for i := range items {
		if items[i].ID == id {
			return i
		}
	}
	return -1
}

// DeleteManagedProfile 删除托管 Profile 配置引用；仅对共享根目录内部的托管目录执行磁盘清理，外部挂载目录绝不删磁盘文件。
func (s *Service) DeleteManagedProfile(profileID string) error {
	id := strings.TrimSpace(profileID)
	cfg := s.currentBrowserConfig()
	idx := findManagedProfileIndex(cfg.ManagedProfiles, id)
	if idx < 0 {
		return fmt.Errorf("managed browser profile %q not found", id)
	}
	mp := cfg.ManagedProfiles[idx]
	rootDir := s.profilesRoot()
	dirPath, isExternal, err := browser.ResolveManagedProfileDir(rootDir, mp)
	if err != nil {
		return err
	}
	running := browser.RunningManagedProfileDirs(rootDir, []string{dirPath})
	if browser.IsProfileDirRunning(running, dirPath) {
		return fmt.Errorf("profile is currently running; please close its browser window first")
	}
	if !isExternal {
		if err := browser.DeleteManagedProfileDirAt(rootDir, dirPath); err != nil {
			return err
		}
	}
	return s.saveBrowserConfig(func(live *model.ExternalBrowserConfig) error {
		next := make([]model.ManagedBrowserProfile, 0, len(live.ManagedProfiles))
		for _, item := range live.ManagedProfiles {
			if item.ID != id {
				next = append(next, item)
			}
		}
		live.ManagedProfiles = next
		if live.DefaultTarget != nil && live.DefaultTarget.Mode == model.BrowserTargetManagedProfile && live.DefaultTarget.ProfileID == id {
			live.DefaultTarget = nil
		}
		for accID, target := range live.AccountBindings {
			if target.Mode == model.BrowserTargetManagedProfile && target.ProfileID == id {
				delete(live.AccountBindings, accID)
			}
		}
		return nil
	})
}

// ClearManagedProfileCache 仅清理托管 Profile 缓存文件，保留 Cookies 与登录态。
func (s *Service) ClearManagedProfileCache(profileID string) (int64, error) {
	id := strings.TrimSpace(profileID)
	cfg := s.currentBrowserConfig()
	idx := findManagedProfileIndex(cfg.ManagedProfiles, id)
	if idx < 0 {
		return 0, fmt.Errorf("managed browser profile %q not found", id)
	}
	rootDir := s.profilesRoot()
	dirPath, _, err := browser.ResolveManagedProfileDir(rootDir, cfg.ManagedProfiles[idx])
	if err != nil {
		return 0, err
	}
	running := browser.RunningManagedProfileDirs(rootDir, []string{dirPath})
	if browser.IsProfileDirRunning(running, dirPath) {
		return 0, fmt.Errorf("profile is currently running; please close its browser window first")
	}
	return browser.ClearManagedProfileCacheAt(dirPath)
}

// CloseManagedProfile 关闭指定托管 Profile 正在运行的浏览器主进程。
func (s *Service) CloseManagedProfile(profileID string) error {
	id := strings.TrimSpace(profileID)
	cfg := s.currentBrowserConfig()
	idx := findManagedProfileIndex(cfg.ManagedProfiles, id)
	if idx < 0 {
		return browser.CloseManagedProfileInstance(s.profilesRoot(), id)
	}
	dirPath, _, err := browser.ResolveManagedProfileDir(s.profilesRoot(), cfg.ManagedProfiles[idx])
	if err != nil {
		return err
	}
	return browser.CloseManagedProfileDir(dirPath)
}

// AddCustomBrowser 手动登记本机浏览器可执行文件路径（支持可选额外启动参数）。
func (s *Service) AddCustomBrowser(req model.AddCustomBrowserRequest) (model.CustomBrowserEntry, error) {
	name := strings.TrimSpace(req.Name)
	exePath := strings.TrimSpace(req.ExecutablePath)
	extraArgs := strings.TrimSpace(req.ExtraArgs)
	if name == "" || exePath == "" {
		return model.CustomBrowserEntry{}, fmt.Errorf("browser name and executable path are required")
	}
	if _, err := model.ParseHostLaunchArgs(extraArgs); err != nil {
		return model.CustomBrowserEntry{}, fmt.Errorf("invalid extra launch args: %w", err)
	}
	entry := model.CustomBrowserEntry{
		ID:             browser.GenerateCustomBrowserID(),
		Name:           name,
		Engine:         model.NormalizeBrowserEngine(req.Engine),
		ExecutablePath: exePath,
		ExtraArgs:      extraArgs,
	}
	if err := s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		cfg.CustomBrowsers = append(cfg.CustomBrowsers, entry)
		return nil
	}); err != nil {
		return model.CustomBrowserEntry{}, err
	}
	return entry, nil
}

// RemoveCustomBrowser 移除自定义浏览器条目并清理悬空的默认/账号引用（托管 Profile 保留记录但标记不可用）。
func (s *Service) RemoveCustomBrowser(browserID string) error {
	id := strings.TrimSpace(browserID)
	if id == "" {
		return fmt.Errorf("browser id is required")
	}
	return s.saveBrowserConfig(func(cfg *model.ExternalBrowserConfig) error {
		next := make([]model.CustomBrowserEntry, 0, len(cfg.CustomBrowsers))
		for _, item := range cfg.CustomBrowsers {
			if item.ID != id {
				next = append(next, item)
			}
		}
		cfg.CustomBrowsers = next
		if cfg.DefaultTarget != nil && cfg.DefaultTarget.BrowserID == id {
			cfg.DefaultTarget = nil
		}
		for accID, target := range cfg.AccountBindings {
			if target.BrowserID == id {
				delete(cfg.AccountBindings, accID)
			}
		}
		return nil
	})
}
