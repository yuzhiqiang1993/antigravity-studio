package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// extractBearerToken 从 Authorization 头提取 Bearer Token。
func extractBearerToken(authHeader string) string {
	trimmed := strings.TrimSpace(authHeader)
	if strings.HasPrefix(strings.ToLower(trimmed), "bearer ") {
		return strings.TrimSpace(trimmed[7:])
	}
	return ""
}

func extractEmailFromJWT(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return ""
	}
	payloadSegment := parts[1]
	decoded, err := base64.RawURLEncoding.DecodeString(payloadSegment)
	if err != nil {
		decoded, err = base64.URLEncoding.DecodeString(payloadSegment)
		if err != nil {
			return ""
		}
	}
	var payload struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(decoded, &payload); err == nil && payload.Email != "" {
		return strings.TrimSpace(payload.Email)
	}
	return ""
}

// resolveActiveHostIDs 将宿主当前活跃邮箱（IDE 与 App/CLI）解析为账号 ID。
// 用于调度时排除其它客户端正在登录的宿主账号。
func (s *Server) resolveActiveHostIDs() []string {
	s.mu.RLock()
	provider := s.activeHostEmailsProvider
	s.mu.RUnlock()
	if provider == nil || s.accountStore == nil {
		return nil
	}

	emails := provider()
	if len(emails) == 0 {
		return nil
	}

	accounts := s.accountStore.GetAccounts()
	seen := make(map[string]bool, len(emails))
	ids := make([]string, 0, len(emails))
	for _, email := range emails {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}
		for i := range accounts {
			if strings.EqualFold(accounts[i].Profile.Email, email) && !seen[accounts[i].ID] {
				seen[accounts[i].ID] = true
				ids = append(ids, accounts[i].ID)
			}
		}
	}
	return ids
}

// findHostAccount 非空 Token 只精确匹配；仅无 Token 时按来源取真实宿主，不猜测凭据身份。
func (s *Server) findHostAccount(incomingToken string, clientSourceOpt ...string) *model.AccountInfo {
	if s.accountStore == nil {
		return nil
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return nil
	}
	if incomingToken != "" {
		// 1. 匹配 AccessToken
		for i := range accounts {
			if strings.TrimSpace(accounts[i].Tokens.AccessToken) == incomingToken {
				cp := accounts[i]
				return &cp
			}
		}
		// 2. 匹配 IDToken
		for i := range accounts {
			if accounts[i].Tokens.IDToken != nil && strings.TrimSpace(*accounts[i].Tokens.IDToken) == incomingToken {
				cp := accounts[i]
				return &cp
			}
		}
		return nil
	}

	// 按客户端来源使用宿主真实活跃账号（IDE 与 App/CLI 账号可能不同）。
	s.mu.RLock()
	provider := s.hostActiveEmailProvider
	s.mu.RUnlock()
	if provider != nil && len(clientSourceOpt) > 0 {
		if email := strings.TrimSpace(provider(clientSourceOpt[0])); email != "" {
			for i := range accounts {
				if strings.EqualFold(accounts[i].Profile.Email, email) {
					cp := accounts[i]
					return &cp
				}
			}
		}
	}

	return nil
}

// resolveDisplayHostEmail 仅用于中枢/日志观测展示：当关闭调度且请求携带宿主自行刷新的未知 Token 时，
// 优先从 JWT 或宿主活跃邮箱探测当前正在使用的账号邮箱；绝不用于替换透传 Bearer Token 或绑定凭据账户。
func (s *Server) resolveDisplayHostEmail(incomingToken string, clientSource string) string {
	if jwtEmail := extractEmailFromJWT(incomingToken); jwtEmail != "" {
		return jwtEmail
	}
	s.mu.RLock()
	provider := s.hostActiveEmailProvider
	s.mu.RUnlock()
	if provider != nil && strings.TrimSpace(clientSource) != "" {
		if email := strings.TrimSpace(provider(clientSource)); email != "" {
			return email
		}
	}
	return ""
}

// findHostOrActiveAccount 保留启用调度时的历史推断与默认主号回退。
func (s *Server) findHostOrActiveAccount(incomingToken string, clientSourceOpt ...string) *model.AccountInfo {
	if host := s.findHostAccount(incomingToken); host != nil {
		return host
	}
	if s.accountStore == nil {
		return nil
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return nil
	}
	if jwtEmail := extractEmailFromJWT(incomingToken); jwtEmail != "" {
		for i := range accounts {
			if strings.EqualFold(accounts[i].Profile.Email, jwtEmail) {
				cp := accounts[i]
				return &cp
			}
		}
	}
	if host := s.findHostAccount("", clientSourceOpt...); host != nil {
		return host
	}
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
	cp := accounts[0]
	return &cp
}

