package store

import (
	"database/sql"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const officialIdentityCacheSchemaVersion = 1

var (
	defaultRegistryMu       sync.RWMutex
	defaultRegistryInst     = NewOfficialIdentityRegistry("")
	globalIdentitySwitchSeq atomic.Uint64
)

// OfficialIdentityCacheFile 描述 .model_identity_cache.json 的持久化结构（Schema v1）。
// CloudCodeHostBuildCache 描述单个宿主持久化到本地缓存的构建档案。
type CloudCodeHostBuildCache struct {
	Subclient string `json:"subclient,omitempty"`
	Version   string `json:"version,omitempty"`
	BuildCL   string `json:"build_cl,omitempty"`
}

type OfficialIdentityCacheFile struct {
	SchemaVersion         int                                `json:"schema_version"`
	UpdatedAt             string                             `json:"updated_at"`
	CloudCodeHostVersion  string                             `json:"cloud_code_host_version,omitempty"`
	CloudCodeHostCL       string                             `json:"cloud_code_host_cl,omitempty"`
	CloudCodeHostBuilds   map[string]CloudCodeHostBuildCache `json:"cloud_code_host_builds,omitempty"`
	Placeholders          map[string]string                  `json:"placeholders"`
	CanonicalDisplayNames map[string]string                  `json:"canonical_display_names"`
	ModelFamilies         map[string]string                  `json:"model_families"`
	ModelContextWindows   map[string]int64                   `json:"model_context_windows"`
	ArgonVariants         []string                           `json:"argon_variants"`
	Aliases               map[string]string                  `json:"aliases"`
}

// OfficialIdentityRegistry 维护运行期动态学习到的官方模型占位符、展示名、家族与上下文窗口。
type OfficialIdentityRegistry struct {
	mu                    sync.RWMutex
	diskMu                sync.Mutex // 串行化缓存快照写盘，避免持有读写锁 r.mu 时执行磁盘 I/O
	savedRevision         uint64     // 仅在 diskMu 内读写，防止乱序落盘旧快照覆盖新版本
	cacheFile             string
	revision              atomic.Uint64
	cloudCodeHostVersion  string
	cloudCodeHostCL       string
	cloudCodeHostBuilds   map[string]CloudCodeHostBuildCache
	placeholders          map[string]string
	canonicalDisplayNames map[string]string
	modelFamilies         map[string]string
	modelContextWindows   map[string]int64
	argonVariants         map[string]struct{}
	aliases               map[string]string
	internalIdentifiers   map[string]struct{}
}

// NewOfficialIdentityRegistry 创建动态模型身份注册表；若 cacheFile 非空且磁盘已有缓存则立即加载。
func NewOfficialIdentityRegistry(cacheFile string) *OfficialIdentityRegistry {
	reg := &OfficialIdentityRegistry{
		cacheFile:             strings.TrimSpace(cacheFile),
		cloudCodeHostBuilds:   make(map[string]CloudCodeHostBuildCache),
		placeholders:          make(map[string]string),
		canonicalDisplayNames: make(map[string]string),
		modelFamilies:         make(map[string]string),
		modelContextWindows:   make(map[string]int64),
		argonVariants:         make(map[string]struct{}),
		aliases:               make(map[string]string),
		internalIdentifiers:   make(map[string]struct{}),
	}
	if reg.cacheFile != "" {
		reg.loadFromDisk()
	}
	return reg
}

// DefaultOfficialIdentityRegistry 返回进程级共享动态身份注册表。
func DefaultOfficialIdentityRegistry() *OfficialIdentityRegistry {
	defaultRegistryMu.RLock()
	reg := defaultRegistryInst
	defaultRegistryMu.RUnlock()
	return reg
}

// SetDefaultOfficialIdentityRegistry 替换共享动态身份注册表并返回恢复函数。
func SetDefaultOfficialIdentityRegistry(reg *OfficialIdentityRegistry) (restore func()) {
	if reg == nil {
		reg = NewOfficialIdentityRegistry("")
	}
	defaultRegistryMu.Lock()
	prev := defaultRegistryInst
	defaultRegistryInst = reg
	defaultRegistryMu.Unlock()
	globalIdentitySwitchSeq.Add(1)
	return func() {
		defaultRegistryMu.Lock()
		defaultRegistryInst = prev
		defaultRegistryMu.Unlock()
		globalIdentitySwitchSeq.Add(1)
	}
}

// UsageIdentityRevision 返回影响用量模型归约缓存的组合版本号。
func UsageIdentityRevision() uint64 {
	return globalIdentitySwitchSeq.Load() + DefaultOfficialIdentityRegistry().IdentityRevision()
}

// IdentityRevision 返回当前注册表的修订版本号。
func (r *OfficialIdentityRegistry) IdentityRevision() uint64 {
	if r == nil {
		return 0
	}
	return r.revision.Load()
}

func (r *OfficialIdentityRegistry) loadFromDisk() {
	data, err := os.ReadFile(r.cacheFile)
	if err != nil {
		return
	}
	var disk OfficialIdentityCacheFile
	if err := json.Unmarshal(data, &disk); err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cloudCodeHostVersion = strings.TrimSpace(disk.CloudCodeHostVersion)
	r.cloudCodeHostCL = strings.TrimSpace(disk.CloudCodeHostCL)
	for rawKey, entry := range disk.CloudCodeHostBuilds {
		hostKey := model.NormalizeOfficialCatalogHostType(rawKey)
		if hostKey == "" {
			continue
		}
		clean := CloudCodeHostBuildCache{
			Subclient: strings.TrimSpace(entry.Subclient),
			Version:   strings.TrimSpace(entry.Version),
			BuildCL:   strings.TrimSpace(entry.BuildCL),
		}
		if clean.Version != "" || clean.BuildCL != "" {
			r.cloudCodeHostBuilds[hostKey] = clean
		}
	}
	for k, v := range disk.Placeholders {
		if ph, ok := normalizePlaceholderKey(k); ok {
			if canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(v))); canon != "" && !isPlaceholderOrInternal(canon) {
				r.placeholders[ph] = canon
			}
		}
	}
	for k, v := range disk.CanonicalDisplayNames {
		canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		if canon == "" {
			continue
		}
		if clean, ok := sanitizeLearnedDisplayName(canon, canon, v); ok {
			r.canonicalDisplayNames[canon] = clean
		}
	}
	for k, v := range disk.ModelFamilies {
		canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		fam := strings.ToLower(strings.TrimSpace(v))
		if canon != "" && fam != "" {
			r.modelFamilies[canon] = fam
		}
	}
	for k, v := range disk.ModelContextWindows {
		key := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		if key != "" && v > 0 {
			r.modelContextWindows[key] = v
		}
	}
	for _, variant := range disk.ArgonVariants {
		clean := strings.TrimSpace(model.NormalizeModelID(variant))
		if clean != "" && !isPlaceholderOrEmpty(clean) && !isQuotaSummaryBucketID(clean) {
			r.argonVariants[clean] = struct{}{}
		}
	}
	for k, v := range disk.Aliases {
		aliasKey := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(v)))
		if aliasKey != "" && canon != "" && !isPlaceholderOrInternal(canon) {
			r.aliases[aliasKey] = canon
		}
	}
	r.savedRevision = r.revision.Add(1)
}

