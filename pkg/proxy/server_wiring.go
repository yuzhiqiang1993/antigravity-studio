package proxy

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// ResolveModelContextLimit 按动态优先级从真实数据源（压缩策略与物理窗口）解析模型上下文工作上限。
func (s *Server) ResolveModelContextLimit(modelCandidates ...string) int64 {
	return s.ResolveModelContextProfile(modelCandidates...).WorkingLimit
}

// ResolveModelContextProfile 按动态优先级解析方案 A 完整上下文画像（WorkingLimit / PhysicalLimit / CompressionThreshold / LimitKind）。
func (s *Server) ResolveModelContextProfile(modelCandidates ...string) requestctx.ModelContextProfile {
	return s.ResolveBYOKModelContextProfile(nil, modelCandidates...)
}

// ResolveBYOKModelContextProfile 按动态优先级解析方案 A 上下文画像；当命中特定 byok.BYOKRoute 时优先消费其真实绑定与压缩策略。
func (s *Server) ResolveBYOKModelContextProfile(byokRoute *byok.BYOKRoute, modelCandidates ...string) requestctx.ModelContextProfile {
	if s == nil {
		return requestctx.ModelContextProfile{}
	}
	s.mu.RLock()
	var cfg *model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.ReadOnlySnapshot()
	}
	probe := s.catalogProbe
	s.mu.RUnlock()
	if byokRoute != nil {
		return resolveModelContextProfile(s.identities, modelCandidates, cfg, probe, byokRoute)
	}
	return resolveModelContextProfile(s.identities, modelCandidates, cfg, probe)
}

// GetInFlightRegistry 获取在途请求注册表
func (s *Server) GetInFlightRegistry() *inflight.Registry {
	return s.inFlightRegistry
}

// GetPricingCatalog 获取模型计价目录
func (s *Server) GetPricingCatalog() *store.PricingCatalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pricingCatalog
}

// SetPricingCatalog shares the catalog managed by the configuration reload owner.
// Pass nil when its configured source is unavailable; missing prices are not free.
func (s *Server) SetPricingCatalog(catalog *store.PricingCatalog) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pricingCatalog = catalog
}

// SetClientRegistry 注入账号专属网络客户端注册表
func (s *Server) SetClientRegistry(cr *network.Registry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clientRegistry = cr
}

func (s *Server) getClientRegistry() *network.Registry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.clientRegistry
}

// SetHostActiveEmailProvider 注入宿主活跃邮箱提供者，用于控制面请求按来源匹配真实登录账号。
func (s *Server) SetHostActiveEmailProvider(provider func(clientSource string) string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hostActiveEmailProvider = provider
}

// SetActiveHostEmailsProvider 注入全部宿主活跃邮箱提供者（IDE + App/CLI）。
// 调度时会排除这些宿主账号作为备用号，避免抢占另一个客户端的登录号。
func (s *Server) SetActiveHostEmailsProvider(provider func() []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeHostEmailsProvider = provider
}

// TokenRefresherFunc 定义上游 OAuth Access Token 续签回调，由组合根注入（解耦 pkg/proxy 与 pkg/auth）。
type TokenRefresherFunc func(ctx context.Context, refreshToken string, account *model.AccountInfo, clientRegistry *network.Registry) (model.OAuthTokens, error)

// SetTokenRefresher 注入上游 OAuth 令牌续签器。
func (s *Server) SetTokenRefresher(fn TokenRefresherFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshAccessToken = fn
}

// SetClientSourceResolver 注入宿主来源探测器（VS Code 会话判定与本地端口反查）。
func (s *Server) SetClientSourceResolver(resolver requestctx.ClientSourceResolver) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clientSourceResolver = resolver
}

func (s *Server) getClientSourceResolver() requestctx.ClientSourceResolver {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.clientSourceResolver
}

// SetParentSessionResolver 注入宿主层父会话解析器
func (s *Server) SetParentSessionResolver(resolver func(string) string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parentSessionResolver = resolver
}

// SetSubagentIdentityResolver 注入宿主层子代理身份解析器（同时解析根父会话、TypeName 与 Role）。
func (s *Server) SetSubagentIdentityResolver(resolver func(string) model.SubagentIdentity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subagentIdentityResolver = resolver
}

func (s *Server) resolveSubagentIdentity(sessionID string) model.SubagentIdentity {
	s.mu.RLock()
	idResolver := s.subagentIdentityResolver
	s.mu.RUnlock()
	if idResolver != nil {
		if ident := idResolver(sessionID); ident.IsSubagent || ident.ParentSessionID != "" {
			if ident.ParentSessionID == "" {
				ident.ParentSessionID = s.resolveParentSessionID(sessionID)
			}
			if ident.RoleBucket == "" {
				ident.RoleBucket = model.ClassifySubagentRoleBucket(ident.TypeName, ident.Role)
			}
			return ident
		}
	}
	parentID := s.resolveParentSessionID(sessionID)
	if parentID == "" {
		return model.SubagentIdentity{}
	}
	return model.SubagentIdentity{
		IsSubagent:      true,
		ParentSessionID: parentID,
	}
}

