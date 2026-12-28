package syncvault

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// BrowserBundleKey 远端独立浏览器配置包路径（加密模式）。
	BrowserBundleKey = "browser/config.enc"
	// BrowserBundlePlainKey 远端独立浏览器配置包路径（明文 JSON 模式）。
	BrowserBundlePlainKey = "browser/config.json"
)

// BrowserBundleProfile 描述一个可跨机迁移的独立托管浏览器环境（含未绑定账号的空闲环境）。
type BrowserBundleProfile struct {
	BrowserID     string              `json:"browser_id"`
	BrowserEngine model.BrowserEngine `json:"browser_engine,omitempty"`
	Profile       BrowserProfile      `json:"profile"`
}

// BrowserBundlePayload 保存全局默认浏览器、启动网址、全部独立环境与账号绑定映射。
// 绝不携带本机可执行程序路径、启动参数或物理数据目录。
type BrowserBundlePayload struct {
	DefaultTarget   *model.BrowserLaunchTarget `json:"default_target,omitempty"`
	LaunchURLs      []string                   `json:"launch_urls,omitempty"`
	ManagedProfiles []BrowserBundleProfile     `json:"managed_profiles,omitempty"`
	AccountBindings map[string]AccountBrowser  `json:"account_bindings,omitempty"`
}

// BrowserBundleShard 是远端存储的独立浏览器配置分片。
type BrowserBundleShard struct {
	Payload          BrowserBundlePayload `json:"payload"`
	ContentHash      string               `json:"content_hash"`
	UpdatedAt        int64                `json:"updated_at"`
	UpdatedByMachine string               `json:"updated_by_machine,omitempty"`
}

// ExtractBrowserBundle 提取本机完整浏览器配置（全部独立环境 + 全局默认目标 + 启动网址 + 按邮箱索引的绑定）。
func ExtractBrowserBundle(cfg model.ExternalBrowserConfig, accounts []model.AccountInfo) BrowserBundlePayload {
	customEngine := make(map[string]model.BrowserEngine, len(cfg.CustomBrowsers))
	for _, entry := range cfg.CustomBrowsers {
		customEngine[entry.ID] = entry.Engine
	}

	profiles := make([]BrowserBundleProfile, 0, len(cfg.ManagedProfiles))
	for _, p := range cfg.ManagedProfiles {
		browserID, engine := p.SyncBrowserID, p.SyncBrowserEngine
		if browserID == "" {
			browserID = p.BrowserID
			engine = customEngine[p.BrowserID]
		}
		bp := BrowserProfile{
			Key:                 BrowserProfileKey(p),
			Name:                p.Name,
			Note:                p.Note,
			ProxyMode:           model.NormalizeBrowserProxyMode(p.ProxyMode),
			TimezoneMode:        model.NormalizeBrowserTimezoneMode(p.TimezoneMode),
			Language:            p.Language,
			FingerprintMode:     model.NormalizeBrowserFingerprintMode(p.FingerprintMode),
			FingerprintSeed:     p.FingerprintSeed,
			FingerprintOverride: p.FingerprintOverride,
		}
		if bp.ProxyMode == model.BrowserProxyModeCustom {
			bp.CustomProxy = p.CustomProxy
		}
		if bp.TimezoneMode == model.BrowserTimezoneModeCustom {
			bp.Timezone = p.Timezone
		}
		profiles = append(profiles, BrowserBundleProfile{
			BrowserID:     browserID,
			BrowserEngine: engine,
			Profile:       bp,
		})
	}
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].Profile.Key < profiles[j].Profile.Key
	})

	bindings := make(map[string]AccountBrowser)
	for _, acc := range accounts {
		email := strings.TrimSpace(acc.Profile.Email)
		if !model.IsValidAccountEmail(email) {
			continue
		}
		if b := ExtractAccountBrowser(cfg, acc.ID); b != nil {
			bindings[AccountKeyForEmail(email)] = *b
		}
	}
	if len(bindings) == 0 {
		bindings = nil
	}

	var defTarget *model.BrowserLaunchTarget
	if cfg.DefaultTarget != nil && cfg.DefaultTarget.Mode != "" && cfg.DefaultTarget.Mode != model.BrowserTargetSystemDefault {
		dt := *cfg.DefaultTarget
		dt.NeedsConfirmation = false
		if dt.Mode == model.BrowserTargetManagedProfile {
			for _, p := range cfg.ManagedProfiles {
				if p.ID == dt.ProfileID {
					dt.ProfileID = BrowserProfileKey(p)
					break
				}
			}
		}
		defTarget = &dt
	}

	var urls []string
	if len(cfg.LaunchURLs) > 0 {
		if norm, err := model.NormalizeBrowserLaunchURLs(cfg.LaunchURLs); err == nil && len(norm) > 0 {
			urls = norm
		}
	}

	return BrowserBundlePayload{
		DefaultTarget:   defTarget,
		LaunchURLs:      urls,
		ManagedProfiles: profiles,
		AccountBindings: bindings,
	}
}

