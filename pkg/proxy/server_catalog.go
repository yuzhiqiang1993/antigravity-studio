package proxy

import (
	"log"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// IsOfficialCatalogPath 判定是否为宿主拉取模型目录的请求。
//
// 1:1 对齐 CMP `ProxyRouteRegistry.isOfficialCatalogFetchPath`。
func IsOfficialCatalogPath(path string) bool {
	lower := strings.ToLower(path)
	return strings.Contains(lower, "fetchavailablemodels") ||
		strings.Contains(lower, "getavailablemodels") ||
		strings.Contains(lower, "listavailablemodels")
}

// handleOfficialCatalog 转发宿主目录请求并注入本地自定义模型与压缩策略。
//
// 对齐 CMP `OfficialPassthroughCatalogHandler`：
//   - 上游 2xx：剔除禁用模型 → 应用压缩策略 → 注入 BYOK 变体 → 重写官方地址为本地代理；
//   - 上游异常：若存在缓存官方目录或自定义模型则返回可用目录（200），否则透传上游错误。
func (s *Server) handleOfficialCatalog(w http.ResponseWriter, r *http.Request, bodyBytes []byte, cleanPath string) {
	s.observeIncomingCloudCodeUserAgent(r)
	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}
	proxyPort := s.GetActualPort()
	fullURL := officialUpstreamURL(r, cleanPath)

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	relayDisabled := s.configStore != nil && !cfg.AccountPoolRelayConfig.Enabled
	var hostAccount *model.AccountInfo
	if relayDisabled {
		hostAccount = s.findHostAccount(incomingToken, DetectClientSource(r))
	} else {
		hostAccount = s.findHostOrActiveAccount(incomingToken, DetectClientSource(r))
	}
	tokenRefreshed := false

	// 目录拉取以 App 活跃账号为准：IDE 与 App 同时登录时，双方账号权限视角可能不同
	// （如 Argon 仅部分账号可见），目录内容必须与 App「模型管理」页的 syncOfficialModels 口径一致。
	// 找不到 App 活跃账号时才回落宿主匹配账号。
	catalogAccount := hostAccount
	catalogIncomingToken := incomingToken
	var activeAppAccount *model.AccountInfo
	if !relayDisabled {
		catalogIncomingToken = ""
		if active := s.findActiveAppAccount(); active != nil {
			activeAppAccount = active
			catalogAccount = active
		}
	}

	var respBody []byte
	var respStatus int
	for attempt := 0; attempt < 2; attempt++ {
		upstreamReq, buildErr := newOfficialUpstreamRequest(r, fullURL, bodyBytes)
		if buildErr != nil {
			break
		}
		upstreamReq.Header.Set("Host", upstreamReq.Host)
		upstreamReq.Header.Set("Accept-Encoding", "identity")

		token := s.resolveUpstreamBearerToken(r.Context(), catalogAccount, catalogAccount, catalogIncomingToken, false, false, tokenRefreshed)
		if token == "" && incomingToken != "" {
			token = incomingToken
		}
		if relayDisabled && token == "" {
			http.Error(w, "宿主未提供可用凭据", http.StatusBadGateway)
			return
		}
		if token != "" {
			upstreamReq.Header.Set("Authorization", "Bearer "+token)
			if relayDisabled && token != incomingToken {
				tokenRefreshed = true
			}
		}

		client := s.apiHTTPClient(catalogAccount)
		resp, doErr := client.Do(upstreamReq)
		if doErr != nil {
			if relayDisabled && attempt == 0 && r.Context().Err() == nil {
				continue
			}
			break
		}
		data, readErr := readLimitedBody(resp.Body, maxOfficialCatalogBytes)
		_ = resp.Body.Close()
		if readErr != nil {
			http.Error(w, "读取上游模型目录失败: "+readErr.Error(), http.StatusBadGateway)
			return
		}
		respStatus = resp.StatusCode
		respBody = data

		if respStatus == http.StatusUnauthorized && attempt == 0 {
			if refreshedAcc, ok := s.recoverFromUnauthorized(r.Context(), catalogAccount, !relayDisabled); ok {
				catalogAccount = refreshedAcc
				tokenRefreshed = true
				continue
			}
		}
		if respStatus == http.StatusForbidden && attempt == 0 && !relayDisabled {
			if (hostAccount != nil && (catalogAccount == nil || hostAccount.ID != catalogAccount.ID)) || (incomingToken != "" && token != incomingToken) {
				catalogAccount = hostAccount
				catalogIncomingToken = incomingToken
				continue
			}
		}
		if relayDisabled && attempt == 0 && r.Context().Err() == nil && ShouldRetryUpstream(respStatus) {
			continue
		}
		break
	}

	w.Header().Set("Content-Type", "application/json")
	if respStatus >= 200 && respStatus < 300 && len(respBody) > 0 {
		rawStr := string(respBody)
		clientSource := DetectClientSource(r)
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
		log.Printf("[ProxyCatalog] path=%s client=%q allowOverwrite=%t ua=%q respModels=%d account=%s",
			cleanPath, clientSource, canRefreshAuthoritative, r.UserAgent(),
			len(catalog.ParseCatalogIdentityModels(rawStr)), catalogAccountID)
		s.learnAndSeedOfficialCatalog(rawStr, catalog.ExcludedCustomModelIDs(&cfg), canRefreshAuthoritative, catalogAccountID)
		officialIDs := s.recordOfficialRuntimeModelIDs(rawStr, &cfg)
		if modified, modErr := catalog.BuildModifiedCatalog(rawStr, &cfg, proxyPort, officialIDs); modErr == nil && modified != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(modified))
			return
		}
		w.WriteHeader(respStatus)
		_, _ = w.Write(respBody)
		return
	}

	if relayDisabled && respStatus > 0 {
		w.WriteHeader(respStatus)
		_, _ = w.Write(respBody)
		return
	}

	// 降级兜底：当上游非 2xx 时，若存在缓存的官方目录或已配置 BYOK 自定义模型，以 200 返回可用目录（1:1 对齐 CMP respondCatalogFallback）
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	cachedRaw := ""
	if probe != nil {
		cachedRaw = strings.TrimSpace(probe.RawBody())
	}
	if cachedRaw != "" {
		if modified, modErr := catalog.BuildModifiedCatalog(cachedRaw, &cfg, proxyPort, s.officialRuntimeModelIDs()); modErr == nil && modified != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(modified))
			return
		}
	}
	if catalog.HasCustomModels(&cfg) {
		if fallback, fbErr := catalog.BuildFallbackCatalog(&cfg, IsCloudCodeEnvelope(cleanPath)); fbErr == nil && fallback != "" {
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

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// 真实目录拼装：在空本地目录上注入 BYOK 路由变体条目、
	// 角色引用与分层档位引用，并按需覆写子代理模型档位。
	// 1:1 对齐 Kotlin `ProxyRouteRegistry.respondModelCatalog` ->
	// `CatalogInjector.injectCustomModels(localCatalog, config, includeTiered = false)`。
	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}

	body, err := catalog.BuildLocalCatalogResponse(&cfg)
	if err != nil {
		log.Printf("[ProxyServer] 本地模型目录拼装失败: %v", err)
		http.Error(w, "模型目录生成失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	_, _ = w.Write([]byte(body))
}

// findActiveAppAccount 返回 App 侧真实活跃账号（忽略宿主登录态）。
//
// 用于官方目录拉取等「以 App 账号数据为准」的控制面请求：
// IDE 与 App 同时登录时双方账号权限视角可能不同，目录内容须与 App 的
// syncOfficialModels 口径一致。找不到时返回 nil，由调用方自行回落。
func (s *Server) findActiveAppAccount() *model.AccountInfo {
	if s.accountStore == nil {
		return nil
	}
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].IsActive && accounts[i].Status != model.AccountStatusError {
			cp := accounts[i]
			return &cp
		}
	}
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive || accounts[i].Status == "" {
			cp := accounts[i]
			return &cp
		}
	}
	return nil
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

