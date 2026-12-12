package proxy

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// IsOfficialCatalogPath 判定是否为宿主拉取模型目录的请求。
func IsOfficialCatalogPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.Contains(lower, "fetchavailablemodels") ||
		strings.Contains(lower, "getavailablemodels") ||
		strings.Contains(lower, "listavailablemodels")
}

// handleOfficialCatalog 在调度开启时下发 Studio 选定来源的目录，并应用 BYOK、禁用与压缩配置。
// 关闭调度时保留宿主身份直通；未装配目录来源的独立代理沿用原转发与缓存兜底。
func (s *Server) handleOfficialCatalog(w http.ResponseWriter, r *http.Request, bodyBytes []byte, cleanPath string) {
	s.observeIncomingCloudCodeUserAgent(r)
	if _, directBypass := s.observeAndShouldDirectPassthrough(r, ""); directBypass {
		s.serveHostDirectPassthrough(w, r, cleanPath, bodyBytes, false)
		return
	}
	var cfg model.AppConfig
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			cfg = *snap
		}
	}
	proxyPort := s.GetActualPort()
	fullURL := officialUpstreamURL(r, cleanPath)

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	s.observeRequestHostAccount(r, incomingToken)
	catalogSource, scopedCatalog := s.officialCatalogSource()
	relayDisabled := s.configStore != nil && !cfg.AccountPoolRelayConfig.Enabled
	// 未手动固定官方目录账号，且当前尚未解析到已录入的宿主活跃账号时（如首次登录、登录新账号或切号重启恢复期），
	// 若客户端已携带自身 Bearer Token，允许透传给上游，避免 502 导致宿主 GetUserStatus 丢失 email 形成环形死锁。
	bootstrapPassthrough := scopedCatalog && !relayDisabled &&
		strings.TrimSpace(cfg.OfficialCatalogAccountID) == "" &&
		catalogSource.AccountID == "" &&
		incomingToken != ""
	useHostIdentity := relayDisabled || bootstrapPassthrough || incomingToken == ""
	if scopedCatalog && !useHostIdentity {
		s.handleSelectedOfficialCatalog(w, r)
		return
	}

	upstream := catalogFetch{s: s, r: r, fullURL: fullURL, body: bodyBytes, useHostIdentity: useHostIdentity, incomingToken: incomingToken}
	catalogAccount, activeAppAccount := upstream.selectAccounts()
	respBody, respStatus, catalogAccount, ok := upstream.fetch(w, catalogAccount)
	if !ok {
		return
	}

	w.Header().Set("Content-Type", "application/json")
	var cachedClientSource string
	resolveCatalogClientSource := func() string {
		if cachedClientSource == "" {
			cachedClientSource = s.detectClientSource(r)
		}
		return cachedClientSource
	}
	if respStatus >= 200 && respStatus < 300 && len(respBody) > 0 {
		s.writeOfficialCatalogSuccess(w, r, &cfg, proxyPort, cleanPath, respBody, respStatus, scopedCatalog, catalogSource, catalogAccount, activeAppAccount, relayDisabled, resolveCatalogClientSource())
		return
	}

	s.reportCatalogFetchFailure(catalogAccount, respStatus, respBody)
	if useHostIdentity {
		if respStatus == 0 {
			http.Error(w, "宿主模型目录不可达", http.StatusBadGateway)
			return
		}
		w.WriteHeader(respStatus)
		_, _ = w.Write(respBody)
		return
	}
	s.writeOfficialCatalogFallback(w, &cfg, proxyPort, r.URL.Path, respStatus, respBody, scopedCatalog, catalogSource, catalogAccount, resolveCatalogClientSource)
}

