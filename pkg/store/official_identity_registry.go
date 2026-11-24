package store

import (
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
	ModelContextWindows       map[string]int64                   `json:"model_context_windows"`
	ArgonVariants             []string                           `json:"argon_variants"`
	ArgonOrchestratorVariants []string                           `json:"argon_orchestrator_variants,omitempty"`
	Aliases                   map[string]string                  `json:"aliases"`
}

// OfficialIdentityRegistry 维护运行期动态学习到的官方模型占位符、展示名、家族与上下文窗口。
type OfficialIdentityRegistry struct {
	mu                        sync.RWMutex
	diskMu                    sync.Mutex // 串行化缓存快照写盘，避免持有读写锁 r.mu 时执行磁盘 I/O
	savedRevision             uint64     // 仅在 diskMu 内读写，防止乱序落盘旧快照覆盖新版本
	cacheFile                 string
	revision                  atomic.Uint64
	cloudCodeHostVersion      string
	cloudCodeHostCL           string
	cloudCodeHostBuilds       map[string]CloudCodeHostBuildCache
	placeholders              map[string]string
	canonicalDisplayNames     map[string]string
	modelFamilies             map[string]string
	modelContextWindows       map[string]int64
	argonVariants             map[string]struct{}
	argonOrchestratorVariants map[string]struct{}
	aliases                   map[string]string
	internalIdentifiers       map[string]struct{}
}

