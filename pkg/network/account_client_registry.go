// Package network — 账号级专属网络客户端注册表。
//
//   - 账号级隔离：为配置了专属 SOCKS5/HTTP 代理的账号提供物理隔离的连接池；
//   - 资源复用：相同代理配置的账号共享专有连接池，未配置的账号回退全局单例；
//   - 双客户端分流：短请求 apiClient 与长流式 gatewayClient 分离。
package network

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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

// Registry 账号专属 HTTP 客户端注册表。
type Registry struct {
	mu sync.RWMutex

	apiClients     map[string]*http.Client
	gatewayClients map[string]*http.Client
	transports     map[string]*http.Transport

	// 全局单例：未配置专属代理时全链路复用，避免重复建连。
	apiClient     *http.Client
	gatewayClient *http.Client
	// globalTransport 全局单例共享的 Transport，切换出站代理时整体替换。
	globalTransport *http.Transport

	outboundProvider OutboundProxyProvider
	// gatewayPort 返回 Studio 本地监听端口，用于防止代理自环。
	gatewayPort func() int
}

// NewRegistry 创建注册表，并初始化全局单例客户端。
func NewRegistry() *Registry {
	r := &Registry{
		apiClients:     map[string]*http.Client{},
		gatewayClients: map[string]*http.Client{},
		transports:     map[string]*http.Transport{},
	}
	r.globalTransport = r.buildGlobalTransport()
	r.apiClient = &http.Client{Timeout: APITimeout, Transport: r.globalTransport}
	r.gatewayClient = &http.Client{Timeout: GatewayTimeout, Transport: r.globalTransport}
	return r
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
	r.globalTransport = r.buildGlobalTransport()
	// 已交给调用方的客户端保持不变，避免与在途 Do 并发读写 Transport。
	r.apiClient = &http.Client{Timeout: APITimeout, Transport: r.globalTransport}
	r.gatewayClient = &http.Client{Timeout: GatewayTimeout, Transport: r.globalTransport}
	var stale []*http.Transport
	for key, tr := range r.transports {
		if strings.HasSuffix(key, "|global") {
			delete(r.apiClients, key)
			delete(r.gatewayClients, key)
			delete(r.transports, key)
			if tr != nil {
				stale = append(stale, tr)
			}
		}
	}
	r.mu.Unlock()
	if old != nil {
		old.CloseIdleConnections()
	}
	closeIdleTransports(stale)
}

func defaultHTTP2Config() *http.HTTP2Config {
	return &http.HTTP2Config{
		SendPingTimeout:  ScopedGatewayPingInterval,
		PingTimeout:      ScopedGatewayPingTimeout,
		WriteByteTimeout: ConnectTimeout,
	}
}

// buildGlobalTransport 共享 Transport，参数对齐 `StudioHttpClientFactory` 的共享池。
//
// Proxy 走动态选路：未配置出站代理时等价于 `http.ProxyFromEnvironment`，
// 配置了 auto/system/manual 时按 Studio 设置下发。
func (r *Registry) buildGlobalTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 r.globalProxyFunc(),
		DialContext:           (&net.Dialer{Timeout: ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:          ScopedPoolMaxIdleConns,
		MaxIdleConnsPerHost:   ScopedMaxConnsPerHost,
		MaxConnsPerHost:       ScopedMaxConnsPerHost,
		IdleConnTimeout:       ScopedPoolKeepAlive,
		TLSHandshakeTimeout:   ConnectTimeout,
		ResponseHeaderTimeout: 0,
		ForceAttemptHTTP2:     true,
		HTTP2:                 defaultHTTP2Config(),
	}
}

// globalProxyFunc 返回全局出站代理的动态选路函数。
func (r *Registry) globalProxyFunc() func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		r.mu.Lock()
		provider := r.outboundProvider
		portProvider := r.gatewayPort
		r.mu.Unlock()

		cfg := model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}
		if provider != nil {
			cfg = provider()
		}
		gatewayPort := 0
		if portProvider != nil {
			gatewayPort = portProvider()
		}
		if proxyURL := resolveGlobalProxyURL(req, cfg, gatewayPort); proxyURL != nil {
			return proxyURL, nil
		}
		// resolveGlobalProxyURL 已覆盖 auto/system 的系统与环境变量代理（含 NO_PROXY），
		// 不能再回落到 http.ProxyFromEnvironment：否则 direct 模式仍会走环境代理，
		// 关闭直连回退的 system/manual 模式也会静默直连。
		if reason := strictRouteBlockedReason(cfg); reason != "" {
			return nil, errors.New(reason)
		}
		return nil, nil
	}
}

