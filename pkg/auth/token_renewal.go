package auth

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// Token 自动续签巡检参数，对齐 Kotlin TokenRenewalManager。
const (
	// TokenCheckInterval 巡检间隔：1 分钟
	TokenCheckInterval = 60 * time.Second
	// TokenExpiryBufferSeconds 到期前 5 分钟开始刷新
	TokenExpiryBufferSeconds int64 = 300
)

// TokenRefresher 底层 OAuth 刷新函数签名。
// 返回 access_token 与新的过期时间戳。
type TokenRefresher func(refreshToken string) (accessToken string, expiryTimestamp int64, err error)

// ExternalAccountReader 读取外部宿主（IDE/App）当前登录账号，用于凭据自愈。
type ExternalAccountReader func() *model.AccountInfo

// TokenRenewalManager 账号 Token 自动续签与生命周期巡检管理器。
//
// 对齐 Kotlin TokenRenewalManager：
//   - 每分钟巡检所有托管账号，Access Token 到期前 5 分钟自动静默刷新；
//   - 账号级细粒度互斥锁，同一账号刷新互斥、不同账号完全并行；
//   - 刷新失败时尝试从外部宿主凭据自愈恢复；
//   - 失败写入 ERROR 状态与错误原因，不中断其他账号巡检。
type TokenRenewalManager struct {
	accountStore *store.AccountStore
	refresh      TokenRefresher
	readExternal ExternalAccountReader

	mu       sync.Mutex
	running  bool
	cancel   context.CancelFunc
	done     chan struct{}
	locksMu  sync.Mutex
	accLocks map[string]*sync.Mutex
}

// NewTokenRenewalManager 创建 Token 巡检管理器。
// readExternal 可为 nil，此时跳过外部凭据自愈。
func NewTokenRenewalManager(
	accountStore *store.AccountStore,
	refresh TokenRefresher,
	readExternal ExternalAccountReader,
) *TokenRenewalManager {
	return &TokenRenewalManager{
		accountStore: accountStore,
		refresh:      refresh,
		readExternal: readExternal,
		accLocks:     make(map[string]*sync.Mutex),
	}
}

// Start 启动后台巡检循环。重复调用无副作用。
func (m *TokenRenewalManager) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.done = make(chan struct{})
	m.running = true

	go func() {
		defer close(m.done)
		ticker := time.NewTicker(TokenCheckInterval)
		defer ticker.Stop()

		// 启动即巡检一次，避免等待首个周期
		m.checkAndRenewTokens(ctx)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.checkAndRenewTokens(ctx)
			}
		}
	}()
}

// Stop 停止巡检并等待循环退出。
func (m *TokenRenewalManager) Stop() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	cancel := m.cancel
	done := m.done
	m.running = false
	m.cancel = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// IsRunning 返回巡检循环是否在运行。