func (r *OfficialIdentityRegistry) snapshotLocked() OfficialIdentityCacheFile {
	argon := make([]string, 0, len(r.argonVariants))
	for v := range r.argonVariants {
		argon = append(argon, v)
	}
	sort.Strings(argon)

	var buildsCopy map[string]CloudCodeHostBuildCache
	if len(r.cloudCodeHostBuilds) > 0 {
		buildsCopy = maps.Clone(r.cloudCodeHostBuilds)
	}

	return OfficialIdentityCacheFile{
		SchemaVersion:         officialIdentityCacheSchemaVersion,
		UpdatedAt:             time.Now().UTC().Format(time.RFC3339),
		CloudCodeHostVersion:  r.cloudCodeHostVersion,
		CloudCodeHostCL:       r.cloudCodeHostCL,
		CloudCodeHostBuilds:   buildsCopy,
		Placeholders:          cloneNonNilMap(r.placeholders),
		CanonicalDisplayNames: cloneNonNilMap(r.canonicalDisplayNames),
		ModelFamilies:         cloneNonNilMap(r.modelFamilies),
		ModelContextWindows:   cloneNonNilMap(r.modelContextWindows),
		ArgonVariants:         argon,
		Aliases:               cloneNonNilMap(r.aliases),
	}
}

