package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type AccountStore struct {
	mu sync.RWMutex
	// accountWriteMu 串行化账号落盘与写操作：并发保存或导入时保证写盘顺序，
	// 并在 WriteFileAtomically 期间释放 s.mu，避免阻塞 GetAccounts() 等并发只读调用。
	accountWriteMu sync.Mutex
	// quotaWriteMu 串行化配额快照落盘：并发刷新（如 QuotaPoller 多协程）时
	// 避免多个 goroutine 同时写 quotas.v1.json 造成内容互相覆盖。
	quotaWriteMu          sync.Mutex
	paths                 *AppDataPaths
	accountPath           string
	quotaPath             string
	quotaVersion          int
	accounts              []model.AccountInfo
	activeAccountID       string
	customTags            []string
	quotas                map[string]model.AccountQuotaSnapshot
	requiresInvalidBackup bool
	pendingNormalization  bool
}

// NewAccountStore 初始化账号与配额存储仓储
func NewAccountStore(paths ...*AppDataPaths) (*AccountStore, error) {
	p := NewAppDataPaths()
	if len(paths) > 0 && paths[0] != nil {
		p = paths[0]
	}

	appDir := p.RootDir()
	if err := os.MkdirAll(appDir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create app data dir: %w", err)
	}

	as := &AccountStore{
		paths:        p,
		accountPath:  p.AccountsFile(),
		quotaPath:    p.QuotasFile(),
		quotaVersion: 1,
		quotas:       make(map[string]model.AccountQuotaSnapshot),
		customTags:   []string{},
	}

	// 尝试加载账号，若解析损坏则自动执行容灾备份，严禁空覆盖
	if err := as.loadAccounts(); err != nil && !os.IsNotExist(err) {
		// 返回错误给调用方，保留案发现场
		return nil, err
	}
	_ = as.loadQuotas()

	return as, nil
}

func (s *AccountStore) loadAccounts() error {
	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	if _, err := os.Lstat(s.accountPath); os.IsNotExist(err) {
		s.mu.Lock()
		s.accounts = []model.AccountInfo{}
		s.activeAccountID = ""
		s.customTags = []string{}
		s.mu.Unlock()
		return nil
	}

	data, err := os.ReadFile(s.accountPath)
	if err != nil {
		return fmt.Errorf("failed to read accounts.v1.json: %w", err)
	}

	var accData model.AccountStoreFile
	if err := json.Unmarshal(data, &accData); err != nil {
		s.mu.Lock()
		s.requiresInvalidBackup = true
		s.mu.Unlock()
		// 立即创建 .invalid.<UUID> 备份留存案发现场
		backupFile := fmt.Sprintf("%s.invalid.%s", s.accountPath, uuid.New().String())
		_ = WriteFileAtomically(backupFile, data, true)
		return fmt.Errorf("accounts.v1.json corrupted, backed up to %s: %w", backupFile, err)
	}

	accounts := accData.Accounts
	activeAccountID := accData.ActiveAccountID
	customTags := accData.CustomTags
	if customTags == nil {
		customTags = []string{}
	}

	activeIndex := -1
	needsNormalize := false
	for i := range accounts {
		if accounts[i].ID == activeAccountID || accounts[i].IsActive {
			if activeIndex < 0 {
				activeIndex = i
			} else {
				needsNormalize = true
			}
		}
	}
	if activeIndex < 0 && len(accounts) > 0 {
		activeIndex = 0
	}
	if activeIndex >= 0 {
		if activeAccountID != accounts[activeIndex].ID {
			needsNormalize = true
		}
		activeAccountID = accounts[activeIndex].ID
		for i := range accounts {
			if accounts[i].IsActive != (i == activeIndex) {
				needsNormalize = true
			}
			accounts[i].IsActive = i == activeIndex
		}
	} else {
		needsNormalize = len(accounts) > 0
		activeAccountID = ""
	}

	s.mu.Lock()
	s.accounts = snapshotAccountList(accounts)
	s.activeAccountID = activeAccountID
	s.customTags = customTags
	if needsNormalize {
		s.pendingNormalization = true
	}
	s.mu.Unlock()

	if needsNormalize {
		_ = s.persistAccountsLocked(accounts, activeAccountID, customTags)
	}
	return nil
}

func (s *AccountStore) loadQuotas() error {
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()

	if _, err := os.Lstat(s.quotaPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(s.quotaPath)
	if err != nil {
		return err
	}
	var qData model.QuotasData
	if err := json.Unmarshal(data, &qData); err != nil {
		return fmt.Errorf("failed to parse quotas.v1.json: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotaVersion = qData.Version
	s.quotas = qData.Snapshots
	if s.quotas == nil {
		s.quotas = make(map[string]model.AccountQuotaSnapshot)
	}
	return nil
}

// GetAccounts 返回独立快照，调用方修改可变字段不会影响仓储状态。
func (s *AccountStore) GetAccounts() []model.AccountInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return snapshotAccountList(s.accounts)
}

// GetAccountByEmail 按邮箱查找首个账号并返回独立快照，未找到时返回 nil。
func (s *AccountStore) GetAccountByEmail(email string) *model.AccountInfo {
	email = strings.TrimSpace(email)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.accounts {
		if strings.EqualFold(strings.TrimSpace(s.accounts[i].Profile.Email), email) {
			account := snapshotAccount(s.accounts[i])
			return &account
		}
	}
	return nil
}

func snapshotAccount(account model.AccountInfo) model.AccountInfo {
	cloneString := func(value *string) *string {
		if value == nil {
			return nil
		}
		copy := *value
		return &copy
	}
	account.Tokens.IDToken = cloneString(account.Tokens.IDToken)
	account.Profile.PlanName = cloneString(account.Profile.PlanName)
	account.LastErrorMessage = cloneString(account.LastErrorMessage)
	account.CustomNote = cloneString(account.CustomNote)
	account.Tags = slices.Clone(account.Tags)
	if account.ProxyConfig != nil {
		proxy := *account.ProxyConfig
		proxy.Username = cloneString(proxy.Username)
		proxy.Password = cloneString(proxy.Password)
		account.ProxyConfig = &proxy
	}
	return account
}

func snapshotAccountList(accounts []model.AccountInfo) []model.AccountInfo {
	result := make([]model.AccountInfo, len(accounts))
	for i := range accounts {
		result[i] = snapshotAccount(accounts[i])
	}
	return result
}

// GetActiveAccountID 获取当前激活的主账号 ID
func (s *AccountStore) GetActiveAccountID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activeAccountID
}

// SetActiveAccountID 设置当前激活的主账号 ID 并保存
func (s *AccountStore) SetActiveAccountID(id string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		found := false
		for _, account := range accounts {
			if account.ID == id || strings.EqualFold(strings.TrimSpace(account.Profile.Email), strings.TrimSpace(id)) {
				id = account.ID
				found = true
				break
			}
		}
		if !found && id != "" {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}

		for i := range accounts {
			accounts[i].IsActive = accounts[i].ID == id
		}
		return accounts, id, customTags, true, nil
	})
}

