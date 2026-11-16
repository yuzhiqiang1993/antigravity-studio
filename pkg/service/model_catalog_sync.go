package service

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// TestOutboundProxy 用一次真实的 Cloud Code 会话验证出站网络代理配置。
//
// 探测沿用网关相同的上游地址、UA 与主账号凭据：只有拿到 Google 的 2xx 会话响应才算通过，
// 单纯 TCP/TLS 握手不再视为成功。
func (s *StudioService) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return network.TestOutboundProxy(ctx, cfg, s.outboundProbe(), s.gatewayPort()), nil
}

// outboundProbe 构造真实会话探测上下文。
func (s *StudioService) outboundProbe() network.OutboundProbe {
	probe := network.OutboundProbe{
		BaseURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")), "/"),
		UserAgent: cloudCodeUserAgentProvider()(),
	}
	if s.accountStore == nil {
		return probe
	}
	for _, account := range s.accountStore.GetAccounts() {
		if account.Status == model.AccountStatusActive || account.IsActive {
			probe.AccessToken = account.Tokens.AccessToken
			break
		}
	}
	return probe
}

// InspectOutboundProxy 返回系统代理、环境代理与当前模式实际生效的路由。
//
// 对齐 CMP PlatformNetworkConfig.inspectOutboundProxy：纯本地检查，不发起请求。
func (s *StudioService) InspectOutboundProxy(cfg model.OutboundProxyConfig) model.OutboundProxyInspection {
	return network.InspectOutboundProxy(cfg, environmentMap(), s.gatewayPort())
}

func environmentMap() map[string]string {
	out := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}

// DiagnoseNetwork 执行一次网络体检：分层探测后只返回命中的规则 ID。
//
// 判定在前端本地化，因此这里不返回任何文案；探测本身在 10 秒内完成。
func (s *StudioService) DiagnoseNetwork() model.NetworkDiagnosis {
	port := s.gatewayPort()
	proxiesConfigured := false
	if s.configStore != nil {
		inspection := network.InspectOutboundProxy(s.configStore.Get().OutboundProxy, environmentMap(), port)
		proxiesConfigured = len(inspection.EffectiveProxies) > 0
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 12*time.Second)
	defer cancel()
	return network.Diagnose(ctx, network.DiagnosisOptions{GatewayPort: port, ProxiesConfigured: proxiesConfigured})
}

// ExplainNetworkDiagnosis 让 AI 标题模型把体检结论润色成一句建议。
//
// 失败（未登录、网络不通、模型不支持）一律返回空串，前端保留规则文案。
func (s *StudioService) ExplainNetworkDiagnosis(diag model.NetworkDiagnosis) string {
	if s.configStore == nil {
		return ""
	}
	baseURL := s.localProxyBaseURL()
	if baseURL == "" {
		return ""
	}
	cfg := s.configStore.Get()
	modelID := s.resolvePreferredAdviceModelID(cfg.AITitleModel)
	if modelID == "" {
		return ""
	}
	isZh := !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")
	ctx, cancel := context.WithTimeout(s.operationContext(), 6*time.Second)
	defer cancel()
	advice, err := network.AdviseNetwork(ctx, baseURL, modelID, diag, isZh)
	if err != nil {
		log.Printf("[Network] AI 建议生成失败: %v", err)
		return ""
	}
	return advice
}

// SyncOfficialModels 从 Google 官方 CloudCode PA 端点真实拉取官方模型目录
//
//   - 使用所选账号或所选宿主当前登录账号的凭据（含 token 自动续期）；
//   - 调用 `/v1internal:loadCodeAssist` 取 projectId；
//   - 调用 `/v1internal:fetchAvailableModels` 拉取并解析官方模型；
//   - 成功后广播事件，让前端刷新模型矩阵并持久化到本地磁盘快照缓存。
func (s *StudioService) SyncOfficialModels() error {
	return s.syncOfficialModels(s.operationContext())
}

// EnsureOfficialCatalog 确保当前所选宿主与账号对应的官方模型目录已就绪（命中内存或同源磁盘缓存时零请求返回）。
func (s *StudioService) EnsureOfficialCatalog() error {
	return s.ensureOfficialCatalog(s.operationContext())
}

func (s *StudioService) ensureOfficialCatalog(ctx context.Context) error {
	if s == nil || s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	source := s.officialCatalogSource()
	if s.catalogProbe.RawBodyForSource(source) != "" {
		return nil
	}

	s.catalogEnsureMu.Lock()
	defer s.catalogEnsureMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	_ = s.effectiveOfficialCatalogHost()
	source = s.officialCatalogSource()
	if s.catalogProbe.RawBodyForSource(source) != "" {
		return nil
	}

	s.loadOfficialCatalogCache()
	source = s.officialCatalogSource()
	if s.catalogProbe.RawBodyForSource(source) != "" {
		if s.eventBus != nil {
			s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
				"count":  len(s.catalogProbe.Models()),
				"source": "disk_cache",
			})
		}
		return nil
	}

	return s.syncOfficialModelsLocked(ctx)
}

