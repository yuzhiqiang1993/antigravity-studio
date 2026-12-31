package accountmgr

import (
	"fmt"
	"strings"

	hostaccount "github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// ForIPC 从真实凭据计算可用性，再清空 Token；不修改仓储或调用方持有的账号。
func ForIPC(account model.AccountInfo) model.AccountInfo {
	account.HasUsableCredential = pool.HasUsableCredential(account)
	account.HasRefreshToken = strings.TrimSpace(account.Tokens.RefreshToken) != ""
	account.NeedsAICodeReauth = hostaccount.NeedsAICodeReauth(account)
	account.Tokens = model.OAuthTokens{}
	return account
}

func ListForIPC(accounts []model.AccountInfo) []model.AccountInfo {
	projected := make([]model.AccountInfo, len(accounts))
	for i, account := range accounts {
		projected[i] = store.SnapshotAccount(ForIPC(account))
	}
	return projected
}

// GetTopRelayBackupAccounts 返回模型或模型族的接力候选预览，不修改配置或服务绑定。
func (s *Service) GetTopRelayBackupAccounts(hostAccountID string, modelID string) []model.AccountInfo {
	if s.Pool == nil {
		return []model.AccountInfo{}
	}
	return ListForIPC(s.Pool.GetTopRelayBackupAccounts(hostAccountID, modelID))
}

// GetActiveRelayAssignments 获取当前活跃的代跑接力绑定清单
// 结果附带宿主让位原因，供账号卡片区分“官方限流 / 额度告急 / 待命中”。
func (s *Service) GetActiveRelayAssignments() []model.RelayServingAssignment {
	if s.Pool == nil {
		return []model.RelayServingAssignment{}
	}
	return s.Pool.AnnotateSuspendedReasons(s.Pool.GetActiveRelayAssignments())
}

// GetAccountPoolCooldownScopes 返回各账号当前因 429 限流冷却、配额版本锁或断路器熔断而不可用的作用域映射。
func (s *Service) GetAccountPoolCooldownScopes() map[string][]string {
	if s.Pool == nil {
		return map[string][]string{}
	}
	return s.Pool.GetCooldownScopesByAccount()
}

func (s *Service) emitMutation() {
	s.EnforceRelay()
	s.emitStoreChanged()
}

// AccountsChanged 在导入或恢复整批账号后清理失效的专属代理，再通知调度与界面。
func (s *Service) AccountsChanged() {
	s.pruneClients()
	s.emitMutation()
}

// SaveAccount 新增或更新账号
func (s *Service) SaveAccount(acc model.AccountInfo) error {
	if err := s.Accounts.SaveAccount(acc); err != nil {
		return err
	}
	s.Sync.ClearAccountTombstones(acc.Profile.Email)
	s.AccountsChanged()
	return nil
}

func (s *Service) pruneClients() {
	if s == nil || s.Clients == nil || s.Accounts == nil {
		return
	}
	s.Clients.PruneUnusedProxyClients(s.Accounts.AccountsSnapshotReadOnly())
}

// DeleteAccount 删除指定账号
func (s *Service) DeleteAccount(id string) error {
	return s.DeleteAccountIfCurrent(id, nil)
}

func (s *Service) DeleteAccountIfCurrent(id string, expected *store.AccountTarget) error {
	removed, err := s.Accounts.DeleteAccountIfCurrent(id, expected)
	if err != nil {
		return err
	}
	if removed != nil {
		s.afterRemoval([]store.AccountTarget{*removed})
	}
	return nil
}

func (s *Service) afterRemoval(removed []store.AccountTarget) {
	if len(removed) == 0 {
		return
	}
	ids := make([]string, 0, len(removed))
	emails := make([]string, 0, len(removed))
	for _, target := range removed {
		ids = append(ids, target.ID)
		if target.Email != "" {
			emails = append(emails, target.Email)
		}
	}
	if s.UnbindAccountBrowser != nil {
		s.UnbindAccountBrowser(ids...)
	}
	s.Sync.RecordAccountDeletions(emails...)
	s.AccountsChanged()
}

// SetPrimaryAccount 设为主账号
func (s *Service) SetPrimaryAccount(id string) error {
	if err := s.Accounts.SetPrimaryAccount(id); err != nil {
		return err
	}
	if s.Pool != nil {
		s.Pool.ClearCooldown(id)
		s.Pool.CheckAndRestoreHostRelay()
	}
	s.emitMutation()
	return nil
}

func (s *Service) emitStoreChanged() {
	if s.Events != nil && s.Accounts != nil {
		s.Events.NotifyAccountListChanged()
		s.Events.EmitAccountPoolServingChanged()
	}
}

func (s *Service) afterEdit(err error) error {
	if err == nil {
		s.emitStoreChanged()
	}
	return err
}

// SetAccountDisabled 在本机落盘后重算调度和轮询，不会自动开启已关闭的调度。
func (s *Service) SetAccountDisabled(id string, disabled bool) error {
	if err := s.Accounts.SetAccountDisabled(id, disabled); err != nil {
		return err
	}
	s.availabilityChanged([]string{id}, disabled)
	return nil
}

func (s *Service) SetConfirmedAccountsDisabled(targets []store.AccountTarget, disabled bool) (store.AvailabilityChange, error) {
	change, err := s.Accounts.SetConfirmedAccountsDisabled(targets, disabled)
	if err == nil {
		s.availabilityChanged(change.IDs(), disabled)
	}
	return change, err
}

func (s *Service) UndoAccountDisable(change store.AvailabilityChange) (int, error) {
	reverted, err := s.Accounts.UndoAccountDisable(change)
	if err != nil {
		return 0, err
	}
	ids := reverted.IDs()
	s.availabilityChanged(ids, false)
	return len(ids), nil
}

func (s *Service) availabilityChanged(ids []string, disabled bool) {
	if len(ids) == 0 {
		return
	}
	if s.Pool != nil {
		s.Pool.AccountsAvailabilityChanged(ids, disabled)
	}
	s.EnforceRelay()
	if s.RefreshScheduling != nil {
		s.RefreshScheduling()
	}
	if s.Quotas != nil {
		s.Quotas.EmitQuotaRefreshState(ids[0])
	}
	s.emitStoreChanged()
}

// TogglePinAccount 切换账号的置顶状态
func (s *Service) TogglePinAccount(id string) error {
	return s.afterEdit(s.Accounts.TogglePinAccount(id))
}

// CleanInvalidAccounts 清理所有错误或过期的失效账号
func (s *Service) CleanInvalidAccounts() (int, error) {
	return s.CleanInvalidAccountsIn(nil)
}

func (s *Service) CleanInvalidAccountsIn(confirmed map[string]string) (int, error) {
	removed, err := s.Accounts.CleanInvalidAccountTargets(confirmed)
	if err != nil {
		return 0, err
	}
	s.afterRemoval(removed)
	return len(removed), nil
}

// GetCustomTags 获取全局自定义分类标签列表
func (s *Service) GetCustomTags() []string {
	if s.Accounts == nil {
		return []string{}
	}
	return s.Accounts.GetCustomTags()
}

// GetSuppressedHostSyncEmails 获取用户主动删除后暂停宿主自动同步的邮箱列表
func (s *Service) GetSuppressedHostSyncEmails() []string {
	if s.Accounts == nil {
		return []string{}
	}
	return s.Accounts.GetSuppressedHostSyncEmails()
}

// CreateCustomTag 创建全局自定义分类标签
func (s *Service) CreateCustomTag(tag string) error {
	return s.afterEdit(s.Accounts.CreateCustomTag(tag))
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *Service) RenameCustomTag(oldTag, newTag string) error {
	return s.afterEdit(s.Accounts.RenameCustomTag(oldTag, newTag))
}

// DeleteCustomTag 删除全局自定义分类标签并级联移除
func (s *Service) DeleteCustomTag(tag string) error {
	return s.afterEdit(s.Accounts.DeleteCustomTag(tag))
}

// UpdateMetadata 辅助控制面按指定字段修改账号，保留各项更新原有的通知与调度行为。
func (s *Service) UpdateMetadata(acc model.AccountInfo, primary, pin, disabled *bool, tags *[]string, note, tier *string) error {
	if primary != nil && !*primary {
		return fmt.Errorf("请选择另一个账号设为主号")
	}
	if tier != nil {
		if _, ok := model.NormalizeUltraTier(*tier); !ok {
			return fmt.Errorf("Ultra 档位仅支持 5x、20x 或空串")
		}
	}
	if primary != nil && !acc.IsActive {
		if err := s.SetPrimaryAccount(acc.ID); err != nil {
			return err
		}
	}
	if pin != nil {
		changed, err := s.Accounts.SetAccountPinned(acc.ID, acc.Profile.Email, *pin)
		if err != nil {
			return err
		}
		if changed {
			s.emitStoreChanged()
		}
	}
	if disabled != nil && acc.Disabled != *disabled {
		if err := s.SetAccountDisabled(acc.ID, *disabled); err != nil {
			return err
		}
	}
	if tags != nil || note != nil {
		if err := s.afterEdit(s.Accounts.PatchAccountLabels(acc.ID, acc.Profile.Email, tags, note)); err != nil {
			return err
		}
	}
	if tier != nil {
		if err := s.UpdateAccountUltraTier(acc.ID, *tier); err != nil {
			return err
		}
	}
	return nil
}

// BatchUpdateAccountTags 整批提交成功后仅通知一次，未修改的账号不计入成功数。
func (s *Service) BatchUpdateAccountTags(confirmed map[string]string, tags []string, remove bool) (int, error) {
	changed, err := s.Accounts.BatchUpdateAccountTags(confirmed, tags, remove)
	if err == nil && changed > 0 {
		s.emitStoreChanged()
	}
	return changed, err
}

// UpdateAccountTags 更新账号标签与备注
func (s *Service) UpdateAccountTags(id string, tags []string, note string) error {
	return s.afterEdit(s.Accounts.UpdateAccountTags(id, tags, note))
}

// UpdateAccountNote 单独更新账号自定义备注（空串清除），保留既有标签不变
func (s *Service) UpdateAccountNote(id string, note string) error {
	return s.afterEdit(s.Accounts.UpdateAccountNote(id, note))
}

func (s *Service) UpdateConfirmedAccountNote(id, email, expected, next string, tags []string) error {
	return s.afterEdit(s.Accounts.UpdateConfirmedAccountNote(id, email, expected, next, tags))
}

// UpdateAccountUltraTier 更新账号的 Ultra 倍率档位标记（"5x" | "20x" | ""，空串恢复自动识别）
func (s *Service) UpdateAccountUltraTier(id string, ultraTier string) error {
	return s.afterEdit(s.Accounts.UpdateAccountUltraTier(id, ultraTier))
}

// UpdateAccountProxyConfig 更新单个账号的专属出站代理配置
func (s *Service) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	return s.UpdateAccountProxyConfigIfCurrent(id, proxyConfig, nil)
}

func (s *Service) UpdateAccountProxyConfigIfCurrent(id string, proxyConfig *model.AccountProxyConfig, before *model.AccountInfo) error {
	normalized, err := network.NormalizeAccountProxyConfig(proxyConfig, s.GatewayPort())
	if err != nil {
		return err
	}
	if err := s.Accounts.UpdateAccountProxyConfigIfCurrent(id, normalized, before); err != nil {
		return err
	}
	if s.Pool != nil {
		s.Pool.ClearProxyRisk(id)
	}
	s.pruneClients()
	s.emitStoreChanged()
	return nil
}
