package catalog

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// Source 标识目录所属宿主与账号；Generation 阻止切走再切回后的旧请求提交。
type Source struct {
	Host       string `json:"host"`
	AccountID  string `json:"account_id"`
	Generation uint64 `json:"generation"`
}

type modifiedCatalogCacheEntry struct {
	valid          bool
	source         Source
	rawBody        string
	configRevision int64
	port           int
	body           string
}

// Probe 保存真实官方目录；配置来源解析器后，读取和提交都必须匹配当前来源。
type Probe struct {
	projects       *network.CloudCodeProjects
	mu             sync.RWMutex
	source         Source
	sourceProvider func() Source

	// rawBody 最近一次成功拉取的原始 JSON 报文
	rawBody string

	// models 最近一次解析后的模型列表（已按 agentSortOrder 排序）
	models []model.OfficialCatalogModel

	// identityModels 最近一次解析的完整身份模型列表（含 isInternal 与 disabled 条目，剔除 excludedModelIDs）
	identityModels []model.OfficialCatalogModel

	// snapshot 最近一次解析后的完整快照（含 tierGroups / roleModelIds / replacements）
	snapshot model.OfficialCatalogSnapshot

	// officialRuntimeIDs 已观测到的官方模型运行期槽位集合（如 MODEL_PLACEHOLDER_M403）
	officialRuntimeIDs map[string]bool

	modifiedCache modifiedCatalogCacheEntry

	// lastOnlineSyncAt 最近一次在线实时拉取成功的时间（不计磁盘缓存加载）
	lastOnlineSyncAt time.Time
	// fromDiskCache 当前目录是否仅从磁盘缓存加载、尚未经过本次在线校验
	fromDiskCache bool
	// baselines 按同源 host|accountID 记录上次健康快照的可见非废弃模型数，用于检测残缺目录
	baselines map[string]catalogHealthyBaseline

	// httpClient 上游 HTTP 客户端
	httpClient HTTPDoer

	userAgentProvider func() string
}

// NewProbe 为独立实例创建官方模型目录探针。
func NewProbe(provider ...func() string) *Probe {
	return NewProbeWithHTTPDoer(nil, nil, provider...)
}

// NewProbeWithHTTPDoer 创建可注入上游 HTTP 实现的官方模型目录探针实例。
func NewProbeWithHTTPDoer(projects *network.CloudCodeProjects, doer HTTPDoer, provider ...func() string) *Probe {
	if doer == nil {
		doer = network.NewRegistry().GlobalAPIClient()
	}
	p := &Probe{httpClient: doer, projects: projects}
	if len(provider) > 0 {
		p.userAgentProvider = provider[0]
	}
	return p
}

// SetSourceProvider enables account/host-scoped cache reads and commits. Configure before use.
// The callback runs under the probe lock: it must only read memory, never perform I/O,
// reenter Probe, or acquire a lock whose owner may call Probe.
func (p *Probe) SetSourceProvider(provider func() Source) { p.sourceProvider = provider }

func (p *Probe) Source() Source {
	if p.sourceProvider != nil {
		return p.sourceProvider()
	}
	return Source{}
}

func (p *Probe) validSourceLocked() bool {
	return p.sourceProvider == nil || (p.source.AccountID != "" && p.source == p.Source())
}

func (p *Probe) ApplyRawCatalogForSource(body string, excluded []string, source Source) (bool, error) {
	return p.applyRawCatalogWithMode(body, excluded, true, false, source)
}

// LoadDiskCatalogForSource 加载本地磁盘快照缓存；记录同源初始基线但不刷新在线同步时间。
func (p *Probe) LoadDiskCatalogForSource(body string, excluded []string, source Source) (bool, error) {
	return p.applyRawCatalogWithMode(body, excluded, true, true, source)
}

// LastOnlineSyncAt 返回指定来源最近一次在线实时同步成功时间；不匹配当前来源或仅来自磁盘缓存时返回零值。
func (p *Probe) LastOnlineSyncAt(source Source) time.Time {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.source != source || !p.validSourceLocked() || p.fromDiskCache {
		return time.Time{}
	}
	return p.lastOnlineSyncAt
}

// IsFromDiskCache 判断指定来源的当前目录是否仅来自磁盘缓存。
func (p *Probe) IsFromDiskCache(source Source) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.source != source || !p.validSourceLocked() {
		return false
	}
	return p.fromDiskCache
}

// VisibleModelCount 返回指定来源当前缓存中的非废弃可见官方模型数量。
func (p *Probe) VisibleModelCount(source Source) int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.source != source || !p.validSourceLocked() {
		return 0
	}
	return countActiveOfficialModels(p.models)
}