var (
	officialDefaultVersionRegex     = regexp.MustCompile(`(\d+)(?:\.(\d+))?`)
	officialDefaultPlaceholderRegex = regexp.MustCompile(`(?i)\bm\d+\b`)
)

// learnAndSeedOfficialCatalog 从上游 2xx 官方目录响应学习完整身份映射（含内部占位符）；
// 当 probe 未初始化时播种，当 allowOverwrite=true（池开启且活跃 App 主号响应）且目录内容发生变化时权威刷新并触发回调。
func (s *Server) learnAndSeedOfficialCatalog(rawBody string, excludedModelIDs []string, allowOverwrite bool, accountID string) {
	if strings.TrimSpace(rawBody) == "" {
		return
	}
	if identityModels := catalog.ParseCatalogIdentityModels(rawBody); len(identityModels) > 0 {
		if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
			reg.LearnFromCatalogModels(identityModels)
		}
	}
	s.mu.RLock()
	probe := s.catalogProbe
	onUpdated := s.onOfficialCatalogUpdated
	s.mu.RUnlock()
	if probe == nil {
		return
	}
	updated := false
	if allowOverwrite {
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
}

// resolveOfficialDefaultModelID 按动态优先级解析缺失 model 时的官方默认模型：
// DefaultAgentModelID -> TierGroups 首可用文本模型 -> 最高分非内部文本模型。
func (s *Server) resolveOfficialDefaultModelID(cfg *model.AppConfig) string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	probe := s.catalogProbe
	s.mu.RUnlock()
	if probe == nil || !probe.HasData() {
		return ""
	}

	disabled := make(map[string]struct{})
	if cfg != nil {
		for _, id := range cfg.DisabledOfficialCatalogModelIDs {
			if norm := strings.ToLower(model.NormalizeModelID(id)); norm != "" {
				disabled[norm] = struct{}{}
			}
		}
	}

	snapshot := probe.Snapshot()
	candidates := make(map[string]model.OfficialCatalogModel, len(snapshot.Models))
	ordered := make([]model.OfficialCatalogModel, 0, len(snapshot.Models))
	for _, m := range snapshot.Models {
		norm := strings.ToLower(model.NormalizeModelID(m.CatalogModelID))
		if norm == "" || m.IsDeprecated || !isEligibleOfficialDefaultModel(m) {
			continue
		}
		if _, skip := disabled[norm]; skip {
			continue
		}
		candidates[norm] = m
		ordered = append(ordered, m)
	}
	if len(ordered) == 0 {
		return ""
	}

	if def := strings.ToLower(model.NormalizeModelID(snapshot.DefaultAgentModelID)); def != "" {
		if m, ok := candidates[def]; ok {
			return m.CatalogModelID
		}
	}

	if len(snapshot.TierGroups) > 0 {
		groupKeys := make([]string, 0, len(snapshot.TierGroups))
		for k := range snapshot.TierGroups {
			groupKeys = append(groupKeys, k)
		}
		slices.Sort(groupKeys)
		for _, groupKey := range groupKeys {
			for _, id := range snapshot.TierGroups[groupKey] {
				if m, ok := candidates[strings.ToLower(model.NormalizeModelID(id))]; ok {
					return m.CatalogModelID
				}
			}
		}
	}

	best := ordered[0]
	bestScore := scoreOfficialDefaultModel(best)
	for _, candidate := range ordered[1:] {
		if score := scoreOfficialDefaultModel(candidate); score > bestScore {
			best = candidate
			bestScore = score
		}
	}
	return best.CatalogModelID
}

