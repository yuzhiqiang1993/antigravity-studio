package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type AccountStore struct {
	mu sync.RWMutex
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
	if _, err := os.Lstat(s.accountPath); os.IsNotExist(err) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.accounts = []model.AccountInfo{}
		s.activeAccountID = ""
		s.customTags = []string{}
		return nil
	}

	data, err := os.ReadFile(s.accountPath)
	if err != nil {
		return fmt.Errorf("failed to read accounts.v1.json: %w", err)
	}

	var accData model.AccountStoreFile
	if err := json.Unmarshal(data, &accData); err != nil {
		s.requiresInvalidBackup = true
		// 立即创建 .invalid.<UUID> 备份留存案发现场
		backupFile := fmt.Sprintf("%s.invalid.%s", s.accountPath, uuid.New().String())
		_ = WriteFileAtomically(backupFile, data, true)
		return fmt.Errorf("accounts.v1.json corrupted, backed up to %s: %w", backupFile, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts = accData.Accounts
	s.activeAccountID = accData.ActiveAccountID
	s.customTags = accData.CustomTags
	if s.customTags == nil {
		s.customTags = []string{}
	}

	activeIndex := -1
	needsNormalize := false
	for i := range s.accounts {
		if s.accounts[i].ID == s.activeAccountID || s.accounts[i].IsActive {
			if activeIndex < 0 {
				activeIndex = i
			} else {
				needsNormalize = true
			}
		}
	}
	if activeIndex < 0 && len(s.accounts) > 0 {
		activeIndex = 0
	}
	if activeIndex >= 0 {
		if s.activeAccountID != s.accounts[activeIndex].ID {
			needsNormalize = true
		}
		s.activeAccountID = s.accounts[activeIndex].ID
		for i := range s.accounts {
			if s.accounts[i].IsActive != (i == activeIndex) {
				needsNormalize = true
			}
			s.accounts[i].IsActive = i == activeIndex
		}
	} else {
		needsNormalize = len(s.accounts) > 0
		s.activeAccountID = ""
	}
	if needsNormalize {
		_ = s.saveAccountsLocked(s.accounts)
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
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, account := range s.accounts {
		if account.ID == id || strings.EqualFold(strings.TrimSpace(account.Profile.Email), strings.TrimSpace(id)) {
			id = account.ID
			found = true
			break
		}
	}
	if !found && id != "" {
		return fmt.Errorf("account not found: %s", id)
	}

	oldActive := s.activeAccountID
	oldAccounts := make([]model.AccountInfo, len(s.accounts))
	copy(oldAccounts, s.accounts)
	s.activeAccountID = id
	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	for i := range accounts {
		accounts[i].IsActive = accounts[i].ID == id
	}
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.activeAccountID = oldActive
		s.accounts = oldAccounts
		return err
	}
	return nil
}

// RestoreSwitchState 在切号事务回滚时恢复账号 active 标记、activeAccountId 与 Token。
func (s *AccountStore) RestoreSwitchState(activeID string, flags map[string]bool, tokens map[string]model.OAuthTokens) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	oldAccounts := make([]model.AccountInfo, len(s.accounts))
	copy(oldAccounts, s.accounts)
	for i := range accounts {
		if active, ok := flags[accounts[i].ID]; ok {
			accounts[i].IsActive = active
		}
		if original, ok := tokens[accounts[i].ID]; ok {
			accounts[i].Tokens = original
		}
	}
	oldActive := s.activeAccountID
	s.activeAccountID = activeID
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.activeAccountID = oldActive
		s.accounts = oldAccounts
		return err
	}
	return nil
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
	s.mu.Lock()
	defer s.mu.Unlock()
	oldTags := s.customTags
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
	s.customTags = newTags
	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.customTags = oldTags
		return err
	}
	return nil
}

