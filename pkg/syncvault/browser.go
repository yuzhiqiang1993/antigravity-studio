package syncvault

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountBrowser 是单账号的可迁移配置。缺字段表示未备份，system_default 表示已主动解绑。
// 系统 Profile 只保存名称，独立环境只保存配置，不能从文件指定可执行程序、启动参数或数据路径。
type AccountBrowser struct {
	Mode             string              `json:"mode"`
	BrowserID        string              `json:"browser_id,omitempty"`
	BrowserEngine    model.BrowserEngine `json:"browser_engine,omitempty"`
	ProfileDirectory string              `json:"profile_directory,omitempty"`
	Profile          *BrowserProfile     `json:"profile,omitempty"`
}

type BrowserProfile struct {
	Key                 string                            `json:"key"`
	Name                string                            `json:"name"`
	Note                string                            `json:"note,omitempty"`
	ProxyMode           string                            `json:"proxy_mode"`
	CustomProxy         *model.BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	TimezoneMode        string                            `json:"timezone_mode"`
	Timezone            string                            `json:"timezone,omitempty"`
	Language            string                            `json:"language,omitempty"`
	FingerprintMode     string                            `json:"fingerprint_mode"`
	FingerprintSeed     string                            `json:"fingerprint_seed,omitempty"`
	FingerprintOverride *model.BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
}

// BrowserProfileKey 区分同名或同 ID 的独立环境。还原后沿用来源标识，本机 ID 和目录另行分配。
func BrowserProfileKey(p model.ManagedBrowserProfile) string {
	if p.SyncID != "" {
		return p.SyncID
	}
	return hashJSON(json.Marshal([]string{p.ID, p.BrowserID, fmt.Sprint(p.CreatedAt)}))
}

func ExtractAccountBrowser(cfg model.ExternalBrowserConfig, accountID string) *AccountBrowser {
	t, ok := cfg.AccountBindings[accountID]
	if !ok || t.Mode == model.BrowserTargetSystemDefault {
		return nil
	}
	b := &AccountBrowser{Mode: t.Mode, BrowserID: t.BrowserID, ProfileDirectory: t.ProfileDirectory}
	if t.Mode == model.BrowserTargetManagedProfile {
		for _, p := range cfg.ManagedProfiles {
			if p.ID != t.ProfileID {
				continue
			}
			b.BrowserID, b.BrowserEngine = p.SyncBrowserID, p.SyncBrowserEngine
			if b.BrowserID == "" {
				b.BrowserID = p.BrowserID
				for _, entry := range cfg.CustomBrowsers {
					if entry.ID == p.BrowserID {
						b.BrowserEngine = entry.Engine
						break
					}
				}
			}
			b.Profile = &BrowserProfile{
				Key: BrowserProfileKey(p), Name: p.Name, Note: p.Note,
				ProxyMode:    model.NormalizeBrowserProxyMode(p.ProxyMode),
				TimezoneMode: model.NormalizeBrowserTimezoneMode(p.TimezoneMode), Language: p.Language,
				FingerprintMode: model.NormalizeBrowserFingerprintMode(p.FingerprintMode),
				FingerprintSeed: p.FingerprintSeed, FingerprintOverride: p.FingerprintOverride,
			}
			if b.Profile.ProxyMode == model.BrowserProxyModeCustom {
				b.Profile.CustomProxy = p.CustomProxy
			}
			if b.Profile.TimezoneMode == model.BrowserTimezoneModeCustom {
				b.Profile.Timezone = p.Timezone
			}
			break
		}
	}
	return b
}

func (b *AccountBrowser) contentHash() string {
	if b == nil || b.Mode == model.BrowserTargetSystemDefault {
		return "unbound"
	}
	return hashJSON(json.Marshal(b))
}

func (b *AccountBrowser) RequiresLocalBrowser() bool {
	return b != nil && b.Profile != nil && (b.BrowserEngine != "" || strings.HasPrefix(b.BrowserID, "custom_"))
}

func (b *AccountBrowser) needsConfirmationOn(cfg model.ExternalBrowserConfig) bool {
	if b == nil {
		return false
	}
	if b.Profile == nil {
		return b.Mode == model.BrowserTargetSystemProfile || b.Mode == model.BrowserTargetCustomBrowser
	}
	if !b.RequiresLocalBrowser() {
		return false
	}
	for _, p := range cfg.ManagedProfiles {
		if BrowserProfileKey(p) == b.Profile.Key {
			return p.BrowserID == ""
		}
	}
	return true
}

func validBrowserName(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && s != "." && s != ".." && len(s) <= 255 &&
		!strings.ContainsAny(s, "\x00\r\n/\\:") && !strings.HasPrefix(s, "-")
}