// RecordCloudCodeHostBuild 记录从官方宿主代理流量中学习到的宿主版本与构建 CL，并持久化到本地缓存。
func (r *OfficialIdentityRegistry) RecordCloudCodeHostBuild(version, buildCL string) bool {
	return r.RecordCloudCodeHostBuildForHost(model.HostTypeApp, "hub", version, buildCL)
}

// RecordCloudCodeHostBuildForHost 按宿主维度持久化从代理流量学习到的客户端构建标识。
func (r *OfficialIdentityRegistry) RecordCloudCodeHostBuildForHost(hostType, subclient, version, buildCL string) bool {
	if r == nil {
		return false
	}
	hostKey := model.NormalizeOfficialCatalogHostType(hostType)
	subclient = strings.TrimSpace(subclient)
	version = strings.TrimSpace(version)
	buildCL = strings.TrimSpace(buildCL)
	if version == "" && buildCL == "" {
		return false
	}
	r.mu.Lock()
	changed := false
	if hostKey == "" || hostKey == model.HostTypeApp {
		if (version != "" && r.cloudCodeHostVersion != version) || (buildCL != "" && r.cloudCodeHostCL != buildCL) {
			if version != "" {
				r.cloudCodeHostVersion = version
			}
			if buildCL != "" {
				r.cloudCodeHostCL = buildCL
			}
			changed = true
		}
	}
	if hostKey != "" {
		if r.cloudCodeHostBuilds == nil {
			r.cloudCodeHostBuilds = make(map[string]CloudCodeHostBuildCache)
		}
		cur := r.cloudCodeHostBuilds[hostKey]
		next := cur
		if subclient != "" {
			next.Subclient = subclient
		}
		if version != "" {
			next.Version = version
		}
		if buildCL != "" {
			next.BuildCL = buildCL
		}
		if next != cur {
			r.cloudCodeHostBuilds[hostKey] = next
			changed = true
		}
	}
	if changed {
		r.commitLocked(true)
	}
	r.mu.Unlock()
	if changed {
		r.persistSnapshot()
	}
	return changed
}

// CloudCodeHostBuild 返回本地缓存的官方宿主版本与构建 CL。
func (r *OfficialIdentityRegistry) CloudCodeHostBuild() (version, buildCL string) {
	if r == nil {
		return "", ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.cloudCodeHostVersion, r.cloudCodeHostCL
}

// CloudCodeHostBuilds 返回缓存的各宿主构建档案副本。
func (r *OfficialIdentityRegistry) CloudCodeHostBuilds() map[string]CloudCodeHostBuildCache {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.cloudCodeHostBuilds) == 0 {
		return nil
	}
	return maps.Clone(r.cloudCodeHostBuilds)
}

func cloneNonNilMap[K comparable, V any](src map[K]V) map[K]V {
	if len(src) == 0 {
		return map[K]V{}
	}
	return maps.Clone(src)
}

func (r *OfficialIdentityRegistry) commitLocked(changed bool) bool {
	if !changed {
		return false
	}
	r.revision.Add(1)
	return true
}