func (s *Server) resolveParentSessionID(sessionID string) string {
	if s != nil {
		s.mu.RLock()
		resolver := s.parentSessionResolver
		s.mu.RUnlock()
		if resolver != nil {
			if res := strings.TrimSpace(resolver(sessionID)); res != "" {
				return res
			}
		}
	}
	return model.ParseParentSessionID(sessionID)
}

func (s *Server) detectClientSource(r *http.Request, sessionIDOpt ...string) string {
	sessionID := ""
	if len(sessionIDOpt) > 0 {
		sessionID = sessionIDOpt[0]
	}
	if s == nil {
		var sources requestctx.SessionSourceCache
		return sources.Detect(r, sessionID, nil, nil)
	}
	return s.sessionSources.Detect(r, sessionID, s.getClientSourceResolver(), s.resolveParentSessionID)
}

func (s *Server) detectIsSubagent(r *http.Request, sessionID string, bodyBytes []byte) bool {
	if s == nil {
		return requestctx.DetectIsSubagent(r, sessionID, bodyBytes)
	}
	return requestctx.DetectIsSubagentWithParentResolver(r, sessionID, bodyBytes, s.resolveParentSessionID)
}

// SetCatalogProbe 注入官方模型目录探针，用于 fetchAvailableModels 缓存更新与降级兜底
func (s *Server) SetCatalogProbe(cp *catalog.Probe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalogProbe = cp
}

// SetQuotaRefreshTrigger 注入账号配额按需刷新回调，供上游返回 429 且本地快照仍显示有余量时触发。
func (s *Server) SetQuotaRefreshTrigger(trigger func(accountID string, since time.Time)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotaRefreshTrigger = trigger
}

// SetOnOfficialCatalogUpdated 注入代理透传更新全局官方模型目录探针后的回调，供持久化和前端通知消费。
func (s *Server) SetOnOfficialCatalogUpdated(callback func(rawBody string, accountID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onOfficialCatalogUpdated = callback
}

// SetOnUpstreamHealthSignal 注入上游节点健康信号观测回调（只读通知，不阻塞请求）。
func (s *Server) SetOnUpstreamHealthSignal(callback func(signal UpstreamHealthSignal)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onUpstreamHealthSignal = callback
}

func (s *Server) emitUpstreamHealthSignal(signal UpstreamHealthSignal) {
	if s == nil {
		return
	}
	s.mu.RLock()
	cb := s.onUpstreamHealthSignal
	s.mu.RUnlock()
	if cb != nil {
		cb(signal)
	}
}

// SetOnOfficialHostBuildUpdated 注入观测到更高官方宿主版本或构建 CL 时的回调。
func (s *Server) SetOnOfficialHostBuildUpdated(callback func(version string, buildCL string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onOfficialHostBuildUpdated = callback
}

// SetOfficialCatalogHostProvider 注入当前生效的官方宿主解析函数，用于决定允许哪个宿主的目录透传权威更新本地缓存。
func (s *Server) SetOfficialCatalogHostProvider(provider func() model.HostType) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.officialCatalogHostProvider = provider
}

// SetOfficialCatalogSync 注入所选账号目录的冷启动同步；宿主请求不得自行另取其他账号目录。
func (s *Server) SetOfficialCatalogSync(syncCatalog func(context.Context) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncOfficialCatalog = syncCatalog
}

// SetOfficialCatalogSourceProvider enables the Studio-owned catalog for relayed host requests.
func (s *Server) SetOfficialCatalogSourceProvider(provider func() catalog.Source) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.officialCatalogSourceProvider = provider
}

func (s *Server) officialCatalogSource() (catalog.Source, bool) {
	s.mu.RLock()
	provider := s.officialCatalogSourceProvider
	s.mu.RUnlock()
	if provider == nil {
		return catalog.Source{}, false
	}
	return provider(), true
}

func (s *Server) effectiveOfficialCatalogHost() model.HostType {
	if s == nil {
		return model.HostTypeApp
	}
	s.mu.RLock()
	provider := s.officialCatalogHostProvider
	s.mu.RUnlock()
	if provider != nil {
		if resolved := model.NormalizeOfficialCatalogHostType(provider()); resolved != "" {
			return resolved
		}
	}
	return model.HostTypeApp
}

