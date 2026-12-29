package network

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 连接池与超时常量（池参数沿用 `StudioHttpClientFactory` 的共享池设置）。
const (
	// ScopedPoolMaxIdleConns 专有连接池最大空闲连接数。
	ScopedPoolMaxIdleConns = 32
	// ScopedPoolKeepAlive 专有连接 Keep-Alive 时长。
	ScopedPoolKeepAlive = 5 * time.Minute
	// ScopedGatewayPingInterval 网关侧 HTTP/2 保活 ping 间隔。
	ScopedGatewayPingInterval = 30 * time.Second
	// ScopedGatewayPingTimeout 网关侧 HTTP/2 ping 响应超时（超时未回包即判定静默断连并主动关闭连接）。
	ScopedGatewayPingTimeout = 10 * time.Second
	// ScopedMaxConnsPerHost 单宿主最大并发连接数（对齐 maxRequestsPerHost = 8）。
	ScopedMaxConnsPerHost = 8

	registryTCPKeepAlive = 30 * time.Second

	// ConnectTimeout 连接超时，api 与 gateway 一致。
	ConnectTimeout = 15 * time.Second
	// APITimeout 控制面与短任务的单次请求总超时（含连接及读取）。
	// 与额度抓取和筛查的 30 秒预算一致；调用方 Context 仍可设置更短的截止时间。
	APITimeout = 30 * time.Second
	// GatewayTimeout 长流式请求总超时。
	GatewayTimeout = 900 * time.Second
)

// OutboundProxyProvider 每次请求返回当前生效的全局出站代理配置。
//
// 配置变更后
// 无需重建 Client，下一次请求即按最新配置选路。
type OutboundProxyProvider func() model.OutboundProxyConfig

var ErrMissingOutboundClient = errors.New("出站客户端未初始化")

// Registry 账号专属 HTTP 客户端注册表。
type Registry struct {
	systemProxy systemProxyCache
	profiles    *HostProfiles
	projects    *CloudCodeProjects
	google      googleTokenCache
	mu          sync.RWMutex

	apiClients     map[string]*http.Client
	gatewayClients map[string]*http.Client
	transports     map[string]*http.Transport

	// 注册表内共享：未配置专属代理时全链路复用，避免重复建连。
	apiClient     *http.Client
	gatewayClient *http.Client
	// globalTransport 注册表内共享的 Transport，切换出站代理时整体替换。
	globalTransport *http.Transport

	outboundProvider OutboundProxyProvider
	// gatewayPort 返回 Studio 本地监听端口，用于防止代理自环。
	gatewayPort func() int
}

// NewRegistry 创建注册表，并初始化注册表内共享客户端。
func NewRegistry() *Registry {
	r := &Registry{
		projects:       newCloudCodeProjects(),
		profiles:       newHostProfiles(),
		apiClients:     map[string]*http.Client{},
		gatewayClients: map[string]*http.Client{},
		transports:     map[string]*http.Transport{},
	}
	r.resetGlobalClients()
	return r
}

// Projects 的并发去重、开通节流和等待取消均属于同一个应用实例。
func (r *Registry) Projects() *CloudCodeProjects {
	if r == nil {
		return nil
	}
	return r.projects
}

// Hosts 只共享本次应用装配所观察到的宿主构建信息。
func (r *Registry) Hosts() *HostProfiles {
	if r == nil {
		return nil
	}
	return r.profiles
}

// SetOutboundProxyProvider 注入全局出站代理提供者（可重复调用，仅替换引用）。
//
// 提供者按请求调用，因此无需在配置变更时手动刷新连接池；
// 但代理目标发生切换时旧连接应尽快释放，见 InvalidateGlobalPool。
func (r *Registry) SetOutboundProxyProvider(provider OutboundProxyProvider) {
	r.mu.Lock()
	r.outboundProvider = provider
	r.mu.Unlock()
}

// SetGatewayPortProvider 注入 Studio 本地监听端口，用于剔除指向自身的代理路由。
func (r *Registry) SetGatewayPortProvider(provider func() int) {
	r.mu.Lock()
	r.gatewayPort = provider
	r.mu.Unlock()
}