func (r *OfficialIdentityRegistry) persistSnapshot() {
	if r.cacheFile == "" {
		return
	}
	r.diskMu.Lock()
	defer r.diskMu.Unlock()
	if r.revision.Load() <= r.savedRevision {
		return
	}
	r.mu.RLock()
	rev := r.revision.Load()
	payload := r.snapshotLocked()
	r.mu.RUnlock()
	if rev <= r.savedRevision {
		return
	}
	if data, err := json.MarshalIndent(payload, "", "  "); err == nil {
		_ = os.MkdirAll(filepath.Dir(r.cacheFile), 0700)
		if err := WriteFileAtomically(r.cacheFile, data, true); err == nil {
			r.savedRevision = rev
		}
	}
}

// LearnFromCatalogSnapshot 从完整官方目录快照中学习模型身份与上下文窗口。
func (r *OfficialIdentityRegistry) LearnFromCatalogSnapshot(snap model.OfficialCatalogSnapshot) bool {
	if r == nil || len(snap.Models) == 0 {
		return false
	}
	return r.LearnFromCatalogModels(snap.Models)
}

type learnedModelCandidate struct {
	canonical    string
	rawID        string
	displayName  string
	family       string
	contextWin   int64
	isArgon      bool
	isInternal   bool
	disabled     bool
	placeholders []string
	aliases      []string
	variants     []string
}