// RawBody 返回最近一次成功拉取的原始 JSON 报文。
func (p *Probe) RawBody() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.validSourceLocked() {
		return ""
	}
	return p.rawBody
}

// RawBodyForSource never lends a newer account's cache to an older request.
func (p *Probe) RawBodyForSource(source Source) string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.source != source || !p.validSourceLocked() {
		return ""
	}
	return p.rawBody
}

// ModifiedCatalogForSource 是模型页与宿主下发共用的目录构建入口。
// 保留原报文的 raw/envelope 结构，构建后再次校验来源，避免下发切换前的目录。
func (p *Probe) ModifiedCatalogForSource(source Source, cfg *model.AppConfig, port int) (string, error) {
	raw := p.RawBodyForSource(source)
	if strings.TrimSpace(raw) == "" {
		return "", fmt.Errorf("所选来源的官方目录尚未同步或已变更")
	}
	canCache := cfg != nil && cfg.ConfigRevision > 0
	if canCache {
		p.mu.RLock()
		c := p.modifiedCache
		if c.valid && c.source == source && c.rawBody == raw && c.configRevision == cfg.ConfigRevision && c.port == port && p.validSourceLocked() {
			p.mu.RUnlock()
			return c.body, nil
		}
		p.mu.RUnlock()
	}
	officialIDs := p.OfficialRuntimeModelIDs()
	body, err := BuildModifiedCatalog(raw, cfg, port, officialIDs)
	if err != nil {
		return "", err
	}
	if p.RawBodyForSource(source) == "" {
		return "", fmt.Errorf("官方目录来源已变更，请重试")
	}
	if canCache {
		p.mu.Lock()
		if p.source == source && p.rawBody == raw && p.validSourceLocked() && maps.Equal(p.officialRuntimeIDs, officialIDs) {
			p.modifiedCache = modifiedCatalogCacheEntry{
				valid:          true,
				source:         source,
				rawBody:        raw,
				configRevision: cfg.ConfigRevision,
				port:           port,
				body:           body,
			}
		}
		p.mu.Unlock()
	}
	return body, nil
}

// ModelsAndIdentityModels 单次加锁返回可见模型与完整身份模型切片副本，供上下文画像批量查询复用。
func (p *Probe) ModelsAndIdentityModels() ([]model.OfficialCatalogModel, []model.OfficialCatalogModel) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.validSourceLocked() {
		return nil, nil
	}
	return slices.Clone(p.models), slices.Clone(p.identityModels)
}

// Models 返回最近一次解析后的官方模型列表（返回副本，避免调用方修改内部状态）。
func (p *Probe) Models() []model.OfficialCatalogModel {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.validSourceLocked() || len(p.models) == 0 {
		return []model.OfficialCatalogModel{}
	}
	return slices.Clone(p.models)
}

// IdentityModels 返回最近一次解析的完整身份模型列表（含 isInternal 与 disabled 条目，返回副本）。
func (p *Probe) IdentityModels() []model.OfficialCatalogModel {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.validSourceLocked() || len(p.identityModels) == 0 {
		return []model.OfficialCatalogModel{}
	}
	return slices.Clone(p.identityModels)
}

// Snapshot 返回最近一次解析后的完整快照。
func (p *Probe) Snapshot() model.OfficialCatalogSnapshot {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.validSourceLocked() {
		return model.OfficialCatalogSnapshot{Models: []model.OfficialCatalogModel{}}
	}
	if p.snapshot.Models == nil {
		snap := p.snapshot
		snap.Models = []model.OfficialCatalogModel{}
		return snap
	}
	return p.snapshot
}

// HasData 判断是否已成功拉取过官方目录。
func (p *Probe) HasData() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.validSourceLocked() && len(p.models) > 0
}

// Clear 清空所有已缓存的官方目录数据。
func (p *Probe) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rawBody = ""
	p.models = nil
	p.identityModels = nil
	p.snapshot = model.OfficialCatalogSnapshot{}
	p.officialRuntimeIDs = nil
	p.modifiedCache = modifiedCatalogCacheEntry{}
	p.lastOnlineSyncAt = time.Time{}
	p.fromDiskCache = false
	p.baselines = nil
}

func (p *Probe) baselineLocked(source Source) (catalogHealthyBaseline, bool) {
	key := catalogBaselineKey(source)
	if key == "" || p.baselines == nil {
		return catalogHealthyBaseline{}, false
	}
	b, ok := p.baselines[key]
	return b, ok
}

func (p *Probe) recordBaselineLocked(source Source, models []model.OfficialCatalogModel) {
	key := catalogBaselineKey(source)
	if key == "" {
		return
	}
	activeCount := countActiveOfficialModels(models)
	if activeCount == 0 {
		return
	}
	if p.baselines == nil {
		p.baselines = make(map[string]catalogHealthyBaseline)
	}
	p.baselines[key] = catalogHealthyBaseline{visibleCount: activeCount}
}