// GlobalAPIClient 返回全局 apiClient 单例，供测试与需要显式走全局链路的调用方使用。
func (r *Registry) GlobalAPIClient() *http.Client {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.apiClient
}

// GlobalTransport 返回全局共享的 Transport（跟随出站代理配置）。
// 更新检查等非账号请求可用此 Transport 构建自定义 Client，
// 无需自行处理代理和连接池。
func (r *Registry) GlobalTransport() http.RoundTripper {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.globalTransport
}

// GetAPIClient 返回账号短请求客户端。
// 按账号物理隔离 HTTP/2 与 TLS 连接池；未指定账号且无专属代理时回退全局单例。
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
	if r == nil {
		return newAutoProxyClient(timeout)
	}
	tr := &http.Transport{
		Proxy:                 r.globalProxyFunc(),
		DialContext:           (&net.Dialer{Timeout: ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:          2,
		MaxIdleConnsPerHost:   1,
		MaxConnsPerHost:       2,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   ConnectTimeout,
		TLSClientConfig:       isolatedAccountTLSConfig(),
		ForceAttemptHTTP2:     true,
		HTTP2:                 defaultHTTP2Config(),
		ResponseHeaderTimeout: timeout,
	}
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

func (r *Registry) getClient(account *model.AccountInfo, isStreaming bool) *http.Client {
	key, accID, cfg, isGlobal := clientPoolIdentity(account)

	r.mu.RLock()
	if key == "" {
		client := r.apiClient
		if isStreaming {
			client = r.gatewayClient
		}
		r.mu.RUnlock()
		return client
	}
	// 测试通过替换 GlobalAPIClient().Transport / GetGatewayClient(nil).Transport 拦截全局出口流量时尊重其覆盖。
	if isGlobal {
		if isStreaming && r.gatewayClient.Transport != r.globalTransport {
			client := r.gatewayClient
			r.mu.RUnlock()
			return client
		}
		if !isStreaming && r.apiClient.Transport != r.globalTransport {
			client := r.apiClient
			r.mu.RUnlock()
			return client
		}
	}
	fastMap := r.apiClients
	if isStreaming {
		fastMap = r.gatewayClients
	}
	if cached, ok := fastMap[key]; ok {
		r.mu.RUnlock()
		return cached
	}
	r.mu.RUnlock()

	r.mu.Lock()
	if isGlobal {
		if isStreaming && r.gatewayClient.Transport != r.globalTransport {
			client := r.gatewayClient
			r.mu.Unlock()
			return client
		}
		if !isStreaming && r.apiClient.Transport != r.globalTransport {
			client := r.apiClient
			r.mu.Unlock()
			return client
		}
	}

	var stale []*http.Transport
	if accID != "" {
		prefix := "acc:" + accID + "|"
		for existingKey, tr := range r.transports {
			if strings.HasPrefix(existingKey, prefix) && existingKey != key {
				delete(r.apiClients, existingKey)
				delete(r.gatewayClients, existingKey)
				delete(r.transports, existingKey)
				if tr != nil {
					stale = append(stale, tr)
				}
			}
		}
	}

	clientsMap := r.apiClients
	timeout := APITimeout
	if isStreaming {
		clientsMap = r.gatewayClients
		timeout = GatewayTimeout
	}
	client, ok := clientsMap[key]
	if !ok {
		transport := r.scopedTransportLocked(key, cfg, isGlobal, isStreaming)
		client = &http.Client{
			Timeout:   timeout,
			Transport: transport,
		}
		clientsMap[key] = client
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
	transport := &http.Transport{
		Proxy:               proxyFn,
		DialContext:         (&net.Dialer{Timeout: ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 2,
		MaxConnsPerHost:     4,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: ConnectTimeout,
		TLSClientConfig:     isolatedAccountTLSConfig(),
		ForceAttemptHTTP2:   true,
		HTTP2:               defaultHTTP2Config(),
	}
	if isStreaming {
		transport.IdleConnTimeout = ScopedGatewayPingInterval * 3
	}

	r.transports[key] = transport
	return transport
}

// scopedProxyFunc 返回强制走专属代理的 Dialer 工厂。
//
// 无论目标 URI 为何都走该代理。
func (r *Registry) scopedProxyFunc(cfg *model.AccountProxyConfig) func(*http.Request) (*url.URL, error) {
	proxyURL := ProxyURL(*cfg)
	return func(*http.Request) (*url.URL, error) {
		return proxyURL, nil
	}
}

// ProxyURL 组装代理 URL，含可选的 Basic 鉴权。
func ProxyURL(cfg model.AccountProxyConfig) *url.URL {
	scheme := "http"
	if cfg.Protocol == model.OutboundProxyProtocolSOCKS5 {
		scheme = "socks5"
	}
	host := strings.TrimSpace(cfg.Host)
	host = strings.Trim(host, "[]")

	userInfo := ""
	if cfg.Username != nil && strings.TrimSpace(*cfg.Username) != "" {
		userInfo = url.UserPassword(*cfg.Username, derefOr(cfg.Password, "")).String() + "@"
	}

	raw := fmt.Sprintf("%s://%s%s:%d", scheme, userInfo, host, cfg.Port)
	parsed, err := url.Parse(raw)
	if err != nil {
		// 端口与主机已由 IsValidProxyConfig 校验，理论上不可达。
		parsed = &url.URL{Scheme: scheme, Host: fmt.Sprintf("%s:%d", host, cfg.Port)}
	}
	return parsed
}

// IsValidProxyConfig 判定专属代理配置是否可用。
//
// enabled && host 非空 && 端口在 1..65535。
func IsValidProxyConfig(cfg model.AccountProxyConfig) bool {
	return cfg.Enabled &&
		strings.TrimSpace(cfg.Host) != "" &&
		cfg.Port >= 1 && cfg.Port <= 65535
}

// CacheKey 生成代理配置的缓存键。
//
// 用户名及密码按 ProxyURL 的实际鉴权信息编码后参与摘要，不落明文；host 统一小写。
func CacheKey(cfg model.AccountProxyConfig) string {
	authPart := ""
	if cfg.Username != nil && strings.TrimSpace(*cfg.Username) != "" {
		credential := url.UserPassword(*cfg.Username, derefOr(cfg.Password, "")).String()
		sum := sha256.Sum256([]byte(credential))
		authPart = hex.EncodeToString(sum[:]) + "@"
	}
	host := strings.ToLower(strings.TrimSpace(cfg.Host))
	return fmt.Sprintf("%s://%s%s:%d", cfg.Protocol, authPart, host, cfg.Port)
}

// accountProxyConfig 提取账号的专属代理配置，账号为空时返回 nil。
func accountProxyConfig(account *model.AccountInfo) *model.AccountProxyConfig {
	if account == nil {
		return nil
	}
	return account.ProxyConfig
}

func derefOr(v *string, fallback string) string {
	if v == nil {
		return fallback
	}
	return *v
}

// ActiveScopedTransportCount 返回当前专有 Transport 数量（对齐 activeScopedPoolCount）。
func (r *Registry) ActiveScopedTransportCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.transports)
}

// UnregisterProxyClient 注销指定代理配置对应的客户端与底层连接池。
func (r *Registry) UnregisterProxyClient(cfg model.AccountProxyConfig) {
	suffix := "|" + CacheKey(cfg)
	r.mu.Lock()
	var stale []*http.Transport
	for key, tr := range r.transports {
		if key == CacheKey(cfg) || strings.HasSuffix(key, suffix) {
			delete(r.apiClients, key)
			delete(r.gatewayClients, key)
			delete(r.transports, key)
			if tr != nil {
				stale = append(stale, tr)
			}
		}
	}
	r.mu.Unlock()
	closeIdleTransports(stale)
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
	var stale []*http.Transport
	for key, tr := range r.transports {
		if _, keep := activeKeys[key]; !keep {
			delete(r.apiClients, key)
			delete(r.gatewayClients, key)
			delete(r.transports, key)
			if tr != nil {
				stale = append(stale, tr)
			}
		}
	}
	r.mu.Unlock()

	closeIdleTransports(stale)
	return len(stale)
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
	r.mu.Lock()
	var list []*http.Transport
	if r.globalTransport != nil {
		list = append(list, r.globalTransport)
	}
	for _, t := range r.transports {
		if t != nil {
			list = append(list, t)
		}
	}
	r.mu.Unlock()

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
}