// ensureAccountAccessToken 确保账号持有未过期的有效 AccessToken；过期或为空时用 RefreshToken 自动续期。
func (s *Server) ensureAccountAccessToken(ctx context.Context, acc *model.AccountInfo, forceRefresh bool) string {
	if ctx.Err() != nil || acc == nil {
		return ""
	}
	access := strings.TrimSpace(acc.Tokens.AccessToken)
	isPlaceholder := strings.HasPrefix(access, "host:")
	if !forceRefresh && access != "" && !isPlaceholder && !store.IsOAuthTokenExpired(acc.Tokens) {
		return access
	}
	refresh := strings.TrimSpace(acc.Tokens.RefreshToken)
	if refresh == "" {
		if !isPlaceholder {
			return access
		}
		return ""
	}
	accountID := acc.ID
	expected := acc.Tokens
	if expected.IDToken != nil {
		idToken := *expected.IDToken
		expected.IDToken = &idToken
	}
	var newToken string
	var expiresAt int64
	var err error
	cr := s.getClientRegistry()
	if s.refreshAccessToken != nil {
		newToken, expiresAt, err = s.refreshAccessToken(ctx, refresh, acc, cr)
	} else {
		newToken, expiresAt, err = auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, refresh, acc, cr)
	}
	if ctx.Err() != nil {
		return ""
	}
	if err != nil || strings.TrimSpace(newToken) == "" {
		if !forceRefresh && !isPlaceholder && access != "" {
			return access
		}
		return ""
	}
	if s.accountStore != nil {
		updated := expected
		updated.AccessToken = newToken
		updated.ExpiryTimestamp = expiresAt
		committed, err := s.accountStore.UpdateTokensIfUnchanged(accountID, expected, updated)
		if err != nil {
			log.Printf("[ProxyServer] 账号 %s 的续签凭据保存失败: %v", accountID, err)
			return ""
		}
		if !committed {
			// 并发请求或后台轮询以相同授权抢先提交续签时，回读并复用最新有效令牌；若已重新授权或删号则返回空以拒绝旧凭据。
			if latest, getErr := s.accountStore.GetAccount(ctx, accountID); getErr == nil && latest != nil &&
				strings.TrimSpace(latest.Tokens.RefreshToken) == refresh &&
				equalOptionalString(latest.Tokens.IDToken, expected.IDToken) {
				latestAccess := strings.TrimSpace(latest.Tokens.AccessToken)
				if latestAccess != "" && !strings.HasPrefix(latestAccess, "host:") && !store.IsOAuthTokenExpired(latest.Tokens) {
					acc.Tokens = latest.Tokens
					return latestAccess
				}
			}
			return ""
		}
	}
	acc.Tokens.AccessToken = newToken
	acc.Tokens.ExpiryTimestamp = expiresAt
	return newToken
}

// resolveUpstreamBearerToken 解析发往官方上游的最终 Bearer Token。
// 控制面请求（如 loadCodeAssist）在未强制刷新时优先保留宿主自带的合法 Token，防止被池内过期账号覆盖。
func (s *Server) resolveUpstreamBearerToken(
	ctx context.Context,
	finalAccount *model.AccountInfo,
	hostAccount *model.AccountInfo,
	incomingToken string,
	isAiChat bool,
	isRelayed bool,
	tokenRefreshed bool,
) string {
	if ctx.Err() != nil {
		return ""
	}
	// 生成请求必须使用选号账号的凭据；取不到时由调用方失败关闭，不能借用宿主 Token。
	if isAiChat && finalAccount != nil {
		return s.ensureAccountAccessToken(ctx, finalAccount, false)
	}
	if !isAiChat && !tokenRefreshed && incomingToken != "" {
		// 控制面请求：宿主自带的 Token 若确属本地已知账号且已过期，先原地刷新；否则原样放行。
		// （宿主 Token 未知时的兜底由 controlPlaneAuthTokens 的候选重试承担）
		if hostAccount != nil && strings.TrimSpace(hostAccount.Tokens.AccessToken) == incomingToken &&
			store.IsOAuthTokenExpired(hostAccount.Tokens) {
			if refreshed := s.ensureAccountAccessToken(ctx, hostAccount, true); refreshed != "" {
				return refreshed
			}
		}
		return incomingToken
	}
	if finalAccount == nil {
		return incomingToken
	}
	if tokenRefreshed || isRelayed || incomingToken == "" {
		if tok := s.ensureAccountAccessToken(ctx, finalAccount, false); tok != "" {
			return tok
		}
	}
	return incomingToken
}

// controlPlaneAuthTokens 返回控制面请求的鉴权候选（宿主 Token 优先，账号 Token 兜底）。
func (s *Server) controlPlaneAuthTokens(ctx context.Context, incomingToken string, account *model.AccountInfo) []string {
	tokens := make([]string, 0, 2)
	if t := strings.TrimSpace(incomingToken); t != "" {
		tokens = append(tokens, t)
	}
	if account != nil {
		if t := s.ensureAccountAccessToken(ctx, account, false); t != "" && !slices.Contains(tokens, t) {
			tokens = append(tokens, t)
		}
	}
	return tokens
}