// OfficialRuntimeModelIDs 返回已观测到的官方模型运行期 ID 集合副本。
func (p *Probe) OfficialRuntimeModelIDs() map[string]bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.officialRuntimeIDs) == 0 {
		return nil
	}
	out := make(map[string]bool, len(p.officialRuntimeIDs))
	for k, v := range p.officialRuntimeIDs {
		if v {
			out[k] = true
		}
	}
	return out
}

// RecordOfficialRuntimeIDsFromRaw 从上游目录报文中提取官方运行期槽位并增量并入已知集合。
func (p *Probe) RecordOfficialRuntimeIDsFromRaw(body string, excludedModelIDs ...string) {
	observed := CollectOfficialRuntimeModelIDsFromRaw(body, excludedModelIDs...)
	if len(observed) == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recordRuntimeIDsLocked(observed)
}

func (p *Probe) recordRuntimeIDsLocked(observed map[string]bool) {
	if len(observed) == 0 {
		return
	}
	if p.officialRuntimeIDs == nil {
		p.officialRuntimeIDs = make(map[string]bool, len(observed))
	}
	for k := range observed {
		if !p.officialRuntimeIDs[k] {
			p.officialRuntimeIDs[k] = true
			p.modifiedCache = modifiedCatalogCacheEntry{}
		}
	}
}

func (p *Probe) commitWorkerCatalog(worker *Probe, source Source) error {
	if worker == nil || len(worker.models) == 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sourceProvider != nil && (source.AccountID == "" || source != p.Source()) {
		return fmt.Errorf("官方目录账号或宿主已变更，请重新同步")
	}
	baseline, hasBaseline := p.baselineLocked(source)
	if err := validateCatalogCompleteness(worker.models, baseline, hasBaseline); err != nil {
		return err
	}
	p.source = source
	p.rawBody = worker.rawBody
	p.models = slices.Clone(worker.models)
	p.identityModels = slices.Clone(worker.identityModels)
	p.snapshot = worker.snapshot
	// 切源时保留历史已观测到的官方槽位并增量合并新源 ID，避免切源空窗期让 BYOK 撞上官方槽位。
	p.recordRuntimeIDsLocked(worker.officialRuntimeIDs)
	p.modifiedCache = modifiedCatalogCacheEntry{}
	p.lastOnlineSyncAt = time.Now()
	p.fromDiskCache = false
	p.recordBaselineLocked(source, worker.models)
	return nil
}

// SetRawCatalog 写入并解析一份原始官方目录报文。
//
// 目录内容严格以最新报文为准：新报文中不再出现的模型（含灰度模型）立即下线，
// 不做跨次保留，避免模型管理页长期展示上游已经停止下发的模型。
// 仅剔除 excludedModelIDs（BYOK 自定义模型的 catalog key）。
//
// 报文不含任何模型（上游异常响应）时直接忽略，不用空目录覆盖已有目录。
func (p *Probe) SetRawCatalog(body string, excludedModelIDs []string) error {
	_, err := p.applyRawCatalog(body, excludedModelIDs, false)
	return err
}

// ApplyRawCatalogIfChanged 仅在探针尚无有效目录或新报文解析结果相对当前快照发生真实变化时更新状态。
func (p *Probe) ApplyRawCatalogIfChanged(body string, excludedModelIDs []string) (bool, error) {
	return p.applyRawCatalog(body, excludedModelIDs, true)
}

// ExcludedCustomModelIDs 汇总配置中属于 BYOK 自定义路由变体的模型目录键，防止被误当作官方模型纳入探针。
func ExcludedCustomModelIDs(cfg *model.AppConfig) []string {
	if cfg == nil || len(cfg.ModelRouteVariants) == 0 {
		return nil
	}
	out := make([]string, 0, len(cfg.ModelRouteVariants)*2)
	for _, variant := range cfg.ModelRouteVariants {
		if variant.VariantID != "" {
			out = append(out, variant.VariantID)
		}
		if k := model.CatalogKey(variant); k != "" {
			out = append(out, k)
		}
	}
	return out
}

func (p *Probe) applyRawCatalog(body string, excludedModelIDs []string, onlyIfChanged bool, sources ...Source) (bool, error) {
	return p.applyRawCatalogWithMode(body, excludedModelIDs, onlyIfChanged, false, sources...)
}

