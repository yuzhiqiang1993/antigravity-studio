package syncvault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// VaultHeaderKey 远端明文信封头路径。
	VaultHeaderKey = "vault.json"
	// AccountMetaKey 远端账号全局元数据路径（加密模式）。
	AccountMetaKey = "accounts/meta.enc"
	// AccountMetaPlainKey 远端账号全局元数据路径（明文 JSON 模式）。
	AccountMetaPlainKey = "accounts/meta.json"
	// BYOKConfigKey 远端 BYOK 与路由策略路径（加密模式）。
	BYOKConfigKey = "byok/config.enc"
	// BYOKConfigPlainKey 远端 BYOK 与路由策略路径（明文 JSON 模式）。
	BYOKConfigPlainKey = "byok/config.json"
	// AccountsPrefix 远端账号分片目录前缀。
	AccountsPrefix = "accounts"
	// MachinesPrefix 远端设备水印目录前缀。
	MachinesPrefix = "machines"
)

// AccountKeyForEmail 生成与本机随机 UUID 无关的确定性同步账号键（对齐 auth.NewAccountID 算法）。
func AccountKeyForEmail(email string) string {
	normalized := strings.ToLower(strings.TrimSpace(email))
	sum := sha256.Sum256([]byte(normalized))
	return "acc_" + hex.EncodeToString(sum[:8])
}

// AccountObjectKeyForMode 按加密模式返回单账号分片键（加密用 .enc，不加密用 .json）。
func AccountObjectKeyForMode(accountKey string, encrypted bool) string {
	ext := ".json"
	if encrypted {
		ext = ".enc"
	}
	return AccountsPrefix + "/" + accountKey + ext
}

// MachineObjectKeyForMode 按加密模式返回设备水印键（加密用 .enc，不加密用 .json）。
func MachineObjectKeyForMode(machineID string, encrypted bool) string {
	ext := ".json"
	if encrypted {
		ext = ".enc"
	}
	return MachinesPrefix + "/" + machineID + ext
}

// AccountShard 表示单账号的跨机同步分片（同时承载存活态或 DeletedAt 墓碑）。
type AccountShard struct {
	AccountKey       string                    `json:"account_key"`
	Email            string                    `json:"email"`
	Name             string                    `json:"name,omitempty"`
	AvatarURL        string                    `json:"avatar_url,omitempty"`
	Tier             model.AccountTier         `json:"tier,omitempty"`
	PlanName         *string                   `json:"plan_name,omitempty"`
	RefreshToken     string                    `json:"refresh_token,omitempty"`
	TokenType        string                    `json:"token_type,omitempty"`
	CustomNote       *string                   `json:"custom_note,omitempty"`
	Tags             []string                  `json:"tags,omitempty"`
	UltraTier        model.UltraTier           `json:"ultra_tier,omitempty"`
	IsPinned         bool                      `json:"is_pinned,omitempty"`
	SortOrder        int                       `json:"sort_order,omitempty"`
	AddedAt          int64                     `json:"added_at,omitempty"`
	ProxyConfig      *model.AccountProxyConfig `json:"proxy_config,omitempty"`
	Browser          *AccountBrowser           `json:"browser,omitempty"`
	UpdatedAt        int64                     `json:"updated_at"`
	DeletedAt        int64                     `json:"deleted_at,omitempty"`
	UpdatedByMachine string                    `json:"updated_by_machine,omitempty"`
}

// AccountMetaShard 表示账号池共享标签库与宿主删除抑制名单。
type AccountMetaShard struct {
	CustomTags               []string `json:"custom_tags"`
	SuppressedHostSyncEmails []string `json:"suppressed_host_sync_emails"`
	UpdatedAt                int64    `json:"updated_at"`
	UpdatedByMachine         string   `json:"updated_by_machine,omitempty"`
}

