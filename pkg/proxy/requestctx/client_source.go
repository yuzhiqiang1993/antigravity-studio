package requestctx

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ClientSourceResolver 提供展示用的宿主线索；仅实现该接口不构成使用宿主凭据的依据。
type ClientSourceResolver interface {
	IsKnownVsCodeSession(sessionID string) bool
	ResolvePortClient(remotePort, proxyPort int) string
}

// ClientSourceDetectors 以纯函数回调实现 ClientSourceResolver，方便组合根按需装配。
type ClientSourceDetectors struct {
	IsKnownVsCodeSessionFn func(sessionID string) bool
	ResolvePortClientFn    func(remotePort, proxyPort int) string
	ResolveConnClientFn    func(remoteAddr, localAddr string) string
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

// ResolveConnClient 只使用凭据专用的连接解析器；未装配或归属未知时均不应降级到展示线索。
func (d ClientSourceDetectors) ResolveConnClient(remoteAddr, localAddr string) (string, bool) {
	if d.ResolveConnClientFn == nil {
		return "", false
	}
	return d.ResolveConnClientFn(remoteAddr, localAddr), true
}

type connClientSourceContextKey struct{}

type connClientSourceCache struct {
	client atomic.Pointer[string]
	mu     sync.Mutex
}

// WithConnClientSourceCache 为单条底层 TCP 连接挂接连接级宿主来源缓存槽。
// 同一条 TCP 连接在其存活期间必然属于同一发起进程；连接断开后随上下文自动释放，
// 既避免同一长连接重复反查端口，也彻底杜绝跨宿主或端口复用导致的来源串台。
func WithConnClientSourceCache(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, connClientSourceContextKey{}, &connClientSourceCache{})
}

func connClientSourceFromContext(ctx context.Context) *connClientSourceCache {
	if ctx == nil {
		return nil
	}
	cache, _ := ctx.Value(connClientSourceContextKey{}).(*connClientSourceCache)
	return cache
}

func (c *connClientSourceCache) load() string {
	if c == nil {
		return ""
	}
	if ptr := c.client.Load(); ptr != nil {
		return *ptr
	}
	return ""
}