// LearnFromCatalogModels 从官方目录模型条目切片动态学习占位符、别名、展示名与窗口。
func (r *OfficialIdentityRegistry) LearnFromCatalogModels(models []model.OfficialCatalogModel) bool {
	if r == nil || len(models) == 0 {
		return false
	}

	candidates := make([]learnedModelCandidate, 0, len(models))
	activePlaceholderTargets := make(map[string]map[string]struct{})
	activeAliasTargets := make(map[string]map[string]struct{})

	for _, m := range models {
		isInternal := isCatalogModelInternal(m)
		isDisabled := isCatalogModelDisabled(m)

		rawIDs := collectNonEmptyStrings(
			m.CatalogModelID,
			m.RuntimeModelID,
			m.ProviderModelID,
			m.CanonicalModelID,
			m.BaseModelID,
		)
		var placeholders []string
		var explicitCanonical string
		var nonPlaceholderIDs []string

		for _, raw := range rawIDs {
			cleaned := stripModelWrapperPrefix(raw)
			if cleaned == "" {
				continue
			}
			if ph, ok := normalizePlaceholderKey(cleaned); ok {
				placeholders = appendUniqueString(placeholders, ph)
				continue
			}
			if strings.Contains(cleaned, "/") || strings.HasPrefix(strings.ToLower(cleaned), "byok-") {
				continue
			}
			nonPlaceholderIDs = appendUniqueString(nonPlaceholderIDs, cleaned)
		}

		// Canonical 优先级：CanonicalModelID > BaseModelID > 非内部 CatalogModelID > ProviderModelID > RuntimeModelID
		for _, fieldVal := range []string{m.CanonicalModelID, m.BaseModelID, m.CatalogModelID, m.ProviderModelID, m.RuntimeModelID} {
			cleaned := stripModelWrapperPrefix(fieldVal)
			if cleaned == "" || isPlaceholderOrEmpty(cleaned) {
				continue
			}
			if strings.Contains(cleaned, "/") || strings.HasPrefix(strings.ToLower(cleaned), "byok-") {
				continue
			}
			explicitCanonical = normalizeLearnedCanonical(cleaned)
			if explicitCanonical != "" {
				break
			}
		}
		if explicitCanonical == "" {
			continue
		}

		isArgon := strings.Contains(strings.ToLower(explicitCanonical), "argon")
		for _, id := range nonPlaceholderIDs {
			if strings.Contains(strings.ToLower(id), "argon") {
				isArgon = true
				break
			}
		}
		if strings.Contains(strings.ToLower(m.DisplayName), "argon") {
			isArgon = true
		}

		family := strings.ToLower(strings.TrimSpace(m.ProviderVendor))
		if isArgon {
			family = model.QuotaGroupGeminiArgon
		} else if family == "" {
			family = inferFamilyFromCanonical(explicitCanonical)
		}

		ctxWin := extractCatalogContextWindow(m)
		if ctxWin <= 0 {
			for _, id := range nonPlaceholderIDs {
				if parsed := parseContextWindowFromBracketTag(id); parsed > 0 {
					ctxWin = parsed
					break
				}
			}
		}

		var aliases []string
		var argonVars []string
		for _, id := range nonPlaceholderIDs {
			lowerID := strings.ToLower(id)
			aliases = appendUniqueString(aliases, lowerID)
			if isArgon && !isDisabled && !isInternal {
				if !strings.EqualFold(id, explicitCanonical) {
					argonVars = appendUniqueString(argonVars, id)
				} else if m.CatalogModelID != "" && !isPlaceholderOrEmpty(m.CatalogModelID) {
					argonVars = appendUniqueString(argonVars, stripModelWrapperPrefix(m.CatalogModelID))
				}
			}
		}
		if isArgon && !isDisabled && !isInternal && len(argonVars) == 0 && len(nonPlaceholderIDs) > 0 {
			argonVars = appendUniqueString(argonVars, nonPlaceholderIDs[0])
		}

		if !isDisabled {
			for _, ph := range placeholders {
				targets := activePlaceholderTargets[ph]
				if targets == nil {
					targets = make(map[string]struct{})
					activePlaceholderTargets[ph] = targets
				}
				targets[explicitCanonical] = struct{}{}
			}
			for _, ak := range aliases {
				targets := activeAliasTargets[ak]
				if targets == nil {
					targets = make(map[string]struct{})
					activeAliasTargets[ak] = targets
				}
				targets[explicitCanonical] = struct{}{}
			}
		}

		displayName, _ := sanitizeLearnedDisplayName(strings.Join(nonPlaceholderIDs, ","), explicitCanonical, m.DisplayName)
		candidates = append(candidates, learnedModelCandidate{
			canonical:    explicitCanonical,
			rawID:        strings.Join(nonPlaceholderIDs, ","),
			displayName:  displayName,
			family:       family,
			contextWin:   ctxWin,
			isArgon:      isArgon,
			isInternal:   isInternal,
			disabled:     isDisabled,
			placeholders: placeholders,
			aliases:      aliases,
			variants:     argonVars,
		})
	}

	if len(candidates) == 0 {
		return false
	}

	r.mu.Lock()
	changed := false

	// 第一遍：非 disabled/deprecated 观测；第二遍：disabled/deprecated 仅做缺口补全
	for _, passDisabled := range []bool{false, true} {
		for _, c := range candidates {
			if c.disabled != passDisabled {
				continue
			}
			if r.applyCandidateLocked(c, !passDisabled, activePlaceholderTargets, activeAliasTargets) {
				changed = true
			}
		}
	}

	committed := r.commitLocked(changed)
	r.mu.Unlock()

	if committed {
		r.persistSnapshot()
	}
	return committed
}