// GetCustomTags 获取用户自定义分类标签
func (s *AccountStore) GetCustomTags() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tags := make([]string, len(s.customTags))
	copy(tags, s.customTags)
	return tags
}

// SetCustomTags 更新用户自定义标签
func (s *AccountStore) SetCustomTags(tags []string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, _ []string) ([]model.AccountInfo, string, []string, bool, error) {
		newTags := make([]string, 0, len(tags))
		seen := make(map[string]bool, len(tags))
		for _, tag := range tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			newTags = append(newTags, tag)
		}
		return accounts, activeID, newTags, true, nil
	})
}

// UpdateAccountTags 原子更新账号标签/备注，并把新标签并入全局标签库。
func (s *AccountStore) UpdateAccountTags(id string, tags []string, note string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		index := -1
		for i := range accounts {
			if accounts[i].ID == id || strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), strings.TrimSpace(id)) {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}

		cleanedTags := make([]string, 0, len(tags))
		seen := make(map[string]bool, len(tags))
		for _, tag := range tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			cleanedTags = append(cleanedTags, tag)
		}
		accounts[index].Tags = cleanedTags
		trimmedNote := strings.TrimSpace(note)
		if trimmedNote == "" {
			accounts[index].CustomNote = nil
		} else {
			accounts[index].CustomNote = &trimmedNote
		}

		mergedTags := make([]string, 0, len(customTags)+len(cleanedTags))
		globalSeen := make(map[string]bool, len(customTags)+len(cleanedTags))
		for _, tag := range append(append([]string{}, customTags...), cleanedTags...) {
			tag = strings.TrimSpace(tag)
			if tag == "" || globalSeen[tag] {
				continue
			}
			globalSeen[tag] = true
			mergedTags = append(mergedTags, tag)
		}
		return accounts, activeID, mergedTags, true, nil
	})
}

// GetQuotas 获取配额映射副本
func (s *AccountStore) GetQuotas() map[string]model.AccountQuotaSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]model.AccountQuotaSnapshot, len(s.quotas))
	for k, v := range s.quotas {
		result[k] = v
	}
	return result
}

// GetQuotaSnapshot 获取单个配额快照的浅值副本；嵌套切片与指针与 GetQuotas 一致，仅供只读。
func (s *AccountStore) GetQuotaSnapshot(accountID string) (model.AccountQuotaSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, ok := s.quotas[accountID]
	return snapshot, ok
}

// writeAccountsFileOnlyLocked 仅完成容灾备份、序列化与原子写盘，不向内存发布状态。
// 调用方必须持有 s.accountWriteMu；I/O 期间不持有 s.mu，避免阻塞 GetAccounts() 等并发只读调用。
func (s *AccountStore) writeAccountsFileOnlyLocked(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, error) {
	s.mu.RLock()
	needsBackup := s.requiresInvalidBackup
	s.mu.RUnlock()

	if needsBackup {
		if raw, err := os.ReadFile(s.accountPath); err == nil {
			backupFile := fmt.Sprintf("%s.invalid.%s", s.accountPath, uuid.New().String())
			_ = WriteFileAtomically(backupFile, raw, true)
		}
		s.mu.Lock()
		s.requiresInvalidBackup = false
		s.mu.Unlock()
	}

	accountsSnap := snapshotAccountList(accounts)
	accData := model.AccountStoreFile{
		Version:         1,
		Accounts:        accountsSnap,
		ActiveAccountID: activeID,
		CustomTags:      append([]string{}, customTags...),
	}
	if accData.CustomTags == nil {
		accData.CustomTags = []string{}
	}

	data, err := json.MarshalIndent(accData, "", "    ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal accounts data: %w", err)
	}

	if err := WriteFileAtomically(s.accountPath, data, true); err != nil {
		return nil, fmt.Errorf("failed to atomically write accounts file: %w", err)
	}
	return accountsSnap, nil
}

// persistAccountsLocked 先原子落盘，再在极短写锁内提交内存状态。
// 调用方必须已持有 s.accountWriteMu，且不得持有 s.mu。
func (s *AccountStore) persistAccountsLocked(accounts []model.AccountInfo, activeID string, customTags []string) error {
	accountsSnap, err := s.writeAccountsFileOnlyLocked(accounts, activeID, customTags)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.accounts = accountsSnap
	s.activeAccountID = activeID
	if customTags == nil {
		s.customTags = []string{}
	} else {
		s.customTags = append([]string{}, customTags...)
	}
	s.pendingNormalization = false
	s.mu.Unlock()
	return nil
}