func equalOptionalString(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// recoverFromUnauthorized 刷新 401 凭据；allowAlternate=false 时绝不遍历其它账号。
// AI 池请求和单号直通由调用方分别执行选择器准入或保持同号。
func (s *Server) recoverFromUnauthorized(ctx context.Context, current *model.AccountInfo, allowAlternate ...bool) (*model.AccountInfo, bool) {
	if current != nil && strings.TrimSpace(current.Tokens.RefreshToken) != "" {
		cp := *current
		if tok := s.ensureAccountAccessToken(ctx, &cp, true); tok != "" {
			return &cp, true
		}
	}
	if ctx.Err() != nil || (len(allowAlternate) > 0 && !allowAlternate[0]) || s.accountStore == nil {
		return nil, false
	}
	for _, acc := range s.accountStore.GetAccounts() {
		if current != nil && acc.ID == current.ID {
			continue
		}
		if acc.Status == model.AccountStatusError || strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
			continue
		}
		cp := acc
		if tok := s.ensureAccountAccessToken(ctx, &cp, true); tok != "" {
			return &cp, true
		}
	}
	return nil, false
}

// ResolveQuotaBadgeText 对外暴露账号模型组实时配额余量徽章查询，供宿主 HUD 只读展示。
func (s *Server) ResolveQuotaBadgeText(accountID, accountEmail, modelID string) string {
	if s == nil {
		return ""
	}
	return s.resolveQuotaBadgeText(accountID, accountEmail, modelID)
}

// resolveQuotaBadgeText 从账号配额快照中提取目标模型（含 Argon 独立/共享池）的剩余百分比徽章。
// 支持 accountID 与 accountEmail 双向查找，确保账号标识不完整时仍能命中配额。
func (s *Server) resolveQuotaBadgeText(accountID, accountEmail, modelID string) string {
	if s.accountStore == nil {
		return ""
	}
	accID := accountID
	if accID == "" && accountEmail != "" {
		for _, acc := range s.accountStore.GetAccounts() {
			if strings.EqualFold(acc.Profile.Email, accountEmail) {
				accID = acc.ID
				break
			}
		}
	}
	if accID == "" {
		return ""
	}
	snap, ok := s.accountStore.GetQuotaSnapshot(accID)
	if !ok {
		return ""
	}
	family := pool.ResolveQuotaFamily(modelID)
	weekly, fiveHour := pool.ExtractFamilyQuotaInfo(&snap, family)
	if pctText, ok := formatQuotaBadgePercent(fiveHour); ok {
		return "5h " + pctText
	}
	if pctText, ok := formatQuotaBadgePercent(weekly); ok {
		return "周 " + pctText
	}
	return ""
}

func formatQuotaBadgePercent(q *model.ModelQuotaInfo) (string, bool) {
	if q == nil || q.Disabled {
		return "", false
	}
	if q.IsExhausted {
		return "0%", true
	}
	frac := q.RemainingFraction
	if math.IsNaN(frac) || math.IsInf(frac, 0) || frac < 0 || frac > 1 {
		return "", false
	}
	if frac <= 0 {
		return "0%", true
	}
	if frac >= 1 {
		return "100%", true
	}
	pct := min(max(math.Round(frac*10000)/100, 0.01), 99.99)
	return fmt.Sprintf("%.2f%%", pct), true
}

func officialUpstreamBaseURL() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")), "/")
	if base == "" {
		return "https://daily-cloudcode-pa.googleapis.com"
	}
	return base
}

func officialUpstreamURL(r *http.Request, cleanPath string) string {
	fullURL := officialUpstreamBaseURL() + cleanPath
	if r.URL.RawQuery != "" {
		fullURL += "?" + r.URL.RawQuery
	}
	return fullURL
}

func newOfficialUpstreamRequest(r *http.Request, fullURL string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(r.Context(), r.Method, fullURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, values := range r.Header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	req.Host = upstreamHostOf(fullURL)
	req.Header.Del("Content-Length")
	stripInternalRequestHeaders(req.Header)
	return req, nil
}

// stripInternalRequestHeaders 保留网关内的日志归属，禁止将内部用途及会话头发送给上游。
func stripInternalRequestHeaders(header http.Header) {
	for key := range header {
		switch strings.ToLower(key) {
		case "x-session-id", "x-client-source", "x-studio-request-purpose", "x-studio-operation-id":
			delete(header, key)
		}
	}
}

func upstreamHostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return "daily-cloudcode-pa.googleapis.com"
	}
	return parsed.Host
}

