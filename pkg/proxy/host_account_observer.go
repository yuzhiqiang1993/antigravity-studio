package proxy

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	hostTokenEmailSuccessTTL = 15 * time.Minute
	hostTokenEmailFailureTTL = 5 * time.Minute
	hostTokenEmailCacheLimit = 64
	hostTokenResolveTimeout  = 5 * time.Second
)

type hostTokenEmailEntry struct {
	email     string
	expiresAt time.Time
}

type hostTokenEmailCache struct {
	mu       sync.Mutex
	entries  map[[32]byte]hostTokenEmailEntry
	inFlight map[[32]byte]bool
}

func tokenDigest(token string) [32]byte {
	return sha256.Sum256([]byte(token))
}

func (c *hostTokenEmailCache) lookup(hash [32]byte, now time.Time) (email string, cached bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		return "", false
	}
	entry, ok := c.entries[hash]
	if !ok {
		return "", false
	}
	if now.After(entry.expiresAt) {
		delete(c.entries, hash)
		return "", false
	}
	return entry.email, true
}

func (c *hostTokenEmailCache) beginResolve(hash [32]byte, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[hash]; ok && !now.After(entry.expiresAt) {
		return false
	}
	if c.inFlight == nil {
		c.inFlight = make(map[[32]byte]bool)
	}
	if c.inFlight[hash] {
		return false
	}
	c.inFlight[hash] = true
	return true
}

func (c *hostTokenEmailCache) complete(hash [32]byte, email string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.inFlight, hash)
	if c.entries == nil {
		c.entries = make(map[[32]byte]hostTokenEmailEntry)
	}
	if len(c.entries) >= hostTokenEmailCacheLimit {
		c.evictLocked(now)
	}
	ttl := hostTokenEmailFailureTTL
	if email != "" {
		ttl = hostTokenEmailSuccessTTL
	}
	c.entries[hash] = hostTokenEmailEntry{
		email:     email,
		expiresAt: now.Add(ttl),
	}
}

func (c *hostTokenEmailCache) evictLocked(now time.Time) {
	for k, v := range c.entries {
		if now.After(v.expiresAt) {
			delete(c.entries, k)
		}
	}
	if len(c.entries) < hostTokenEmailCacheLimit {
		return
	}
	var oldestKey [32]byte
	var oldestExp time.Time
	first := true
	for k, v := range c.entries {
		if first || v.expiresAt.Before(oldestExp) {
			oldestKey = k
			oldestExp = v.expiresAt
			first = false
		}
	}
	if !first {
		delete(c.entries, oldestKey)
	}
}

func (c *hostTokenEmailCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
	clear(c.inFlight)
}

// SetOnObservedHostAccount 注入网关观测到宿主真实登录邮箱时的回调。
func (s *Server) SetOnObservedHostAccount(cb func(hostType model.HostType, email string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onObservedHostAccount = cb
}

// SetTokenEmailResolver 注入通过 Google OAuth access_token 查询邮箱的函数。
func (s *Server) SetTokenEmailResolver(resolver func(ctx context.Context, accessToken string) (string, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokenEmailResolver = resolver
}

func (s *Server) observeContext() context.Context {
	s.mu.RLock()
	ctx := s.observeCtx
	s.mu.RUnlock()
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func (s *Server) emitObservedHostAccount(hostType model.HostType, email string) {
	email = strings.TrimSpace(email)
	if hostType == "" || !model.IsValidAccountEmail(email) {
		return
	}
	s.mu.RLock()
	cb := s.onObservedHostAccount
	s.mu.RUnlock()
	if cb != nil {
		cb(hostType, email)
	}
}

func (s *Server) lookupObservedTokenEmail(incomingToken string) string {
	incomingToken = strings.TrimSpace(incomingToken)
	if incomingToken == "" {
		return ""
	}
	email, ok := s.observedTokenEmails.lookup(tokenDigest(incomingToken), time.Now())
	if !ok {
		return ""
	}
	return email
}

// 写入的邮箱会用于后续无 token 请求，因此写入与读取必须使用同一份宿主归属证据。
func (s *Server) observeRequestHostAccount(r *http.Request, token string) {
	s.mu.RLock()
	enabled := s.onObservedHostAccount != nil
	s.mu.RUnlock()
	if enabled && token != "" {
		s.observeIncomingHostAccount(s.credentialHostSource(r), token, true)
	}
}

// observeIncomingHostAccount 从真实入站官方请求中观测宿主登录账号，
// 用于适配不再在进程参数暴露 --csrf_token 的新版宿主（如 Antigravity 2.34+）。
func (s *Server) observeIncomingHostAccount(clientSource string, incomingToken string, isOfficial bool) {
	if s == nil {
		return
	}
	hostType := model.NormalizeOfficialCatalogHostType(clientSource)
	if hostType == model.HostTypeExtension {
		hostType = model.HostTypeVSCode
	}
	if hostType == "" {
		return
	}
	incomingToken = strings.TrimSpace(incomingToken)
	if incomingToken == "" {
		return
	}
	// 快路径 1：精确匹配本地已录入账号的 AccessToken / IDToken（不走默认主号回退）。
	if hostAcc := s.findHostAccount(incomingToken); hostAcc != nil && model.IsValidAccountEmail(hostAcc.Profile.Email) {
		s.emitObservedHostAccount(hostType, hostAcc.Profile.Email)
		return
	}
	// 未验签 JWT 中的邮箱只可展示，不能成为后续请求使用本地凭据的依据。
	now := time.Now()
	digest := tokenDigest(incomingToken)
	// 快路径 3：命中已解析缓存。
	if email, cached := s.observedTokenEmails.lookup(digest, now); cached {
		if email != "" {
			s.emitObservedHostAccount(hostType, email)
		}
		return
	}
	// 慢路径：仅对官方请求携带的 Google OAuth Access Token (ya29.*) 异步查一次 userinfo。
	if !isOfficial || !strings.HasPrefix(incomingToken, "ya29.") {
		return
	}
	s.mu.RLock()
	resolver := s.tokenEmailResolver
	s.mu.RUnlock()
	if resolver == nil {
		return
	}
	if !s.observedTokenEmails.beginResolve(digest, now) {
		return
	}
	parentCtx := s.observeContext()
	go func() {
		ctx, cancel := context.WithTimeout(parentCtx, hostTokenResolveTimeout)
		defer cancel()
		email, err := resolver(ctx, incomingToken)
		if err != nil || !model.IsValidAccountEmail(email) {
			s.observedTokenEmails.complete(digest, "", time.Now())
			return
		}
		email = strings.TrimSpace(email)
		s.observedTokenEmails.complete(digest, email, time.Now())
		s.emitObservedHostAccount(hostType, email)
	}()
}