// mutateAccounts 严格按 accountWriteMu -> s.mu 锁序执行 RMW 账号变更：
// 在 s.mu.RLock() 下克隆草稿并在纯内存副本上计算新状态，落盘成功前绝不改写内存字段。
func (s *AccountStore) mutateAccounts(fn func(accounts []model.AccountInfo, activeID string, customTags []string) (nextAccounts []model.AccountInfo, nextActiveID string, nextCustomTags []string, persist bool, err error)) error {
	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	s.mu.RLock()
	draftAccounts := snapshotAccountList(s.accounts)
	draftActiveID := s.activeAccountID
	draftCustomTags := append([]string{}, s.customTags...)
	s.mu.RUnlock()

	nextAccounts, nextActiveID, nextCustomTags, persist, err := fn(draftAccounts, draftActiveID, draftCustomTags)
	if err != nil {
		return err
	}
	if !persist {
		return nil
	}
	return s.persistAccountsLocked(nextAccounts, nextActiveID, nextCustomTags)
}

// SaveAccounts 保存账号列表，并完整保留 activeAccountId 与 customTags
func (s *AccountStore) SaveAccounts(accounts []model.AccountInfo) error {
	return s.mutateAccounts(func(_ []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		activeIndex := -1
		for i := range accounts {
			if accounts[i].ID == activeID || accounts[i].IsActive {
				if activeIndex < 0 {
					activeIndex = i
				}
			}
		}
		if activeIndex < 0 && len(accounts) > 0 {
			activeIndex = 0
		}
		nextActiveID := ""
		if activeIndex >= 0 {
			nextActiveID = accounts[activeIndex].ID
			for i := range accounts {
				accounts[i].IsActive = i == activeIndex
			}
		}
		return snapshotAccountList(accounts), nextActiveID, customTags, true, nil
	})
}

// SaveAccount 新增或更新单个账号（全程持锁执行 RMW 与持久化）。
//
// 对齐 Kotlin AccountStore.saveAccount：
//   - 按**邮箱**（忽略大小写）匹配已有账号，而不是按 ID；
//   - 匹配到已有账号时保留其原始 ID，避免同一邮箱因 ID 算法变化产生重复账号；
//   - 邮箱相同但 ID 不同的记录视为同一账号，不会新增。
func (s *AccountStore) SaveAccount(acc model.AccountInfo) error {
	return s.saveAccountWithMode(acc, false)
}

// ImportAuthenticatedAccount 导入认证换票结果（authenticationImport = true）。
// 保护本地用户维护的备注、标签、代理与排序，仅合并有效凭据与最新资料。
func (s *AccountStore) ImportAuthenticatedAccount(acc model.AccountInfo) error {
	return s.saveAccountWithMode(acc, true)
}

func (s *AccountStore) saveAccountWithMode(acc model.AccountInfo, authenticationImport bool) error {
	if !model.IsValidAccount(acc) {
		return fmt.Errorf("账号数据不完整或邮箱无效，禁止保存: %s", acc.Profile.Email)
	}

	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	s.mu.RLock()
	oldAccounts := snapshotAccountList(s.accounts)
	oldActive := s.activeAccountID
	customTags := append([]string{}, s.customTags...)
	requiresBackup := s.requiresInvalidBackup
	pendingNorm := s.pendingNormalization
	s.mu.RUnlock()

	accounts := snapshotAccountList(oldAccounts)
	email := strings.TrimSpace(acc.Profile.Email)
	existingIndex := -1
	conflictingID := false
	for i, a := range accounts {
		// 优先按邮箱匹配（KMP 语义），ID 仅作为兜底
		sameEmail := email != "" && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email)
		sameID := a.ID == acc.ID
		if sameEmail {
			existingIndex = i
			break
		}
		if sameID {
			conflictingID = true
		}
	}
	if acc.ID == "" {
		acc.ID = "acc_" + uuid.NewString()
	}
	if existingIndex < 0 && conflictingID {
		return fmt.Errorf("账号 ID 与其他邮箱冲突，禁止覆盖: %s", acc.ID)
	}

	if existingIndex >= 0 {
		existing := accounts[existingIndex]
		// 保留已有账号 ID，避免破坏既有数据与外部引用
		acc.ID = existing.ID
		if authenticationImport {
			merged := mergeImportedAccount(existing, acc)
			merged.ID = existing.ID
			accounts[existingIndex] = merged
		} else {
			accounts[existingIndex] = acc
		}
	} else {
		accounts = append(accounts, acc)
	}

	nextActiveID := oldActive
	makeActive := acc.IsActive || (existingIndex >= 0 && accounts[existingIndex].IsActive) ||
		(oldActive == "" && (existingIndex < 0 || len(accounts) == 1))
	if makeActive {
		activeID := accounts[len(accounts)-1].ID
		if existingIndex >= 0 {
			activeID = accounts[existingIndex].ID
		}
		for i := range accounts {
			accounts[i].IsActive = accounts[i].ID == activeID
		}
		nextActiveID = activeID
	} else {
		for i := range accounts {
			if accounts[i].ID != oldActive {
				accounts[i].IsActive = false
			}
		}
	}

	// 认证导入可能由宿主周期性触发；仅在状态未变且账号文件仍为普通文件时跳过落盘。
	if authenticationImport && !requiresBackup && !pendingNorm && nextActiveID == oldActive && reflect.DeepEqual(oldAccounts, accounts) {
		// Windows 的 Mode().Perm() 不能反映 ACL，不用于判断是否需要重写。
		if info, err := os.Lstat(s.accountPath); err == nil && info.Mode().IsRegular() &&
			(runtime.GOOS == "windows" || info.Mode().Perm()&0o077 == 0) {
			return nil
		}
	}

	return s.persistAccountsLocked(accounts, nextActiveID, customTags)
}