// UpdateAccountTags 原子更新账号标签/备注，并把新标签并入全局标签库。
func (s *AccountStore) UpdateAccountTags(id string, tags []string, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	index := -1
	for i := range accounts {
		if accounts[i].ID == id || strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), strings.TrimSpace(id)) {
			index = i
			break
		}
	}
	if index < 0 {
		return fmt.Errorf("account not found: %s", id)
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

	oldTags := s.customTags
	mergedTags := make([]string, 0, len(oldTags)+len(cleanedTags))
	globalSeen := make(map[string]bool, len(oldTags)+len(cleanedTags))
	for _, tag := range append(append([]string{}, oldTags...), cleanedTags...) {
		tag = strings.TrimSpace(tag)
		if tag == "" || globalSeen[tag] {
			continue
		}
		globalSeen[tag] = true
		mergedTags = append(mergedTags, tag)
	}
	s.customTags = mergedTags
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.customTags = oldTags
		return err
	}
	return nil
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

// saveAccountsLocked 保存账号列表的核心实现（调用方必须已持有 s.mu.Lock()）
func (s *AccountStore) saveAccountsLocked(accounts []model.AccountInfo) error {
	// 若此前标记需要备份，先备份旧文件后再覆盖
	if s.requiresInvalidBackup {
		if raw, err := os.ReadFile(s.accountPath); err == nil {
			backupFile := fmt.Sprintf("%s.invalid.%s", s.accountPath, uuid.New().String())
			_ = WriteFileAtomically(backupFile, raw, true)
		}
		s.requiresInvalidBackup = false
	}

	// 持久化与内存发布使用同一份凭据快照，避免调用方持有的指针绕过仓储锁。
	accounts = snapshotAccountList(accounts)

	accData := model.AccountStoreFile{
		Version:         1,
		Accounts:        accounts,
		ActiveAccountID: s.activeAccountID,
		CustomTags:      s.customTags,
	}
	if accData.CustomTags == nil {
		accData.CustomTags = []string{}
	}

	data, err := json.MarshalIndent(accData, "", "    ")
	if err != nil {
		return fmt.Errorf("failed to marshal accounts data: %w", err)
	}

	if err := WriteFileAtomically(s.accountPath, data, true); err != nil {
		return fmt.Errorf("failed to atomically write accounts file: %w", err)
	}

	s.accounts = accounts
	return nil
}

// SaveAccounts 保存账号列表，并完整保留 activeAccountId 与 customTags
func (s *AccountStore) SaveAccounts(accounts []model.AccountInfo) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	oldActive := s.activeAccountID
	activeIndex := -1
	for i := range accounts {
		if accounts[i].ID == oldActive || accounts[i].IsActive {
			if activeIndex < 0 {
				activeIndex = i
			}
		}
	}
	if activeIndex < 0 && len(accounts) > 0 {
		activeIndex = 0
	}
	if activeIndex >= 0 {
		s.activeAccountID = accounts[activeIndex].ID
		for i := range accounts {
			accounts[i].IsActive = i == activeIndex
		}
	} else {
		s.activeAccountID = ""
	}
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.activeAccountID = oldActive
		return err
	}
	return nil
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

	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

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

	oldActive := s.activeAccountID
	oldAccounts := make([]model.AccountInfo, len(s.accounts))
	copy(oldAccounts, s.accounts)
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

	makeActive := acc.IsActive || (existingIndex >= 0 && accounts[existingIndex].IsActive) ||
		(s.activeAccountID == "" && (existingIndex < 0 || len(accounts) == 1))
	if makeActive {
		activeID := accounts[len(accounts)-1].ID
		if existingIndex >= 0 {
			activeID = accounts[existingIndex].ID
		}
		for i := range accounts {
			accounts[i].IsActive = accounts[i].ID == activeID
		}
		s.activeAccountID = activeID
	} else {
		for i := range accounts {
			if accounts[i].ID != s.activeAccountID {
				accounts[i].IsActive = false
			}
		}
	}

	if err := s.saveAccountsLocked(accounts); err != nil {
		s.activeAccountID = oldActive
		s.accounts = oldAccounts
		return err
	}
	return nil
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