// BYOKPayload 仅包含可安全跨机同步的 BYOK 服务商、模型路由与调度策略白名单字段。
type BYOKPayload struct {
	Providers                       []model.Provider                         `json:"providers"`
	CanonicalModels                 []model.CanonicalModel                   `json:"canonical_models"`
	ProviderModelBindings           []model.ProviderModelBinding             `json:"provider_model_bindings"`
	ModelRouteVariants              []model.ModelRouteVariant                `json:"model_route_variants"`
	CustomRuntimeModelSlots         map[string]model.CustomRuntimeModelSlot  `json:"custom_runtime_model_slots,omitempty"`
	CompressionPolicyAssignments    []model.ModelCompressionPolicyAssignment `json:"compression_policy_assignments"`
	DisabledOfficialCatalogModelIDs []string                                 `json:"disabled_official_catalog_model_ids"`
	ModelPresets                    []model.ModelPreset                      `json:"model_presets,omitempty"`
	SubagentModelPolicy             model.SubagentModelPolicy                `json:"subagent_model_policy"`
	PolicyGuardianModelPolicy       model.PolicyGuardianModelPolicy          `json:"policy_guardian_model_policy"`
	AITitleModel                    string                                   `json:"ai_title_model,omitempty"`
	AccountPoolRelayConfig          model.AccountPoolRelayConfig             `json:"account_pool_relay_config"`
	ExcludedAccountEmails           []string                                 `json:"excluded_account_emails,omitempty"`
}

// BYOKShard 是远端加密存储的 BYOK 分片包装。
type BYOKShard struct {
	Payload          BYOKPayload `json:"payload"`
	ContentHash      string      `json:"content_hash"`
	UpdatedAt        int64       `json:"updated_at"`
	UpdatedByMachine string      `json:"updated_by_machine,omitempty"`
}

// MachineWatermarkShard 记录单台设备的最近同步摘要（各写各的文件，多机互不覆盖）。
type MachineWatermarkShard struct {
	MachineID   string `json:"machine_id"`
	MachineName string `json:"machine_name"`
	LastSyncAt  int64  `json:"last_sync_at"`
	Summary     string `json:"summary,omitempty"`
}

// AccountSyncBaseline 记录单账号在本机的同步水位线与本地观测变更时间。
type AccountSyncBaseline struct {
	Email          string `json:"email"`
	SyncedHash     string `json:"synced_hash,omitempty"`
	BrowserHash    string `json:"browser_hash,omitempty"`
	SyncedAt       int64  `json:"synced_at,omitempty"`
	LastLocalHash  string `json:"last_local_hash,omitempty"`
	LocalUpdatedAt int64  `json:"local_updated_at,omitempty"`
}

// TombstoneRecord 记录本机主动删除账号的墓碑时间戳，用于多机防复活。
type TombstoneRecord struct {
	AccountKey  string `json:"account_key"`
	Email       string `json:"email"`
	DeletedAt   int64  `json:"deleted_at"`
	MachineName string `json:"machine_name,omitempty"`
}

// LocalSyncState 保存在本机 <RootDir>/sync_state.v1.json，与 accounts.v1.json / config.v2.json 隔离。
type LocalSyncState struct {
	Version                     int                            `json:"version"`
	MachineID                   string                         `json:"machine_id"`
	MachineName                 string                         `json:"machine_name"`
	LastSyncAt                  int64                          `json:"last_sync_at,omitempty"`
	LastSyncMachine             string                         `json:"last_sync_machine,omitempty"`
	LastSyncSummary             string                         `json:"last_sync_summary,omitempty"`
	LastBackupDir               string                         `json:"last_backup_dir,omitempty"`
	PendingBrowserUnbindIDs     []string                       `json:"pending_browser_unbind_ids,omitempty"` // 仅本机使用，不进入远端分片或归档
	Accounts                    map[string]AccountSyncBaseline `json:"accounts,omitempty"`
	Tombstones                  map[string]TombstoneRecord     `json:"tombstones,omitempty"`
	BaseBYOKHash                string                         `json:"base_byok_hash,omitempty"`
	LastLocalBYOKHash           string                         `json:"last_local_byok_hash,omitempty"`
	LocalBYOKUpdatedAt          int64                          `json:"local_byok_updated_at,omitempty"`
	BasePasswordBookHash        string                         `json:"base_password_book_hash,omitempty"`
	LastLocalPasswordBookHash   string                         `json:"last_local_password_book_hash,omitempty"`
	LocalPasswordBookUpdatedAt  int64                          `json:"local_password_book_updated_at,omitempty"`
	BaseBrowserBundleHash       string                         `json:"base_browser_bundle_hash,omitempty"`
	LastLocalBrowserBundleHash  string                         `json:"last_local_browser_bundle_hash,omitempty"`
	LocalBrowserBundleUpdatedAt int64                          `json:"local_browser_bundle_updated_at,omitempty"`
}