func (s *Server) writeOfficialCatalogSuccess(
	w http.ResponseWriter,
	r *http.Request,
	cfg *model.AppConfig,
	proxyPort int,
	cleanPath string,
	respBody []byte,
	respStatus int,
	scopedCatalog bool,
	catalogSource catalog.Source,
	catalogAccount *model.AccountInfo,
	activeAppAccount *model.AccountInfo,
	relayDisabled bool,
	clientSource string,
) {
	rawStr := string(respBody)
	incomingHost := model.NormalizeOfficialCatalogHostType(clientSource)
	activeCatalogHost := s.effectiveOfficialCatalogHost()
	isLegacyNodeSubset := strings.Contains(strings.ToLower(r.UserAgent()), "google-api-nodejs-client")
	allowAuthoritativeClient := (!isLegacyNodeSubset && incomingHost != "" && incomingHost == activeCatalogHost) ||
		(strings.TrimSpace(r.UserAgent()) == "" && clientSource == "Other Client")
	canRefreshAuthoritative := !relayDisabled && allowAuthoritativeClient &&
		activeAppAccount != nil && catalogAccount != nil && catalogAccount.ID == activeAppAccount.ID
	catalogAccountID := ""
	if catalogAccount != nil {
		catalogAccountID = catalogAccount.ID
	}
	if scopedCatalog {
		canRefreshAuthoritative = !relayDisabled && allowAuthoritativeClient &&
			catalogSource.AccountID != "" && catalogAccountID == catalogSource.AccountID && incomingHost == catalogSource.Host
	}
	excludedIDs := catalog.ExcludedCustomModelIDs(cfg)
	identityModels := catalog.ParseCatalogIdentityModels(rawStr)
	log.Printf("[ProxyCatalog] path=%s client=%q allowOverwrite=%t ua=%q respModels=%d account=%s",
		cleanPath, clientSource, canRefreshAuthoritative, r.UserAgent(),
		len(identityModels), catalogAccountID)
	var catalogIncomplete bool
	if scopedCatalog {
		catalogIncomplete = s.learnAndSeedOfficialCatalogWithParsed(rawStr, identityModels, excludedIDs, canRefreshAuthoritative, catalogAccountID, catalogSource)
	} else {
		catalogIncomplete = s.learnAndSeedOfficialCatalogWithParsed(rawStr, identityModels, excludedIDs, canRefreshAuthoritative, catalogAccountID)
	}
	if catalogIncomplete && !relayDisabled {
		if cachedRaw := s.cachedHealthyCatalogRaw(scopedCatalog, catalogSource); cachedRaw != "" {
			log.Printf("[ProxyCatalog] upstream returned incomplete catalog; serving cached healthy catalog to client=%q account=%s",
				clientSource, catalogAccountID)
			rawStr = cachedRaw
			respBody = []byte(cachedRaw)
			respStatus = http.StatusOK
		}
	}
	if !catalogIncomplete && network.UsesGlobalOutboundRoute(catalogAccount) && len(identityModels) > 0 {
		s.emitUpstreamHealthSignal(UpstreamHealthSignal{
			Healthy:     true,
			Kind:        model.UpstreamHealthHealthy,
			Source:      "proxy_catalog",
			GlobalRoute: true,
		})
	}
	officialIDs := s.recordOfficialRuntimeModelIDs(rawStr, cfg)
	if s.configStore != nil {
		if err := s.reconcileCustomRuntimeModelIDs(officialIDs); err != nil {
			log.Printf("[ProxyCatalog] 保存自定义模型运行期槽位失败: %v", err)
		}
		if snapshot := s.configStore.ReadOnlySnapshot(); snapshot != nil {
			cfg = snapshot
		}
	}
	if catalog.ShouldBypassCatalogModification(rawStr, cfg, proxyPort) {
		if !relayDisabled {
			if projected := s.projectCatalogQuotaForRelay(rawStr, cfg); projected != rawStr {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(projected))
				return
			}
		}
		w.WriteHeader(respStatus)
		_, _ = w.Write(respBody)
		return
	}
	if modified, modErr := catalog.BuildModifiedCatalog(rawStr, cfg, proxyPort, officialIDs); modErr == nil && modified != "" {
		if !relayDisabled {
			modified = s.projectCatalogQuotaForRelay(modified, cfg)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(modified))
		return
	}
	w.WriteHeader(respStatus)
	_, _ = w.Write(respBody)
}

func (s *Server) cachedHealthyCatalogRaw(scopedCatalog bool, catalogSource catalog.Source) string {
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil {
		return ""
	}
	if scopedCatalog {
		return strings.TrimSpace(probe.RawBodyForSource(catalogSource))
	}
	return strings.TrimSpace(probe.RawBody())
}

