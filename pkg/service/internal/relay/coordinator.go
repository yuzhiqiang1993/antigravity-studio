// Package relay 负责调度配置的账号校验与提交后生效。
package relay

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	DisabledNoAccounts    = "no_accounts"
	DisabledSingleAccount = "single_account"
	DisabledEmptyPool     = "empty_pool"
	DisabledHostOnlyPool  = "host_only_pool"
)

// Coordinator 使用当前宿主身份和账号快照校验并应用调度配置。
type Coordinator struct {
	Accounts *store.AccountStore
	Config   *store.ConfigStore
	Pool     *pool.AccountPool
	Hosts    *account.HostAccountSyncService
	Poller   *quota.QuotaPoller
	Update   func(func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error)
	Emit     func()
}

type Status struct {
	AccountCount    int
	PoolMemberCount int
	DisableReason   string
}

var ErrConfigConflict = errors.New("configuration changed; reload before saving")
var ErrRelayRequiresMultipleAccounts = errors.New("账号池至少需要 2 个账号才能开启账号调度，请先新增账号")
var ErrRelayPoolEmpty = errors.New("账号池中暂无可用账号，请至少保留有效账号或新增账号后再开启调度")
var ErrRelayHostOnlyPool = errors.New("账号池中只有当前宿主自己的账号，请再保留或新增至少 1 个其他账号后再开启调度")
var errRelayGuardNoChange = errors.New("relay guard no change")

// CurrentHostAccountIDs 仅根据宿主同步服务已确认的运行态宿主邮箱解析当前宿主账号 ID。
// 不再回退到 accounts.v1.json 的 Studio 主账号（is_active），避免冷启动、宿主离线或外部换号后
// 将过期主账号误判为当前宿主，进而误触发 host_only_pool 静默关停或阻断单号代跑。
func (s *Coordinator) CurrentHostAccountIDs(accounts []model.AccountInfo) map[string]bool {
	hostIDs := make(map[string]bool, 4)
	if s == nil || s.Hosts == nil {
		return hostIDs
	}
	emails := s.Hosts.ActiveHostEmails()
	emailSet := make(map[string]bool, len(emails))
	for _, raw := range emails {
		if normalized := strings.ToLower(strings.TrimSpace(raw)); normalized != "" {
			emailSet[normalized] = true
		}
	}
	if len(emailSet) == 0 {
		return hostIDs
	}
	for i := range accounts {
		if email := strings.ToLower(strings.TrimSpace(accounts[i].Profile.Email)); email != "" && emailSet[email] {
			hostIDs[accounts[i].ID] = true
		}
	}
	return hostIDs
}

func isAccountEligiblePoolMember(
	account model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	excludedMap map[string]bool,
) bool {
	if excludedMap[account.ID] {
		return false
	}
	account.HasUsableCredential = pool.HasUsableCredential(account)
	account.HasRefreshToken = strings.TrimSpace(account.Tokens.RefreshToken) != ""
	snap := quotas[account.ID]
	return EligibleMember(account, &snap)
}

// EligibleMember 只接受已按真实凭据计算可用性标记的账号，供服务守卫和界面预览共用。
func EligibleMember(account model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	if account.Disabled || !account.HasUsableCredential || account.IsSuspended() ||
		account.Status == model.AccountStatusExpired || account.Status == model.AccountStatusError {
		return false
	}
	if snap == nil {
		return true
	}
	if snap.IsForbidden {
		return false
	}
	if !snap.IsError || snap.ErrorMessage == nil {
		return true
	}
	if account.HasRefreshToken {
		return !model.IsPermanentTokenRefreshMessage(*snap.ErrorMessage)
	}
	return !pool.CredentialExpired(account, snap)
}

// RoutingStrategyName 只读调度开关和运行时策略，概览无需遍历账号池。
func (s *Coordinator) RoutingStrategyName() string {
	var lang string
	if s != nil && s.Config != nil {
		snap := s.Config.ReadOnlySnapshot()
		lang = snap.Language
		if !snap.AccountPoolRelayConfig.Enabled {
			return model.SchedulingDisabledLabel(lang)
		}
	}
	if s != nil && s.Pool != nil {
		switch strategy := s.Pool.GetStrategy(); strategy {
		case model.StrategyResetFirst, model.StrategyFailoverRelay, model.StrategyStickySession, model.StrategyRoundRobin:
			return model.SelectionStrategyLabel(strategy, lang)
		}
	}
	return model.SelectionStrategyLabel(model.StrategyFailoverRelay, lang)
}

