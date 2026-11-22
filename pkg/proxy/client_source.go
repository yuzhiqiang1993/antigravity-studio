package proxy

import (
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ClientSourceResolver 抽象宿主侧来源判定能力，避免 pkg/proxy 直接依赖 pkg/host。
type ClientSourceResolver interface {
	IsKnownVsCodeSession(sessionID string) bool
	ResolvePortClient(remotePort, proxyPort int) string
}

// ClientSourceDetectors 以纯函数回调实现 ClientSourceResolver，方便组合根按需装配。
type ClientSourceDetectors struct {
	IsKnownVsCodeSessionFn func(sessionID string) bool
	ResolvePortClientFn    func(remotePort, proxyPort int) string
}

func (d ClientSourceDetectors) IsKnownVsCodeSession(sessionID string) bool {
	if d.IsKnownVsCodeSessionFn == nil {
		return false
	}
	return d.IsKnownVsCodeSessionFn(sessionID)
}

func (d ClientSourceDetectors) ResolvePortClient(remotePort, proxyPort int) string {
	if d.ResolvePortClientFn == nil {
		return ""
	}
	return d.ResolvePortClientFn(remotePort, proxyPort)
}

const maxSessionSourceCacheEntries = 4096

type boundedSessionSourceCache struct {
	mu      sync.RWMutex
	entries map[string]string
}

func (c *boundedSessionSourceCache) Load(key string) (string, bool) {
	if key == "" {
		return "", false
	}
	c.mu.RLock()
	val, ok := c.entries[key]
	c.mu.RUnlock()
	return val, ok && val != ""
}

func (c *boundedSessionSourceCache) Store(key, val string) {
	if key == "" || val == "" {
		return
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]string, 64)
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= maxSessionSourceCacheEntries {
		// 达到上界时淘汰约四分之一旧项，避免整表清空造成瞬时端口扫描毛刺。
		evict := maxSessionSourceCacheEntries / 4
		for k := range c.entries {
			delete(c.entries, k)
			if evict--; evict <= 0 {
				break
			}
		}
	}
	c.entries[key] = val
	c.mu.Unlock()
}

func (c *boundedSessionSourceCache) Clear() {
	c.mu.Lock()
	clear(c.entries)
	c.mu.Unlock()
}

// DetectClientSource 精准探测请求发起方宿主身份
var (
	sessionSourceCache boundedSessionSourceCache // sessionID (lowercase) -> clientSource

	parentSessionResolverMu     sync.RWMutex
	globalParentSessionResolver func(string) string = model.ParseParentSessionID

	clientSourceResolverMu     sync.RWMutex
	globalClientSourceResolver ClientSourceResolver
)

// SetDefaultClientSourceResolver 注入全局默认宿主来源探测器（由组合根在启动时装配）。
func SetDefaultClientSourceResolver(resolver ClientSourceResolver) {
	clientSourceResolverMu.Lock()
	defer clientSourceResolverMu.Unlock()
	globalClientSourceResolver = resolver
}

func getClientSourceResolver() ClientSourceResolver {
	clientSourceResolverMu.RLock()
	defer clientSourceResolverMu.RUnlock()
	return globalClientSourceResolver
}

// SetDefaultParentSessionResolver 注入全局默认父会话解析器（供 DetectClientSource / DetectIsSubagent 使用）
func SetDefaultParentSessionResolver(resolver func(string) string) {
	parentSessionResolverMu.Lock()
	defer parentSessionResolverMu.Unlock()
	if resolver == nil {
		globalParentSessionResolver = model.ParseParentSessionID
		return
	}
	globalParentSessionResolver = resolver
}

func resolveGlobalParentSession(sessionID string) string {
	parentSessionResolverMu.RLock()
	resolver := globalParentSessionResolver
	parentSessionResolverMu.RUnlock()
	if resolver != nil {
		if res := strings.TrimSpace(resolver(sessionID)); res != "" {
			return res
		}
	}
	return model.ParseParentSessionID(sessionID)
}

