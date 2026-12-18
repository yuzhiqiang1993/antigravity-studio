package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

// =========================================================================
// 3. 多账号管理与配额大盘 (Multi-Account & Quota Pool)
// =========================================================================

// accountForIPC 从真实凭据计算可用性，再清空 Token；不修改仓储或调用方持有的账号。
func accountForIPC(account model.AccountInfo) model.AccountInfo {
	account.HasUsableCredential = pool.HasUsableCredential(account)
	account.HasRefreshToken = strings.TrimSpace(account.Tokens.RefreshToken) != ""
	account.Tokens = model.OAuthTokens{}
	return account
}

func accountsForIPC(accounts []model.AccountInfo) []model.AccountInfo {
	projected := make([]model.AccountInfo, len(accounts))
	for i, account := range accounts {
		projected[i] = accountForIPC(account)
	}
	return projected
}

// GetAccounts 获取所有账号列表（Token 脱敏，附带实时凭据可用性）。
func (s *StudioService) GetAccounts() []model.AccountInfo {
	return accountsForIPC(s.accountStore.GetAccounts())
}

// DebugAccountAPI 调试指定账号的白名单上游接口，仅开发者模式可用。
// targetModel 为可选的目标模型 ID（当 endpoint 为 streamGenerateContent 时生效；为空时自动选用账号实际可用模型）。
func (s *StudioService) DebugAccountAPI(accountID string, endpoint string, targetModel ...string) (*model.AccountAPIDebugResult, error) {
	var modelID string
	if len(targetModel) > 0 {
		modelID = targetModel[0]
	}
	return debugAccountAPI(s, accountID, endpoint, modelID)
}

// GetTopRelayBackupAccounts 返回模型或模型族的接力候选预览，不修改配置或服务绑定。
func (s *StudioService) GetTopRelayBackupAccounts(hostAccountID string, modelID string) []model.AccountInfo {
	if s.accountPool == nil {
		return []model.AccountInfo{}
	}
	return accountsForIPC(s.accountPool.GetTopRelayBackupAccounts(hostAccountID, modelID))
}

// GetActiveRelayAssignments 获取当前活跃的代跑接力绑定清单
// 结果附带宿主让位原因，供账号卡片区分“官方限流 / 额度告急 / 待命中”。
func (s *StudioService) GetActiveRelayAssignments() []model.RelayServingAssignment {
	if s.accountPool == nil {
		return []model.RelayServingAssignment{}
	}
	return s.accountPool.AnnotateSuspendedReasons(s.accountPool.GetActiveRelayAssignments())
}

// GetAccountPoolCooldownScopes 返回各账号当前因 429 限流冷却、配额版本锁或断路器熔断而不可用的作用域映射。
func (s *StudioService) GetAccountPoolCooldownScopes() map[string][]string {
	if s.accountPool == nil {
		return map[string][]string{}
	}
	return s.accountPool.GetCooldownScopesByAccount()
}

func emitAccountMutation(s *StudioService, emitServing bool) {
	s.enforceRelayAccountCountGuard()
	if s.eventBus != nil && s.accountStore != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		if emitServing {
			s.eventBus.EmitAccountPoolServingChanged()
		}
	}
}

// SaveAccount 新增或更新账号
func (s *StudioService) SaveAccount(acc model.AccountInfo) error {
	if err := s.accountStore.SaveAccount(acc); err != nil {
		return err
	}
	s.clearSyncAccountTombstones(acc.Profile.Email)
	pruneStaleAccountProxyClients(s)
	emitAccountMutation(s, true)
	return nil
}

func pruneStaleAccountProxyClients(s *StudioService) {
	if s == nil || s.clientRegistry == nil || s.accountStore == nil {
		return
	}
	s.clientRegistry.PruneUnusedProxyClients(s.accountStore.AccountsSnapshotReadOnly())
}

// DeleteAccount 删除指定账号
func (s *StudioService) DeleteAccount(id string) error {
	var deletedEmail string
	if s.accountStore != nil {
		for _, a := range s.accountStore.GetAccounts() {
			if a.ID == id || strings.EqualFold(strings.TrimSpace(a.Profile.Email), strings.TrimSpace(id)) {
				deletedEmail = a.Profile.Email
				break
			}
		}
	}
	if err := s.accountStore.DeleteAccount(id); err != nil {
		return err
	}
	if deletedEmail != "" {
		s.recordSyncAccountDeletions(deletedEmail)
	}
	pruneStaleAccountProxyClients(s)
	emitAccountMutation(s, true)
	return nil
}