// mergeImportedAccount 将新导入的认证结果合并到已有账号（对齐 Kotlin saveAccount(authenticationImport=true)）。
// 保留用户维护的备注、标签与资料，只更新凭据与状态。
func mergeImportedAccount(existing, incoming model.AccountInfo) model.AccountInfo {
	merged := incoming

	// 资料：新值优先，空值回退旧值
	if strings.TrimSpace(merged.Profile.Name) == "" {
		merged.Profile.Name = existing.Profile.Name
	}
	if strings.TrimSpace(merged.Profile.AvatarURL) == "" {
		merged.Profile.AvatarURL = existing.Profile.AvatarURL
	}
	if merged.Profile.Tier == "" {
		merged.Profile.Tier = existing.Profile.Tier
	}
	if merged.Profile.PlanName == nil {
		merged.Profile.PlanName = existing.Profile.PlanName
	}

	// 凭据：refresh_token / token_type / id_token 缺失时保留旧值
	merged.Tokens = MergeOAuthTokens(existing.Tokens, merged.Tokens)

	// 用户维护字段：新值为空时保留旧值
	if merged.CustomNote == nil || strings.TrimSpace(*merged.CustomNote) == "" {
		merged.CustomNote = existing.CustomNote
	}
	if len(merged.Tags) == 0 {
		merged.Tags = existing.Tags
	}
	if merged.ProxyConfig == nil {
		merged.ProxyConfig = existing.ProxyConfig
	}
	if merged.AddedAt == 0 {
		merged.AddedAt = existing.AddedAt
	}
	if merged.SortOrder == 0 {
		merged.SortOrder = existing.SortOrder
	}
	if !merged.IsPinned {
		merged.IsPinned = existing.IsPinned
	}
	if merged.GeminiStatus == "" {
		merged.GeminiStatus = existing.GeminiStatus
	}
	if merged.ClaudeStatus == "" {
		merged.ClaudeStatus = existing.ClaudeStatus
	}

	// 激活态沿用 KMP：任一为 true 即保持激活
	merged.IsActive = incoming.IsActive || existing.IsActive
	return merged
}

// SaveAccountsBatch 批量保存或更新账号列表，并在最后统一执行单次落盘。
func (s *AccountStore) SaveAccountsBatch(incoming []model.AccountInfo) (int, error) {
	if len(incoming) == 0 {
		return 0, nil
	}

	count := 0
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		count = 0
		changed := false

		for _, acc := range incoming {
			if !model.IsValidAccount(acc) {
				continue
			}
			email := strings.TrimSpace(acc.Profile.Email)
			existingIndex := -1
			for i, a := range accounts {
				if email != "" && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email) {
					existingIndex = i
					break
				}
			}
			if acc.ID == "" {
				acc.ID = "acc_" + uuid.NewString()
			}
			if existingIndex >= 0 {
				existing := accounts[existingIndex]
				acc.ID = existing.ID
				if !reflect.DeepEqual(existing, acc) {
					accounts[existingIndex] = acc
					changed = true
				}
				count++
			} else {
				accounts = append(accounts, acc)
				changed = true
				count++
			}
		}

		nextActiveID := activeID
		if nextActiveID == "" && len(accounts) > 0 {
			accounts[0].IsActive = true
			nextActiveID = accounts[0].ID
			changed = true
		}

		return accounts, nextActiveID, customTags, changed, nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

// ImportAuthenticatedAccountsBatch 批量导入认证账号，保护本地备注/标签并合并资料，最后统一执行单次原子落盘。
func (s *AccountStore) ImportAuthenticatedAccountsBatch(incoming []model.AccountInfo) ([]model.AccountInfo, error) {
	if len(incoming) == 0 {
		return nil, nil
	}

	var imported []model.AccountInfo
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		imported = nil
		changed := false

		for _, acc := range incoming {
			if !model.IsValidAccount(acc) {
				continue
			}
			email := strings.TrimSpace(acc.Profile.Email)
			existingIndex := -1
			for i, a := range accounts {
				if email != "" && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email) {
					existingIndex = i
					break
				}
			}
			if acc.ID == "" {
				acc.ID = "acc_" + uuid.NewString()
			}
			if existingIndex >= 0 {
				existing := accounts[existingIndex]
				acc.ID = existing.ID
				merged := mergeImportedAccount(existing, acc)
				merged.ID = existing.ID
				if !reflect.DeepEqual(existing, merged) {
					accounts[existingIndex] = merged
					changed = true
				}
				imported = append(imported, accounts[existingIndex])
			} else {
				accounts = append(accounts, acc)
				imported = append(imported, acc)
				changed = true
			}
		}

		nextActiveID := activeID
		if nextActiveID == "" && len(accounts) > 0 {
			accounts[0].IsActive = true
			nextActiveID = accounts[0].ID
			changed = true
		}

		return accounts, nextActiveID, customTags, changed, nil
	})
	if err != nil {
		return nil, err
	}
	return snapshotAccountList(imported), nil
}

// UpdateWakeStatuses 批量更新账号状态、错误信息及 Gemini/Claude 渠道状态，仅执行单次写盘。
// 返回 (changed, error)，供 accountWakeRunner 等批量巡检调度使用。
func (s *AccountStore) UpdateWakeStatuses(accountID string, status *model.AccountStatus, errorMessage *string, gemini *model.ProviderStatus, claude *model.ProviderStatus) (bool, error) {
	changed := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := -1
		for i := range accounts {
			if accounts[i].ID == accountID || strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), strings.TrimSpace(accountID)) {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}

		changed = false
		if status != nil {
			if accounts[idx].Status != *status || !reflect.DeepEqual(accounts[idx].LastErrorMessage, errorMessage) {
				accounts[idx].Status = *status
				accounts[idx].LastErrorMessage = nil
				if errorMessage != nil {
					msg := *errorMessage
					accounts[idx].LastErrorMessage = &msg
				}
				changed = true
			}
		}
		if gemini != nil {
			if accounts[idx].GeminiStatus != *gemini {
				accounts[idx].GeminiStatus = *gemini
				changed = true
			}
		}
		if claude != nil {
			if accounts[idx].ClaudeStatus != *claude {
				accounts[idx].ClaudeStatus = *claude
				changed = true
			}
		}

		return accounts, activeID, customTags, changed, nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// DeleteAccount 删除指定账号（支持 ID 或邮箱，全程持锁执行 RMW 与持久化）。
