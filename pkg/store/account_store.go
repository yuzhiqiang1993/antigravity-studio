package store

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type accountLookupMode uint8

const (
	accountLookupByID accountLookupMode = iota
	accountLookupByIDOrEmail
	accountLookupByIDOrTrimmedEmail
	accountLookupByEmail
	accountLookupByTrimmedEmail
)

func findAccountIndex(accounts []model.AccountInfo, target string, mode accountLookupMode) int {
	trimmedTarget := strings.TrimSpace(target)
	for i := range accounts {
		switch mode {
		case accountLookupByID:
			if accounts[i].ID == target {
				return i
			}
		case accountLookupByIDOrEmail:
			if accounts[i].ID == target || strings.EqualFold(accounts[i].Profile.Email, target) {
				return i
			}
		case accountLookupByIDOrTrimmedEmail:
			if accounts[i].ID == target || strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), trimmedTarget) {
				return i
			}
		case accountLookupByEmail:
			if strings.EqualFold(accounts[i].Profile.Email, target) {
				return i
			}
		case accountLookupByTrimmedEmail:
			if strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), trimmedTarget) {
				return i
			}
		}
	}
	return -1
}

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
	quotaVersion             int
	accounts                 []model.AccountInfo
	activeAccountID          string
	customTags               []string
	suppressedHostSyncEmails []string
	quotas                   map[string]model.AccountQuotaSnapshot
	requiresInvalidBackup    bool
	pendingNormalization     bool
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
		paths:                    p,
		accountPath:              p.AccountsFile(),
		quotaPath:                p.QuotasFile(),
		quotaVersion:             1,
		quotas:                   make(map[string]model.AccountQuotaSnapshot),
		customTags:               []string{},
		suppressedHostSyncEmails: []string{},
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
		s.suppressedHostSyncEmails = []string{}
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
	suppressed := normalizeSuppressedEmails(accData.SuppressedHostSyncEmails)

	activeAccountID, needsNormalize := normalizeActiveAccount(accounts, activeAccountID)

	s.mu.Lock()
	s.accounts = snapshotAccountList(accounts)
	s.activeAccountID = activeAccountID
	s.customTags = customTags
	s.suppressedHostSyncEmails = suppressed
	if needsNormalize {
		s.pendingNormalization = true
	}
	s.mu.Unlock()

	if needsNormalize {
		_ = s.persistAccountsLocked(accounts, activeAccountID, customTags, suppressed)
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

// AccountsSnapshotReadOnly 返回内部只读账号切片引用（零拷贝）。
// 仅限只读遍历使用；AccountStore 每次持久化都会原子替换整个切片引用，调用方严禁修改返回切片或元素字段。
func (s *AccountStore) AccountsSnapshotReadOnly() []model.AccountInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accounts
}

// GetAccountByEmail 按邮箱查找首个账号并返回独立快照，未找到时返回 nil。
func (s *AccountStore) GetAccountByEmail(email string) *model.AccountInfo {
	email = strings.TrimSpace(email)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if idx := findAccountIndex(s.accounts, email, accountLookupByTrimmedEmail); idx >= 0 {
		account := snapshotAccount(s.accounts[idx])
		return &account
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
		if idx := findAccountIndex(accounts, id, accountLookupByIDOrTrimmedEmail); idx >= 0 {
			id = accounts[idx].ID
		} else if id != "" {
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
	if len(s.customTags) == 0 {
		return []string{}
	}
	return slices.Clone(s.customTags)
}

func dedupTrimmedTags(groups ...[]string) []string {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	result := make([]string, 0, total)
	seen := make(map[string]bool, total)
	for _, group := range groups {
		for _, tag := range group {
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[tag] {
				continue
			}
			seen[tag] = true
			result = append(result, tag)
		}
	}
	return result
}

// SetCustomTags 更新用户自定义标签
func (s *AccountStore) SetCustomTags(tags []string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, _ []string) ([]model.AccountInfo, string, []string, bool, error) {
		return accounts, activeID, dedupTrimmedTags(tags), true, nil
	})
}

// UpdateAccountTags 原子更新账号标签/备注，并把新标签并入全局标签库。
func (s *AccountStore) UpdateAccountTags(id string, tags []string, note string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		index := findAccountIndex(accounts, id, accountLookupByIDOrTrimmedEmail)
		if index < 0 {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}

		cleanedTags := dedupTrimmedTags(tags)
		accounts[index].Tags = cleanedTags
		trimmedNote := strings.TrimSpace(note)
		if trimmedNote == "" {
			accounts[index].CustomNote = nil
		} else {
			accounts[index].CustomNote = &trimmedNote
		}

		return accounts, activeID, dedupTrimmedTags(customTags, cleanedTags), true, nil
	})
}