func (r *OfficialIdentityRegistry) applyCandidateLocked(
	c learnedModelCandidate,
	allowOverwrite bool,
	conflictPlaceholders map[string]map[string]struct{},
	conflictAliases map[string]map[string]struct{},
) bool {
	changed := false
	for _, ph := range c.placeholders {
		if allowOverwrite && len(conflictPlaceholders[ph]) > 1 {
			continue
		}
		if !allowOverwrite && len(conflictPlaceholders[ph]) > 0 {
			continue
		}
		prev, exists := r.placeholders[ph]
		if !exists || (allowOverwrite && prev != c.canonical) {
			r.placeholders[ph] = c.canonical
			changed = true
		}
	}
	for _, ak := range c.aliases {
		if ak == "" || ak == c.canonical {
			continue
		}
		if allowOverwrite && len(conflictAliases[ak]) > 1 {
			continue
		}
		if !allowOverwrite && len(conflictAliases[ak]) > 0 {
			continue
		}
		prev, exists := r.aliases[ak]
		if !exists || (allowOverwrite && prev != c.canonical) {
			r.aliases[ak] = c.canonical
			changed = true
		}
	}

	// 记录 canonical 自身存在（即便无额外别名，也代表其是官方已收录模型）
	if _, exists := r.aliases[c.canonical]; !exists {
		r.aliases[c.canonical] = c.canonical
		changed = true
	}

	if c.isInternal {
		if _, exists := r.internalIdentifiers[c.canonical]; !exists {
			r.internalIdentifiers[c.canonical] = struct{}{}
			changed = true
		}
		for _, ak := range c.aliases {
			if _, exists := r.internalIdentifiers[ak]; !exists {
				r.internalIdentifiers[ak] = struct{}{}
				changed = true
			}
		}
	}

	if c.displayName != "" {
		prev, exists := r.canonicalDisplayNames[c.canonical]
		if !exists || (allowOverwrite && prev != c.displayName) {
			r.canonicalDisplayNames[c.canonical] = c.displayName
			changed = true
		}
	}

	if c.family != "" {
		prev, exists := r.modelFamilies[c.canonical]
		if !exists || (allowOverwrite && prev != c.family) {
			r.modelFamilies[c.canonical] = c.family
			changed = true
		}
	}

	if c.contextWin > 0 {
		if prev := r.modelContextWindows[c.canonical]; prev <= 0 || (allowOverwrite && prev != c.contextWin) {
			r.modelContextWindows[c.canonical] = c.contextWin
			changed = true
		}
		for _, ak := range c.aliases {
			if prev := r.modelContextWindows[ak]; prev <= 0 || (allowOverwrite && prev != c.contextWin) {
				r.modelContextWindows[ak] = c.contextWin
				changed = true
			}
		}
	}

	for _, variant := range c.variants {
		if variant == "" || isPlaceholderOrEmpty(variant) || isQuotaSummaryBucketID(variant) {
			continue
		}
		if _, exists := r.argonVariants[variant]; !exists {
			r.argonVariants[variant] = struct{}{}
			changed = true
		}
	}

	return changed
}