// IsSelfGatewayURL 判断给定 URL 是否指向当前 Studio 本地模型网关自身。
// 用于防止额度唤醒、凭据探测等指定账号直通任务误打入本地网关而触发账号池调度策略。
func (r *Registry) IsSelfGatewayURL(rawURL string) bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	portProvider := r.gatewayPort
	r.mu.RUnlock()
	if portProvider == nil {
		return false
	}
	gatewayPort := portProvider()
	if gatewayPort < 1 {
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Hostname() == "" {
		return false
	}
	port, _ := strconv.Atoi(parsed.Port())
	if port == 0 {
		switch strings.ToLower(parsed.Scheme) {
		case "http":
			port = 80
		case "https":
			port = 443
		}
	}
	return isSelfProxy(model.NetworkProxyEndpoint{
		Host: parsed.Hostname(),
		Port: port,
	}, gatewayPort)
}

// InvalidateGlobalPool 替换全局客户端与 Transport，并关闭全局及所有未绑定专属代理账号的连接池空闲连接。
//
// 出站代理目标变化后必须调用，否则旧 Transport 仍持有指向旧代理的空闲连接。
func (r *Registry) InvalidateGlobalPool() {
	r.mu.Lock()
	old := r.globalTransport
	// 已交给调用方的客户端保持不变，避免与在途 Do 并发读写 Transport。
	r.resetGlobalClients()
	stale := r.detachTransportsLocked(func(key string) bool { return strings.HasSuffix(key, "|global") })
	r.mu.Unlock()
	if old != nil {
		old.CloseIdleConnections()
	}
	closeIdleTransports(stale)
}

// 各池使用相同的连接与 HTTP/2 保活策略，但每次构造独立的 Transport。
func newRegistryTransport(proxy func(*http.Request) (*url.URL, error)) *http.Transport {
	return &http.Transport{
		Proxy:               proxy,
		DialContext:         (&net.Dialer{Timeout: ConnectTimeout, KeepAlive: registryTCPKeepAlive}).DialContext,
		TLSHandshakeTimeout: ConnectTimeout,
		ForceAttemptHTTP2:   true,
		HTTP2: &http.HTTP2Config{
			SendPingTimeout:  ScopedGatewayPingInterval,
			PingTimeout:      ScopedGatewayPingTimeout,
			WriteByteTimeout: ConnectTimeout,
		},
	}
}

// resetGlobalClients 在初始化或持有写锁时替换全局客户端。两种超时共用同一个动态选路连接池。
func (r *Registry) resetGlobalClients() {
	tr := newRegistryTransport(r.globalProxyFunc())
	tr.MaxIdleConns = ScopedPoolMaxIdleConns
	tr.MaxIdleConnsPerHost = ScopedMaxConnsPerHost
	tr.MaxConnsPerHost = ScopedMaxConnsPerHost
	tr.IdleConnTimeout = ScopedPoolKeepAlive
	r.globalTransport = tr
	r.apiClient = &http.Client{Timeout: APITimeout, Transport: tr}
	r.gatewayClient = &http.Client{Timeout: GatewayTimeout, Transport: tr}
}

// globalProxyFunc 返回全局出站代理的动态选路函数。
func (r *Registry) globalProxyFunc() func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		// 本机网关始终直连，不受外网代理的“禁止直连回退”限制。
		if isLocalHost(req.URL.Hostname()) {
			return nil, nil
		}
		r.mu.RLock()
		provider := r.outboundProvider
		portProvider := r.gatewayPort
		r.mu.RUnlock()

		cfg := model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}
		if provider != nil {
			cfg = provider()
		}
		gatewayPort := 0
		if portProvider != nil {
			gatewayPort = portProvider()
		}
		if proxyURL := r.resolveGlobalProxyURL(req, cfg, gatewayPort); proxyURL != nil {
			return proxyURL, nil
		}
		// resolveGlobalProxyURL 已覆盖 auto/system 的系统与环境变量代理（含 NO_PROXY），
		// 不能再回落到 http.ProxyFromEnvironment：否则 direct 模式仍会走环境代理，
		// 关闭直连回退的 system/manual 模式也会静默直连。
		if reason := strictRouteBlockedReason(cfg); reason != "" {
			return nil, &UpstreamNodeError{Kind: model.UpstreamHealthNetworkUnreachable, Detail: reason}
		}
		return nil, nil
	}
}

// GlobalAPIClient 返回本注册表内共享的短请求客户端。
func (r *Registry) GlobalAPIClient() *http.Client {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.apiClient
}

// GlobalTransport 返回全局共享的 Transport（跟随出站代理配置）。
// 更新检查等非账号请求可用此 Transport 构建自定义 Client，
// 无需自行处理代理和连接池。
func (r *Registry) GlobalTransport() http.RoundTripper {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.globalTransport
}