// 删除当前激活账号后自动提升剩余首个账号，保证 active 唯一且不悬空。
func (s *AccountStore) DeleteAccount(idOrEmail string) error {
	return s.mutateAccounts(func(oldAccounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		accounts := make([]model.AccountInfo, 0, len(oldAccounts))
		removed := false
		for _, a := range oldAccounts {
			if a.ID == idOrEmail || strings.EqualFold(strings.TrimSpace(a.Profile.Email), strings.TrimSpace(idOrEmail)) {
				removed = true
				continue
			}
			accounts = append(accounts, a)
		}
		if !removed {
			return nil, "", nil, false, nil
		}

		activeIndex := -1
		for i := range accounts {
			if accounts[i].IsActive || accounts[i].ID == activeID {
				activeIndex = i
				break
			}
		}
		if activeIndex < 0 && len(accounts) > 0 {
			activeIndex = 0
		}
		nextActiveID := ""
		if activeIndex >= 0 {
			nextActiveID = accounts[activeIndex].ID
			for i := range accounts {
				accounts[i].IsActive = i == activeIndex
			}
		}
		return accounts, nextActiveID, customTags, true, nil
	})
}

// SetPrimaryAccount 设为主账号（置顶并置 is_active 为 true）
func (s *AccountStore) SetPrimaryAccount(id string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, _ string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		var target *model.AccountInfo
		var targetIdx int
		for i := range accounts {
			if accounts[i].ID == id {
				accounts[i].IsActive = true
				accounts[i].IsPinned = true
				accounts[i].SortOrder = 0
				target = &accounts[i]
				targetIdx = i
			} else {
				accounts[i].IsActive = false
				accounts[i].IsPinned = false
			}
		}
		if target == nil {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}

		// 保留置顶字段语义；仅将激活账号移至首位，供现有卡片列表稳定展示。
		savedTarget := *target
		accounts = append(accounts[:targetIdx], accounts[targetIdx+1:]...)
		accounts = append([]model.AccountInfo{savedTarget}, accounts...)

		return accounts, id, customTags, true, nil
	})
}

// SaveQuotaSnapshot 原子写回单个账号的配额快照到 `quotas.v1.json`。
//
// 用于 `RefreshQuotas` 从上游真实拉取后的持久化。
func (s *AccountStore) SaveQuotaSnapshot(accountID string, snapshot model.AccountQuotaSnapshot) error {
	// 落盘串行化，避免并发刷新时多个 goroutine 同时写 quotas.v1.json。
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()

	s.mu.RLock()
	version := s.quotaVersion
	draft := make(map[string]model.AccountQuotaSnapshot, len(s.quotas)+1)
	for k, v := range s.quotas {
		draft[k] = v
	}
	s.mu.RUnlock()
	draft[accountID] = snapshot

	return s.persistQuotaSnapshots(version, draft)
}

// replaceQuotaSnapshots 用于同进程 QuotaStore 适配器的全量事务提交。
func (s *AccountStore) replaceQuotaSnapshots(version int, snapshots map[string]model.AccountQuotaSnapshot) error {
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()
	return s.persistQuotaSnapshots(version, snapshots)
}

// persistQuotaSnapshots 先原子落盘，再发布由序列化结果重建的独立内存状态。
// 调用方必须持有 quotaWriteMu。
func (s *AccountStore) persistQuotaSnapshots(version int, snapshots map[string]model.AccountQuotaSnapshot) error {
	if snapshots == nil {
		snapshots = make(map[string]model.AccountQuotaSnapshot)
	}
	qData := model.QuotasData{Version: version, Snapshots: snapshots}
	data, err := json.MarshalIndent(qData, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配额数据失败: %w", err)
	}

	var stored model.QuotasData
	if err := json.Unmarshal(data, &stored); err != nil {
		return fmt.Errorf("复制配额数据失败: %w", err)
	}
	if stored.Snapshots == nil {
		stored.Snapshots = make(map[string]model.AccountQuotaSnapshot)
	}
	if err := os.MkdirAll(filepath.Dir(s.quotaPath), 0o755); err != nil {
		return err
	}
	if err := WriteFileAtomically(s.quotaPath, data, true); err != nil {
		return err
	}

	s.mu.Lock()
	s.quotaVersion = stored.Version
	s.quotas = stored.Snapshots
	s.mu.Unlock()
	return nil
}