func (p *Probe) applyRawCatalogWithMode(body string, excludedModelIDs []string, onlyIfChanged bool, fromDisk bool, sources ...Source) (bool, error) {
	var source Source
	if len(sources) > 0 {
		source = sources[0]
	}
	root, response, modelsObject, ok := extractCatalogRootAndResponse(body)
	if !ok {
		return false, nil
	}
	if len(modelsObject) == 0 {
		p.mu.RLock()
		defer p.mu.RUnlock()
		baseline, hasBaseline := p.baselineLocked(source)
		if !fromDisk && hasBaseline && p.source == source && p.validSourceLocked() {
			return false, validateCatalogCompleteness(nil, baseline, true)
		}
		return false, nil
	}
	snapshot := buildCatalogSnapshotFromObjects(response, modelsObject, false)
	if len(snapshot.Models) == 0 {
		return false, nil
	}

	excluded := make(map[string]struct{}, len(excludedModelIDs))
	for _, id := range excludedModelIDs {
		if norm := model.NormalizeModelID(id); norm != "" {
			excluded[norm] = struct{}{}
		}
	}

	incoming := filterExcludedModels(snapshot.Models, excluded)
	if len(incoming) == 0 {
		return false, nil
	}
	identityModels := filterExcludedModels(buildCatalogSnapshotFromObjects(response, modelsObject, true).Models, excluded)
	observedRuntimeIDs := CollectOfficialRuntimeModelIDs(root, excludedModelIDs...)
	sortModels(incoming)
	sortModels(identityModels)

	snapshot.Models = incoming

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.sourceProvider != nil && (source.AccountID == "" || source != p.Source()) {
		return false, fmt.Errorf("官方目录账号或宿主已变更，请重新同步")
	}
	if !fromDisk && source.AccountID != "" {
		baseline, hasBaseline := p.baselineLocked(source)
		if err := validateCatalogCompleteness(incoming, baseline, hasBaseline); err != nil {
			return false, err
		}
	}
	if p.source != source {
		p.rawBody = ""
		p.models = nil
		p.identityModels = nil
		p.lastOnlineSyncAt = time.Time{}
		p.fromDiskCache = false
	}
	p.source = source
	if onlyIfChanged && len(p.models) > 0 &&
		reflect.DeepEqual(p.models, incoming) &&
		reflect.DeepEqual(p.identityModels, identityModels) &&
		sameCatalogSnapshotContent(p.snapshot, snapshot) {
		if !fromDisk {
			p.lastOnlineSyncAt = time.Now()
			p.fromDiskCache = false
			p.recordBaselineLocked(source, incoming)
		}
		return false, nil
	}

	p.modifiedCache = modifiedCatalogCacheEntry{}
	p.rawBody = body
	p.recordRuntimeIDsLocked(observedRuntimeIDs)
	for _, m := range incoming {
		if norm := model.NormalizeModelID(m.RuntimeModelID); norm != "" {
			if p.officialRuntimeIDs == nil {
				p.officialRuntimeIDs = make(map[string]bool)
			}
			p.officialRuntimeIDs[norm] = true
		}
	}

	// 服务端声明废弃的模型仍保留在列表中并标记 IsDeprecated，由展示层与下发层各自处理，
	// 这里不再额外过滤，保证「接口返回什么就有什么」。
	p.models = incoming
	p.identityModels = identityModels
	p.snapshot = snapshot
	if fromDisk {
		p.fromDiskCache = true
		if _, hasBaseline := p.baselineLocked(source); !hasBaseline {
			p.recordBaselineLocked(source, incoming)
		}
	} else {
		p.lastOnlineSyncAt = time.Now()
		p.fromDiskCache = false
		p.recordBaselineLocked(source, incoming)
	}
	return true, nil
}

func sameCatalogSnapshotContent(a, b model.OfficialCatalogSnapshot) bool {
	b.FetchedAt = a.FetchedAt
	return reflect.DeepEqual(a, b)
}

func filterExcludedModels(models []model.OfficialCatalogModel, excluded map[string]struct{}) []model.OfficialCatalogModel {
	if len(models) == 0 {
		return nil
	}
	out := make([]model.OfficialCatalogModel, 0, len(models))
	for _, m := range models {
		if _, skip := excluded[model.NormalizeModelID(m.CatalogModelID)]; skip {
			continue
		}
		out = append(out, m)
	}
	return out
}

// sortModels 按 agentSortOrder 升序、其次按 CatalogModelID 字典序排序。
//
// Long.MAX_VALUE }.thenBy { it.catalogModelId }`。
func sortModels(list []model.OfficialCatalogModel) {
	sort.SliceStable(list, func(i, j int) bool {
		oi, oj := list[i].AgentSortOrder, list[j].AgentSortOrder
		switch {
		case oi == nil && oj == nil:
			return list[i].CatalogModelID < list[j].CatalogModelID
		case oi == nil:
			return false
		case oj == nil:
			return true
		case *oi != *oj:
			return *oi < *oj
		default:
			return list[i].CatalogModelID < list[j].CatalogModelID
		}
	})
}
