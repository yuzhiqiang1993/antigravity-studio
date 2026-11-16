// Package catalog 实现官方模型目录探针。
//
// 1:1 对齐 Kotlin 原版 `proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/catalog/OfficialCatalogProbe.kt`：
// 基于当前有效账号凭据与 Token 自动续期，直接请求 Google 官方 CloudCode PA 远端端点，
// 实时拉取并解析 fetchAvailableModels 官方原生协议报文与能力元数据。
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	// fetchTimeout 单次上游请求超时
	fetchTimeout = 30 * time.Second

	// maxCatalogResponseBytes 限制单个上游响应，避免异常响应耗尽内存。
	maxCatalogResponseBytes = 8 << 20
)

// HTTPDoer 执行目录探针的上游 HTTP 请求。
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// Source 标识目录所属宿主与账号；Generation 阻止切走再切回后的旧请求提交。
type Source struct {
	Host       string `json:"host"`
	AccountID  string `json:"account_id"`
	Generation uint64 `json:"generation"`
}

// Probe 保存真实官方目录；配置来源解析器后，读取和提交都必须匹配当前来源。
type Probe struct {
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

	// httpClient 上游 HTTP 客户端
	httpClient HTTPDoer

	userAgentProvider func() string
}

// NewProbe 创建使用默认 HTTP 客户端的官方模型目录探针实例。
func NewProbe(provider ...func() string) *Probe {
	return NewProbeWithHTTPDoer(&http.Client{Timeout: fetchTimeout}, provider...)
}

// NewProbeWithHTTPDoer 创建可注入上游 HTTP 实现的官方模型目录探针实例。
func NewProbeWithHTTPDoer(doer HTTPDoer, provider ...func() string) *Probe {
	if doer == nil {
		doer = &http.Client{Timeout: fetchTimeout}
	}
	p := &Probe{httpClient: doer}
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
	return p.applyRawCatalog(body, excluded, true, source)
}

// userAgent is resolved per request, including retries and debug HTTP doers.
func (p *Probe) userAgent() string {
	return network.ResolveCloudCodeUserAgent(p.userAgentProvider)
}