// DeleteAccount 删除指定账号（支持 ID 或邮箱，全程持锁执行 RMW 与持久化）。
// 删除当前激活账号后自动提升剩余首个账号，保证 active 唯一且不悬空。
func (s *AccountStore) DeleteAccount(idOrEmail string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, 0, len(s.accounts))
	removed := false
	for _, a := range s.accounts {
		if a.ID == idOrEmail || strings.EqualFold(strings.TrimSpace(a.Profile.Email), strings.TrimSpace(idOrEmail)) {
			removed = true
			continue
		}
		accounts = append(accounts, a)
	}
	if !removed {
		return nil
	}

	oldActive := s.activeAccountID
	activeIndex := -1
	for i := range accounts {
		if accounts[i].IsActive || accounts[i].ID == s.activeAccountID {
			activeIndex = i
			break
		}
	}
	if activeIndex < 0 && len(accounts) > 0 {
		activeIndex = 0
	}
	if activeIndex >= 0 {
		s.activeAccountID = accounts[activeIndex].ID
		for i := range accounts {
			accounts[i].IsActive = i == activeIndex
		}
	} else {
		s.activeAccountID = ""
	}
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.activeAccountID = oldActive
		return err
	}
	return nil
}

// SetPrimaryAccount 设为主账号（置顶并置 is_active 为 true）
func (s *AccountStore) SetPrimaryAccount(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	oldAccounts := make([]model.AccountInfo, len(s.accounts))
	copy(oldAccounts, s.accounts)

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
		return fmt.Errorf("account not found: %s", id)
	}

	oldActive := s.activeAccountID
	s.activeAccountID = id

	// 保留置顶字段语义；仅将激活账号移至首位，供现有卡片列表稳定展示。
	savedTarget := *target
	accounts = append(accounts[:targetIdx], accounts[targetIdx+1:]...)
	accounts = append([]model.AccountInfo{savedTarget}, accounts...)

	if err := s.saveAccountsLocked(accounts); err != nil {
		s.activeAccountID = oldActive
		s.accounts = oldAccounts
		return err
	}
	return nil
}

// ReloadQuotas 重新从磁盘加载配额
func (s *AccountStore) ReloadQuotas() error {
	return s.loadQuotas()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	oldActive := s.activeAccountID
	oldTags := s.customTags
	s.activeAccountID = file.ActiveAccountID
	s.customTags = file.CustomTags
	if err := s.saveAccountsLocked(file.Accounts); err != nil {
		s.activeAccountID = oldActive
		s.customTags = oldTags
		return err
	}
	return nil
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

// UpsertAccount Clean Architecture 账号增改接口
func (s *AccountStore) UpsertAccount(ctx context.Context, account model.AccountInfo) error {
	return s.SaveAccount(account)
}

// DeleteAccountByID Clean Architecture 账号删除接口
func (s *AccountStore) DeleteAccountByID(ctx context.Context, id string) error {
	return s.DeleteAccount(id)
}

// TogglePinAccount 切换账号的置顶状态
func (s *AccountStore) TogglePinAccount(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	found := false
	for i := range accounts {
		if accounts[i].ID == id {
			accounts[i].IsPinned = !accounts[i].IsPinned
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("account not found: %s", id)
	}

	return s.saveAccountsLocked(accounts)
}

// CreateCustomTag 创建全局自定义标签
func (s *AccountStore) CreateCustomTag(tag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}

	for _, t := range s.customTags {
		if t == tag {
			return nil
		}
	}

	oldTags := s.customTags
	s.customTags = append(s.customTags, tag)
	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.customTags = oldTags
		return err
	}
	return nil
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *AccountStore) RenameCustomTag(oldTag, newTag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	oldTag = strings.TrimSpace(oldTag)
	newTag = strings.TrimSpace(newTag)
	if oldTag == "" || newTag == "" || oldTag == newTag {
		return nil
	}

	// 1. 更新全局标签库
	updatedTags := make([]string, 0, len(s.customTags))
	found := false
	for _, t := range s.customTags {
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
	oldTags := s.customTags
	s.customTags = updatedTags

	// 2. 级联更新账号中的标签
	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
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

	if err := s.saveAccountsLocked(accounts); err != nil {
		s.customTags = oldTags
		return err
	}
	return nil
}

// DeleteCustomTag 删除全局自定义标签并级联从所有账号中移除
func (s *AccountStore) DeleteCustomTag(tag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}

	// 1. 从全局库移除
	updatedTags := make([]string, 0, len(s.customTags))
	for _, t := range s.customTags {
		if t != tag {
			updatedTags = append(updatedTags, t)
		}
	}
	oldTags := s.customTags
	s.customTags = updatedTags

	// 2. 级联从所有账号中移除该标签
	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	for i := range accounts {
		newAccTags := make([]string, 0, len(accounts[i].Tags))
		for _, t := range accounts[i].Tags {
			if t != tag {
				newAccTags = append(newAccTags, t)
			}
		}
		accounts[i].Tags = newAccTags
	}

	if err := s.saveAccountsLocked(accounts); err != nil {
		s.customTags = oldTags
		return err
	}
	return nil
}