// ValidateBrowserBundle 严格校验跨机恢复前的独立浏览器配置包，防非法名称或伪造路径。
func ValidateBrowserBundle(p BrowserBundlePayload) error {
	seenKeys := make(map[string]bool, len(p.ManagedProfiles))
	for _, item := range p.ManagedProfiles {
		probe := AccountBrowser{
			Mode:          model.BrowserTargetManagedProfile,
			BrowserID:     item.BrowserID,
			BrowserEngine: item.BrowserEngine,
			Profile:       &item.Profile,
		}
		if !probe.Valid() || seenKeys[item.Profile.Key] {
			return errors.New("备份中的独立浏览器环境配置无效，请取消勾选浏览器配置后再恢复")
		}
		seenKeys[item.Profile.Key] = true
	}
	for _, key := range slices.Sorted(maps.Keys(p.AccountBindings)) {
		b := p.AccountBindings[key]
		if !b.Valid() {
			return errors.New("备份中的账号浏览器绑定无效，请取消勾选浏览器配置后再恢复")
		}
	}
	if len(p.LaunchURLs) > 0 {
		if _, err := model.NormalizeBrowserLaunchURLs(p.LaunchURLs); err != nil {
			return errors.New("备份中的浏览器启动网址格式无效")
		}
	}
	return nil
}

// BrowserBundleContentHash 计算独立浏览器配置包的稳定摘要。
func BrowserBundleContentHash(p BrowserBundlePayload) string {
	return hashJSON(json.Marshal(p))
}

// IsEmptyBrowserBundle 判断浏览器配置包是否完全为空默认状态。
func IsEmptyBrowserBundle(p BrowserBundlePayload) bool {
	return p.DefaultTarget == nil && len(p.LaunchURLs) == 0 && len(p.ManagedProfiles) == 0 && len(p.AccountBindings) == 0
}

func planBrowserBundle(in SyncPlanInput, plan *SyncPlan, now int64) {
	localPayload := ExtractBrowserBundle(in.LocalConfig.ExternalBrowser, in.LocalAccounts)
	localHash := BrowserBundleContentHash(localPayload)
	preview := model.SyncBrowserBundlePreview{
		ProfilesLocal:   len(localPayload.ManagedProfiles),
		BindingsLocal:   len(localPayload.AccountBindings),
		LaunchURLsLocal: len(localPayload.LaunchURLs),
	}
	if in.Remote.BrowserBundle != nil {
		rp := in.Remote.BrowserBundle.Payload
		preview.ProfilesRemote = len(rp.ManagedProfiles)
		preview.BindingsRemote = len(rp.AccountBindings)
		preview.LaunchURLsRemote = len(rp.LaunchURLs)
	}
	if !in.Scope.BrowserProfiles {
		preview.Action = model.SyncActionSkipped
		plan.Preview.BrowserBundle = preview
		return
	}

	if in.Remote.BrowserBundle == nil {
		if IsEmptyBrowserBundle(localPayload) {
			preview.Action = model.SyncActionUpToDate
			plan.Preview.BrowserBundle = preview
			return
		}
		preview.Action = model.SyncActionPushRemote
		plan.BrowserBundlePushToRemote = &BrowserBundleShard{
			Payload: localPayload, ContentHash: localHash, UpdatedAt: now, UpdatedByMachine: in.LocalState.MachineName,
		}
		recordBrowserBundleState(&plan.NextLocalState, localHash, now)
		plan.Preview.BrowserBundle = preview
		return
	}

	remoteHash := in.Remote.BrowserBundle.ContentHash
	if remoteHash == "" {
		remoteHash = BrowserBundleContentHash(in.Remote.BrowserBundle.Payload)
	}
	if localHash == remoteHash {
		preview.Action = model.SyncActionUpToDate
		recordBrowserBundleState(&plan.NextLocalState, localHash, now)
		plan.Preview.BrowserBundle = preview
		return
	}

	baseHash := in.LocalState.BaseBrowserBundleHash
	localChanged := baseHash == "" || localHash != baseHash
	remoteChanged := baseHash == "" || remoteHash != baseHash
	if baseHash == "" && IsEmptyBrowserBundle(localPayload) {
		localChanged = false
	}
	if !localChanged && remoteChanged {
		rp := in.Remote.BrowserBundle.Payload
		preview.Action = model.SyncActionUpdateLocal
		plan.BrowserBundleApplyToLocal = &rp
		recordBrowserBundleState(&plan.NextLocalState, remoteHash, in.Remote.BrowserBundle.UpdatedAt)
		plan.Preview.BrowserBundle = preview
		return
	}
	if localChanged && !remoteChanged {
		preview.Action = model.SyncActionPushRemote
		plan.BrowserBundlePushToRemote = &BrowserBundleShard{
			Payload: localPayload, ContentHash: localHash, UpdatedAt: now, UpdatedByMachine: in.LocalState.MachineName,
		}
		recordBrowserBundleState(&plan.NextLocalState, localHash, now)
		plan.Preview.BrowserBundle = preview
		return
	}

	switch in.BrowserConflictOverride {
	case model.SyncConflictUseRemote:
		rp := in.Remote.BrowserBundle.Payload
		preview.Action = model.SyncActionUpdateLocal
		plan.BrowserBundleApplyToLocal = &rp
		recordBrowserBundleState(&plan.NextLocalState, remoteHash, in.Remote.BrowserBundle.UpdatedAt)
	case model.SyncConflictUseLocal:
		preview.Action = model.SyncActionPushRemote
		plan.BrowserBundlePushToRemote = &BrowserBundleShard{
			Payload: localPayload, ContentHash: localHash, UpdatedAt: now, UpdatedByMachine: in.LocalState.MachineName,
		}
		recordBrowserBundleState(&plan.NextLocalState, localHash, now)
	default:
		preview.Action = model.SyncActionConflict
		preview.Conflict = true
		plan.Preview.BrowserConflicts++
	}
	plan.Preview.BrowserBundle = preview
}

func recordBrowserBundleState(state *LocalSyncState, hash string, updatedAt int64) {
	state.BaseBrowserBundleHash = hash
	state.LastLocalBrowserBundleHash = hash
	state.LocalBrowserBundleUpdatedAt = updatedAt
}