// NewOfficialIdentityRegistry 创建动态模型身份注册表；若 cacheFile 非空且磁盘已有缓存则立即加载。
func NewOfficialIdentityRegistry(cacheFile string) *OfficialIdentityRegistry {
	reg := &OfficialIdentityRegistry{
		cacheFile:                 strings.TrimSpace(cacheFile),
		cloudCodeHostBuilds:       make(map[string]CloudCodeHostBuildCache),
		placeholders:              make(map[string]string),
		canonicalDisplayNames:     make(map[string]string),
		modelFamilies:             make(map[string]string),
		modelContextWindows:       make(map[string]int64),
		argonVariants:             make(map[string]struct{}),
		argonOrchestratorVariants: make(map[string]struct{}),
		aliases:                   make(map[string]string),
		internalIdentifiers:       make(map[string]struct{}),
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
			if canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(v))); canon != "" && !isPlaceholderOrInternal(canon) && !isQuotaSummaryBucketID(canon) {
				r.placeholders[ph] = canon
			}
		}
	}
	for k, v := range disk.CanonicalDisplayNames {
		canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		if canon == "" || isQuotaSummaryBucketID(canon) {
			continue
		}
		if clean, ok := sanitizeLearnedDisplayName(canon, canon, v); ok {
			r.canonicalDisplayNames[canon] = clean
		}
	}
	for k, v := range disk.ModelFamilies {
		canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		fam := strings.ToLower(strings.TrimSpace(v))
		if canon != "" && fam != "" && !isQuotaSummaryBucketID(canon) {
			r.modelFamilies[canon] = fam
		}
	}
	for k, v := range disk.ModelContextWindows {
		key := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		if key != "" && v > 0 && !isQuotaSummaryBucketID(key) {
			r.modelContextWindows[key] = v
		}
	}
	for _, variant := range disk.ArgonVariants {
		clean := strings.TrimSpace(model.NormalizeModelID(variant))
		if clean != "" && !isPlaceholderOrEmpty(clean) && !isQuotaSummaryBucketID(clean) && !isOrchestratorOrWorkerModelID(clean) {
			r.argonVariants[clean] = struct{}{}
		}
	}
	for _, variant := range disk.ArgonOrchestratorVariants {
		clean := strings.TrimSpace(model.NormalizeModelID(variant))
		if clean != "" && !isPlaceholderOrEmpty(clean) && !isQuotaSummaryBucketID(clean) && isOrchestratorNonWorkerModelID(clean) {
			r.argonOrchestratorVariants[clean] = struct{}{}
		}
	}
	for k, v := range disk.Aliases {
		aliasKey := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(k)))
		canon := strings.ToLower(strings.TrimSpace(stripModelWrapperPrefix(v)))
		if aliasKey != "" && canon != "" && !isPlaceholderOrInternal(canon) && !isQuotaSummaryBucketID(aliasKey) && !isQuotaSummaryBucketID(canon) {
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

	argonOrch := make([]string, 0, len(r.argonOrchestratorVariants))
	for v := range r.argonOrchestratorVariants {
		argonOrch = append(argonOrch, v)
	}
	sort.Strings(argonOrch)

	var buildsCopy map[string]CloudCodeHostBuildCache
	if len(r.cloudCodeHostBuilds) > 0 {
		buildsCopy = maps.Clone(r.cloudCodeHostBuilds)
	}

	return OfficialIdentityCacheFile{
		SchemaVersion:             officialIdentityCacheSchemaVersion,
		UpdatedAt:                 time.Now().UTC().Format(time.RFC3339),
		CloudCodeHostVersion:      r.cloudCodeHostVersion,
		CloudCodeHostCL:           r.cloudCodeHostCL,
		CloudCodeHostBuilds:       buildsCopy,
		Placeholders:              cloneNonNilMap(r.placeholders),
		CanonicalDisplayNames:     cloneNonNilMap(r.canonicalDisplayNames),
		ModelFamilies:             cloneNonNilMap(r.modelFamilies),
		ModelContextWindows:       cloneNonNilMap(r.modelContextWindows),
		ArgonVariants:             argon,
		ArgonOrchestratorVariants: argonOrch,
		Aliases:                   cloneNonNilMap(r.aliases),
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
		prevVer := r.cloudCodeHostVersion
		nextVer := prevVer
		if version != "" {
			nextVer = version
		}
		nextCL := r.cloudCodeHostCL
		if buildCL != "" {
			nextCL = buildCL
		} else if version != "" && prevVer != "" && version != prevVer {
			// 版本变更而未提供新版本 buildCL 时清空旧 CL，防止不同版本与构建号混搭。
			nextCL = ""
		}
		if nextVer != r.cloudCodeHostVersion || nextCL != r.cloudCodeHostCL {
			r.cloudCodeHostVersion = nextVer
			r.cloudCodeHostCL = nextCL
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
		} else if version != "" && cur.Version != "" && version != cur.Version {
			next.BuildCL = ""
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

func (r *OfficialIdentityRegistry) pruneSunsetArgonVariantsLocked(candidates []learnedModelCandidate) bool {
	activeBases := make(map[string]bool)
	activeOrchBases := make(map[string]bool)
	deprecatedBases := make(map[string]bool)
	for _, c := range candidates {
		if !c.isArgon || c.isInternal {
			continue
		}
		if c.disabled {
			if base := model.CapabilityModelBaseKey(c.canonical); base != "" {
				deprecatedBases[base] = true
			}
			for _, ak := range c.aliases {
				if base := model.CapabilityModelBaseKey(ak); base != "" {
					deprecatedBases[base] = true
				}
			}
			continue
		}
		for _, v := range c.variants {
			if base := model.CapabilityModelBaseKey(v); base != "" {
				activeBases[base] = true
			}
		}
		for _, o := range c.orchVariants {
			if base := model.CapabilityModelBaseKey(o); base != "" {
				activeOrchBases[base] = true
			}
		}
	}
	changed := false
	baseAbsentWithOrchPresent := len(activeBases) == 0 && len(activeOrchBases) > 0
	for v := range r.argonVariants {
		base := model.CapabilityModelBaseKey(v)
		if (deprecatedBases[base] && !activeBases[base]) || baseAbsentWithOrchPresent {
			delete(r.argonVariants, v)
			changed = true
		}
	}
	for o := range r.argonOrchestratorVariants {
		base := model.CapabilityModelBaseKey(o)
		if deprecatedBases[base] && !activeOrchBases[base] {
			delete(r.argonOrchestratorVariants, o)
			changed = true
		}
	}
	return changed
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