// LearnFromQuotaSnapshot 从全账号配额快照动态学习占位符映射与 Argon 分组变体。
func (r *OfficialIdentityRegistry) LearnFromQuotaSnapshot(snap model.AccountQuotaSnapshot) bool {
	if r == nil {
		return false
	}

	var modelsToLearn []model.OfficialCatalogModel
	var directArgonVars []string
	var directArgonPlaceholders []string

	appendQuotaInfo := func(m model.ModelQuotaInfo, groupFamily string, groupIsArgon bool) {
		id := stripModelWrapperPrefix(m.ID)
		rt := stripModelWrapperPrefix(m.RuntimeModelID)
		if isQuotaSummaryBucketID(id) || isQuotaSummaryBucketID(rt) {
			return
		}
		fam := groupFamily
		if m.Family != nil && strings.TrimSpace(*m.Family) != "" {
			fam = strings.TrimSpace(*m.Family)
		}
		isArgon := groupIsArgon ||
			strings.EqualFold(fam, model.QuotaGroupGeminiArgon) ||
			strings.Contains(strings.ToLower(id+" "+rt+" "+m.DisplayName), "argon")
		if isArgon {
			fam = model.QuotaGroupGeminiArgon
			if id != "" && !isPlaceholderOrEmpty(id) && !isQuotaSummaryBucketID(id) && !m.Disabled {
				directArgonVars = appendUniqueString(directArgonVars, id)
			}
			if rt != "" && !isPlaceholderOrEmpty(rt) && !isQuotaSummaryBucketID(rt) && !m.Disabled {
				directArgonVars = appendUniqueString(directArgonVars, rt)
			}
			if ph, ok := normalizePlaceholderKey(id); ok {
				directArgonPlaceholders = appendUniqueString(directArgonPlaceholders, ph)
			}
			if ph, ok := normalizePlaceholderKey(rt); ok {
				directArgonPlaceholders = appendUniqueString(directArgonPlaceholders, ph)
			}
		}

		// 至少需有一侧非占位 ID 才能构建身份映射（绝不用 displayName 逆推 canonical）
		hasNonPlaceholder := (id != "" && !isPlaceholderOrEmpty(id)) || (rt != "" && !isPlaceholderOrEmpty(rt))
		if !hasNonPlaceholder {
			return
		}
		modelsToLearn = append(modelsToLearn, model.OfficialCatalogModel{
			CatalogModelID: id,
			RuntimeModelID: rt,
			DisplayName:    m.DisplayName,
			ProviderVendor: fam,
			IsDeprecated:   m.Disabled,
		})
	}

	for _, m := range snap.Models {
		appendQuotaInfo(m, "", false)
	}
	for _, g := range snap.Groups {
		gText := strings.ToLower(g.ID + " " + g.Family + " " + g.Label + " " + g.DisplayName)
		gIsArgon := strings.EqualFold(strings.TrimSpace(g.ID), model.QuotaGroupGeminiArgon) || strings.Contains(gText, "argon")
		gFamily := strings.TrimSpace(g.Family)
		if gIsArgon {
			gFamily = model.QuotaGroupGeminiArgon
		}
		for _, b := range g.Buckets {
			appendQuotaInfo(b, gFamily, gIsArgon)
		}
	}

	changed := false
	if len(modelsToLearn) > 0 {
		if r.LearnFromCatalogModels(modelsToLearn) {
			changed = true
		}
	}

	if len(directArgonVars) > 0 || len(directArgonPlaceholders) > 0 {
		r.mu.Lock()
		extraChanged := false
		for _, v := range directArgonVars {
			if _, exists := r.argonVariants[v]; !exists {
				r.argonVariants[v] = struct{}{}
				extraChanged = true
			}
		}
		// 若占位符在注册表中已有 canonical，补齐该 canonical 的 Argon 家族标
		for _, ph := range directArgonPlaceholders {
			if canon, ok := r.placeholders[ph]; ok && canon != "" {
				if r.modelFamilies[canon] != model.QuotaGroupGeminiArgon {
					r.modelFamilies[canon] = model.QuotaGroupGeminiArgon
					extraChanged = true
				}
			}
		}
		extraCommitted := r.commitLocked(extraChanged)
		r.mu.Unlock()
		if extraCommitted {
			changed = true
			r.persistSnapshot()
		}
	}

	return changed
}