func (m *TokenRenewalManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// accountLock 返回账号级互斥锁，保证同一账号刷新串行、不同账号并行。
func (m *TokenRenewalManager) accountLock(email string) *sync.Mutex {
	key := strings.ToLower(strings.TrimSpace(email))
	m.locksMu.Lock()
	defer m.locksMu.Unlock()
	if lock, ok := m.accLocks[key]; ok {
		return lock
	}
	lock := &sync.Mutex{}
	m.accLocks[key] = lock
	return lock
}

// RefreshAllNow 手动触发所有账号的 Token 续期，返回成功刷新的账号数。
func (m *TokenRenewalManager) RefreshAllNow() (int, error) {
	if m.accountStore == nil {
		return 0, fmt.Errorf("account store not initialized")
	}

	refreshed := 0
	for _, account := range m.accountStore.GetAccounts() {
		if strings.TrimSpace(account.Tokens.RefreshToken) == "" {
			continue
		}
		if m.refreshOne(account) {
			refreshed++
		}
	}
	return refreshed, nil
}

// RefreshAccount 手动刷新指定账号（按邮箱，忽略大小写）。
func (m *TokenRenewalManager) RefreshAccount(email string) error {
	if m.accountStore == nil {
		return fmt.Errorf("account store not initialized")
	}

	accounts := m.accountStore.GetAccounts()
	var target *model.AccountInfo
	for i := range accounts {
		if strings.EqualFold(accounts[i].Profile.Email, email) {
			target = &accounts[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("未找到账号: %s", email)
	}
	if strings.TrimSpace(target.Tokens.RefreshToken) == "" {
		return fmt.Errorf("账号暂无可用 Refresh Token: %s", email)
	}

	lock := m.accountLock(target.Profile.Email)
	lock.Lock()
	defer lock.Unlock()

	if err := m.renewAccountLocked(*target); err != nil {
		return err
	}
	return nil
}

// checkAndRenewTokens 巡检所有即将过期的账号并静默续期。
func (m *TokenRenewalManager) checkAndRenewTokens(ctx context.Context) {
	if m.accountStore == nil {
		return
	}

	for _, account := range m.accountStore.GetAccounts() {
		select {
		case <-ctx.Done():
			return
		default:
		}

		if strings.TrimSpace(account.Tokens.RefreshToken) == "" {
			continue
		}
		if !store.IsOAuthTokenExpiringSoon(account.Tokens, TokenExpiryBufferSeconds) {
			continue
		}

		lock := m.accountLock(account.Profile.Email)
		lock.Lock()
		// 巡检失败只记录错误，不中断其他账号
		_ = m.renewAccountLocked(account)
		lock.Unlock()
	}
}

// refreshOne 在账号锁内执行一次续期，返回是否成功。
func (m *TokenRenewalManager) refreshOne(account model.AccountInfo) bool {
	lock := m.accountLock(account.Profile.Email)
	lock.Lock()
	defer lock.Unlock()
	return m.renewAccountLocked(account) == nil
}

// renewAccountLocked 调用底层刷新并落盘；失败时尝试外部凭据自愈。
// 调用方必须已持有该账号的锁。
func (m *TokenRenewalManager) renewAccountLocked(account model.AccountInfo) error {
	accessToken, expiry, err := m.refresh(account.Tokens.RefreshToken)
	if err == nil && strings.TrimSpace(accessToken) != "" {
		newTokens := model.OAuthTokens{
			AccessToken:     accessToken,
			RefreshToken:    account.Tokens.RefreshToken,
			ExpiryTimestamp: expiry,
			TokenType:       account.Tokens.TokenType,
			IDToken:         account.Tokens.IDToken,
		}
		committed, saveErr := m.accountStore.UpdateTokensIfUnchanged(account.ID, account.Tokens, newTokens)
		if saveErr != nil {
			return saveErr
		}
		if !committed {
			return fmt.Errorf("账号凭据已变化，请重试续签")
		}
		return nil
	}

	// 刷新失败：尝试从外部宿主凭据自愈
	if recovered, recoveryErr := m.tryRecoverFromExternal(account); recovered || recoveryErr != nil {
		return recoveryErr
	}

	msg := "刷新 Token 失败"
	if err != nil {
		msg = err.Error()
	}
	_ = m.accountStore.MarkAccountError(account.Profile.Email, msg)
	if err != nil {
		return err
	}
	return fmt.Errorf("%s", msg)
}

// tryRecoverFromExternal 用外部宿主当前登录的凭据覆盖本地失效凭据。
// 仅当邮箱一致且外部 refresh_token 与本地不同时才执行。
func (m *TokenRenewalManager) tryRecoverFromExternal(account model.AccountInfo) (bool, error) {
	if m.readExternal == nil {
		return false, nil
	}
	external := m.readExternal()
	if external == nil {
		return false, nil
	}
	if !strings.EqualFold(external.Profile.Email, account.Profile.Email) {
		return false, nil
	}
	externalRefresh := strings.TrimSpace(external.Tokens.RefreshToken)
	if externalRefresh == "" || externalRefresh == account.Tokens.RefreshToken {
		return false, nil
	}
	committed, err := m.accountStore.UpdateTokensIfUnchanged(account.ID, account.Tokens, external.Tokens)
	if err == nil && !committed {
		err = fmt.Errorf("账号凭据已变化，跳过外部凭据恢复")
	}
	return committed, err
}