// ExtractAccountShard 从本机 AccountInfo 构造可跨机同步的分片（剥离 AccessToken 与 CloudCodeProjectID）。
func ExtractAccountShard(acc model.AccountInfo, includeProxy bool, updatedAt int64, machineName string) (AccountShard, bool) {
	return ExtractAccountShardWithOptions(acc, includeProxy, true, updatedAt, machineName)
}

// ExtractAccountShardWithOptions 支持按需剥离 RefreshToken（仅导出元数据/标签/代理等非凭据信息）。
func ExtractAccountShardWithOptions(acc model.AccountInfo, includeProxy, includeCredentials bool, updatedAt int64, machineName string) (AccountShard, bool) {
	email := strings.TrimSpace(acc.Profile.Email)
	if !model.IsValidAccountEmail(email) {
		return AccountShard{}, false
	}
	rt := strings.TrimSpace(acc.Tokens.RefreshToken)
	if includeCredentials && rt == "" {
		return AccountShard{}, false
	}
	shard := AccountShard{
		AccountKey:       AccountKeyForEmail(email),
		Email:            email,
		Name:             strings.TrimSpace(acc.Profile.Name),
		AvatarURL:        strings.TrimSpace(acc.Profile.AvatarURL),
		Tier:             acc.Profile.Tier,
		PlanName:         cloneStringPtr(acc.Profile.PlanName),
		CustomNote:       normalizeNotePtr(acc.CustomNote),
		Tags:             normalizeTags(acc.Tags),
		UltraTier:        acc.UltraTier,
		IsPinned:         acc.IsPinned,
		SortOrder:        acc.SortOrder,
		AddedAt:          acc.AddedAt,
		UpdatedAt:        updatedAt,
		UpdatedByMachine: machineName,
	}
	if includeCredentials {
		shard.RefreshToken = rt
		shard.TokenType = strings.TrimSpace(acc.Tokens.TokenType)
	}
	if includeProxy && acc.ProxyConfig != nil {
		cp := *acc.ProxyConfig
		cp.Username = cloneStringPtr(cp.Username)
		cp.Password = cloneStringPtr(cp.Password)
		shard.ProxyConfig = &cp
	}
	return shard, true
}

// AccountContentHash 计算账号可同步字段的稳定摘要，忽略易变实时态与时间戳。
func AccountContentHash(shard AccountShard, includeProxy bool) string {
	type canonicalAccount struct {
		Email        string                    `json:"email"`
		Name         string                    `json:"name"`
		AvatarURL    string                    `json:"avatar_url"`
		Tier         model.AccountTier         `json:"tier"`
		PlanName     *string                   `json:"plan_name,omitempty"`
		RefreshToken string                    `json:"refresh_token"`
		CustomNote   *string                   `json:"custom_note,omitempty"`
		Tags         []string                  `json:"tags,omitempty"`
		UltraTier    model.UltraTier           `json:"ultra_tier,omitempty"`
		IsPinned     bool                      `json:"is_pinned,omitempty"`
		SortOrder    int                       `json:"sort_order,omitempty"`
		ProxyConfig  *model.AccountProxyConfig `json:"proxy_config,omitempty"`
	}
	tags := normalizeTags(shard.Tags)
	sort.Strings(tags)
	c := canonicalAccount{
		Email:        strings.ToLower(strings.TrimSpace(shard.Email)),
		Name:         strings.TrimSpace(shard.Name),
		AvatarURL:    strings.TrimSpace(shard.AvatarURL),
		Tier:         shard.Tier,
		PlanName:     cloneStringPtr(shard.PlanName),
		RefreshToken: strings.TrimSpace(shard.RefreshToken),
		CustomNote:   normalizeNotePtr(shard.CustomNote),
		Tags:         tags,
		UltraTier:    shard.UltraTier,
		IsPinned:     shard.IsPinned,
		SortOrder:    shard.SortOrder,
	}
	if includeProxy && shard.ProxyConfig != nil {
		c.ProxyConfig = shard.ProxyConfig
	}
	return hashJSON(json.Marshal(c))
}