func (s *Server) writeOfficialCatalogFallback(
	w http.ResponseWriter,
	cfg *model.AppConfig,
	proxyPort int,
	rawPath string,
	respStatus int,
	respBody []byte,
	scopedCatalog bool,
	catalogSource catalog.Source,
	catalogAccount *model.AccountInfo,
	resolveClientSource func() string,
) {
	// 降级兜底：当上游非 2xx 时，若存在缓存的官方目录或已配置 BYOK 自定义模型，以 200 返回可用目录
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	cachedRaw := ""
	if probe != nil && (!scopedCatalog || (catalogAccount != nil && catalogSource.AccountID != "" && catalogAccount.ID == catalogSource.AccountID && model.NormalizeOfficialCatalogHostType(resolveClientSource()) == catalogSource.Host)) {
		if scopedCatalog {
			cachedRaw = strings.TrimSpace(probe.RawBodyForSource(catalogSource))
		} else {
			cachedRaw = strings.TrimSpace(probe.RawBody())
		}
	}
	if cachedRaw != "" {
		if modified, modErr := catalog.BuildModifiedCatalog(cachedRaw, cfg, proxyPort, s.officialRuntimeModelIDs()); modErr == nil && modified != "" {
			if cfg != nil && cfg.AccountPoolRelayConfig.Enabled {
				modified = s.projectCatalogQuotaForRelay(modified, cfg)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(modified))
			return
		}
	}
	if catalog.HasCustomModels(cfg) {
		if fallback, fbErr := catalog.BuildFallbackCatalog(cfg, codec.IsCloudCodeEnvelope(rawPath), s.officialRuntimeModelIDs()); fbErr == nil && fallback != "" {
			if network.UsesGlobalOutboundRoute(catalogAccount) {
				s.emitUpstreamHealthSignal(UpstreamHealthSignal{
					Healthy:     false,
					Kind:        model.UpstreamHealthCatalogIncomplete,
					Source:      "proxy_catalog",
					Message:     "官方模型目录不可达，当前仅向宿主下发自定义 BYOK 模型（官方模型缺失）",
					GlobalRoute: true,
				})
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fallback))
			return
		}
	}
	if respStatus > 0 {
		w.WriteHeader(respStatus)
		_, _ = w.Write(respBody)
		return
	}
	http.Error(w, "官方模型目录不可达", http.StatusBadGateway)
}

// ensureSelectedOfficialCatalog 只串行冷启动；已有同源缓存的请求不获取锁、不访问上游。
func (s *Server) ensureSelectedOfficialCatalog(ctx context.Context, probe *catalog.Probe) error {
	source, _ := s.officialCatalogSource()
	if probe.RawBodyForSource(source) != "" {
		return nil
	}
	s.catalogSyncMu.Lock()
	defer s.catalogSyncMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	source, _ = s.officialCatalogSource()
	if probe.RawBodyForSource(source) != "" {
		return nil
	}
	s.mu.RLock()
	syncCatalog := s.syncOfficialCatalog
	s.mu.RUnlock()
	if syncCatalog == nil {
		return fmt.Errorf("官方目录同步未初始化")
	}
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil && !snap.AccountPoolRelayConfig.Enabled {
			return fmt.Errorf("账号调度已关闭，请重试")
		}
	}
	return syncCatalog(ctx)
}