// GetQuotas 获取配额映射副本
func (s *AccountStore) GetQuotas() map[string]model.AccountQuotaSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneNonNilMap(s.quotas)
}

// QuotasSnapshotReadOnly 返回内部只读配额快照映射引用（零拷贝）。
// 仅限只读查询使用；AccountStore 每次更新配额都会原子替换整张映射引用，调用方严禁写入或修改返回的 map。
func (s *AccountStore) QuotasSnapshotReadOnly() map[string]model.AccountQuotaSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.quotas
}

// SnapshotAccount 返回单个账号的深拷贝，供需要修改令牌或局部字段的调用方使用。
func SnapshotAccount(account model.AccountInfo) model.AccountInfo {
	return snapshotAccount(account)
}

// GetQuotaSnapshot 获取单个配额快照的浅值副本；嵌套切片与指针与 GetQuotas 一致，仅供只读。
func (s *AccountStore) GetQuotaSnapshot(accountID string) (model.AccountQuotaSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, ok := s.quotas[accountID]
	return snapshot, ok
}

// GetSuppressedHostSyncEmails 返回被用户主动删除、暂停宿主自动同步的邮箱列表。
func (s *AccountStore) GetSuppressedHostSyncEmails() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.suppressedHostSyncEmails) == 0 {
		return []string{}
	}
	return slices.Clone(s.suppressedHostSyncEmails)
}

// IsHostSyncSuppressed 判断指定邮箱是否已被用户移除而暂停宿主自动导入。
func (s *AccountStore) IsHostSyncSuppressed(email string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return hasSuppressedEmail(s.suppressedHostSyncEmails, email)
}

func normalizeSuppressedEmails(groups ...[]string) []string {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	result := make([]string, 0, total)
	seen := make(map[string]bool, total)
	for _, group := range groups {
		for _, raw := range group {
			email := strings.ToLower(strings.TrimSpace(raw))
			if email == "" || seen[email] {
				continue
			}
			seen[email] = true
			result = append(result, email)
		}
	}
	return result
}

func hasSuppressedEmail(list []string, email string) bool {
	normalized := strings.ToLower(strings.TrimSpace(email))
	if normalized == "" {
		return false
	}
	return slices.Contains(list, normalized)
}

func addSuppressedEmails(list []string, emails ...string) []string {
	return normalizeSuppressedEmails(list, emails)
}

func removeSuppressedEmails(list []string, emails ...string) []string {
	if len(list) == 0 || len(emails) == 0 {
		return normalizeSuppressedEmails(list)
	}
	removed := make(map[string]bool, len(emails))
	for _, raw := range emails {
		if normalized := strings.ToLower(strings.TrimSpace(raw)); normalized != "" {
			removed[normalized] = true
		}
	}
	result := make([]string, 0, len(list))
	for _, email := range normalizeSuppressedEmails(list) {
		if !removed[email] {
			result = append(result, email)
		}
	}
	return result
}

