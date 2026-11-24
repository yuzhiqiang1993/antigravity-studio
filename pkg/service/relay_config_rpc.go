package service

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

const (
	relayDisableReasonNoAccounts    = "no_accounts"
	relayDisableReasonSingleAccount = "single_account"
	relayDisableReasonEmptyPool     = "empty_pool"
	relayDisableReasonHostOnlyPool  = "host_only_pool"
)

type relayPoolStatus struct {
	TotalCount      int
	PoolMemberCount int
	DisableReason   string
}

var ErrConfigConflict = errors.New("configuration changed; reload before saving")
var ErrRelayRequiresMultipleAccounts = errors.New("账号池至少需要 2 个账号才能开启账号调度，请先新增账号")
var ErrRelayPoolEmpty = errors.New("账号池中暂无可用账号，请至少保留有效账号或新增账号后再开启调度")
var ErrRelayHostOnlyPool = errors.New("账号池中只有当前宿主自己的账号，请再保留或新增至少 1 个其他账号后再开启调度")
var ErrModelDispatchRequiresRules = errors.New("开启「模型优先账号」前，请至少为 1 个模型配置优先账号")
var errRelayGuardNoChange = errors.New("relay guard no change")

func resolveCurrentHostAccountIDs(s *StudioService, accounts []model.AccountInfo) map[string]bool {
	hostIDs := make(map[string]bool, 4)
	if s.hostAccountSync != nil {
		emails := s.hostAccountSync.ActiveHostEmails()
		emailSet := make(map[string]bool, len(emails))
		for _, raw := range emails {
			if normalized := strings.ToLower(strings.TrimSpace(raw)); normalized != "" {
				emailSet[normalized] = true
			}
		}
		if len(emailSet) > 0 {
			for i := range accounts {
				if email := strings.ToLower(strings.TrimSpace(accounts[i].Profile.Email)); email != "" && emailSet[email] {
					hostIDs[accounts[i].ID] = true
				}
			}
			return hostIDs
		}
	}
	for i := range accounts {
		if accounts[i].IsActive && accounts[i].Status != model.AccountStatusError && accounts[i].Status != model.AccountStatusExpired {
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
	if account.Status == model.AccountStatusExpired || account.Status == model.AccountStatusError || account.IsSuspended() {
		return false
	}
	if !pool.HasUsableCredential(account) {
		return false
	}
	if quotas != nil {
		if snap, ok := quotas[account.ID]; ok {
			if snap.IsForbidden {
				return false
			}
			if snap.IsError && isPermanentCredentialSnapshotFailure(account, snap) {
				return false
			}
		}
	}
	return true
}

func isPermanentCredentialSnapshotFailure(account model.AccountInfo, snap model.AccountQuotaSnapshot) bool {
	if strings.TrimSpace(account.Tokens.RefreshToken) == "" {
		return pool.CredentialExpired(account, &snap)
	}
	if snap.ErrorMessage == nil {
		return false
	}
	return model.IsPermanentTokenRefreshError(errors.New(*snap.ErrorMessage))
}

func evaluateRelayPoolStatus(
	s *StudioService,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	relay model.AccountPoolRelayConfig,
) relayPoolStatus {
	normalizedExcluded := model.NormalizeRelayExcludedAccountIDs(relay.ExcludedAccountIDs, accounts)
	excludedMap := make(map[string]bool, len(normalizedExcluded))
	for _, id := range normalizedExcluded {
		excludedMap[id] = true
	}

	var members []model.AccountInfo
	for _, acc := range accounts {
		if isAccountEligiblePoolMember(acc, quotas, excludedMap) {
			members = append(members, acc)
		}
	}

	status := relayPoolStatus{
		TotalCount:      len(accounts),
		PoolMemberCount: len(members),
	}
	switch {
	case len(accounts) == 0:
		status.DisableReason = relayDisableReasonNoAccounts
	case len(accounts) < 2:
		status.DisableReason = relayDisableReasonSingleAccount
	case len(members) == 0:
		status.DisableReason = relayDisableReasonEmptyPool
	case len(members) == 1:
		hostIDs := resolveCurrentHostAccountIDs(s, accounts)
		if hostIDs[members[0].ID] {
			status.DisableReason = relayDisableReasonHostOnlyPool
		}
	}
	return status
}

func validateRelayConfigWithAccounts(s *StudioService, accounts []model.AccountInfo, relay model.AccountPoolRelayConfig) error {
	normalized, err := model.NormalizeAccountPoolRelayConfig(relay)
	if err != nil {
		return err
	}
	normalized = model.NormalizeRelayConfigWithAccounts(normalized, accounts)
	if !normalized.Enabled {
		return nil
	}
	if normalized.ModelDispatchEnabled && !normalized.HasModelDispatchRules() {
		return ErrModelDispatchRequiresRules
	}
	if s.accountStore == nil {
		return nil
	}
	status := evaluateRelayPoolStatus(s, accounts, s.accountStore.GetQuotas(), normalized)
	switch status.DisableReason {
	case relayDisableReasonNoAccounts, relayDisableReasonSingleAccount:
		return ErrRelayRequiresMultipleAccounts
	case relayDisableReasonEmptyPool:
		return ErrRelayPoolEmpty
	case relayDisableReasonHostOnlyPool:
		return ErrRelayHostOnlyPool
	default:
		return nil
	}
}

// SetRelayConfig 按读取时的配置版本更新调度策略，拒绝覆盖已提交的新配置。
func (s *StudioService) SetRelayConfig(config model.AccountPoolRelayConfig, expectedRevision int64) error {
	if _, err := s.updateConfigWithAccounts(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		if expectedRevision != cfg.ConfigRevision {
			return fmt.Errorf("%w (配置已更新，请重新加载后再保存)", ErrConfigConflict)
		}
		if err := validateRelayConfigWithAccounts(s, accounts, config); err != nil {
			return err
		}
		cfg.AccountPoolRelayConfig = config
		return nil
	}); err != nil {
		return err
	}
	s.applyRelayConfig()
	return nil
}

// enforceRelayAccountCountGuard 当总账号不足、账号池为空或仅包含当前宿主自己时，自动关闭账号调度并清理代跑绑定。
func (s *StudioService) enforceRelayAccountCountGuard() {
	if s == nil || s.configStore == nil || s.accountStore == nil {
		return
	}
	disabledByGuard := false
	if _, err := s.updateConfigWithAccounts(func(cfg *model.AppConfig, accounts []model.AccountInfo) error {
		if !cfg.AccountPoolRelayConfig.Enabled {
			return errRelayGuardNoChange
		}
		status := evaluateRelayPoolStatus(s, accounts, s.accountStore.GetQuotas(), cfg.AccountPoolRelayConfig)
		emptyModelDispatch := cfg.AccountPoolRelayConfig.ModelDispatchEnabled && !cfg.AccountPoolRelayConfig.HasModelDispatchRules()
		if status.DisableReason == "" && !emptyModelDispatch {
			return errRelayGuardNoChange
		}
		if status.DisableReason != "" {
			cfg.AccountPoolRelayConfig.Enabled = false
		}
		if emptyModelDispatch {
			cfg.AccountPoolRelayConfig.ModelDispatchEnabled = false
		}
		disabledByGuard = true
		return nil
	}); err != nil && !errors.Is(err, errRelayGuardNoChange) {
		log.Printf("[RelayGuard] 自动关闭调度失败: %v", err)
		return
	}
	if disabledByGuard {
		s.applyRelayConfig()
	}
}

func (s *StudioService) applyRelayConfig() {
	if s.accountPool != nil {
		s.accountPool.SetStrategy(s.configStore.Get().AccountPoolRelayConfig.Strategy)
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Wake()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountPoolServingChanged()
	}
}