// GetAPIClient 返回账号短请求客户端。
// 按账号物理隔离 HTTP/2 与 TLS 连接池；未指定账号且无专属代理时回退注册表内共享。
func (r *Registry) GetAPIClient(account *model.AccountInfo) *http.Client {
	return r.getClient(account, false)
}

// GetGatewayClient 返回账号长流式客户端。
func (r *Registry) GetGatewayClient(account *model.AccountInfo) *http.Client {
	return r.getClient(account, true)
}

// NewEphemeralAPIClient 构造随全局代理选路的一次性独立短请求客户端，用完须调用返回的清理函数。
func (r *Registry) NewEphemeralAPIClient(timeout time.Duration) (*http.Client, func()) {
	if timeout <= 0 {
		timeout = APITimeout
	}
	tr := newRegistryTransport(r.globalProxyFunc())
	tr.MaxIdleConns = 2
	tr.MaxIdleConnsPerHost = 1
	tr.MaxConnsPerHost = 2
	tr.IdleConnTimeout = 30 * time.Second
	tr.TLSClientConfig = isolatedAccountTLSConfig()
	tr.ResponseHeaderTimeout = timeout
	return &http.Client{Timeout: timeout, Transport: tr}, tr.CloseIdleConnections
}

func isolatedAccountTLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		ClientSessionCache: tls.NewLRUClientSessionCache(8),
	}
}

func clientPoolIdentity(account *model.AccountInfo) (key string, accID string, cfg *model.AccountProxyConfig, isGlobal bool) {
	if account != nil {
		accID = strings.TrimSpace(account.ID)
	}
	rawCfg := accountProxyConfig(account)
	hasCustomProxy := rawCfg != nil && IsValidProxyConfig(*rawCfg)
	if accID == "" {
		if !hasCustomProxy {
			return "", "", nil, true
		}
		return "anon|" + CacheKey(*rawCfg), "", rawCfg, false
	}
	if hasCustomProxy {
		return "acc:" + accID + "|" + CacheKey(*rawCfg), accID, rawCfg, false
	}
	return "acc:" + accID + "|global", accID, nil, true
}

// clientSetLocked 同时选取同一类请求的全局客户端、账号缓存和超时。调用方持有读锁或写锁。
func (r *Registry) clientSetLocked(streaming bool) (*http.Client, map[string]*http.Client, time.Duration) {
	if streaming {
		return r.gatewayClient, r.gatewayClients, GatewayTimeout
	}
	return r.apiClient, r.apiClients, APITimeout
}

func (r *Registry) getClient(account *model.AccountInfo, isStreaming bool) *http.Client {
	key, accID, cfg, isGlobal := clientPoolIdentity(account)

	r.mu.RLock()
	global, clients, _ := r.clientSetLocked(isStreaming)
	// 全局出口的 Transport 可由调用方替换，账号专用代理不受该覆盖影响。
	if key == "" || (isGlobal && global.Transport != r.globalTransport) {
		r.mu.RUnlock()
		return global
	}
	client, ok := clients[key]
	r.mu.RUnlock()
	if ok {
		return client
	}

	r.mu.Lock()
	// 读写锁之间可能发生全局池替换或账号客户端创建，重新获取两者。
	global, clients, timeout := r.clientSetLocked(isStreaming)
	if isGlobal && global.Transport != r.globalTransport {
		r.mu.Unlock()
		return global
	}

	var stale []*http.Transport
	if accID != "" {
		prefix := "acc:" + accID + "|"
		stale = r.detachTransportsLocked(func(existingKey string) bool {
			return strings.HasPrefix(existingKey, prefix) && existingKey != key
		})
	}

	client, ok = clients[key]
	if !ok {
		client = &http.Client{
			Timeout:   timeout,
			Transport: r.scopedTransportLocked(key, cfg, isGlobal, isStreaming),
		}
		clients[key] = client
	}
	r.mu.Unlock()

	closeIdleTransports(stale)
	return client
}