func (c *connClientSourceCache) resolve(probe func() string) string {
	if c == nil {
		return probe()
	}
	if resolved := c.load(); resolved != "" {
		return resolved
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if resolved := c.load(); resolved != "" {
		return resolved
	}
	resolved := probe()
	if resolved != "" {
		c.client.Store(&resolved)
	}
	return resolved
}

const maxSessionSourceCacheEntries = 4096

type sessionSourceEntry struct {
	client     string
	remotePort int
	proxyPort  int
}

type boundedSessionSourceCache struct {
	mu      sync.RWMutex
	entries map[string]sessionSourceEntry
}

func (c *boundedSessionSourceCache) Load(key string) (sessionSourceEntry, bool) {
	if key == "" {
		return sessionSourceEntry{}, false
	}
	c.mu.RLock()
	val, ok := c.entries[key]
	c.mu.RUnlock()
	return val, ok && val.client != ""
}

func (c *boundedSessionSourceCache) Store(key string, val sessionSourceEntry) {
	if key == "" || val.client == "" {
		return
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]sessionSourceEntry, 64)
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

var (
	sessionSourceCache boundedSessionSourceCache // sessionID (lowercase) -> clientSource

	parentSessionResolverMu     sync.RWMutex
	globalParentSessionResolver func(string) string = model.ParseParentSessionID

	clientSourceResolverMu     sync.RWMutex
	globalClientSourceResolver ClientSourceResolver
)

// ClearSessionSourceCache 清空全局会话来源缓存。
func ClearSessionSourceCache() {
	sessionSourceCache.Clear()
}

// SetDefaultClientSourceResolver 注入全局默认宿主来源探测器（由组合根在启动时装配）。
func SetDefaultClientSourceResolver(resolver ClientSourceResolver) {
	clientSourceResolverMu.Lock()
	defer clientSourceResolverMu.Unlock()
	globalClientSourceResolver = resolver
}

// GetClientSourceResolver 读取全局默认宿主来源探测器。
func GetClientSourceResolver() ClientSourceResolver {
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

// ResolveGlobalParentSession 使用全局默认父会话解析器解析父会话 ID，未命中时回退约定格式解析。
func ResolveGlobalParentSession(sessionID string) string {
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

// DetectClientSource 精准探测请求发起方宿主身份（使用包级默认探测器）。
func DetectClientSource(r *http.Request, sessionIDOpt ...string) string {
	sessionID := ""
	if len(sessionIDOpt) > 0 {
		sessionID = sessionIDOpt[0]
	}
	return DetectClientSourceWithResolvers(r, sessionID, nil, nil)
}

// DetectClientSourceWithResolvers 使用显式注入的探测器探测请求来源，零值时回退包级默认解析器。
func DetectClientSourceWithResolvers(
	r *http.Request,
	rawSessionID string,
	sourceResolver ClientSourceResolver,
	parentResolver func(string) string,
) string {
	if r == nil {
		return "Other Client"
	}

	sessionID := ""
	if rawSessionID != "" {
		candidate := strings.ToLower(strings.TrimSpace(rawSessionID))
		if !IsPlaceholderSessionID(candidate) {
			sessionID = candidate
		}
	}

	// 1. 显式客户端声明 Header（最高优先级）
	for _, key := range []string{"X-Antigravity-Client", "X-Client-Type", "X-Client-Name"} {
		if c := r.Header.Get(key); c != "" {
			return cacheAndReturn(sessionID, NormalizeClientName(c))
		}
	}
	// 2. Codeium / IDE 内部特征
	if r.Header.Get("x-codeium-csrf-token") != "" {
		return cacheAndReturn(sessionID, "Antigravity IDE")
	}
	// 3. User-Agent 精准匹配（明确非歧义宿主优先短路）
	ua := r.UserAgent()
	lower := strings.ToLower(ua)
	if client := detectClientSourceFromUA(ua, lower); client != "" {
		return cacheAndReturn(sessionID, client)
	}
	// 4-5. 实时连接进程反查优先，端口不可反查时回退会话缓存与 VS Code 状态库
	if resolved := resolveClientSourceBySessionOrPort(r, sessionID, sourceResolver, parentResolver); resolved != "" {
		return resolved
	}
	// 7. 歧义客户端（包含 antigravity/hub/、antigravity-app 等）：保底为 Antigravity App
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

func detectClientSourceFromUA(ua, lower string) string {
	switch {
	case strings.Contains(lower, "antigravity/cockpit/") || strings.Contains(lower, "cockpit"):
		return "Cockpit Plugin"
	case strings.Contains(lower, "antigravity/cli/") || strings.Contains(lower, "antigravity-cli") || strings.HasPrefix(lower, "agy/"):
		return "Antigravity CLI"
	case strings.Contains(lower, "cursor"):
		return "Cursor"
	case strings.Contains(lower, "antigravity/ide/") ||
		strings.Contains(lower, "antigravity-ide") ||
		strings.Contains(lower, "antigravity ide") ||
		strings.Contains(lower, "codeium") ||
		(strings.HasPrefix(lower, "antigravity/") && strings.Contains(lower, "google-api-nodejs-client")):
		// Antigravity IDE 基于 VS Code 内核，UA 可能同时带 Code/<version>，必须先匹配 IDE 专属特征。
		return "Antigravity IDE"
	case strings.Contains(lower, "vscode") || strings.Contains(lower, "visual_studio_code") || strings.Contains(ua, "Code"):
		return "VS Code"
	case strings.Contains(lower, "jetbrains") || strings.Contains(lower, "intellij"):
		return "JetBrains"
	case strings.Contains(lower, "zed"):
		return "Zed"
	case strings.Contains(lower, "xcode"):
		return "Xcode"
	default:
		return ""
	}
}

func resolveClientSourceBySessionOrPort(
	r *http.Request,
	sessionID string,
	sourceResolver ClientSourceResolver,
	parentResolver func(string) string,
) string {
	resolver := sourceResolver
	if resolver == nil {
		resolver = GetClientSourceResolver()
	}

	parentResolved := false
	parentSessionID := ""
	resolveParent := func() string {
		if parentResolved || sessionID == "" {
			return parentSessionID
		}
		parentResolved = true
		if parentResolver != nil {
			parentSessionID = strings.ToLower(strings.TrimSpace(parentResolver(sessionID)))
		}
		if parentSessionID == "" {
			parentSessionID = strings.ToLower(strings.TrimSpace(ResolveGlobalParentSession(sessionID)))
		}
		return parentSessionID
	}

	storeSessionSource := func(client string, remotePort, proxyPort int) {
		if sessionID == "" || client == "" {
			return
		}
		entry := sessionSourceEntry{client: client, remotePort: remotePort, proxyPort: proxyPort}
		if prev, ok := sessionSourceCache.Load(sessionID); ok && prev == entry {
			return
		}
		sessionSourceCache.Store(sessionID, entry)
		if parentID := resolveParent(); parentID != "" {
			sessionSourceCache.Store(parentID, entry)
		}
	}

	remotePort := ExtractRemotePort(r.RemoteAddr)
	proxyPort := 0
	if remotePort > 0 {
		proxyPort = extractProxyPort(r)
	}

	// 4. 实时连接身份优先：共享数据目录的会话可在不同宿主（如 IDE 与 App）间切换，
	//    必须先以当前 TCP 连接的真实进程为准并覆盖刷新会话缓存，避免被历史会话缓存锁死。
	if connCache := connClientSourceFromContext(r.Context()); connCache != nil {
		if cached := connCache.load(); cached != "" {
			storeSessionSource(cached, remotePort, proxyPort)
			return cached
		}
		if remotePort > 0 && resolver != nil {
			if resolved := connCache.resolve(func() string {
				return resolver.ResolvePortClient(remotePort, proxyPort)
			}); resolved != "" {
				storeSessionSource(resolved, remotePort, proxyPort)
				return resolved
			}
		}
	} else if remotePort > 0 && resolver != nil {
		// 无 ConnContext（如单测直接调用 Handler）：仅当远端与网关端口完全一致时复用会话缓存，
		// 端口变化视作新连接，重新反查并覆盖刷新会话缓存。
		if sessionID != "" {
			if entry, ok := sessionSourceCache.Load(sessionID); ok && entry.remotePort == remotePort && entry.proxyPort == proxyPort {
				return entry.client
			}
		}
		if resolved := resolver.ResolvePortClient(remotePort, proxyPort); resolved != "" {
			storeSessionSource(resolved, remotePort, proxyPort)
			return resolved
		}
	}

	// 5. 兜底回退：仅当当前连接无法反查进程（如短连接已关闭、无 RemoteAddr 或孤儿进程）时，
	//    才回退历史会话缓存与 VS Code 状态库线索。
	if sessionID != "" {
		if entry, ok := sessionSourceCache.Load(sessionID); ok {
			return entry.client
		}
		if parentID := resolveParent(); parentID != "" {
			if entry, ok := sessionSourceCache.Load(parentID); ok {
				sessionSourceCache.Store(sessionID, sessionSourceEntry{client: entry.client})
				return entry.client
			}
		}
		if resolver != nil {
			parentID := resolveParent()
			if resolver.IsKnownVsCodeSession(sessionID) || (parentID != "" && resolver.IsKnownVsCodeSession(parentID)) {
				storeSessionSource("VS Code", 0, 0)
				return "VS Code"
			}
		}
	}
	return ""
}

func extractProxyPort(r *http.Request) int {
	if r != nil {
		if local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && local != nil && local.Port > 0 {
			return local.Port
		}
		if port := ExtractRemotePort(r.Host); port > 0 {
			return port
		}
	}
	return model.DefaultGoProxyPort
}

func cacheAndReturn(sessionID, clientName string) string {
	if sessionID != "" {
		sessionSourceCache.Store(sessionID, sessionSourceEntry{client: clientName})
	}
	return clientName
}

// NormalizeClientName 归一化展示用客户端来源名称。
func NormalizeClientName(raw string) string {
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

// ExtractRemotePort 从 addr ("host:port") 中提取端口号。
func ExtractRemotePort(remoteAddr string) int {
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
