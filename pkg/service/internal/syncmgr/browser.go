package syncmgr

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

// 在账号草稿确定本机 ID 后准备配置，账号成功落盘后再提交并广播。
type browserRestore struct {
	items    map[string]syncvault.AccountBrowser
	pending  []string
	ids      map[string]string
	created  []string
	config   *model.ExternalBrowserConfig
	deleted  map[string]bool
	revision int64
}

func (r *browserRestore) cleanup() {
	// 只移除本次新建且仍为空的目录。
	for _, dir := range r.created {
		_ = os.Remove(dir)
	}
}

func (r *browserRestore) prepare(s *Coordinator, accounts []model.AccountInfo, removed []string) error {
	if len(r.items)+len(r.pending)+len(removed) == 0 {
		return nil
	}
	if s.Config == nil || s.UpdateConfig == nil {
		return errors.New("本机浏览器配置不可用")
	}
	cfg := s.Config.Get()
	browser := &cfg.ExternalBrowser
	ids := browserAccountIDs(accounts, r.items)
	if len(ids) != len(r.items) {
		return errors.New("账号列表已变化，请重新检查差异")
	}
	// 重试时跳过已重新登录的账号，不清理未参与删除的其他绑定。
	unbound := make(map[string]bool)
	for _, id := range r.pending {
		unbound[id] = true
	}
	for _, a := range s.Accounts.AccountsSnapshotReadOnly() {
		delete(unbound, a.ID)
	}
	for _, id := range removed {
		if _, ok := browser.AccountBindings[id]; ok {
			unbound[id] = true
		}
	}
	for id := range unbound {
		delete(browser.AccountBindings, id)
	}
	if len(r.items) > 0 && browser.AccountBindings == nil {
		browser.AccountBindings = make(map[string]model.BrowserLaunchTarget)
	}
	profiles := make(map[string]int)
	for _, key := range slices.Sorted(maps.Keys(r.items)) {
		b, id := r.items[key], ids[key]
		if b.Mode == model.BrowserTargetSystemDefault {
			delete(browser.AccountBindings, id)
			continue
		}
		if b.Profile == nil {
			target := model.BrowserLaunchTarget{Mode: b.Mode, BrowserID: b.BrowserID, ProfileDirectory: b.ProfileDirectory}
			target.NeedsConfirmation = browser.AccountBindings[id] != target
			browser.AccountBindings[id] = target
			continue
		}
		idx, ok := profiles[b.Profile.Key]
		if !ok {
			var err error
			idx, err = s.restoreBrowserProfile(browser, b, &r.created)
			if err != nil {
				return err
			}
			profiles[b.Profile.Key] = idx
		} else if !matchesBrowserProfile(browser.ManagedProfiles[idx], b) {
			return errors.New("同一浏览器环境有多份不同配置，请核对账号绑定后重试")
		}
		browser.AccountBindings[id] = model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: browser.ManagedProfiles[idx].ID}
	}
	before := s.Config.ReadOnlySnapshot()
	if before.ConfigRevision != cfg.ConfigRevision {
		return errors.New("本机配置已变化，请重新检查差异")
	}
	if err := checkSharedBrowserChanges(before.ExternalBrowser, *browser, ids); err != nil {
		return err
	}
	next := slices.Sorted(maps.Keys(unbound))
	if !reflect.DeepEqual(before.ExternalBrowser, *browser) {
		r.ids, r.config, r.revision = ids, browser, cfg.ConfigRevision
		r.deleted = unbound
	}
	if !slices.Equal(r.pending, next) {
		if err := s.Store.SetPendingBrowserUnbinds(next); err != nil {
			return err
		}
		r.pending = next
	}
	return nil
}

func (r *browserRestore) commit(s *Coordinator) error {
	if r.config != nil {
		_, err := s.UpdateConfig(func(live *model.AppConfig, accounts []model.AccountInfo) error {
			if live.ConfigRevision != r.revision || !maps.Equal(r.ids, browserAccountIDs(accounts, r.items)) {
				return errors.New("本机配置或账号已变化，请重新检查差异")
			}
			for _, acc := range accounts {
				if r.deleted[acc.ID] {
					return errors.New("账号已重新登录，请重新检查差异")
				}
			}
			live.ExternalBrowser = *r.config
			return nil
		})
		if err != nil {
			return err
		}
		r.created = nil
	}
	if len(r.pending) > 0 {
		return s.Store.SetPendingBrowserUnbinds(nil)
	}
	return nil
}