// CurrentStatus 从同一份账号快照统计总数和可调度成员，关闭调度时仍展示禁用原因。
func (s *Coordinator) CurrentStatus() Status {
	if s == nil || s.Accounts == nil {
		return Status{}
	}
	accounts := s.Accounts.AccountsSnapshotReadOnly()
	cfg := s.Config.ReadOnlySnapshot()
	if cfg == nil {
		return Status{AccountCount: len(accounts)}
	}
	return s.evaluate(accounts, cfg.AccountPoolRelayConfig)
}

func (s *Coordinator) evaluate(accounts []model.AccountInfo, relay model.AccountPoolRelayConfig) Status {
	quotas := s.Accounts.QuotasSnapshotReadOnly()
	normalizedExcluded := model.NormalizeRelayExcludedAccountIDs(relay.ExcludedAccountIDs, accounts)
	excludedMap := make(map[string]bool, len(normalizedExcluded))
	for _, id := range normalizedExcluded {
		excludedMap[id] = true
	}

	status := Status{AccountCount: len(accounts)}
	var onlyID string
	for _, acc := range accounts {
		if isAccountEligiblePoolMember(acc, quotas, excludedMap) {
			status.PoolMemberCount++
			onlyID = acc.ID
		}
	}
	switch {
	case len(accounts) == 0:
		status.DisableReason = DisabledNoAccounts
	case len(accounts) < 2:
		status.DisableReason = DisabledSingleAccount
	case status.PoolMemberCount == 0:
		status.DisableReason = DisabledEmptyPool
	case status.PoolMemberCount == 1:
		hostIDs := s.CurrentHostAccountIDs(accounts)
		if hostIDs[onlyID] {
			status.DisableReason = DisabledHostOnlyPool
		}
	}
	return status
}

func (s *Coordinator) Validate(accounts []model.AccountInfo, relay model.AccountPoolRelayConfig) error {
	normalized, err := model.NormalizeAccountPoolRelayConfig(relay)
	if err != nil {
		return err
	}
	normalized = model.NormalizeRelayConfigWithAccounts(normalized, accounts)
	if !normalized.Enabled {
		return nil
	}
	if s.Accounts == nil {
		return nil
	}
	status := s.evaluate(accounts, normalized)
	switch status.DisableReason {
	case DisabledNoAccounts, DisabledSingleAccount:
		return ErrRelayRequiresMultipleAccounts
	case DisabledEmptyPool:
		return ErrRelayPoolEmpty
	case DisabledHostOnlyPool:
		return ErrRelayHostOnlyPool
	default:
		return nil
	}
}

// SetRelayConfig 按读取时的配置版本更新调度策略，拒绝覆盖已提交的新配置。
func (s *Coordinator) SetRelayConfig(config model.AccountPoolRelayConfig, expectedRevision int64) error {
	if _, err := s.Update(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		if expectedRevision != cfg.ConfigRevision {
			return fmt.Errorf("%w (配置已更新，请重新加载后再保存)", ErrConfigConflict)
		}
		if err := s.Validate(accounts, config); err != nil {
			return err
		}
		cfg.AccountPoolRelayConfig = config
		return nil
	}); err != nil {
		return err
	}
	s.Apply()
	return nil
}

// Enforce 当总账号不足、账号池为空或仅包含当前宿主自己时，自动关闭账号调度并清理代跑绑定。
func (s *Coordinator) Enforce() {
	if s == nil || s.Config == nil || s.Accounts == nil {
		return
	}
	disabledByGuard := false
	if _, err := s.Update(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		if !cfg.AccountPoolRelayConfig.Enabled {
			return errRelayGuardNoChange
		}
		status := s.evaluate(accounts, cfg.AccountPoolRelayConfig)
		if status.DisableReason == "" {
			return errRelayGuardNoChange
		}
		cfg.AccountPoolRelayConfig.Enabled = false
		disabledByGuard = true
		return nil
	}); err != nil && !errors.Is(err, errRelayGuardNoChange) {
		log.Printf("[RelayGuard] 自动关闭调度失败: %v", err)
		return
	}
	if disabledByGuard {
		s.Apply()
	}
}

func (s *Coordinator) Apply() {
	if s.Pool != nil {
		s.Pool.SetStrategy(s.Config.GetRelayConfig().Strategy)
		s.Pool.CheckAndRestoreHostRelay()
	}
	if s.Poller != nil {
		s.Poller.Wake()
	}
	if s.Emit != nil {
		s.Emit()
	}
}