// DetectClientSource 精准探测请求发起方宿主身份
func DetectClientSource(r *http.Request, sessionIDOpt ...string) string {
	if r == nil {
		return "Other Client"
	}

	sessionID := ""
	if len(sessionIDOpt) > 0 && sessionIDOpt[0] != "" {
		candidate := strings.ToLower(strings.TrimSpace(sessionIDOpt[0]))
		if !isPlaceholderSessionID(candidate) {
			sessionID = candidate
		}
	}

	// 1. 显式客户端声明 Header（最高优先级）
	for _, key := range []string{"X-Antigravity-Client", "X-Client-Type", "X-Client-Name"} {
		if c := r.Header.Get(key); c != "" {
			return cacheAndReturn(sessionID, normalizeClientName(c))
		}
	}

	// 2. Codeium / IDE 内部特征
	if r.Header.Get("x-codeium-csrf-token") != "" {
		return cacheAndReturn(sessionID, "Antigravity IDE")
	}

	// 3. User-Agent 精准匹配（明确非歧义宿主优先短路）
	ua := r.UserAgent()
	lower := strings.ToLower(ua)
	switch {
	case strings.Contains(lower, "antigravity/cockpit/") || strings.Contains(lower, "cockpit"):
		return cacheAndReturn(sessionID, "Cockpit Plugin")
	case strings.Contains(lower, "antigravity/cli/") || strings.Contains(lower, "antigravity-cli") || strings.HasPrefix(lower, "agy/"):
		return cacheAndReturn(sessionID, "Antigravity CLI")
	case strings.Contains(lower, "cursor"):
		return cacheAndReturn(sessionID, "Cursor")
	case strings.Contains(lower, "antigravity/ide/") ||
		strings.Contains(lower, "antigravity-ide") ||
		strings.Contains(lower, "antigravity ide") ||
		strings.Contains(lower, "codeium") ||
		(strings.HasPrefix(lower, "antigravity/") && strings.Contains(lower, "google-api-nodejs-client")):
		// Antigravity IDE 基于 VS Code 内核，UA 可能同时带 Code/<version>。
		// 必须先匹配 IDE 专属特征，避免被下面的 Code/ 宽匹配误判为 VS Code。
		return cacheAndReturn(sessionID, "Antigravity IDE")
	case strings.Contains(lower, "vscode") || strings.Contains(lower, "visual_studio_code") || strings.Contains(ua, "Code"):
		return cacheAndReturn(sessionID, "VS Code")
	case strings.Contains(lower, "jetbrains") || strings.Contains(lower, "intellij"):
		return cacheAndReturn(sessionID, "JetBrains")
	case strings.Contains(lower, "zed"):
		return cacheAndReturn(sessionID, "Zed")
	case strings.Contains(lower, "xcode"):
		return cacheAndReturn(sessionID, "Xcode")
	}

	// 4. 会话粘性缓存（同一 Session 及子代理继承父会话来源绝对稳固，0ms 极速命中）
	parentSessionID := ""
	if sessionID != "" {
		if cached, ok := sessionSourceCache.Load(sessionID); ok {
			return cached
		}
		parentSessionID = strings.ToLower(strings.TrimSpace(resolveGlobalParentSession(sessionID)))
		if parentSessionID != "" {
			if cached, ok := sessionSourceCache.Load(parentSessionID); ok {
				sessionSourceCache.Store(sessionID, cached)
				return cached
			}
		}
	}

	// 5. 核心防御：通过 VS Code 官方状态库判定 session_id（或其父会话）是否发自 VS Code 官方扩展
	resolver := getClientSourceResolver()
	if sessionID != "" && resolver != nil {
		if resolver.IsKnownVsCodeSession(sessionID) || (parentSessionID != "" && resolver.IsKnownVsCodeSession(parentSessionID)) {
			sessionSourceCache.Store(sessionID, "VS Code")
			if parentSessionID != "" {
				sessionSourceCache.Store(parentSessionID, "VS Code")
			}
			return "VS Code"
		}
	}

	// 6. 端口反查：利用本地 TCP Socket 临时端口反查发起端真实进程
	remotePort := extractRemotePort(r.RemoteAddr)
	if remotePort > 0 && resolver != nil {
		proxyPort := extractRemotePort(r.Host)
		if proxyPort <= 0 {
			proxyPort = model.DefaultGoProxyPort
		}
		if resolved := resolver.ResolvePortClient(remotePort, proxyPort); resolved != "" {
			if sessionID != "" {
				sessionSourceCache.Store(sessionID, resolved)
			}
			if parentSessionID != "" {
				sessionSourceCache.Store(parentSessionID, resolved)
			}
			return resolved
		}
	}

	// 7. 歧义客户端（包含 antigravity/hub/、antigravity-app 等）：在未命中端口与 VS Code 会话时，保底为 Antigravity App
	if strings.Contains(lower, "antigravity") {
		return "Antigravity App"
	}

	if ua != "" {
		parts := strings.Split(ua, " ")
		if len(parts) > 0 && len(parts[0]) <= 32 {
			return parts[0]
		}
	}
	return "Other Client"
}

func cacheAndReturn(sessionID, clientName string) string {
	if sessionID != "" {
		sessionSourceCache.Store(sessionID, clientName)
	}
	return clientName
}

func normalizeClientName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "vscode") || strings.Contains(lower, "visual_studio_code") || lower == "code":
		return "VS Code"
	case strings.Contains(lower, "ide"):
		return "Antigravity IDE"
	case strings.Contains(lower, "cli") || strings.Contains(lower, "agy"):
		return "Antigravity CLI"
	case strings.Contains(lower, "app") || strings.Contains(lower, "desktop"):
		return "Antigravity App"
	case strings.Contains(lower, "plugin") || strings.Contains(lower, "cockpit"):
		return "Cockpit Plugin"
	default:
		return trimmed
	}
}

func extractRemotePort(remoteAddr string) int {
	if remoteAddr == "" {
		return 0
	}
	idx := strings.LastIndex(remoteAddr, ":")
	if idx < 0 || idx >= len(remoteAddr)-1 {
		return 0
	}
	port, err := strconv.Atoi(remoteAddr[idx+1:])
	if err != nil {
		return 0
	}
	return port
}