// writeAccountsFileOnlyLocked 仅完成容灾备份、序列化与原子写盘，不向内存发布状态。
// 调用方必须持有 s.accountWriteMu；I/O 期间不持有 s.mu，避免阻塞 GetAccounts() 等并发只读调用。
func (s *AccountStore) writeAccountsFileOnlyLocked(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, error) {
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
		Version:                  1,
		Accounts:                 accountsSnap,
		ActiveAccountID:          activeID,
		CustomTags:               append([]string{}, customTags...),
		SuppressedHostSyncEmails: normalizeSuppressedEmails(suppressedEmails),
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
func (s *AccountStore) persistAccountsLocked(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) error {
	normalizedSuppressed := normalizeSuppressedEmails(suppressedEmails)
	accountsSnap, err := s.writeAccountsFileOnlyLocked(accounts, activeID, customTags, normalizedSuppressed)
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
	s.suppressedHostSyncEmails = normalizedSuppressed
	s.pendingNormalization = false
	s.mu.Unlock()
	return nil
}

// mutateAccountsWithSuppression 严格按 accountWriteMu -> s.mu 锁序执行 RMW 账号变更（含宿主自动同步抑制名单）。
func (s *AccountStore) mutateAccountsWithSuppression(fn func(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) (nextAccounts []model.AccountInfo, nextActiveID string, nextCustomTags []string, nextSuppressed []string, persist bool, err error)) error {
	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	s.mu.RLock()
	draftAccounts := snapshotAccountList(s.accounts)
	draftActiveID := s.activeAccountID
	draftCustomTags := append([]string{}, s.customTags...)
	draftSuppressed := slices.Clone(s.suppressedHostSyncEmails)
	s.mu.RUnlock()

	nextAccounts, nextActiveID, nextCustomTags, nextSuppressed, persist, err := fn(draftAccounts, draftActiveID, draftCustomTags, draftSuppressed)
	if err != nil {
		return err
	}
	if !persist {
		return nil
	}
	return s.persistAccountsLocked(nextAccounts, nextActiveID, nextCustomTags, nextSuppressed)
}

// mutateAccounts 严格按 accountWriteMu -> s.mu 锁序执行 RMW 账号变更：
// 在 s.mu.RLock() 下克隆草稿并在纯内存副本上计算新状态，落盘成功前绝不改写内存字段。
func (s *AccountStore) mutateAccounts(fn func(accounts []model.AccountInfo, activeID string, customTags []string) (nextAccounts []model.AccountInfo, nextActiveID string, nextCustomTags []string, persist bool, err error)) error {
	return s.mutateAccountsWithSuppression(func(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		nextAccounts, nextActiveID, nextCustomTags, persist, err := fn(accounts, activeID, customTags)
		return nextAccounts, nextActiveID, nextCustomTags, suppressedEmails, persist, err
	})
}

// normalizeActiveAccount 统一收敛唯一激活账号并同步 IsActive 标记，返回最终激活 ID 及是否发生字段规范化。
func normalizeActiveAccount(accounts []model.AccountInfo, preferredID string) (string, bool) {
	if len(accounts) == 0 {
		return "", false
	}
	activeIndex := -1
	changed := false
	for i := range accounts {
		if accounts[i].ID == preferredID || accounts[i].IsActive {
			if activeIndex < 0 {
				activeIndex = i
			} else {
				changed = true
			}
		}
	}
	if activeIndex < 0 {
		activeIndex = 0
	}
	nextActiveID := accounts[activeIndex].ID
	if preferredID != nextActiveID {
		changed = true
	}
	for i := range accounts {
		isActive := i == activeIndex
		if accounts[i].IsActive != isActive {
			changed = true
		}
		accounts[i].IsActive = isActive
	}
	return nextActiveID, changed
}

// SaveAccounts 保存账号列表，并完整保留 activeAccountId 与 customTags；显式保存的账号解除宿主自动同步抑制。
func (s *AccountStore) SaveAccounts(accounts []model.AccountInfo) error {
	return s.mutateAccountsWithSuppression(func(_ []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		nextActiveID, _ := normalizeActiveAccount(accounts, activeID)
		emails := make([]string, 0, len(accounts))
		for _, a := range accounts {
			emails = append(emails, a.Profile.Email)
		}
		return snapshotAccountList(accounts), nextActiveID, customTags, removeSuppressedEmails(suppressedEmails, emails...), true, nil
	})
}

// SaveAccount 新增或更新单个账号（全程持锁执行 RMW 与持久化）。
//
// 对齐 Kotlin AccountStore.saveAccount：
//   - 按**邮箱**（忽略大小写）匹配已有账号，而不是按 ID；
//   - 匹配到已有账号时保留其原始 ID，避免同一邮箱因 ID 算法变化产生重复账号；
//   - 邮箱相同但 ID 不同的记录视为同一账号，不会新增。
func (s *AccountStore) SaveAccount(acc model.AccountInfo) error {
	_, err := s.saveAccountWithMode(acc, false, false)
	return err
}

// DeleteAccount 删除指定账号（支持 ID 或邮箱，全程持锁执行 RMW 与持久化）。
// 删除后自动记录该邮箱以暂停宿主自动同步重新导入，并清理对应配额快照；
// 删除当前激活账号后自动提升剩余首个账号，保证 active 唯一且不悬空。
func (s *AccountStore) DeleteAccount(idOrEmail string) error {
	var removedIDs []string
	err := s.mutateAccountsWithSuppression(func(oldAccounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		accounts := make([]model.AccountInfo, 0, len(oldAccounts))
		removedIDs = nil
		var removedEmails []string
		for _, a := range oldAccounts {
			if a.ID == idOrEmail || strings.EqualFold(strings.TrimSpace(a.Profile.Email), strings.TrimSpace(idOrEmail)) {
				removedIDs = append(removedIDs, a.ID)
				if email := strings.TrimSpace(a.Profile.Email); email != "" {
					removedEmails = append(removedEmails, email)
				}
				continue
			}
			accounts = append(accounts, a)
		}
		if len(removedIDs) == 0 {
			return nil, "", nil, nil, false, nil
		}

		nextActiveID, _ := normalizeActiveAccount(accounts, activeID)
		nextSuppressed := addSuppressedEmails(suppressedEmails, removedEmails...)
		return accounts, nextActiveID, customTags, nextSuppressed, true, nil
	})
	if err != nil {
		return err
	}
	if len(removedIDs) > 0 {
		_ = s.deleteQuotaSnapshots(removedIDs...)
	}
	return nil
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