// 共享同一目录的其他账号没有参与恢复时，不允许通过一份旧备份改写它们的环境设置。
func checkSharedBrowserChanges(before, after model.ExternalBrowserConfig, ids map[string]string) error {
	included := make(map[string]bool, len(ids))
	for _, id := range ids {
		included[id] = true
	}
	for id, target := range after.AccountBindings {
		if included[id] || target.Mode != model.BrowserTargetManagedProfile {
			continue
		}
		if !reflect.DeepEqual(syncvault.ExtractAccountBrowser(before, id), syncvault.ExtractAccountBrowser(after, id)) {
			return errors.New("该浏览器环境还绑定了本次未恢复的账号，请先核对共享绑定，或取消勾选浏览器配置")
		}
	}
	return nil
}

func browserAccountIDs(accounts []model.AccountInfo, items map[string]syncvault.AccountBrowser) map[string]string {
	result := make(map[string]string, len(items))
	for _, a := range accounts {
		key := syncvault.AccountKeyForEmail(a.Profile.Email)
		if _, exists := items[key]; exists {
			result[key] = a.ID
		}
	}
	return result
}

func (s *Coordinator) restoreBrowserProfile(cfg *model.ExternalBrowserConfig, b syncvault.AccountBrowser, created *[]string) (int, error) {
	now := time.Now().UnixMilli()
	for i, p := range cfg.ManagedProfiles {
		if syncvault.BrowserProfileKey(p) != b.Profile.Key {
			continue
		}
		if cmp.Or(p.SyncBrowserID, p.BrowserID) != b.BrowserID ||
			(p.SyncBrowserEngine != "" && b.BrowserEngine != "" && p.SyncBrowserEngine != b.BrowserEngine) {
			return 0, errors.New("浏览器类型与本机已有环境不一致，已停止恢复")
		}
		next := withBrowserSettings(p, *b.Profile)
		if p.SyncBrowserID != "" && p.SyncBrowserEngine == "" {
			next.SyncBrowserEngine = b.BrowserEngine
		}
		if !reflect.DeepEqual(next, p) {
			next.UpdatedAt = now
			cfg.ManagedProfiles[i] = next
		}
		return i, nil
	}
	root := strings.TrimSpace(cfg.ProfilesRootDir)
	if root == "" && s.Paths != nil {
		root = s.Paths.BrowserProfilesDir()
	}
	if !filepath.IsAbs(root) {
		return 0, errors.New("请先设置本机浏览器环境目录")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return 0, err
	}
	dir, err := os.MkdirTemp(root, "bp_")
	if err != nil {
		return 0, err
	}
	*created = append(*created, dir)
	id := filepath.Base(dir)
	for _, p := range cfg.ManagedProfiles {
		if p.ID == id {
			return 0, errors.New("新建的浏览器环境与本机 ID 重复，请重试")
		}
	}
	profile := model.ManagedBrowserProfile{ID: id, DirectoryPath: id, SyncID: b.Profile.Key, BrowserID: b.BrowserID, CreatedAt: now, UpdatedAt: now}
	if b.RequiresLocalBrowser() {
		// 自定义程序的随机 ID 仅在来源机器有效，禁止按同名或同 ID 自动执行。
		profile.SyncBrowserID, profile.SyncBrowserEngine = b.BrowserID, b.BrowserEngine
		profile.BrowserID = ""
	}
	cfg.ManagedProfiles = append(cfg.ManagedProfiles, withBrowserSettings(profile, *b.Profile))
	return len(cfg.ManagedProfiles) - 1, nil
}

func withBrowserSettings(p model.ManagedBrowserProfile, b syncvault.BrowserProfile) model.ManagedBrowserProfile {
	p.Name, p.Note = b.Name, b.Note
	p.ProxyMode, p.CustomProxy = b.ProxyMode, b.CustomProxy
	p.TimezoneMode, p.Timezone, p.Language = b.TimezoneMode, b.Timezone, b.Language
	p.FingerprintMode, p.FingerprintSeed, p.FingerprintOverride = b.FingerprintMode, b.FingerprintSeed, b.FingerprintOverride
	return p
}

func matchesBrowserProfile(p model.ManagedBrowserProfile, b syncvault.AccountBrowser) bool {
	return cmp.Or(p.SyncBrowserID, p.BrowserID) == b.BrowserID && (p.SyncBrowserEngine == "" || p.SyncBrowserEngine == b.BrowserEngine) &&
		reflect.DeepEqual(p, withBrowserSettings(p, *b.Profile))
}