func isEligibleOfficialDefaultModel(m model.OfficialCatalogModel) bool {
	if m.RawExtra != nil {
		if disabled, ok := m.RawExtra["disabled"].(bool); ok && disabled {
			return false
		}
		if internal, ok := m.RawExtra["isInternal"].(bool); ok && internal {
			return false
		}
		if internalSnake, ok := m.RawExtra["is_internal"].(bool); ok && internalSnake {
			return false
		}
	}
	norm := strings.ToLower(model.NormalizeModelID(m.CatalogModelID))
	if norm == "" ||
		strings.HasPrefix(norm, "tab_") ||
		strings.HasPrefix(norm, "chat_") ||
		strings.HasPrefix(norm, "internal_") ||
		isOfficialImageModelID(norm) ||
		strings.Contains(norm, "tts") ||
		strings.Contains(norm, "whisper") ||
		strings.Contains(norm, "embedding") {
		return false
	}
	if len(m.Roles) > 0 && !slices.Contains(m.Roles, "agent") {
		hasChatCapableRole := false
		for _, role := range m.Roles {
			switch strings.ToLower(strings.TrimSpace(role)) {
			case "command", "chat", "completion":
				hasChatCapableRole = true
			}
		}
		if !hasChatCapableRole {
			return false
		}
	}
	return true
}

func scoreOfficialDefaultModel(m model.OfficialCatalogModel) int {
	score := 0
	if m.IsRecommended {
		score += 10_000
	}
	if slices.Contains(m.Roles, "agent") {
		score += 5_000
	}
	source := m.CanonicalModelID
	if strings.TrimSpace(source) == "" {
		source = m.CatalogModelID
	}
	cleaned := officialDefaultPlaceholderRegex.ReplaceAllString(strings.ToLower(source), " ")
	for _, match := range officialDefaultVersionRegex.FindAllStringSubmatch(cleaned, -1) {
		if len(match[1]) >= 8 {
			continue
		}
		major, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		minor := 0
		if match[2] != "" && len(match[2]) < 8 {
			if v, err := strconv.Atoi(match[2]); err == nil {
				minor = v
			}
		}
		if verScore := major*100 + minor*10; verScore > 0 {
			score += verScore
			break
		}
	}
	return score
}