// Load Clean Architecture 标准上下文读取接口
func (s *AccountStore) Load(ctx context.Context) (*model.AccountStoreFile, error) {
	if err := s.loadAccounts(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := model.AccountStoreFile{
		Version:         1,
		Accounts:        snapshotAccountList(s.accounts),
		ActiveAccountID: s.activeAccountID,
		CustomTags:      append([]string{}, s.customTags...),
	}
	return &res, nil
}

// Save Clean Architecture 标准上下文写入接口
func (s *AccountStore) Save(ctx context.Context, file *model.AccountStoreFile) error {
	if file == nil {
		return fmt.Errorf("cannot save nil account store file")
	}
	return s.mutateAccounts(func(_ []model.AccountInfo, _ string, _ []string) ([]model.AccountInfo, string, []string, bool, error) {
		return snapshotAccountList(file.Accounts), file.ActiveAccountID, append([]string{}, file.CustomTags...), true, nil
	})
}

// GetAccount 根据 ID 获取单个账号
func (s *AccountStore) GetAccount(ctx context.Context, id string) (*model.AccountInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.accounts {
		if a.ID == id || strings.EqualFold(strings.TrimSpace(a.Profile.Email), strings.TrimSpace(id)) {
			cp := snapshotAccount(a)
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("account not found: %s", id)
}

// TogglePinAccount 切换账号的置顶状态
func (s *AccountStore) TogglePinAccount(id string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		found := false
		for i := range accounts {
			if accounts[i].ID == id {
				accounts[i].IsPinned = !accounts[i].IsPinned
				found = true
				break
			}
		}
		if !found {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}
		return accounts, activeID, customTags, true, nil
	})
}

// CreateCustomTag 创建全局自定义标签
func (s *AccountStore) CreateCustomTag(tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		for _, t := range customTags {
			if t == tag {
				return nil, "", nil, false, nil
			}
		}
		nextTags := append(append([]string{}, customTags...), tag)
		return accounts, activeID, nextTags, true, nil
	})
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *AccountStore) RenameCustomTag(oldTag, newTag string) error {
	oldTag = strings.TrimSpace(oldTag)
	newTag = strings.TrimSpace(newTag)
	if oldTag == "" || newTag == "" || oldTag == newTag {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		// 1. 更新全局标签库
		updatedTags := make([]string, 0, len(customTags))
		found := false
		for _, t := range customTags {
			if t == oldTag {
				updatedTags = append(updatedTags, newTag)
				found = true
			} else if t == newTag {
				// 避免重复
			} else {
				updatedTags = append(updatedTags, t)
			}
		}
		if !found {
			updatedTags = append(updatedTags, newTag)
		}

		// 2. 级联更新账号中的标签
		for i := range accounts {
			hasOld := false
			newAccTags := make([]string, 0, len(accounts[i].Tags))
			for _, t := range accounts[i].Tags {
				if t == oldTag {
					hasOld = true
					newAccTags = append(newAccTags, newTag)
				} else {
					newAccTags = append(newAccTags, t)
				}
			}
			if hasOld {
				accounts[i].Tags = newAccTags
			}
		}
		return accounts, activeID, updatedTags, true, nil
	})
}

// DeleteCustomTag 删除全局自定义标签并级联从所有账号中移除
func (s *AccountStore) DeleteCustomTag(tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		// 1. 从全局库移除
		updatedTags := make([]string, 0, len(customTags))
		for _, t := range customTags {
			if t != tag {
				updatedTags = append(updatedTags, t)
			}
		}

		// 2. 级联从所有账号中移除该标签
		for i := range accounts {
			newAccTags := make([]string, 0, len(accounts[i].Tags))
			for _, t := range accounts[i].Tags {
				if t != tag {
					newAccTags = append(newAccTags, t)
				}
			}
			accounts[i].Tags = newAccTags
		}
		return accounts, activeID, updatedTags, true, nil
	})
}

// CleanInvalidAccounts 清理除当前激活账号外所有状态为 ERROR 或已过期的账号
func (s *AccountStore) CleanInvalidAccounts() (int, error) {
	removedCount := 0
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		initialCount := len(accounts)
		retained := make([]model.AccountInfo, 0, initialCount)

		for _, acc := range accounts {
			// 激活账号必须保留
			if acc.ID == activeID || acc.IsActive {
				retained = append(retained, acc)
				continue
			}
			// 过滤错误/过期状态或凭据已自然过期的账号
			if acc.Status == model.AccountStatusError ||
				acc.Status == model.AccountStatusExpired ||
				(acc.Tokens.AccessToken == "" && acc.Tokens.RefreshToken == "") ||
				(acc.Tokens.RefreshToken == "" && IsOAuthTokenExpired(acc.Tokens)) {
				continue
			}
			retained = append(retained, acc)
		}

		removedCount = initialCount - len(retained)
		return retained, activeID, customTags, removedCount > 0, nil
	})
	if err != nil {
		return 0, err
	}
	return removedCount, nil
}

// CommitSwitchedAccount 提交切号结果：更新激活状态、设为主账号并写入 active-account.json
func (s *AccountStore) CommitSwitchedAccount(acc model.AccountInfo) error {
	return s.commitSwitchedAccount(acc, s.writeActiveAccountSnapshotLocked)
}

// writeMirror 必须像 WriteFileAtomically 一样：返回错误时不改变原目标文件。
// 独立参数只用于验证第二次写入和补偿失败，不改变其他账号保存路径。
func (s *AccountStore) commitSwitchedAccount(acc model.AccountInfo, writeMirror func(model.AccountInfo) error) error {
	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	originalBytes, readErr := os.ReadFile(s.accountPath)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return fmt.Errorf("capture accounts before switch: %w", readErr)
	}
	defer clear(originalBytes)
	originalExisted := readErr == nil

	s.mu.RLock()
	accounts := snapshotAccountList(s.accounts)
	customTags := append([]string{}, s.customTags...)
	originalBackup := s.requiresInvalidBackup
	s.mu.RUnlock()

	var target model.AccountInfo
	var targetIdx = -1
	for i := range accounts {
		if accounts[i].ID == acc.ID || (accounts[i].Profile.Email != "" && strings.EqualFold(accounts[i].Profile.Email, acc.Profile.Email)) {
			accounts[i].IsActive = true
			accounts[i].Status = model.AccountStatusActive
			accounts[i].Tokens = MergeOAuthTokens(accounts[i].Tokens, acc.Tokens)
			if acc.Profile.Tier != "" {
				accounts[i].Profile.Tier = acc.Profile.Tier
			}
			if acc.Profile.Name != "" {
				accounts[i].Profile.Name = acc.Profile.Name
			}
			if acc.Profile.AvatarURL != "" {
				accounts[i].Profile.AvatarURL = acc.Profile.AvatarURL
			}
			target = accounts[i]
			targetIdx = i
		} else {
			accounts[i].IsActive = false
		}
	}

	if targetIdx < 0 {
		acc.IsActive = true
		acc.Status = model.AccountStatusActive
		target = acc
		accounts = append([]model.AccountInfo{target}, accounts...)
	} else if targetIdx > 0 {
		// target 是值副本，不受原切片重排影响。
		copy(accounts[1:targetIdx+1], accounts[:targetIdx])
		accounts[0] = target
	}

	// 两次落盘完成前，绝不向读者发布中间状态。
	accountsSnap, err := s.writeAccountsFileOnlyLocked(accounts, target.ID, customTags)
	if err != nil {
		return err
	}
	if err := writeMirror(target); err != nil {
		var restoreErr error
		if originalExisted {
			restoreErr = WriteFileAtomically(s.accountPath, originalBytes, true)
		} else {
			restoreErr = os.Remove(s.accountPath)
			if errors.Is(restoreErr, os.ErrNotExist) {
				restoreErr = nil
			}
		}
		s.mu.Lock()
		s.requiresInvalidBackup = originalBackup
		if restoreErr != nil {
			s.pendingNormalization = true
		}
		s.mu.Unlock()
		err = fmt.Errorf("write active account mirror: %w", err)
		if restoreErr != nil {
			return errors.Join(err, fmt.Errorf("补偿账号文件失败，磁盘状态可能不一致: %w", restoreErr))
		}
		return err
	}

	s.mu.Lock()
	s.accounts = accountsSnap
	s.activeAccountID = target.ID
	s.pendingNormalization = false
	s.mu.Unlock()
	return nil
}