func (s *Server) observeIncomingCloudCodeUserAgent(r *http.Request, knownClientSource ...string) {
	if s == nil || r == nil {
		return
	}
	ua := r.UserAgent()
	profiles := s.getClientRegistry().Hosts()
	var detectedHost model.HostType
	// 独立版本和同版本 Hub 均以目录连接归属为准。普通推理无需额外反查。
	if profiles != nil && r.URL != nil && IsOfficialCatalogPath(r.URL.Path) && strings.HasPrefix(strings.ToLower(strings.TrimSpace(ua)), "antigravity/hub/") {
		detectedHost = model.NormalizeOfficialCatalogHostType(s.credentialHostSource(r))
		if build, installedVer, changed := profiles.ObserveEditorHub(detectedHost, ua); build.Version != "" {
			if changed {
				s.identities.RecordEditorHubBuild(detectedHost, installedVer, build.Subclient, build.Version, build.BuildCL)
				s.notifyHostBuildUpdated(build)
			}
			return
		}
	}
	subclient, canAdvance := profiles.CanAdvanceOfficialHostUserAgent(ua)
	if !canAdvance {
		return
	}
	if subclient == "cli" {
		detectedHost = model.HostTypeCLI
	} else if subclient != "hub" {
		// 编辑器的版本前缀可能没有宿主名。只信真实连接归属，不能按显示名称猜测。
		detectedHost = model.NormalizeOfficialCatalogHostType(s.credentialHostSource(r))
		if detectedHost != model.HostTypeExtension && detectedHost != model.HostTypeIDE {
			return
		}
	} else if detectedHost == "" {
		clientSource := ""
		if len(knownClientSource) > 0 {
			clientSource = strings.TrimSpace(knownClientSource[0])
		}
		if clientSource == "" {
			clientSource = s.detectClientSource(r)
		}
		detectedHost = model.NormalizeOfficialCatalogHostType(clientSource)
		if detectedHost == model.HostTypeExtension || detectedHost == model.HostTypeIDE {
			return // 请求头和会话缓存仅供展示，不能据此给编辑器写入 Hub 档案。
		}
	}
	hostKey, profile, changed := profiles.ObserveCloudCodeUserAgentForHost(detectedHost, ua)
	if !changed {
		return
	}
	s.identities.RecordCloudCodeHostBuildForHost(hostKey, profile.Subclient, profile.Version, profile.BuildCL)
	s.notifyHostBuildUpdated(profile)
}

func (s *Server) notifyHostBuildUpdated(profile network.CloudCodeHostBuildProfile) {
	s.mu.RLock()
	cb := s.onOfficialHostBuildUpdated
	s.mu.RUnlock()
	if cb != nil {
		cb(profile.Version, profile.BuildCL)
	}
}

func (s *Server) officialRuntimeModelIDs() map[string]bool {
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil {
		return nil
	}
	return probe.OfficialRuntimeModelIDs()
}

// SetCustomRuntimeModelReconciler 注入官方槽位冲突处理，成功提交后由服务层广播配置。
func (s *Server) SetCustomRuntimeModelReconciler(reconcile func(map[string]bool) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.customRuntimeModelReconciler = reconcile
}

func (s *Server) reconcileCustomRuntimeModelIDs(officialIDs map[string]bool) error {
	s.mu.RLock()
	reconcile := s.customRuntimeModelReconciler
	s.mu.RUnlock()
	if reconcile != nil {
		return reconcile(officialIDs)
	}
	_, err := s.configStore.ReconcileCustomRuntimeModelIDs(officialIDs)
	return err
}

func (s *Server) recordOfficialRuntimeModelIDs(rawBody string, cfg *model.AppConfig) map[string]bool {
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil {
		return nil
	}
	probe.RecordOfficialRuntimeIDsFromRaw(rawBody, catalog.ExcludedCustomModelIDs(cfg)...)
	return probe.OfficialRuntimeModelIDs()
}

func toBYOKRouteRefs(routes []*byok.BYOKRoute) []requestctx.BYOKRouteRef {
	if len(routes) == 0 {
		return nil
	}
	refs := make([]requestctx.BYOKRouteRef, 0, len(routes))
	for _, route := range routes {
		if route == nil {
			continue
		}
		refs = append(refs, requestctx.BYOKRouteRef{
			VariantID: route.VariantID,
			BindingID: route.BindingID,
			Variant:   route.Variant,
			Binding:   route.Binding,
		})
	}
	return refs
}

func resolveModelContextProfile(
	identities *store.OfficialIdentityRegistry,
	modelCandidates []string,
	cfg *model.AppConfig,
	probe *catalog.Probe,
	byokRoutes ...*byok.BYOKRoute,
) requestctx.ModelContextProfile {
	return requestctx.ResolveModelContextProfile(identities, modelCandidates, cfg, probe, toBYOKRouteRefs(byokRoutes)...)
}