func (s *StudioService) handleHostActiveAccountChanged() {
	if s == nil || s.catalogProbe == nil {
		return
	}
	if s.configStore != nil && strings.TrimSpace(s.configStore.Get().OfficialCatalogAccountID) != "" {
		return
	}
	s.lifecycleMu.Lock()
	if s.closed || !s.started || s.lifecycleCtx == nil {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()

	go func() {
		defer s.backgroundWG.Done()
		if flag.Lookup("test.v") == nil {
			s.reconcileOfficialCatalogAfterHostChange(ctx)
			return
		}
		if !s.catalogProbe.HasData() && s.eventBus != nil && ctx.Err() == nil {
			s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
				"count":  0,
				"source": "source_invalidated",
			})
		}
	}()
}

func (s *StudioService) reconcileOfficialCatalogAfterHostChange(ctx context.Context) {
	if s == nil || s.catalogProbe == nil || ctx.Err() != nil {
		return
	}
	if s.configStore != nil && strings.TrimSpace(s.configStore.Get().OfficialCatalogAccountID) != "" {
		return
	}
	if err := s.ensureOfficialCatalog(ctx); err == nil {
		return
	}
	if !s.catalogProbe.HasData() && s.eventBus != nil && ctx.Err() == nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":  0,
			"source": "source_invalidated",
		})
	}
}

func (s *StudioService) syncOfficialModels(ctx context.Context) error {
	if s == nil || s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}
	s.catalogEnsureMu.Lock()
	defer s.catalogEnsureMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.syncOfficialModelsLocked(ctx)
}

func (s *StudioService) syncOfficialModelsLocked(ctx context.Context) error {
	if s.catalogProbe == nil {
		return fmt.Errorf("官方模型探针未初始化")
	}

	// 冷启动探测只发生在主动同步入口，不进入 probe 的缓存读写锁。
	_ = s.effectiveOfficialCatalogHost()
	source := s.officialCatalogSource()
	active, err := s.resolveOfficialCatalogAccount(source.Host)
	if err != nil {
		return err
	}
	if active.ID != source.AccountID {
		return fmt.Errorf("官方目录账号已变更，请重新同步")
	}
	if s.clientRegistry == nil {
		return fmt.Errorf("账号网络客户端未初始化")
	}

	cfg := s.configStore.Get()

	// 1:1 对齐 CMP `DefaultModelService.fetchOfficialModels`：
	// 仅排除自定义模型（BYOK 注入的 catalog key），**不排除**用户手动禁用的官方模型。
	// 禁用状态只在下发 IDE 的报文里由 `removeDisabledOfficialModels` 生效，
	// 这样模型卡片仍会展示已禁用模型（仅样式不同），用户可随时重新启用。
	excludedModelIDs := catalog.ExcludedCustomModelIDs(&cfg)

	result, err := s.catalogProbe.Fetch(ctx, catalog.FetchOptions{
		HTTPClient:       s.clientRegistry.GetAPIClient(active),
		Source:           source,
		AccessToken:      active.Tokens.AccessToken,
		RefreshToken:     active.Tokens.RefreshToken,
		ExpiryTimestamp:  active.Tokens.ExpiryTimestamp,
		TokenRefresh:     s.refreshAccountTokenContext,
		ExcludedModelIDs: excludedModelIDs,
	})
	if err != nil {
		return fmt.Errorf("同步官方模型失败: %w", err)
	}
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		reg.LearnFromCatalogModels(s.catalogProbe.IdentityModels())
	}
	s.reconcileCustomRuntimeModelIDs()

	// 持久化到本地磁盘缓存，保障下次启动时直接呈现真实快照
	if raw := s.catalogProbe.RawBodyForSource(source); raw != "" {
		s.persistOfficialCatalogCache(raw, source)
	}

	if s.eventBus != nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":      len(result.Models),
			"project_id": result.ProjectID,
			"host":       result.UsedHost,
		})
	}
	return nil
}

type officialCatalogCache struct {
	Source catalog.Source `json:"source"`
	Body   string         `json:"body"`
}

// readOfficialCatalogCache 将磁盘快照绑定到本进程当前选择代次。
// 磁盘来源只比较宿主和账号；Generation 仅用于阻止本进程的在途旧请求提交。
func (s *StudioService) readOfficialCatalogCache() (officialCatalogCache, bool) {
	if s == nil || s.paths == nil {
		return officialCatalogCache{}, false
	}
	current := s.officialCatalogSource()
	if current.AccountID == "" {
		return officialCatalogCache{}, false
	}
	data, err := os.ReadFile(s.paths.OfficialCatalogCacheFile())
	var cached officialCatalogCache
	if err != nil || json.Unmarshal(data, &cached) != nil || strings.TrimSpace(cached.Body) == "" ||
		cached.Source.Host != current.Host || cached.Source.AccountID != current.AccountID {
		return officialCatalogCache{}, false
	}
	cached.Source = current
	return cached, current == s.officialCatalogSource()
}