func (s *AccountStore) writeActiveAccountSnapshotLocked(acc model.AccountInfo) error {
	dir := s.paths.SharedRuntimeDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	targetFile := filepath.Join(dir, "active-account.json")
	snapshot := model.ActiveAccountSnapshot{
		Version:    1,
		AccountID:  acc.ID,
		Email:      acc.Profile.Email,
		Source:     "antigravity-studio",
		SwitchedAt: time.Now().UnixMilli(),
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomically(targetFile, data, true)
}

// ============================================================================
// KMP AccountPersistence 契约对齐（data/storage/AccountStore.kt）
// ============================================================================

// MergeOAuthTokens 将刷新结果合并进现有凭据。
// OAuth refresh grant 可能不返回 id_token 或新的 refresh_token，
// 此时必须保留账号自身旧值，避免跨认证载体产生不一致（对齐 OAuthTokens.mergeRefreshResult）。
func MergeOAuthTokens(current, refreshed model.OAuthTokens) model.OAuthTokens {
	merged := refreshed
	refreshedAccess := strings.TrimSpace(merged.AccessToken)
	currentAccess := strings.TrimSpace(current.AccessToken)
	if (refreshedAccess == "" || strings.HasPrefix(refreshedAccess, "host:")) &&
		currentAccess != "" && !strings.HasPrefix(currentAccess, "host:") {
		merged.AccessToken = current.AccessToken
		merged.ExpiryTimestamp = current.ExpiryTimestamp
	}
	if strings.TrimSpace(merged.RefreshToken) == "" {
		merged.RefreshToken = current.RefreshToken
	}
	if strings.TrimSpace(merged.TokenType) == "" {
		merged.TokenType = current.TokenType
	}
	if merged.IDToken == nil || strings.TrimSpace(*merged.IDToken) == "" {
		merged.IDToken = current.IDToken
	}
	return merged
}

// IsOAuthTokenExpiringSoon 判断凭据是否将在 bufferSeconds 内过期（对齐 OAuthTokens.isExpiringSoon）。
// ExpiryTimestamp 兼容秒级与毫秒级历史数据。
func IsOAuthTokenExpiringSoon(tokens model.OAuthTokens, bufferSeconds int64) bool {
	access := strings.TrimSpace(tokens.AccessToken)
	if (access == "" || strings.HasPrefix(access, "host:")) && strings.TrimSpace(tokens.RefreshToken) != "" {
		return true
	}
	expirySec := tokens.ExpiryTimestamp
	if expirySec > 100_000_000_000 { // 毫秒级归一化
		expirySec = expirySec / 1000
	}
	if expirySec <= 0 {
		return false
	}
	nowSec := time.Now().Unix()
	return expirySec-nowSec <= bufferSeconds
}

// IsOAuthTokenExpired 判断 access token 是否已完全过期（对齐 OAuthTokens.isExpired）。
func IsOAuthTokenExpired(tokens model.OAuthTokens) bool {
	access := strings.TrimSpace(tokens.AccessToken)
	if (access == "" || strings.HasPrefix(access, "host:")) && strings.TrimSpace(tokens.RefreshToken) != "" {
		return true
	}
	expirySec := tokens.ExpiryTimestamp
	if expirySec > 100_000_000_000 {
		expirySec /= 1000
	}
	return expirySec > 0 && expirySec <= time.Now().Unix()
}

// UpdateTokens 更新指定账号（按邮箱，忽略大小写）的凭据与资料。
// 成功后账号回到 ACTIVE 并清除错误信息（对齐 AccountStore.updateTokens）。
func (s *AccountStore) UpdateTokens(email string, tokens model.OAuthTokens, name string, avatarURL string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		for i := range accounts {
			if strings.EqualFold(accounts[i].Profile.Email, email) {
				nextAccounts, nextActiveID := applyTokenUpdate(accounts, activeID, i, tokens, name, avatarURL)
				return nextAccounts, nextActiveID, customTags, true, nil
			}
		}
		return nil, "", nil, false, fmt.Errorf("账号不存在: %s", email)
	})
}