// LearnFromActivityHistory 从 SQLite activity_logs 历史确定记录中自愈恢复已记录的模型身份映射。
//
// 仅在缺失条目时做低优先级补充（绝不覆盖当前活跃线上目录），且要求 is_official_passthrough = 1、
// 非 uncertain、非内部前缀的确定 canonical/upstream 身份。
func (r *OfficialIdentityRegistry) LearnFromActivityHistory(db *sql.DB) bool {
	if r == nil || db == nil {
		return false
	}
	rows, err := db.Query(`
		SELECT DISTINCT coalesce(model_id, ''), model_identity_json
		FROM activity_logs
		WHERE model_identity_json IS NOT NULL
		  AND model_identity_json != ''
		  AND is_official_passthrough = 1`)
	if err != nil {
		return false
	}
	defer rows.Close()

	type historyDoc struct {
		RequestedModelID     string `json:"requestedModelId"`
		RequestedModelIDSnk  string `json:"requested_model_id"`
		UpstreamModelID      string `json:"upstreamModelId"`
		UpstreamModelIDSnk   string `json:"upstream_model_id"`
		RuntimeModelID       string `json:"runtimeModelId"`
		RuntimeModelIDSnk    string `json:"runtime_model_id"`
		CatalogModelID       string `json:"catalogModelId"`
		CatalogModelIDSnk    string `json:"catalog_model_id"`
		ResponseModelID      string `json:"responseModelId"`
		ResponseModelIDSnk   string `json:"response_model_id"`
		CanonicalModelID     string `json:"canonicalModelId"`
		CanonicalModelIDSnk  string `json:"canonical_model_id"`
		DisplayName          string `json:"displayName"`
		DisplayNameSnk       string `json:"display_name"`
		IdentityUncertain    bool   `json:"identityUncertain"`
		IdentityUncertainSnk bool   `json:"identity_uncertain"`
	}

	var candidates []learnedModelCandidate
	for rows.Next() {
		var rawModelID, rawJSON string
		if err := rows.Scan(&rawModelID, &rawJSON); err != nil {
			continue
		}
		var doc historyDoc
		if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
			continue
		}
		if doc.IdentityUncertain || doc.IdentityUncertainSnk {
			continue
		}

		// 确定规范身份只采信高置信度非占位非内部字段（canonical_model_id > upstream_model_id > response_model_id）
		canonicalSource := ""
		for _, cand := range []string{
			doc.CanonicalModelIDSnk, doc.CanonicalModelID,
			doc.UpstreamModelIDSnk, doc.UpstreamModelID,
			doc.CatalogModelIDSnk, doc.CatalogModelID,
			doc.ResponseModelIDSnk, doc.ResponseModelID,
		} {
			cleaned := stripModelWrapperPrefix(cand)
			if cleaned == "" || isPlaceholderOrInternal(cleaned) {
				continue
			}
			if strings.Contains(cleaned, "/") {
				continue
			}
			if isTruncatedResponseModelID(cleaned) {
				continue
			}
			normalized := normalizeLearnedCanonical(cleaned)
			if normalized != "" && !isPlaceholderOrInternal(normalized) {
				canonicalSource = normalized
				break
			}
		}
		if canonicalSource == "" {
			continue
		}

		var placeholders []string
		for _, cand := range []string{
			rawModelID,
			doc.RequestedModelIDSnk, doc.RequestedModelID,
			doc.RuntimeModelIDSnk, doc.RuntimeModelID,
			doc.CatalogModelIDSnk, doc.CatalogModelID,
		} {
			if ph, ok := normalizePlaceholderKey(cand); ok {
				placeholders = appendUniqueString(placeholders, ph)
			}
		}
		if len(placeholders) == 0 {
			continue
		}

		rawDisp := firstNonEmptyTrimmed(doc.DisplayNameSnk, doc.DisplayName)
		cleanDisp, _ := sanitizeLearnedDisplayName(rawModelID, canonicalSource, rawDisp)
		fam := inferFamilyFromCanonical(canonicalSource)
		isArgon := fam == model.QuotaGroupGeminiArgon
		candidates = append(candidates, learnedModelCandidate{
			canonical:    canonicalSource,
			displayName:  cleanDisp,
			family:       fam,
			isArgon:      isArgon,
			disabled:     true, // 仅填补空缺，绝不覆写活跃目录
			placeholders: placeholders,
		})
	}

	if len(candidates) == 0 {
		return false
	}

	r.mu.Lock()
	changed := false
	emptyTargets := map[string]map[string]struct{}{}
	for _, c := range candidates {
		if r.applyCandidateLocked(c, false, emptyTargets, emptyTargets) {
			changed = true
		}
	}
	committed := r.commitLocked(changed)
	r.mu.Unlock()

	if committed {
		r.persistSnapshot()
	}
	return committed
}