func (s *StudioService) persistOfficialCatalogCache(rawBody string, source catalog.Source) {
	if s == nil || s.paths == nil || strings.TrimSpace(rawBody) == "" {
		return
	}
	cachePath := s.paths.OfficialCatalogCacheFile()
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		return
	}
	data, err := json.Marshal(officialCatalogCache{Source: source, Body: rawBody})
	if err == nil {
		_ = store.WriteFileAtomically(cachePath, data, true)
	}
}

// handleProxyOfficialCatalogUpdated 处理代理透传权威刷新全局官方目录后的落盘、事件广播与活跃主号配额补齐。
func (s *StudioService) handleProxyOfficialCatalogUpdated(rawBody, accountID string) {
	if s == nil {
		return
	}
	source := s.officialCatalogSource()
	if source.AccountID == "" || source.AccountID != accountID || s.catalogProbe == nil || s.catalogProbe.RawBody() != rawBody {
		return
	}
	s.persistOfficialCatalogCache(rawBody, source)
	s.reconcileCustomRuntimeModelIDs()

	models := []model.OfficialCatalogModel(nil)
	if s.catalogProbe != nil {
		models = s.catalogProbe.Models()
	}
	if s.eventBus != nil {
		s.eventBus.Emit(EventModelCatalogUpdate, map[string]any{
			"count":  len(models),
			"source": "proxy_passthrough",
		})
	}

	if strings.TrimSpace(accountID) != "" && s.accountStore != nil && len(models) > 0 {
		snap, ok := s.accountStore.GetQuotaSnapshot(accountID)
		if !ok || hasMissingVisibleCatalogModel(models, snap) {
			s.refreshAccountQuotaAsync(accountID, time.Now().Add(-30*time.Second))
		}
	}
}

// handleOfficialHostBuildUpdated 当代理观测到更高版本或带有构建 CL 的官方宿主请求时，
// 为仍缺失最新官方目录模型的可用账号触发一次按需额度/模型刷新。
func (s *StudioService) handleOfficialHostBuildUpdated(version, buildCL string) {
	if s == nil || strings.TrimSpace(buildCL) == "" {
		return
	}
	log.Printf("[Quota] 已从宿主代理流量同步构建标识 version=%s cl=%s，准备补齐账号模型权限", version, buildCL)
	s.refreshAccountsMissingVisibleCatalogModelsAsync(time.Now().Add(-2 * time.Second))
}

func (s *StudioService) refreshAccountsMissingVisibleCatalogModelsAsync(since time.Time) {
	if s == nil || s.quotaService == nil || s.accountStore == nil {
		return
	}
	var models []model.OfficialCatalogModel
	if s.catalogProbe != nil {
		models = s.catalogProbe.Models()
	}
	accounts := s.accountStore.GetAccounts()
	var targetIDs []string
	for _, acc := range accounts {
		if acc.ID == "" || acc.Status == model.AccountStatusError || acc.Status == model.AccountStatusExpired {
			continue
		}
		snap, ok := s.accountStore.GetQuotaSnapshot(acc.ID)
		if ok && (snap.IsForbidden || snap.IsError) {
			continue
		}
		if !ok || len(models) == 0 || hasMissingVisibleCatalogModel(models, snap) {
			targetIDs = append(targetIDs, acc.ID)
		}
	}
	if len(targetIDs) == 0 {
		return
	}

	s.lifecycleMu.Lock()
	if s.closed || !s.started || s.lifecycleCtx == nil {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()

	go func() {
		defer s.backgroundWG.Done()
		var wg sync.WaitGroup
		sem := make(chan struct{}, 3)
		for _, id := range targetIDs {
			select {
			case <-ctx.Done():
				wg.Wait()
				return
			case sem <- struct{}{}:
			}
			wg.Add(1)
			go func(accountID string) {
				defer wg.Done()
				defer func() { <-sem }()
				_, _ = s.quotaService.RefreshAccountSince(ctx, accountID, since)
			}(id)
		}
		wg.Wait()
	}()
}

func hasMissingVisibleCatalogModel(catalogModels []model.OfficialCatalogModel, snap model.AccountQuotaSnapshot) bool {
	supported := make(map[string]bool, len(snap.Models)*2)
	for _, q := range snap.Models {
		if q.Disabled {
			continue
		}
		if norm := strings.ToLower(model.NormalizeModelID(q.ID)); norm != "" {
			supported[norm] = true
		}
		if norm := strings.ToLower(model.NormalizeModelID(q.RuntimeModelID)); norm != "" {
			supported[norm] = true
		}
	}
	for _, m := range catalogModels {
		if m.IsDeprecated {
			continue
		}
		matched := false
		for _, cand := range []string{m.CatalogModelID, m.CanonicalModelID, m.RuntimeModelID} {
			if norm := strings.ToLower(model.NormalizeModelID(cand)); norm != "" && supported[norm] {
				matched = true
				break
			}
		}
		if !matched {
			return true
		}
	}
	return false
}