// CleanInvalidAccounts 清理除当前激活账号外所有状态为 ERROR 或已过期的账号
func (s *AccountStore) CleanInvalidAccounts() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	activeID := s.activeAccountID
	initialCount := len(s.accounts)
	retained := make([]model.AccountInfo, 0, initialCount)

	for _, acc := range s.accounts {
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

	removedCount := initialCount - len(retained)
	if removedCount > 0 {
		if err := s.saveAccountsLocked(retained); err != nil {
			return 0, err
		}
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
	s.mu.Lock()
	defer s.mu.Unlock()

	originalBytes, readErr := os.ReadFile(s.accountPath)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return fmt.Errorf("capture accounts before switch: %w", readErr)
	}
	defer clear(originalBytes)
	originalExisted := readErr == nil
	originalAccounts, originalActive, originalBackup := s.accounts, s.activeAccountID, s.requiresInvalidBackup

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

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

	// Getter 同样持有 mu；两次落盘完成前，不向读者发布中间状态。
	s.activeAccountID = target.ID
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.accounts, s.activeAccountID, s.requiresInvalidBackup = originalAccounts, originalActive, originalBackup
		return err
	}
	if err := writeMirror(target); err != nil {
		s.accounts, s.activeAccountID, s.requiresInvalidBackup = originalAccounts, originalActive, originalBackup
		var restoreErr error
		if originalExisted {
			restoreErr = WriteFileAtomically(s.accountPath, originalBytes, true)
		} else {
			restoreErr = os.Remove(s.accountPath)
			if errors.Is(restoreErr, os.ErrNotExist) {
				restoreErr = nil
			}
		}
		err = fmt.Errorf("write active account mirror: %w", err)
		if restoreErr != nil {
			return errors.Join(err, fmt.Errorf("补偿账号文件失败，磁盘状态可能不一致: %w", restoreErr))
		}
		return err
	}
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
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.accounts {
		if strings.EqualFold(s.accounts[i].Profile.Email, email) {
			return s.updateTokensLocked(i, tokens, name, avatarURL)
		}
	}
	return fmt.Errorf("账号不存在: %s", email)
}

// UpdateTokensIfUnchanged 仅在账号 ID 和完整凭据仍与快照一致时提交续签结果。
// 返回 false、nil 表示账号已删除或凭据已变化；落盘失败返回错误且不发布新状态。
func (s *AccountStore) UpdateTokensIfUnchanged(accountID string, expected, tokens model.OAuthTokens) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if accountID == "" {
		return false, nil
	}
	for i := range s.accounts {
		if s.accounts[i].ID != accountID {
			continue
		}
		if !reflect.DeepEqual(s.accounts[i].Tokens, expected) {
			return false, nil
		}
		if err := s.updateTokensLocked(i, tokens, "", ""); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// updateTokensLocked 的调用方必须持有 s.mu 写锁。
func (s *AccountStore) updateTokensLocked(idx int, tokens model.OAuthTokens, name string, avatarURL string) error {
	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	oldActiveID := s.activeAccountID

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

	if acc.IsActive {
		for i := range accounts {
			accounts[i].IsActive = i == idx
		}
		s.activeAccountID = acc.ID
	}
	if err := s.saveAccountsLocked(accounts); err != nil {
		s.activeAccountID = oldActiveID
		return err
	}
	return nil
}

// MarkAccountError 将账号标记为 ERROR 并记录错误原因（对齐 AccountStore.markAccountError）。
// 账号不存在时静默成功，避免巡检循环因个别脏数据中断。
func (s *AccountStore) MarkAccountError(email string, errorMessage string) error {
	return s.MarkAccountStatus(email, model.AccountStatusError, &errorMessage)
}

// MarkAccountStatus 按 ID 或邮箱更新账号状态与错误信息，errorMessage 传 nil 表示清除。
// 状态未变化时跳过落盘，供配额巡检与续签自愈反复调用。
func (s *AccountStore) MarkAccountStatus(idOrEmail string, status model.AccountStatus, errorMessage *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	idx := -1
	for i := range accounts {
		if accounts[i].ID == idOrEmail ||
			strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), strings.TrimSpace(idOrEmail)) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	if accounts[idx].Status == status && reflect.DeepEqual(accounts[idx].LastErrorMessage, errorMessage) {
		return nil
	}

	accounts[idx].Status = status
	accounts[idx].LastErrorMessage = nil
	if errorMessage != nil {
		msg := *errorMessage
		accounts[idx].LastErrorMessage = &msg
	}
	return s.saveAccountsLocked(accounts)
}

