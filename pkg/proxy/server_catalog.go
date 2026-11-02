package proxy

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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

	upstreamBase := os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")
	if upstreamBase == "" {
		upstreamBase = "https://daily-cloudcode-pa.googleapis.com"
	}
	fullURL := strings.TrimRight(upstreamBase, "/") + cleanPath
	if r.URL.RawQuery != "" {
		fullURL += "?" + r.URL.RawQuery
	}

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
		req, err := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(bodyBytes))
		if err != nil {
			fallback("构造上游请求失败: " + err.Error())
			return
		}
		for k, vv := range r.Header {
			for _, v := range vv {
				req.Header.Add(k, v)
			}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Del("Content-Length")
		req.Host = upstreamHostOf(fullURL)

		client := s.httpClient
		if s.clientRegistry != nil && account != nil {
			client = s.clientRegistry.GetGatewayClient(account)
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
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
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
	bodyBytes, err := readRequestBody(r)
	if err != nil {
		http.Error(w, "无法读取请求体: "+err.Error(), http.StatusRequestEntityTooLarge)
		return
	}

	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}

	upstreamBase := os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")
	if upstreamBase == "" {
		upstreamBase = "https://daily-cloudcode-pa.googleapis.com"
	}
	fullURL := strings.TrimRight(upstreamBase, "/") + cleanPath
	if r.URL.RawQuery != "" {
		fullURL += "?" + r.URL.RawQuery
	}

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
		upstreamReq, buildErr := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(bodyBytes))
		if buildErr != nil {
			break
		}
		for k, vv := range r.Header {
			for _, v := range vv {
				upstreamReq.Header.Add(k, v)
			}
		}
		upstreamReq.Host = upstreamHostOf(fullURL)
		upstreamReq.Header.Set("Host", upstreamReq.Host)
		upstreamReq.Header.Set("Accept-Encoding", "identity")
		upstreamReq.Header.Del("Content-Length")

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
		if s.clientRegistry != nil && catalogAccount != nil {
			client = s.clientRegistry.GetGatewayClient(catalogAccount)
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
		data, readErr := io.ReadAll(resp.Body)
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
		s.mu.RLock()
		probe := s.catalogProbe
		s.mu.RUnlock()
		if probe != nil {
			// 1:1 对齐 CMP `OfficialPassthroughCatalogHandler`：代理只负责对下游客户端的目录过滤与
			// 自定义模型注入，不用禁用名单冲刷 Studio 业务层探针缓存，避免已禁用模型从模型管理页消失。
			// 仅在探针尚无数据时播种（冷启动）；已有数据时不覆盖——宿主（IDE）登录账号与 App 活跃账号的
			// 权限视角可能不同（如 Argon 仅部分账号可见），模型管理页目录一律以 App 账号的
			// syncOfficialModels 同步结果为准，避免被宿主账号的拉取结果冲掉。
			if !probe.HasData() {
				_ = probe.SetRawCatalog(rawStr, nil)
			}
		}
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