// SetPrimaryAccount 设为主账号
func (s *StudioService) SetPrimaryAccount(id string) error {
	if err := s.accountStore.SetPrimaryAccount(id); err != nil {
		return err
	}
	if s.accountPool != nil {
		s.accountPool.ClearCooldown(id)
		s.accountPool.CheckAndRestoreHostRelay()
	}
	emitAccountMutation(s, true)
	return nil
}

func emitAccountStoreAndPoolChanged(s *StudioService) {
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
}

// TogglePinAccount 切换账号的置顶状态
func (s *StudioService) TogglePinAccount(id string) error {
	if err := s.accountStore.TogglePinAccount(id); err != nil {
		return err
	}
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// CleanInvalidAccounts 清理所有错误或过期的失效账号
func (s *StudioService) CleanInvalidAccounts() (int, error) {
	beforeEmails := map[string]bool{}
	if s.accountStore != nil {
		for _, a := range s.accountStore.GetAccounts() {
			if email := strings.ToLower(strings.TrimSpace(a.Profile.Email)); email != "" {
				beforeEmails[email] = true
			}
		}
	}
	count, err := s.accountStore.CleanInvalidAccounts()
	if err != nil {
		return 0, err
	}
	if count > 0 {
		if s.accountStore != nil && len(beforeEmails) > 0 {
			for _, a := range s.accountStore.GetAccounts() {
				delete(beforeEmails, strings.ToLower(strings.TrimSpace(a.Profile.Email)))
			}
			var removed []string
			for email := range beforeEmails {
				removed = append(removed, email)
			}
			s.recordSyncAccountDeletions(removed...)
		}
		pruneStaleAccountProxyClients(s)
	}
	emitAccountMutation(s, true)
	return count, nil
}

// GetCustomTags 获取全局自定义分类标签列表
func (s *StudioService) GetCustomTags() []string {
	if s.accountStore == nil {
		return []string{}
	}
	return s.accountStore.GetCustomTags()
}

// GetSuppressedHostSyncEmails 获取用户主动删除后暂停宿主自动同步的邮箱列表
func (s *StudioService) GetSuppressedHostSyncEmails() []string {
	if s.accountStore == nil {
		return []string{}
	}
	return s.accountStore.GetSuppressedHostSyncEmails()
}

// CreateCustomTag 创建全局自定义分类标签
func (s *StudioService) CreateCustomTag(tag string) error {
	if err := s.accountStore.CreateCustomTag(tag); err != nil {
		return err
	}
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *StudioService) RenameCustomTag(oldTag, newTag string) error {
	if err := s.accountStore.RenameCustomTag(oldTag, newTag); err != nil {
		return err
	}
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// DeleteCustomTag 删除全局自定义分类标签并级联移除
func (s *StudioService) DeleteCustomTag(tag string) error {
	if err := s.accountStore.DeleteCustomTag(tag); err != nil {
		return err
	}
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// UpdateAccountTags 更新账号标签与备注
func (s *StudioService) UpdateAccountTags(id string, tags []string, note string) error {
	if err := s.accountStore.UpdateAccountTags(id, tags, note); err != nil {
		return err
	}
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// UpdateAccountNote 单独更新账号自定义备注（空串清除），保留既有标签不变
func (s *StudioService) UpdateAccountNote(id string, note string) error {
	if err := s.accountStore.UpdateAccountNote(id, note); err != nil {
		return err
	}
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// UpdateAccountUltraTier 更新账号的 Ultra 倍率档位标记（"5x" | "20x" | ""，空串恢复自动识别）
func (s *StudioService) UpdateAccountUltraTier(id string, ultraTier string) error {
	if err := s.accountStore.UpdateAccountUltraTier(id, ultraTier); err != nil {
		return err
	}
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// UpdateAccountProxyConfig 更新单个账号的专属出站代理配置
func (s *StudioService) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	normalized, err := normalizeAccountProxyConfig(proxyConfig, s.gatewayPort())
	if err != nil {
		return err
	}
	if err := s.accountStore.UpdateAccountProxyConfig(id, normalized); err != nil {
		return err
	}
	pruneStaleAccountProxyClients(s)
	emitAccountStoreAndPoolChanged(s)
	return nil
}

// StartGoogleOAuth 启动本地回调监听并生成 Google 授权 URL
func (s *StudioService) StartGoogleOAuth(openBrowser bool) (*auth.OAuthURLResponse, error) {
	return s.oauthFlowManager().StartOAuthFlow(openBrowser)
}

// CancelOAuthFlow 取消当前正在进行的 Google OAuth 流程
func (s *StudioService) CancelOAuthFlow() {
	s.oauthFlowManager().CancelAuthorization()
}

// WaitForOAuthResult 供前端显式挂起等待 OAuth 结果
func (s *StudioService) WaitForOAuthResult(timeoutSeconds int) (*model.AccountInfo, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 120
	}
	acc, err := s.oauthFlowManager().WaitForOAuthResult(time.Duration(timeoutSeconds) * time.Second)
	if err != nil {
		return nil, err
	}
	if acc != nil {
		if err := s.accountStore.SaveAccount(*acc); err != nil {
			return nil, err
		}
		s.clearSyncAccountTombstones(acc.Profile.Email)
		emitAccountMutation(s, true)
		refreshQuotaAfterSignIn(s, acc)
		projected := accountForIPC(*acc)
		return &projected, nil
	}
	return nil, nil
}

// refreshQuotaAfterSignIn 新账号入池后主动拉取一次额度，
// 避免账号卡片停留在“配额未知”直到下一次定时轮询。
// 异步执行：不拖慢登录返回；失败只记日志，不影响账号入池。
func refreshQuotaAfterSignIn(s *StudioService, acc *model.AccountInfo) {
	if acc == nil || s.quotaService == nil {
		return
	}
	accountID := acc.ID
	s.spawnBackground(false, false, func(ctx context.Context) {
		if _, err := s.quotaService.refreshAccount(ctx, accountID, false, nil); err != nil {
			log.Printf("[Quota] 账号 %s 登录后首次额度刷新失败: %v", accountID, err)
		}
	})
}

// SubmitOAuthCode 提交授权码换取 Token 并保存新账号
//
// 入参既可能是纯 code，也可能是浏览器地址栏里的完整回调 URL，
// 必须统一提取后再向 Google 换票。
func (s *StudioService) SubmitOAuthCode(rawInput string) (*model.AccountInfo, error) {
	code, err := auth.ExtractAuthCode(rawInput)
	if err != nil {
		return nil, err
	}
	manager := s.oauthFlowManager()
	acc, err := manager.ExchangeTokenAndFetchProfile(code)
	if err != nil {
		return nil, err
	}
	// 手动换票已成功，关闭本次授权启动的本地回调监听
	manager.CancelAuthorization()
	if err := s.accountStore.SaveAccount(*acc); err != nil {
		return nil, fmt.Errorf("保存新账号失败: %w", err)
	}
	s.clearSyncAccountTombstones(acc.Profile.Email)
	emitAccountMutation(s, true)
	refreshQuotaAfterSignIn(s, acc)
	projected := accountForIPC(*acc)
	return &projected, nil
}

// ImportBatchInput 批量解析并并发导入输入内容（支持多行 Token、email:token、JSON 及备份数据）
func (s *StudioService) ImportBatchInput(rawText string) (*auth.BatchImportResult, error) {
	res, err := s.oauthFlowManager().ImportBatchRawTextContext(s.operationContext(), rawText)
	if err != nil {
		return nil, err
	}
	if res != nil {
		if len(res.ImportedAccounts) > 0 {
			imported, storeErrors, err := s.accountStore.ImportAuthenticatedAccountsPartial(res.ImportedAccounts)
			if err != nil {
				return nil, err
			}
			res.ImportedAccounts = imported
			if len(storeErrors) > 0 {
				res.Errors = append(res.Errors, storeErrors...)
			}
			res.SuccessCount = len(imported)
			res.FailedCount = len(res.Errors)
			if len(imported) > 0 {
				var emails []string
				for _, a := range imported {
					emails = append(emails, a.Profile.Email)
				}
				s.clearSyncAccountTombstones(emails...)
				emitAccountMutation(s, true)
			}
		}
		projected := *res
		projected.ImportedAccounts = accountsForIPC(res.ImportedAccounts)
		return &projected, nil
	}
	return nil, nil
}

// GetAccountToken 仅在用户明确复制凭据时读取指定账号的 Token，不通过列表或事件下发。
func (s *StudioService) GetAccountToken(accountID string) (string, error) {
	for _, account := range s.accountStore.GetAccounts() {
		if account.ID != accountID {
			continue
		}
		if token := strings.TrimSpace(account.Tokens.RefreshToken); token != "" {
			return token, nil
		}
		if pool.HasUsableCredential(account) {
			return strings.TrimSpace(account.Tokens.AccessToken), nil
		}
		return "", fmt.Errorf("该账号暂无有效 Token")
	}
	return "", fmt.Errorf("account not found: %s", accountID)
}

// ExportAccounts 将当前全部账号安全导出为紧凑 JSON 格式
func (s *StudioService) ExportAccounts() (string, error) {
	accounts := s.accountStore.GetAccounts()
	var exportList []map[string]any
	for _, acc := range accounts {
		if strings.TrimSpace(acc.Tokens.RefreshToken) == "" {
			continue
		}
		item := map[string]any{
			"email":         acc.Profile.Email,
			"refresh_token": acc.Tokens.RefreshToken,
			"refreshToken":  acc.Tokens.RefreshToken,
		}
		if name := strings.TrimSpace(acc.Profile.Name); name != "" {
			item["name"] = name
		}
		if acc.CustomNote != nil && strings.TrimSpace(*acc.CustomNote) != "" {
			item["custom_note"] = strings.TrimSpace(*acc.CustomNote)
		}
		exportList = append(exportList, item)
	}
	if exportList == nil {
		exportList = []map[string]any{}
	}
	bytes, err := json.MarshalIndent(exportList, "", "  ")
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// ExportAccountsForFormat 按目标格式导出凭据；refresh_tokens 仅用于复制，CPA 多账号须使用文件导出。
func (s *StudioService) ExportAccountsForFormat(format string) (string, error) {
	format, err := normalizeAccountExportFormat(format)
	if err != nil {
		return "", err
	}
	if format == "studio" {
		return s.ExportAccounts()
	}
	return formatAccountExport(format, exportableAccounts(s.accountStore.GetAccounts()))
}

// ExportAccountsToFile 安全导出凭据文件；CPA 多账号返回新建目录路径，取消时返回空路径。
func (s *StudioService) ExportAccountsToFile(format string, title string) (string, error) {
	return exportAccountsToFile(s, format, title, mygo.Dialog.Save, mygo.Dialog.Open)
}

// ImportAccounts 批量导入外部账号 JSON
func (s *StudioService) ImportAccounts(jsonContent string) (int, error) {
	trimmed := strings.TrimSpace(jsonContent)
	if trimmed == "" {
		return 0, nil
	}

	// 在完整备份分支前校验平台，避免第三方记录借助 profile 字段绕过凭据边界。
	entries, parseErr := auth.ParseWithError(trimmed)

	// 1. 尝试作为完整的 model.AccountInfo 备份数组反序列化
	var fullAccounts []model.AccountInfo
	if err := json.Unmarshal([]byte(trimmed), &fullAccounts); err == nil && len(fullAccounts) > 0 && fullAccounts[0].Profile.Email != "" {
		if parseErr != nil {
			// 原生完整备份允许仅含 AT；只有完全不带第三方格式标记时才保留此兼容路径。
			var records []map[string]json.RawMessage
			if err := json.Unmarshal([]byte(trimmed), &records); err != nil {
				return 0, parseErr
			}
			for _, record := range records {
				for _, key := range []string{"type", "platform", "credentials"} {
					if _, exists := record[key]; exists {
						return 0, parseErr
					}
				}
			}
		}
		for i := range fullAccounts {
			if fullAccounts[i].ID == "" && strings.TrimSpace(fullAccounts[i].Profile.Email) != "" {
				fullAccounts[i].ID = auth.NewAccountID(fullAccounts[i].Profile.Email)
			}
		}
		count, err := s.accountStore.SaveAccountsBatch(fullAccounts)
		if err != nil {
			return 0, err
		}
		if count > 0 {
			var emails []string
			for _, a := range fullAccounts {
				emails = append(emails, a.Profile.Email)
			}
			s.clearSyncAccountTombstones(emails...)
			pruneStaleAccountProxyClients(s)
			emitAccountMutation(s, true)
		}
		return count, nil
	}

	// 2. 使用已经过结构与平台校验的紧凑凭据/文本解析结果
	if parseErr != nil {
		return 0, parseErr
	}
	if len(entries) == 0 {
		return 0, fmt.Errorf("未能从输入中识别出有效的账号凭据")
	}

	batch := make([]model.AccountInfo, 0, len(entries))
	for _, entry := range entries {
		email := strings.TrimSpace(entry.Email)
		token := strings.TrimSpace(entry.Token)
		if token == "" {
			continue
		}
		if email == "" {
			continue
		}

		acc := model.AccountInfo{
			ID: auth.NewAccountID(email),
			Profile: model.AccountProfile{
				Email: email,
				Name:  entry.Name,
				Tier:  model.TierPro,
			},
			Tokens: model.OAuthTokens{
				RefreshToken: token,
			},
			Status:   model.AccountStatusActive,
			IsActive: false,
		}
		if entry.CustomNote != "" {
			note := entry.CustomNote
			acc.CustomNote = &note
		}
		batch = append(batch, acc)
	}
	count, err := s.accountStore.SaveAccountsBatch(batch)
	if err != nil {
		return 0, err
	}
	if count > 0 {
		var emails []string
		for _, a := range batch {
			emails = append(emails, a.Profile.Email)
		}
		s.clearSyncAccountTombstones(emails...)
		pruneStaleAccountProxyClients(s)
		emitAccountMutation(s, true)
	}
	return count, nil
}