// Valid 不信任明文归档或远端 JSON。校验失败时不把原始配置回显到错误消息。
func (b *AccountBrowser) Valid() bool {
	if b == nil {
		return true
	}
	if b.Mode == model.BrowserTargetSystemDefault {
		return *b == (AccountBrowser{Mode: model.BrowserTargetSystemDefault})
	}
	if !validBrowserName(b.BrowserID) {
		return false
	}
	if b.BrowserEngine != "" && (b.Profile == nil || (b.BrowserEngine != model.BrowserEngineChromium && b.BrowserEngine != model.BrowserEngineGecko)) {
		return false
	}
	if b.Mode == model.BrowserTargetSystemProfile || b.Mode == model.BrowserTargetCustomBrowser {
		return b.Profile == nil && (b.ProfileDirectory == "" || validBrowserName(b.ProfileDirectory))
	}
	p := b.Profile
	if b.Mode != model.BrowserTargetManagedProfile || p == nil || b.ProfileDirectory != "" || strings.TrimSpace(p.Name) == "" || len(p.Key) != 64 {
		return false
	}
	if _, err := hex.DecodeString(p.Key); err != nil {
		return false
	}
	if p.ProxyMode != model.NormalizeBrowserProxyMode(p.ProxyMode) || p.TimezoneMode != model.NormalizeBrowserTimezoneMode(p.TimezoneMode) || p.FingerprintMode != model.NormalizeBrowserFingerprintMode(p.FingerprintMode) {
		return false
	}
	if p.ProxyMode == model.BrowserProxyModeCustom {
		proxy, err := model.NormalizeBrowserCustomProxy(p.CustomProxy)
		if err != nil || *proxy != *p.CustomProxy || strings.ContainsRune(proxy.Host, '\x00') {
			return false
		}
	} else if p.CustomProxy != nil {
		return false
	}
	if p.TimezoneMode == model.BrowserTimezoneModeCustom {
		if tz, err := model.ValidateBrowserTimezone(p.Timezone); err != nil || tz != p.Timezone {
			return false
		}
	} else if p.Timezone != "" {
		return false
	}
	lang, langErr := model.ValidateBrowserLanguage(p.Language)
	seed, seedErr := model.ValidateBrowserFingerprintSeed(p.FingerprintSeed)
	_, overrideErr := model.NormalizeBrowserFingerprintOverride(p.FingerprintOverride)
	return langErr == nil && lang == p.Language && seedErr == nil && seed == p.FingerprintSeed && overrideErr == nil
}

// ArchiveBrowsers 只接受同一归档内可导入的存活账号，按邮箱重新建立索引。
func ArchiveBrowsers(payload *ArchivePayload) (map[string]AccountBrowser, error) {
	out := make(map[string]AccountBrowser)
	if !payload.Scope.Accounts || !payload.Scope.IncludeAccountBrowser {
		return out, nil
	}
	profiles := make(map[string]string)
	for _, a := range payload.Accounts {
		if a.Browser == nil || a.DeletedAt != 0 || !model.IsValidAccountEmail(a.Email) || strings.TrimSpace(a.RefreshToken) == "" {
			continue
		}
		key := AccountKeyForEmail(a.Email)
		if _, exists := out[key]; exists || !a.Browser.Valid() || a.Browser.Mode == model.BrowserTargetSystemDefault {
			return nil, errors.New("备份中的浏览器配置无效，请取消勾选浏览器配置后再恢复")
		}
		if p := a.Browser.Profile; p != nil {
			hash := a.Browser.contentHash()
			if existing, ok := profiles[p.Key]; ok && hash != existing {
				return nil, errors.New("备份中同一个浏览器环境有多份不同配置，请取消勾选浏览器配置后再恢复")
			}
			profiles[p.Key] = hash
		}
		out[key] = *a.Browser
	}
	return out, nil
}

func previewArchiveBrowsers(res *model.EncryptedBackupInspectResult, payload *ArchivePayload, local map[string]AccountShard, cfg model.ExternalBrowserConfig, language string) {
	items, err := ArchiveBrowsers(payload)
	if err != nil {
		res.Warnings = append(res.Warnings, msgArchiveBrowserSkipped.Text(language))
		return
	}
	res.BrowserCount = len(items)
	for i := range res.Accounts {
		d := &res.Accounts[i]
		b, ok := items[d.AccountKey]
		if !ok || d.Action == model.SyncActionDeleteLocal {
			continue
		}
		d.BrowserAction = model.SyncActionUpToDate
		if b.contentHash() != local[d.AccountKey].Browser.contentHash() {
			d.BrowserAction = model.SyncActionUpdateLocal
			d.BrowserNeedsConfirmation = b.needsConfirmationOn(cfg)
		}
	}
}