// scopedTransportLocked 构造账号物理隔离 Transport（调用方需持有 r.mu）。
func (r *Registry) scopedTransportLocked(key string, cfg *model.AccountProxyConfig, isGlobal, isStreaming bool) *http.Transport {
	if transport, ok := r.transports[key]; ok {
		return transport
	}

	proxyFn := r.globalProxyFunc()
	if !isGlobal && cfg != nil {
		proxyFn = r.scopedProxyFunc(cfg)
	}
	transport := newRegistryTransport(proxyFn)
	transport.MaxIdleConns = 8
	transport.MaxIdleConnsPerHost = 2
	transport.MaxConnsPerHost = 4
	transport.IdleConnTimeout = 90 * time.Second
	transport.TLSClientConfig = isolatedAccountTLSConfig()
	if isStreaming {
		transport.IdleConnTimeout = ScopedGatewayPingInterval * 3
	}

	r.transports[key] = transport
	return transport
}

// scopedProxyFunc 返回强制走专属代理的 Dialer 工厂。
//
// 无论目标 URI 为何都走该代理；若目标指向 Studio 自身监听端口则拒绝自环且不静默直连。
func (r *Registry) scopedProxyFunc(cfg *model.AccountProxyConfig) func(*http.Request) (*url.URL, error) {
	proxyURL := ProxyURL(*cfg)
	endpoint := model.NetworkProxyEndpoint{Protocol: cfg.Protocol, Host: cfg.Host, Port: cfg.Port}
	return func(*http.Request) (*url.URL, error) {
		r.mu.RLock()
		portProvider := r.gatewayPort
		r.mu.RUnlock()

		gatewayPort := 0
		if portProvider != nil {
			gatewayPort = portProvider()
		}
		if gatewayPort > 0 && isSelfProxy(endpoint, gatewayPort) {
			return nil, errors.New("账号专属代理指向 Studio 本地监听端口，已阻止自环；请改用其他代理端口")
		}
		return proxyURL, nil
	}
}

// ActiveScopedTransportCount 返回当前专有 Transport 数量（对齐 activeScopedPoolCount）。
func (r *Registry) ActiveScopedTransportCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.transports)
}

// PruneUnusedProxyClients 清理不再被任何现存账号引用的客户端与底层连接池。
func (r *Registry) PruneUnusedProxyClients(accounts []model.AccountInfo) int {
	if r == nil {
		return 0
	}
	activeKeys := make(map[string]struct{}, len(accounts))
	for i := range accounts {
		if key, _, _, _ := clientPoolIdentity(&accounts[i]); key != "" {
			activeKeys[key] = struct{}{}
		}
	}

	r.mu.Lock()
	stale := r.detachTransportsLocked(func(key string) bool {
		_, keep := activeKeys[key]
		return !keep
	})
	r.mu.Unlock()

	closeIdleTransports(stale)
	return len(stale)
}

// 同步移除共享同一 Transport 的两类账号客户端，空闲连接由调用方在锁外关闭。
func (r *Registry) detachTransportsLocked(remove func(string) bool) []*http.Transport {
	var stale []*http.Transport
	for key, tr := range r.transports {
		if !remove(key) {
			continue
		}
		delete(r.apiClients, key)
		delete(r.gatewayClients, key)
		delete(r.transports, key)
		if tr != nil {
			stale = append(stale, tr)
		}
	}
	return stale
}

func closeIdleTransports(list []*http.Transport) {
	for _, tr := range list {
		if tr != nil {
			tr.CloseIdleConnections()
		}
	}
}

// CloseIdleConnections 关闭全局及专有连接池的所有空闲连接，保持实例与连接池配置供后续请求复用。
func (r *Registry) CloseIdleConnections() {
	if r == nil {
		return
	}
	r.mu.RLock()
	var list []*http.Transport
	if r.globalTransport != nil {
		list = append(list, r.globalTransport)
	}
	for _, t := range r.transports {
		if t != nil {
			list = append(list, t)
		}
	}
	r.mu.RUnlock()

	closeIdleTransports(list)
}

// CloseAll 释放全部专有资源。
func (r *Registry) CloseAll() {
	r.mu.Lock()
	transports := make([]*http.Transport, 0, len(r.transports))
	for _, t := range r.transports {
		transports = append(transports, t)
	}
	r.apiClients = map[string]*http.Client{}
	r.gatewayClients = map[string]*http.Client{}
	r.transports = map[string]*http.Transport{}
	r.mu.Unlock()

	closeIdleTransports(transports)
}

// Close 关闭全局空闲连接并释放全部专有客户端资源。
func (r *Registry) Close() {
	if r == nil {
		return
	}
	r.CloseIdleConnections()
	r.CloseAll()
	r.google.Lock()
	clear(r.google.entries)
	r.google.Unlock()
}