// UpdateAccountNote 更新指定账号的自定义备注（对齐 AccountStore.updateAccountNote）。
// note 传空或空串时清除备注。
func (s *AccountStore) UpdateAccountNote(idOrEmail string, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	targetIdx := -1
	for i := range accounts {
		if accounts[i].ID == idOrEmail || strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), strings.TrimSpace(idOrEmail)) {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return fmt.Errorf("未找到账号: %s", idOrEmail)
	}

	trimmed := strings.TrimSpace(note)
	if trimmed == "" {
		accounts[targetIdx].CustomNote = nil
	} else {
		accounts[targetIdx].CustomNote = &trimmed
	}
	return s.saveAccountsLocked(accounts)
}

// UpdateGeminiStatus 更新单个账号的 Gemini 可用性状态（对齐 AccountStore.updateGeminiStatus）。
func (s *AccountStore) UpdateGeminiStatus(accountID string, status model.ProviderStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	idx := -1
	for i := range accounts {
		if accounts[i].ID == accountID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到账号: %s", accountID)
	}

	accounts[idx].GeminiStatus = status
	return s.saveAccountsLocked(accounts)
}

// UpdateClaudeStatus 更新单个账号的 Claude 可用性状态（对齐 AccountStore.updateClaudeStatus）。
func (s *AccountStore) UpdateClaudeStatus(accountID string, status model.ProviderStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	idx := -1
	for i := range accounts {
		if accounts[i].ID == accountID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到账号: %s", accountID)
	}

	accounts[idx].ClaudeStatus = status
	return s.saveAccountsLocked(accounts)
}

// UpdateGeminiStatuses 批量更新 Gemini 状态（对齐 AccountStore.updateGeminiStatuses）。
func (s *AccountStore) UpdateGeminiStatuses(statuses map[string]model.ProviderStatus) error {
	if len(statuses) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	changed := false
	for i := range accounts {
		if status, ok := statuses[accounts[i].ID]; ok {
			accounts[i].GeminiStatus = status
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.saveAccountsLocked(accounts)
}

// UpdateClaudeStatuses 批量更新 Claude 状态（对齐 AccountStore.updateClaudeStatuses）。
func (s *AccountStore) UpdateClaudeStatuses(statuses map[string]model.ProviderStatus) error {
	if len(statuses) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	changed := false
	for i := range accounts {
		if status, ok := statuses[accounts[i].ID]; ok {
			accounts[i].ClaudeStatus = status
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.saveAccountsLocked(accounts)
}

// UpdateAccountTier 更新账号订阅等级（对齐 AccountStore.updateAccountTier）。
func (s *AccountStore) UpdateAccountTier(accountID string, tier model.AccountTier) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)

	idx := -1
	for i := range accounts {
		if accounts[i].ID == accountID || strings.EqualFold(accounts[i].Profile.Email, accountID) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到账号: %s", accountID)
	}
	if accounts[idx].Profile.Tier == tier {
		return nil
	}

	accounts[idx].Profile.Tier = tier
	return s.saveAccountsLocked(accounts)
}

// UpdateAccountProxyConfig 更新账号专属代理配置（nil 表示恢复直连）。
func (s *AccountStore) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	accounts := make([]model.AccountInfo, len(s.accounts))
	copy(accounts, s.accounts)
	for i := range accounts {
		if accounts[i].ID == id || strings.EqualFold(accounts[i].Profile.Email, id) {
			accounts[i].ProxyConfig = proxyConfig
			return s.saveAccountsLocked(accounts)
		}
	}
	return fmt.Errorf("未找到账号: %s", id)
}