// ExtractBYOKPayload 从 AppConfig 中按白名单提取可跨机同步的 BYOK 与路由配置，
// 同时剥离 Vertex 本地 credentials_file 路径并返回被跳过路径的服务商名称。
func ExtractBYOKPayload(cfg model.AppConfig, accounts []model.AccountInfo) (BYOKPayload, []string) {
	providers := make([]model.Provider, 0, len(cfg.Providers))
	var skippedCredFiles []string
	for _, p := range cfg.Providers {
		cp := p
		cp.ModelsEndpoint = cloneStringPtr(p.ModelsEndpoint)
		cp.GenerateEndpoint = cloneStringPtr(p.GenerateEndpoint)
		cp.APIKey = cloneStringPtr(p.APIKey)
		cp.Headers = maps.Clone(p.Headers)
		cp.HeaderOverrides = maps.Clone(p.HeaderOverrides)
		cp.GCPProjectID = cloneStringPtr(p.GCPProjectID)
		cp.GCPLocation = cloneStringPtr(p.GCPLocation)
		if p.CredentialsFile != nil && strings.TrimSpace(*p.CredentialsFile) != "" {
			name := strings.TrimSpace(p.Name)
			if name == "" {
				name = p.ID
			}
			skippedCredFiles = append(skippedCredFiles, name)
		}
		cp.CredentialsFile = nil
		providers = append(providers, cp)
	}

	relay := cfg.AccountPoolRelayConfig
	excludedEmails := mapExcludedIDsToEmails(relay.ExcludedAccountIDs, accounts)
	relay.ExcludedAccountIDs = nil

	disabled := slices.Clone(cfg.DisabledOfficialCatalogModelIDs)
	sort.Strings(disabled)

	payload := BYOKPayload{
		Providers:                       providers,
		CanonicalModels:                 slices.Clone(cfg.CanonicalModels),
		ProviderModelBindings:           slices.Clone(cfg.ProviderModelBindings),
		ModelRouteVariants:              slices.Clone(cfg.ModelRouteVariants),
		CustomRuntimeModelSlots:         maps.Clone(cfg.CustomRuntimeModelSlots),
		CompressionPolicyAssignments:    slices.Clone(cfg.CompressionPolicyAssignments),
		DisabledOfficialCatalogModelIDs: disabled,
		ModelPresets:                    slices.Clone(cfg.ModelPresets),
		SubagentModelPolicy:             cfg.SubagentModelPolicy,
		PolicyGuardianModelPolicy:       cfg.PolicyGuardianModelPolicy,
		AITitleModel:                    strings.TrimSpace(cfg.AITitleModel),
		AccountPoolRelayConfig:          relay,
		ExcludedAccountEmails:           excludedEmails,
	}
	sort.Strings(skippedCredFiles)
	return payload, skippedCredFiles
}

// BYOKContentHash 计算 BYOKPayload 的稳定内容摘要。
func BYOKContentHash(payload BYOKPayload) string {
	return hashJSON(json.Marshal(payload))
}

// IsEmptyBYOK 判断当前 BYOK 负载是否几乎为空（无服务商/绑定/变体/预设且策略全为默认）。
func IsEmptyBYOK(p BYOKPayload) bool {
	return len(p.Providers) == 0 &&
		len(p.ProviderModelBindings) == 0 &&
		len(p.ModelRouteVariants) == 0 &&
		len(p.ModelPresets) == 0 &&
		len(p.DisabledOfficialCatalogModelIDs) == 0 &&
		len(p.ExcludedAccountEmails) == 0 &&
		p.AITitleModel == ""
}