// cloudCodeHosts 返回待尝试的官方地址列表（环境变量优先，其后是默认地址）。
//
// 1:1 对齐 Kotlin `cloudCodeHosts()`。
func cloudCodeHosts() []string {
	defaultHosts := network.DefaultCloudCodeHosts()
	envURL := strings.TrimSpace(envVar(network.EnvCloudCodeURL))
	envURL = strings.TrimRight(envURL, "/")
	if envURL == "" {
		return defaultHosts
	}
	hosts := []string{envURL}
	for _, h := range defaultHosts {
		if !strings.EqualFold(h, envURL) {
			hosts = append(hosts, h)
		}
	}
	return hosts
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
	body, err := BuildModifiedCatalog(raw, cfg, port, p.OfficialRuntimeModelIDs())
	if err != nil {
		return "", err
	}
	if p.RawBodyForSource(source) == "" {
		return "", fmt.Errorf("官方目录来源已变更，请重试")
	}
	return body, nil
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
//
// 1:1 对齐 Kotlin `clearRawOfficialCatalog()`。
func (p *Probe) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rawBody = ""
	p.models = nil
	p.identityModels = nil
	p.snapshot = model.OfficialCatalogSnapshot{}
	p.officialRuntimeIDs = nil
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
	if p.officialRuntimeIDs == nil {
		p.officialRuntimeIDs = make(map[string]bool, len(observed))
	}
	for k := range observed {
		p.officialRuntimeIDs[k] = true
	}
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
	var source Source
	if len(sources) > 0 {
		source = sources[0]
	}
	if strings.TrimSpace(body) == "" {
		return false, nil
	}
	snapshot, err := ParseCatalogSnapshot(body)
	if err != nil {
		return false, err
	}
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
	identityModels := filterExcludedModels(ParseCatalogIdentityModels(body), excluded)
	sortModels(incoming)
	sortModels(identityModels)

	observedRuntimeIDs := CollectOfficialRuntimeModelIDsFromRaw(body, excludedModelIDs...)

	snapshot.Models = incoming

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.sourceProvider != nil && (source.AccountID == "" || source != p.Source()) {
		return false, fmt.Errorf("官方目录账号或宿主已变更，请重新同步")
	}
	if p.source != source {
		p.rawBody = ""
		p.models = nil
		p.identityModels = nil
		p.officialRuntimeIDs = nil
	}
	p.source = source
	if onlyIfChanged && len(p.models) > 0 &&
		reflect.DeepEqual(p.models, incoming) &&
		reflect.DeepEqual(p.identityModels, identityModels) &&
		sameCatalogSnapshotContent(p.snapshot, snapshot) {
		return false, nil
	}

	p.rawBody = body
	if len(observedRuntimeIDs) > 0 {
		if p.officialRuntimeIDs == nil {
			p.officialRuntimeIDs = make(map[string]bool, len(observedRuntimeIDs))
		}
		for k := range observedRuntimeIDs {
			p.officialRuntimeIDs[k] = true
		}
	}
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
// 1:1 对齐 Kotlin 的 `compareBy { it.agentSortOrder ?: Long.MAX_VALUE }.thenBy { it.catalogModelId }`。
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

// FetchOptions 拉取官方模型所需的运行时参数。
type FetchOptions struct {
	HTTPClient HTTPDoer
	Source     Source
	// AccessToken 当前账号的访问令牌
	AccessToken string
	// RefreshToken 当前账号的刷新令牌（可选，用于 401 自动续期）
	RefreshToken string
	// ExpiryTimestamp 令牌过期时间（Unix 秒）
	ExpiryTimestamp int64
	// TokenRefresh 令牌续期回调，沿用请求 context，返回新的 accessToken
	TokenRefresh func(ctx context.Context, refreshToken string) (string, error)
	// ExcludedModelIDs 需要剔除的模型 ID 集合
	ExcludedModelIDs []string
}

// FetchResult 一次官方模型拉取的结果。
type FetchResult struct {
	Models      []model.OfficialCatalogModel
	ProjectID   string
	UsedHost    string
	RefreshedIn bool
}

// Fetch 基于账号凭据拉取官方模型列表，并将 context 绑定到全部上游请求。
func (p *Probe) Fetch(ctx context.Context, opts FetchOptions) (*FetchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.AccessToken) == "" && strings.TrimSpace(opts.RefreshToken) == "" {
		return nil, fmt.Errorf("当前账号暂无可用认证凭据")
	}

	token := opts.AccessToken
	attemptedRefresh := false
	refreshedIn := false

	// 预检：如果 token 为空或即将过期（60 秒内），优先尝试刷新
	nowSec := time.Now().Unix()
	isExpired := opts.ExpiryTimestamp <= nowSec+60
	if (strings.TrimSpace(token) == "" || isExpired) && opts.RefreshToken != "" && opts.TokenRefresh != nil {
		attemptedRefresh = true
		newToken, err := opts.TokenRefresh(ctx, opts.RefreshToken)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if err == nil && newToken != "" {
			token = newToken
			refreshedIn = true
		}
	}

	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("无法获取有效的 Access Token，请检查账号状态")
	}

	for {
		client := opts.HTTPClient
		if client == nil {
			client = p.httpClient
		}
		worker := NewProbeWithHTTPDoer(client, p.userAgentProvider)
		result, err := worker.executeFetch(ctx, token, opts.ExcludedModelIDs)
		if err == nil {
			if _, err := p.applyRawCatalog(worker.RawBody(), opts.ExcludedModelIDs, false, opts.Source); err != nil {
				return nil, err
			}
			result.RefreshedIn = refreshedIn
			return result, nil
		}

		isUnauthorized := errors.Is(err, errUnauthorized)

		// 遇到 401 且未刷新过时，自动刷新一次重试
		if isUnauthorized && !attemptedRefresh && opts.TokenRefresh != nil && opts.RefreshToken != "" {
			attemptedRefresh = true
			newToken, refreshErr := opts.TokenRefresh(ctx, opts.RefreshToken)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if refreshErr == nil && newToken != "" {
				token = newToken
				refreshedIn = true
				continue
			}
		}

		return nil, err
	}
}