func (s *Server) handleSelectedOfficialCatalog(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil {
		http.Error(w, "官方目录探针未初始化", http.StatusServiceUnavailable)
		return
	}
	if err := s.ensureSelectedOfficialCatalog(r.Context(), probe); err != nil {
		http.Error(w, "同步所选官方目录失败: "+err.Error(), http.StatusBadGateway)
		return
	}
	// 同步期间选择可能改变，只读取同步完成后的当前来源；绝不回退宿主或内部主号。
	source, _ := s.officialCatalogSource()
	var cfg *model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.ReadOnlySnapshot()
	}
	if cfg == nil {
		empty := model.AppConfig{}
		cfg = &empty
	}
	if s.configStore != nil {
		if officialIDs := probe.OfficialRuntimeModelIDs(); hasConflictingCustomRuntimeModelID(cfg, officialIDs) {
			if err := s.reconcileCustomRuntimeModelIDs(officialIDs); err != nil {
				log.Printf("[ProxyCatalog] 保存自定义模型运行期槽位失败: %v", err)
			} else if snapshot := s.configStore.ReadOnlySnapshot(); snapshot != nil {
				cfg = snapshot
			}
		}
	}
	body, err := probe.ModifiedCatalogForSource(source, cfg, s.GetActualPort())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	relayEnabled := true
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			relayEnabled = snap.AccountPoolRelayConfig.Enabled
		}
	}
	if current, _ := s.officialCatalogSource(); current != source || !relayEnabled {
		http.Error(w, "官方目录来源或调度状态已变更，请重试", http.StatusConflict)
		return
	}
	if r.Context().Err() != nil {
		return
	}
	body = s.projectCatalogQuotaForRelay(body, cfg)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func hasConflictingCustomRuntimeModelID(cfg *model.AppConfig, officialIDs map[string]bool) bool {
	if cfg == nil || len(officialIDs) == 0 || len(cfg.ModelRouteVariants) == 0 {
		return false
	}
	for _, variant := range cfg.ModelRouteVariants {
		if variant.Kind == model.ModelVariantTiered || !variant.Enabled {
			continue
		}
		if id := model.NormalizeModelID(variant.RuntimeModelID); id != "" && officialIDs[id] {
			return true
		}
	}
	return false
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// 真实目录拼装：在空本地目录上注入 BYOK 路由变体条目、
	// 角色引用与分层档位引用，并按需覆写子代理模型档位。
	var cfg model.AppConfig
	if s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			cfg = *snap
		}
	}

	build := catalog.BuildLocalCatalogResponse
	if isCLIGeminiGateway(r) {
		build = catalog.BuildCLIGatewayCatalog
	}
	body, err := build(&cfg, s.officialRuntimeModelIDs())
	if err != nil {
		log.Printf("[ProxyServer] 本地模型目录拼装失败: %v", err)
		http.Error(w, "模型目录生成失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	_, _ = w.Write([]byte(body))
}

// findActiveAppAccount 返回 App 侧真实活跃账号（忽略宿主登录态）。
//
// 用于宿主目录控制面的既有转发规则，不用于模型页账号选择。
// 找不到时返回 nil，由调用方自行回落。
func (s *Server) findActiveAppAccount() *model.AccountInfo {
	if s.accountStore == nil {
		return nil
	}
	return snapshotAccount(pool.PreferredActiveAccount(s.accountStore.AccountsSnapshotReadOnly()))
}

// handleOfficialCatalogRequest 处理 fetchAvailableModels 请求：读取请求体后复用统一官方目录透传与注入管线。
func (s *Server) handleOfficialCatalogRequest(w http.ResponseWriter, r *http.Request, cleanPath string) {
	start := time.Now()
	bodyBytes, err := readRequestBody(r)
	if err != nil {
		s.writeRequestBodyReadError(w, r, start, true, err)
		return
	}
	s.handleOfficialCatalog(w, r, bodyBytes, cleanPath)
}

func (s *Server) reportCatalogFetchFailure(catalogAccount *model.AccountInfo, respStatus int, respBody []byte) {
	if !network.UsesGlobalOutboundRoute(catalogAccount) {
		return
	}
	if respStatus == 0 {
		s.emitUpstreamHealthSignal(UpstreamHealthSignal{
			Healthy:     false,
			Kind:        model.UpstreamHealthNetworkUnreachable,
			Source:      "proxy_catalog",
			Message:     "拉取官方模型目录连接失败，请检查代理节点",
			GlobalRoute: true,
		})
		return
	}
	if nodeErr := network.DescribeUpstreamHTTPFailure("fetchAvailableModels", respStatus, string(respBody)); nodeErr != nil {
		if typed, ok := network.AsUpstreamNodeError(nodeErr); ok {
			s.emitUpstreamHealthSignal(UpstreamHealthSignal{
				Healthy:     false,
				Kind:        typed.Kind,
				Source:      "proxy_catalog",
				Message:     typed.Error(),
				GlobalRoute: true,
			})
		}
	}
}

func (s *Server) learnAndSeedOfficialCatalogWithParsed(rawBody string, identityModels []model.OfficialCatalogModel, excludedModelIDs []string, allowOverwrite bool, accountID string, sources ...catalog.Source) bool {
	if strings.TrimSpace(rawBody) == "" {
		return false
	}
	if len(identityModels) > 0 {
		if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
			reg.LearnFromCatalogModels(identityModels)
		}
	}
	s.mu.RLock()
	probe := s.catalogProbe
	onUpdated := s.onOfficialCatalogUpdated
	s.mu.RUnlock()
	if probe == nil {
		return false
	}
	updated := false
	if len(sources) > 0 {
		if !allowOverwrite {
			return false
		}
		changed, err := probe.ApplyRawCatalogForSource(rawBody, excludedModelIDs, sources[0])
		if err == nil {
			updated = changed
		} else if typed, ok := network.AsUpstreamNodeError(err); ok {
			s.emitUpstreamHealthSignal(UpstreamHealthSignal{
				Healthy:       false,
				Kind:          typed.Kind,
				Source:        "proxy_catalog",
				Message:       typed.Error(),
				ExpectedCount: typed.ExpectedCount,
				ObservedCount: typed.ObservedCount,
				GlobalRoute:   true,
			})
			return true
		}
	} else if allowOverwrite {
		if changed, err := probe.ApplyRawCatalogIfChanged(rawBody, excludedModelIDs); err == nil {
			updated = changed
		}
	} else if !probe.HasData() {
		if err := probe.SetRawCatalog(rawBody, excludedModelIDs); err == nil && probe.HasData() {
			updated = true
		}
	}
	if updated && onUpdated != nil {
		onUpdated(rawBody, accountID)
	}
	return false
}