// ApplyBYOKPayload 将同步的 BYOKPayload 安全合入目标 AppConfig，保留本机独占配置及既有本地 credentials_file。
func ApplyBYOKPayload(target *model.AppConfig, payload BYOKPayload, accounts []model.AccountInfo) {
	if target == nil {
		return
	}
	existingCredFiles := make(map[string]*string, len(target.Providers))
	for _, p := range target.Providers {
		if p.CredentialsFile != nil && strings.TrimSpace(*p.CredentialsFile) != "" {
			existingCredFiles[p.ID] = cloneStringPtr(p.CredentialsFile)
		}
	}
	nextProviders := make([]model.Provider, 0, len(payload.Providers))
	for _, p := range payload.Providers {
		cp := p
		cp.ModelsEndpoint = cloneStringPtr(p.ModelsEndpoint)
		cp.GenerateEndpoint = cloneStringPtr(p.GenerateEndpoint)
		cp.APIKey = cloneStringPtr(p.APIKey)
		cp.Headers = maps.Clone(p.Headers)
		cp.HeaderOverrides = maps.Clone(p.HeaderOverrides)
		cp.GCPProjectID = cloneStringPtr(p.GCPProjectID)
		cp.GCPLocation = cloneStringPtr(p.GCPLocation)
		cp.CredentialsFile = nil
		if localCred, ok := existingCredFiles[cp.ID]; ok && (cp.APIKey == nil || strings.TrimSpace(*cp.APIKey) == "") {
			cp.CredentialsFile = localCred
		}
		nextProviders = append(nextProviders, cp)
	}

	target.Providers = nonNilSlice(nextProviders)
	target.CanonicalModels = nonNilSlice(slices.Clone(payload.CanonicalModels))
	target.ProviderModelBindings = nonNilSlice(slices.Clone(payload.ProviderModelBindings))
	target.ModelRouteVariants = nonNilSlice(slices.Clone(payload.ModelRouteVariants))
	target.CustomRuntimeModelSlots = maps.Clone(payload.CustomRuntimeModelSlots)
	target.CompressionPolicyAssignments = nonNilSlice(slices.Clone(payload.CompressionPolicyAssignments))
	target.DisabledOfficialCatalogModelIDs = nonNilSlice(slices.Clone(payload.DisabledOfficialCatalogModelIDs))
	target.ModelPresets = slices.Clone(payload.ModelPresets)
	target.SubagentModelPolicy = payload.SubagentModelPolicy
	target.PolicyGuardianModelPolicy = payload.PolicyGuardianModelPolicy
	target.AITitleModel = strings.TrimSpace(payload.AITitleModel)

	relay := payload.AccountPoolRelayConfig
	relay.ExcludedAccountIDs = model.NormalizeRelayAccountIDs(payload.ExcludedAccountEmails, accounts)
	target.AccountPoolRelayConfig = relay
}

func mapExcludedIDsToEmails(ids []string, accounts []model.AccountInfo) []string {
	byID := make(map[string]string, len(accounts))
	for _, acc := range accounts {
		if email := strings.ToLower(strings.TrimSpace(acc.Profile.Email)); email != "" {
			byID[acc.ID] = email
		}
	}
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		mapped := trimmed
		if email, ok := byID[trimmed]; ok {
			mapped = email
		} else if strings.Contains(trimmed, "@") {
			mapped = strings.ToLower(trimmed)
		}
		if !seen[mapped] {
			seen[mapped] = true
			out = append(out, mapped)
		}
	}
	sort.Strings(out)
	return out
}

func hashJSON(raw []byte, err error) string {
	if err != nil {
		return fmt.Sprintf("err:%v", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func cloneStringPtr(src *string) *string {
	if src == nil {
		return nil
	}
	v := *src
	return &v
}

func normalizeNotePtr(src *string) *string {
	if src == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*src)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func normalizeTags(tags []string) []string {
	seen := make(map[string]bool, len(tags))
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

func nonNilSlice[T string | model.Provider | model.CanonicalModel | model.ProviderModelBinding | model.ModelRouteVariant | model.ModelCompressionPolicyAssignment](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}