// executeFetch 执行一次完整的 loadCodeAssist + fetchAvailableModels 流程。
//
// 1:1 对齐 Kotlin `executeFetch(token, excludedModelIds)`。
func (p *Probe) executeFetch(ctx context.Context, token string, excludedModelIDs []string) (*FetchResult, error) {
	projectID := network.DefaultCloudCodeProjectID
	hosts := cloudCodeHosts()
	var lastErr error

	// 1. 尝试 loadCodeAssist 获取精准 projectId
	for _, host := range hosts {
		url := host + "/v1internal:loadCodeAssist"
		body, status, err := p.postJSON(ctx, url, token, `{"metadata":{"ideType":"ANTIGRAVITY"}}`)
		if err != nil {
			lastErr = err
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, errUnauthorized
		}
		if status >= 200 && status < 300 {
			pid, _ := extractLoadCodeAssistMeta(body)
			if pid != "" {
				projectID = pid
			}
			break
		}
	}

	// 2. 请求 fetchAvailableModels 获取官方模型列表（与宿主一致仅传 project，避免 CCPA 返回 400 INVALID_ARGUMENT）
	for _, host := range hosts {
		url := host + "/v1internal:fetchAvailableModels"
		reqBody := network.BuildFetchAvailableModelsRequestBody(projectID)
		body, status, err := p.postJSON(ctx, url, token, reqBody)
		if err != nil {
			lastErr = err
			continue
		}
		if status == http.StatusUnauthorized {
			return nil, errUnauthorized
		}
		if status < 200 || status >= 300 {
			log.Printf("[CatalogProbe] fetchAvailableModels 失败 (%s HTTP %d): %s",
				host, status, network.SummarizeCloudCodeErrorBody(body, 200))
			lastErr = fmt.Errorf("官方接口返回 HTTP %d", status)
			continue
		}

		applied, applyErr := p.applyRawCatalog(body, excludedModelIDs, false)
		if applyErr != nil {
			lastErr = applyErr
			continue
		}
		if !applied {
			lastErr = fmt.Errorf("官方接口未返回任何可用模型")
			continue
		}

		return &FetchResult{
			Models:    p.Models(),
			ProjectID: projectID,
			UsedHost:  host,
		}, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("拉取官方模型失败")
	}
	return nil, lastErr
}

var errUnauthorized = errors.New("HTTP 401 Unauthorized: Access Token 已失效")

// postJSON 向上游发送一次 JSON POST 请求，返回响应体、状态码与错误。
func (p *Probe) postJSON(ctx context.Context, url, token, body string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", p.userAgent())
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCatalogResponseBytes+1))
	if err != nil {
		return "", resp.StatusCode, err
	}
	if len(data) > maxCatalogResponseBytes {
		return "", resp.StatusCode, fmt.Errorf("官方接口响应超过 %d 字节限制", maxCatalogResponseBytes)
	}
	return string(data), resp.StatusCode, nil
}

// extractLoadCodeAssistMeta 从 loadCodeAssist 响应中提取 projectID 与有效订阅层级 userTier（paidTier 优先）。
func extractLoadCodeAssistMeta(body string) (projectID, userTier string) {
	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return "", ""
	}
	if nested, ok := root["response"].(map[string]any); ok {
		root = nested
	}
	projectID = network.ParseCloudCodeProjectID([]byte(body))
	extractTierID := func(key string) string {
		obj, ok := root[key].(map[string]any)
		if !ok {
			return ""
		}
		for _, field := range []string{"id", "tierId"} {
			if id, ok := obj[field].(string); ok && strings.TrimSpace(id) != "" {
				return strings.TrimSpace(id)
			}
		}
		return ""
	}
	if userTier = extractTierID("paidTier"); userTier == "" {
		userTier = extractTierID("currentTier")
	}
	return projectID, userTier
}

// envVar 读取环境变量（独立包装便于测试替换）。
var envVar = os.Getenv