func (s *Server) handleFallback(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		s.handleHealth(w, r)
		return
	}
	cleanPath := NormalizeProxyPath(r.URL.Path)
	if IsOfficialCatalogFetchPath(r.URL.Path) || IsOfficialCatalogFetchPath(cleanPath) {
		s.handleOfficialCatalogRequest(w, r, cleanPath)
		return
	}
	if IsOfficialPassthroughPath(r.URL.Path) || IsOfficialPassthroughPath(cleanPath) {
		s.handleOfficialRequest(w, r)
		return
	}

	targetURL, err := url.Parse(officialUpstreamBaseURL())
	if err != nil || targetURL.Host == "" {
		targetURL, _ = url.Parse("https://daily-cloudcode-pa.googleapis.com")
	}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	if client := s.apiHTTPClient(nil); client != nil && client.Transport != nil {
		proxy.Transport = client.Transport
	}
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Path = cleanPath
		req.Host = targetURL.Host
		req.Header.Set("Host", targetURL.Host)
	}
	proxy.ServeHTTP(w, r)
}

type modelSelectorFields struct {
	Model               string `json:"model"`
	ModelID             string `json:"model_id"`
	RequestedModel      string `json:"requestedModel"`
	RequestedModelUnder string `json:"requested_model"`
	PlanModel           string `json:"planModel"`
	PlanModelUnder      string `json:"plan_model"`
}

func (f *modelSelectorFields) candidates() []string {
	if f == nil {
		return nil
	}
	return []string{
		f.Model,
		f.RequestedModel,
		f.RequestedModelUnder,
		f.PlanModel,
		f.PlanModelUnder,
		f.ModelID,
	}
}

type modelSelectorEnvelope struct {
	modelSelectorFields
	Request *modelSelectorFields `json:"request"`
}

// outgoingModelID 检查真正发出的请求，不将默认模型或配置别名当作 wire selector。
// 多个已知 selector 不一致时保留未知，避免在 URL 与 body 之间擅自选择。
// 使用轻量结构体解析顶层与 request 标量字段，避免将几十 MB 的 contents 反序列化为 map[string]any。
func outgoingModelID(body []byte, path string) string {
	selected := ""
	conflict := false
	add := func(value string) {
		value = strings.TrimPrefix(strings.TrimSpace(value), "models/")
		if value == "" {
			return
		}
		if selected != "" && selected != value {
			conflict = true
		}
		selected = value
	}
	if len(body) > 0 {
		var env modelSelectorEnvelope
		if json.Unmarshal(body, &env) == nil {
			for _, candidate := range env.candidates() {
				add(candidate)
			}
			for _, candidate := range env.Request.candidates() {
				add(candidate)
			}
		}
	}
	if seg := extractPathModelSegment(path); seg != "" && !strings.Contains(seg, "/") {
		add(seg)
	}
	if conflict {
		return ""
	}
	return selected
}

func extractPathModelSegment(path string) string {
	index := strings.Index(path, "/models/")
	if index < 0 {
		return ""
	}
	value := path[index+len("/models/"):]
	if colon := strings.IndexByte(value, ':'); colon >= 0 {
		value = value[:colon]
	}
	return value
}

func sniffModelFromHeaders(header http.Header) string {
	candidates := []string{
		"x-goog-model",
		"x-goog-model-id",
		"openai-model",
		"x-model-id",
		"anthropic-model",
		"model",
	}
	for _, key := range candidates {
		if val := strings.TrimSpace(header.Get(key)); val != "" {
			return strings.TrimPrefix(val, "models/")
		}
	}
	return ""
}

func extractExplicitModelID(bodyBytes []byte, path string) string {
	var m modelSelectorEnvelope
	if len(bodyBytes) > 0 {
		_ = json.Unmarshal(bodyBytes, &m)
	}
	for _, candidate := range m.candidates() {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
			return trimmed
		}
	}
	for _, candidate := range m.Request.candidates() {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(candidate), "models/"); trimmed != "" {
			return trimmed
		}
	}
	if seg := extractPathModelSegment(path); seg != "" {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(seg), "models/"); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// classifyRelayCategory 判定本次切号的原因类别。
//
// 优先看宿主主号当前状态：处于 RATE_LIMITED 视为 429 限流冷却，否则归为额度告急。
// 仅用于展示文案，不参与调度决策。
func (s *Server) classifyRelayCategory(hostEmail string) string {
	if s.accountStore == nil || strings.TrimSpace(hostEmail) == "" {
		return ""
	}
	for _, acc := range s.accountStore.GetAccounts() {
		if !strings.EqualFold(acc.Profile.Email, hostEmail) {
			continue
		}
		if acc.GeminiStatus == model.ProviderStatusRateLimited || acc.ClaudeStatus == model.ProviderStatusRateLimited {
			return "rate_limit"
		}
		return "exhausted"
	}
	return ""
}
