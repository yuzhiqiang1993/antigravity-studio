package proxy

import (
	"fmt"
	"io"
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

// handleOfficialCatalog 转发宿主目录请求并注入本地自定义模型。
//
// 对齐 CMP `OfficialPassthroughCatalogHandler`：
//   - 上游 2xx：剔除禁用模型 → 应用压缩策略 → 注入 BYOK 变体 → 重写官方地址为本地代理；
//   - 上游异常：若存在自定义模型则返回本地兜底目录（200），否则透传上游错误。
func (s *Server) handleOfficialCatalog(w http.ResponseWriter, r *http.Request, bodyBytes []byte, cleanPath string) {
	cfg := model.AppConfig{}
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}
	proxyPort := 0
	if s.actualPort != 0 {
		proxyPort = s.actualPort
	}

	writeCatalog := func(payload string, status int) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, payload)
	}

	fallback := func(reason string) {
		log.Printf("[ProxyServer] 官方目录降级 path=%s: %s", cleanPath, reason)
		if !catalog.HasCustomModels(&cfg) {
			http.Error(w, reason, http.StatusBadGateway)
			return
		}
		payload, err := catalog.BuildFallbackCatalog(&cfg, IsCloudCodeEnvelope(cleanPath))
		if err != nil {
			http.Error(w, "本地目录拼装失败: "+err.Error(), http.StatusBadGateway)
			return
		}
		writeCatalog(payload, http.StatusOK)
	}

	fullURL := officialUpstreamURL(r, cleanPath)

	incomingToken := extractBearerToken(r.Header.Get("Authorization"))
	relayDisabled := s.configStore != nil && !cfg.AccountPoolRelayConfig.Enabled
	var account *model.AccountInfo
	var tokens []string
	if relayDisabled {
		account = s.findHostAccount(incomingToken, DetectClientSource(r))
		if token := s.resolveUpstreamBearerToken(r.Context(), account, account, incomingToken, false, false, false); token != "" {
			tokens = append(tokens, token)
		}
	} else {
		account = s.findHostOrActiveAccount(incomingToken, DetectClientSource(r))
		tokens = s.controlPlaneAuthTokens(r.Context(), incomingToken, account)
	}
	if len(tokens) == 0 {
		if relayDisabled {
			http.Error(w, "宿主未提供可用凭据", http.StatusBadGateway)
		} else {
			fallback("宿主未提供可用凭据")
		}
		return
	}

	var lastStatus int
	var lastBody []byte
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		req, err := newOfficialUpstreamRequest(r, fullURL, bodyBytes)
		if err != nil {
			fallback("构造上游请求失败: " + err.Error())
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)

		client := s.httpClient
		if s.clientRegistry != nil {
			client = s.clientRegistry.GetAPIClient(account)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastStatus = 0
			lastBody = []byte(err.Error())
			if relayDisabled && index == 0 && r.Context().Err() == nil {
				tokens = append(tokens, token)
			}
			continue
		}
		body, readErr := readLimitedBody(resp.Body, maxOfficialCatalogBytes)
		_ = resp.Body.Close()
		if readErr != nil {
			http.Error(w, "读取上游模型目录失败: "+readErr.Error(), http.StatusBadGateway)
			return
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastStatus = resp.StatusCode
			lastBody = body
			if relayDisabled && resp.StatusCode == http.StatusUnauthorized && index == 0 {
				if refreshed, ok := s.recoverFromUnauthorized(r.Context(), account, false); ok {
					account = refreshed
					tokens = append(tokens, refreshed.Tokens.AccessToken)
					continue
				}
			}
			if relayDisabled && index == 0 && r.Context().Err() == nil && ShouldRetryUpstream(resp.StatusCode) {
				tokens = append(tokens, token)
				continue
			}
			// 403 时换下一个候选 Token 再试
			if resp.StatusCode == http.StatusForbidden {
				continue
			}
			break
		}

		rawStr := string(body)
		s.learnAndSeedOfficialCatalog(rawStr)
		officialIDs := s.recordOfficialRuntimeModelIDs(rawStr, &cfg)
		modified, buildErr := catalog.BuildModifiedCatalog(rawStr, &cfg, proxyPort, officialIDs)
		if buildErr != nil {
			fallback("目录注入失败: " + buildErr.Error())
			return
		}
		writeCatalog(modified, http.StatusOK)
		return
	}

	if relayDisabled && lastStatus > 0 {
		writeCatalog(string(lastBody), lastStatus)
		return
	}
	fallback(fmt.Sprintf("上游目录不可用 (HTTP %d): %s", lastStatus, truncateForLog(lastBody, 200)))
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

// handleOfficialCatalogRequest 处理 fetchAvailableModels 请求：透传拉取官方目录并注入 BYOK 自定义模型与压缩策略。
func (s *Server) handleOfficialCatalogRequest(w http.ResponseWriter, r *http.Request, cleanPath string) {
	start := time.Now()
	bodyBytes, err := readRequestBody(r)
	if err != nil {
		s.writeRequestBodyReadError(w, r, start, true, err)
		return
	}

	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}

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
	if !relayDisabled {
		catalogIncomingToken = ""
		if active := s.findActiveAppAccount(); active != nil {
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

		client := s.httpClient
		if s.clientRegistry != nil {
			client = s.clientRegistry.GetAPIClient(catalogAccount)
		}
		if client == nil {
			client = s.buildHttpClient()
		}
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
		if relayDisabled && attempt == 0 && r.Context().Err() == nil && ShouldRetryUpstream(respStatus) {
			continue
		}
		break
	}

	w.Header().Set("Content-Type", "application/json")
	if respStatus >= 200 && respStatus < 300 && len(respBody) > 0 {
		rawStr := string(respBody)
		s.learnAndSeedOfficialCatalog(rawStr)
		officialIDs := s.recordOfficialRuntimeModelIDs(rawStr, &cfg)
		if modified, modErr := catalog.BuildModifiedCatalog(rawStr, &cfg, s.actualPort, officialIDs); modErr == nil && modified != "" {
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
		if modified, modErr := catalog.BuildModifiedCatalog(cachedRaw, &cfg, s.actualPort, s.officialRuntimeModelIDs()); modErr == nil && modified != "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(modified))
			return
		}
	}
	if catalog.HasCustomModels(&cfg) {
		if fallback, fbErr := catalog.BuildFallbackCatalog(&cfg, true); fbErr == nil && fallback != "" {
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

var (
	officialDefaultVersionRegex     = regexp.MustCompile(`(\d+)(?:\.(\d+))?`)
	officialDefaultPlaceholderRegex = regexp.MustCompile(`(?i)\bm\d+\b`)
)

// learnAndSeedOfficialCatalog 从上游 2xx 官方目录响应学习完整身份映射（含内部占位符），
// 并在探针尚未播种时初始化主目录快照，已有数据时保持覆盖保护。
func (s *Server) learnAndSeedOfficialCatalog(rawBody string) {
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
	s.mu.RUnlock()
	if probe != nil && !probe.HasData() {
		_ = probe.SetRawCatalog(rawBody, nil)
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