// UpdateTokensIfUnchanged 仅在账号 ID 和完整凭据仍与快照一致时提交续签结果。
// 返回 false、nil 表示账号已删除或凭据已变化；落盘失败返回错误且不发布新状态。
func (s *AccountStore) UpdateTokensIfUnchanged(accountID string, expected, tokens model.OAuthTokens) (bool, error) {
	if accountID == "" {
		return false, nil
	}
	committed := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		for i := range accounts {
			if accounts[i].ID != accountID {
				continue
			}
			if !reflect.DeepEqual(accounts[i].Tokens, expected) {
				return nil, "", nil, false, nil
			}
			nextAccounts, nextActiveID := applyTokenUpdate(accounts, activeID, i, tokens, "", "")
			committed = true
			return nextAccounts, nextActiveID, customTags, true, nil
		}
		return nil, "", nil, false, nil
	})
	if err != nil {
		return false, err
	}
	return committed, nil
}

func applyTokenUpdate(accounts []model.AccountInfo, activeID string, idx int, tokens model.OAuthTokens, name string, avatarURL string) ([]model.AccountInfo, string) {
	acc := accounts[idx]
	acc.Tokens = MergeOAuthTokens(acc.Tokens, tokens)
	if strings.TrimSpace(name) != "" {
		acc.Profile.Name = name
	}
	if strings.TrimSpace(avatarURL) != "" {
		acc.Profile.AvatarURL = avatarURL
	}
	acc.Status = model.AccountStatusActive
	acc.LastRefreshedAt = time.Now().UnixMilli()
	acc.LastErrorMessage = nil
	accounts[idx] = acc

	nextActiveID := activeID
	if acc.IsActive {
		for i := range accounts {
			accounts[i].IsActive = i == idx
		}
		nextActiveID = acc.ID
	}
	return accounts, nextActiveID
}

// MarkAccountError 将账号标记为 ERROR 并记录错误原因（对齐 AccountStore.markAccountError）。
// 账号不存在时静默成功，避免巡检循环因个别脏数据中断。
func (s *AccountStore) MarkAccountError(email string, errorMessage string) error {
	return s.MarkAccountStatus(email, model.AccountStatusError, &errorMessage)
}

// MarkAccountStatus 按 ID 或邮箱更新账号状态与错误信息，errorMessage 传 nil 表示清除。
// 状态未变化时跳过落盘，供配额巡检与续签自愈反复调用。
func (s *AccountStore) MarkAccountStatus(idOrEmail string, status model.AccountStatus, errorMessage *string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := -1
		for i := range accounts {
			if accounts[i].ID == idOrEmail ||
				strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), strings.TrimSpace(idOrEmail)) {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, "", nil, false, nil
		}
		if accounts[idx].Status == status && reflect.DeepEqual(accounts[idx].LastErrorMessage, errorMessage) {
			return nil, "", nil, false, nil
		}

		accounts[idx].Status = status
		accounts[idx].LastErrorMessage = nil
		if errorMessage != nil {
			msg := *errorMessage
			accounts[idx].LastErrorMessage = &msg
		}
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateAccountNote 更新指定账号的自定义备注（对齐 AccountStore.updateAccountNote）。
// note 传空或空串时清除备注。
func (s *AccountStore) UpdateAccountNote(idOrEmail string, note string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		targetIdx := -1
		for i := range accounts {
			if accounts[i].ID == idOrEmail || strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), strings.TrimSpace(idOrEmail)) {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", idOrEmail)
		}

		trimmed := strings.TrimSpace(note)
		if trimmed == "" {
			accounts[targetIdx].CustomNote = nil
		} else {
			accounts[targetIdx].CustomNote = &trimmed
		}
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateGeminiStatus 更新单个账号的 Gemini 可用性状态（对齐 AccountStore.updateGeminiStatus）。
func (s *AccountStore) UpdateGeminiStatus(accountID string, status model.ProviderStatus) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := -1
		for i := range accounts {
			if accounts[i].ID == accountID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}
		if accounts[idx].GeminiStatus == status {
			return nil, "", nil, false, nil
		}

		accounts[idx].GeminiStatus = status
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateClaudeStatus 更新单个账号的 Claude 可用性状态（对齐 AccountStore.updateClaudeStatus）。
func (s *AccountStore) UpdateClaudeStatus(accountID string, status model.ProviderStatus) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := -1
		for i := range accounts {
			if accounts[i].ID == accountID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}
		if accounts[idx].ClaudeStatus == status {
			return nil, "", nil, false, nil
		}

		accounts[idx].ClaudeStatus = status
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateClaudeStatuses 批量更新 Claude 状态（对齐 AccountStore.updateClaudeStatuses）。
func (s *AccountStore) UpdateClaudeStatuses(statuses map[string]model.ProviderStatus) error {
	if len(statuses) == 0 {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		changed := false
		for i := range accounts {
			if status, ok := statuses[accounts[i].ID]; ok {
				if accounts[i].ClaudeStatus != status {
					accounts[i].ClaudeStatus = status
					changed = true
				}
			}
		}
		return accounts, activeID, customTags, changed, nil
	})
}

// UpdateAccountTier 更新账号订阅等级（对齐 AccountStore.updateAccountTier）。
func (s *AccountStore) UpdateAccountTier(accountID string, tier model.AccountTier) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := -1
		for i := range accounts {
			if accounts[i].ID == accountID || strings.EqualFold(accounts[i].Profile.Email, accountID) {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}
		if accounts[idx].Profile.Tier == tier {
			return nil, "", nil, false, nil
		}

		accounts[idx].Profile.Tier = tier
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateAccountProxyConfig 更新账号专属代理配置（nil 表示恢复直连）。
func (s *AccountStore) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		for i := range accounts {
			if accounts[i].ID == id || strings.EqualFold(accounts[i].Profile.Email, id) {
				if reflect.DeepEqual(accounts[i].ProxyConfig, proxyConfig) {
					return nil, "", nil, false, nil
				}
				accounts[i].ProxyConfig = proxyConfig
				return accounts, activeID, customTags, true, nil
			}
		}
		return nil, "", nil, false, fmt.Errorf("未找到账号: %s", id)
	})
}
