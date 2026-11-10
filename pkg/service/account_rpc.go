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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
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
	return s.debugAccountAPI(accountID, endpoint, modelID)
}

// GetTopRelayBackupAccounts 返回模型或调度组的接力候选预览，不修改配置或服务绑定。
// 支持 gemini-argon；未指定具体档位时保守要求所有 Argon 档位权限明确可用。
func (s *StudioService) GetTopRelayBackupAccounts(hostAccountID string, modelID string) []model.AccountInfo {
	if s.accountPool == nil {
		return []model.AccountInfo{}
	}
	return accountsForIPC(s.accountPool.GetTopRelayBackupAccounts(hostAccountID, modelID))
}

// GetActiveRelayAssignments 获取当前活跃的代跑接力绑定清单（1:1 对齐 CMP activeRelayAssignments）
// 结果附带宿主让位原因，供账号卡片区分“官方限流 / 额度告急 / 待命中”。
func (s *StudioService) GetActiveRelayAssignments() []model.RelayServingAssignment {
	if s.accountPool == nil {
		return []model.RelayServingAssignment{}
	}
	return s.accountPool.AnnotateSuspendedReasons(s.accountPool.GetActiveRelayAssignments())
}

// GetHostServingAccounts 获取当前宿主代跑服务账号映射表 (1:1 对齐 CMP AccountPoolManager.hostServingAccounts)
func (s *StudioService) GetHostServingAccounts() map[string]string {
	if s.accountPool == nil {
		return map[string]string{}
	}
	return s.accountPool.GetHostServingAccounts()
}

// GetAllServingAccountIDs 获取当前所有正在提供服务的账号 ID 集合 (宿主代跑 + 在途会话代跑)
func (s *StudioService) GetAllServingAccountIDs() []string {
	if s.accountPool == nil {
		return []string{}
	}
	return s.accountPool.GetAllServingAccountIDs()
}

// SaveAccount 新增或更新账号
func (s *StudioService) SaveAccount(acc model.AccountInfo) error {
	return s.accountStore.SaveAccount(acc)
}

// UpdateAccount 契约别名
func (s *StudioService) UpdateAccount(acc model.AccountInfo) error {
	return s.SaveAccount(acc)
}

// DeleteAccount 删除指定账号
func (s *StudioService) DeleteAccount(id string) error {
	return s.accountStore.DeleteAccount(id)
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
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// TogglePinAccount 切换账号的置顶状态
func (s *StudioService) TogglePinAccount(id string) error {
	if err := s.accountStore.TogglePinAccount(id); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// CleanInvalidAccounts 清理所有错误或过期的失效账号
func (s *StudioService) CleanInvalidAccounts() (int, error) {
	count, err := s.accountStore.CleanInvalidAccounts()
	if err != nil {
		return 0, err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return count, nil
}

// GetCustomTags 获取全局自定义分类标签列表
func (s *StudioService) GetCustomTags() []string {
	if s.accountStore == nil {
		return []string{}
	}
	return s.accountStore.GetCustomTags()
}

// CreateCustomTag 创建全局自定义分类标签
func (s *StudioService) CreateCustomTag(tag string) error {
	if err := s.accountStore.CreateCustomTag(tag); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *StudioService) RenameCustomTag(oldTag, newTag string) error {
	if err := s.accountStore.RenameCustomTag(oldTag, newTag); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// DeleteCustomTag 删除全局自定义分类标签并级联移除
func (s *StudioService) DeleteCustomTag(tag string) error {
	if err := s.accountStore.DeleteCustomTag(tag); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountTags 更新账号标签与备注
func (s *StudioService) UpdateAccountTags(id string, tags []string, note string) error {
	if err := s.accountStore.UpdateAccountTags(id, tags, note); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountNote 更新指定账号自定义备注
func (s *StudioService) UpdateAccountNote(id string, note string) error {
	if err := s.accountStore.UpdateAccountNote(id, note); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountTier 更新账号订阅等级
func (s *StudioService) UpdateAccountTier(id string, tier string) error {
	if err := s.accountStore.UpdateAccountTier(id, model.AccountTier(tier)); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// UpdateAccountProxyConfig 更新单个账号的专属出站代理配置
func (s *StudioService) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	if err := s.accountStore.UpdateAccountProxyConfig(id, proxyConfig); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return nil
}

// StartGoogleOAuth 启动本地回调监听并生成 Google 授权 URL
func (s *StudioService) StartGoogleOAuth(openBrowser bool) (*auth.OAuthURLResponse, error) {
	return auth.GetDefaultOAuthManager().StartOAuthFlow(openBrowser)
}

// CancelOAuthFlow 取消当前正在进行的 Google OAuth 流程
func (s *StudioService) CancelOAuthFlow() {
	auth.GetDefaultOAuthManager().CancelAuthorization()
}

// WaitForOAuthResult 供前端显式挂起等待 OAuth 结果
func (s *StudioService) WaitForOAuthResult(timeoutSeconds int) (*model.AccountInfo, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 120
	}
	acc, err := auth.GetDefaultOAuthManager().WaitForOAuthResult(time.Duration(timeoutSeconds) * time.Second)
	if err != nil {
		return nil, err
	}
	if acc != nil {
		if err := s.accountStore.SaveAccount(*acc); err != nil {
			return nil, err
		}
		if s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
			s.eventBus.EmitAccountPoolServingChanged()
		}
		s.refreshQuotaAfterSignIn(acc)
		projected := accountForIPC(*acc)
		return &projected, nil
	}
	return nil, nil
}

// refreshQuotaAfterSignIn 新账号入池后主动拉取一次额度，
// 避免账号卡片停留在“配额未知”直到下一次定时轮询。
// 异步执行：不拖慢登录返回；失败只记日志，不影响账号入池。
func (s *StudioService) refreshQuotaAfterSignIn(acc *model.AccountInfo) {
	if acc == nil || s.quotaService == nil {
		return
	}
	s.lifecycleMu.Lock()
	if s.closed || s.lifecycleCtx == nil {
		s.lifecycleMu.Unlock()
		return
	}
	ctx := s.lifecycleCtx
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()

	accountID := acc.ID
	go func() {
		defer s.backgroundWG.Done()
		if _, err := s.quotaService.RefreshAccount(ctx, accountID); err != nil {
			log.Printf("[Quota] 账号 %s 登录后首次额度刷新失败: %v", accountID, err)
		}
	}()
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
	manager := auth.GetDefaultOAuthManager()
	acc, err := manager.ExchangeTokenAndFetchProfile(code)
	if err != nil {
		return nil, err
	}
	// 手动换票已成功，关闭本次授权启动的本地回调监听
	manager.CancelAuthorization()
	if err := s.accountStore.SaveAccount(*acc); err != nil {
		return nil, fmt.Errorf("保存新账号失败: %w", err)
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	s.refreshQuotaAfterSignIn(acc)
	projected := accountForIPC(*acc)
	return &projected, nil
}

// ImportBatchInput 批量解析并并发导入输入内容（支持多行 Token、email:token、JSON 及备份数据）
func (s *StudioService) ImportBatchInput(rawText string) (*auth.BatchImportResult, error) {
	res, err := auth.GetDefaultOAuthManager().ImportBatchRawText(rawText)
	if err != nil {
		return nil, err
	}
	if res != nil {
		for _, acc := range res.ImportedAccounts {
			_ = s.accountStore.ImportAuthenticatedAccount(acc)
		}
		if len(res.ImportedAccounts) > 0 && s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		}
		projected := *res
		projected.ImportedAccounts = accountsForIPC(res.ImportedAccounts)
		return &projected, nil
	}
	return nil, nil
}

// ImportManualToken 通过给定的 refresh_token 换取凭据与用户资料并入库
func (s *StudioService) ImportManualToken(token string) (*model.AccountInfo, error) {
	acc, err := auth.GetDefaultOAuthManager().ImportRefreshToken(token)
	if err != nil {
		return nil, err
	}
	if acc != nil {
		if err := s.accountStore.SaveAccount(*acc); err != nil {
			return nil, err
		}
		if s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		}
		projected := accountForIPC(*acc)
		return &projected, nil
	}
	return nil, nil
}

// ImportBatchTokens 批量导入多条 refresh_token (兼容旧接口)
func (s *StudioService) ImportBatchTokens(tokens []string) ([]model.AccountInfo, error) {
	accounts, err := auth.GetDefaultOAuthManager().ImportBatchRefreshTokens(tokens)
	if err != nil {
		return nil, err
	}
	for _, acc := range accounts {
		_ = s.accountStore.ImportAuthenticatedAccount(acc)
	}
	if len(accounts) > 0 && s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
	return accountsForIPC(accounts), nil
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

// ExportAccounts 将当前全部账号安全导出为紧凑 JSON 格式（对齐 KMP 标准 JSON 数组格式）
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
	return s.exportAccountsToFile(format, title, mygo.Dialog.Save, mygo.Dialog.Open)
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
		count := 0
		for _, acc := range fullAccounts {
			if acc.Profile.Email != "" {
				if acc.ID == "" {
					acc.ID = auth.NewAccountID(acc.Profile.Email)
				}
				if err := s.accountStore.SaveAccount(acc); err == nil {
					count++
				}
			}
		}
		if count > 0 && s.eventBus != nil {
			s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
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

	count := 0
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
		if err := s.accountStore.SaveAccount(acc); err == nil {
			count++
		}
	}

	if count > 0 && s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
	return count, nil
}

// WakeAccount 真实向上游发送 streamGenerateContent 请求唤醒并探测指定账号会话
func (s *StudioService) WakeAccount(accountID string, targetModel string, prompt string) (*auth.AccountWakeResult, error) {
	accounts := s.accountStore.GetAccounts()
	var target *model.AccountInfo
	for i := range accounts {
		if accounts[i].ID == accountID {
			target = &accounts[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("account not found: %s", accountID)
	}

	token := target.Tokens.AccessToken
	if token == "" || (target.Tokens.ExpiryTimestamp > 0 && target.Tokens.ExpiryTimestamp <= time.Now().Unix()+60) {
		if target.Tokens.RefreshToken != "" {
			refreshed, err := s.refreshAccountToken(target.Tokens.RefreshToken)
			if err == nil && refreshed != "" {
				token = refreshed
			}
		}
	}

	return auth.WakeAccount(target, token, targetModel, prompt, s.clientRegistry)
}

// QuickWakeAccount 快捷唤醒指定单账号（支持 targets 并发探测与独立生命周期）。
func (s *StudioService) QuickWakeAccount(accountID string, targets []model.AccountWakeTarget, prompt string) (*model.AccountWakeItemState, error) {
	s.lifecycleMu.Lock()
	closed := s.closed
	s.lifecycleMu.Unlock()
	if closed {
		return nil, fmt.Errorf("服务已关闭")
	}
	if s.accountWake == nil {
		return nil, fmt.Errorf("账号唤醒服务未初始化")
	}
	return s.accountWake.WakeSingle(s.operationContext(), accountID, targets, prompt)
}

// StopQuickWakeAccount 中止指定单账号的快捷唤醒任务。
func (s *StudioService) StopQuickWakeAccount(accountID string) error {
	if s.accountWake == nil {
		return nil
	}
	s.accountWake.StopSingle(accountID)
	return nil
}

// PrepareAccountWake 初始化账号唤醒选择态与进度快照。
func (s *StudioService) PrepareAccountWake(accounts []model.AccountWakeSelectionAccount) model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	all := s.accountStore.GetAccounts()
	if len(accounts) == 0 {
		return s.accountWake.Prepare(all)
	}
	wanted := make(map[string]bool, len(accounts))
	for _, account := range accounts {
		wanted[account.AccountID] = true
	}
	filtered := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range all {
		if wanted[account.ID] {
			filtered = append(filtered, account)
		}
	}
	return s.accountWake.Prepare(filtered)
}

// SetAccountWakeSelection 设置唤醒账号的选中态；传空 accountIDs 表示全选或全不选。
func (s *StudioService) SetAccountWakeSelection(accountIDs []string, selected bool) model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.SetSelected(accountIDs, selected)
}

// StartAccountWake 启动后端托管的批量账号唤醒任务。
func (s *StudioService) StartAccountWake(req model.AccountWakeRequest) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.accountWake == nil {
		return fmt.Errorf("账号唤醒服务未初始化")
	}
	return s.accountWake.Start(req)
}

// StopAccountWake 中止当前批量唤醒任务。
func (s *StudioService) StopAccountWake() model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.Stop()
}

// GetAccountWakeProgress 返回当前批量唤醒进度。
func (s *StudioService) GetAccountWakeProgress() model.AccountWakeProgress {
	if s.accountWake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.accountWake.GetProgress()
}

// GetAvailableClaudeModels 获取候选 Claude 官方模型（1:1 对齐 CMP getAvailableClaudeModels）
func (s *StudioService) GetAvailableClaudeModels() []auth.ClaudeModelOption {
	if s.claudeScreening == nil {
		return nil
	}
	officialModels := s.catalogProbe.Models()
	models := auth.ExtractClaudeModels(officialModels)
	s.claudeScreening.SetAvailableModels(models)
	return models
}

// PrepareClaudeScreening 初始化 Claude 批量筛查进度状态（1:1 对齐 CMP prepareScreening）
func (s *StudioService) PrepareClaudeScreening(defaultRounds, modelCount int) auth.ClaudeScreeningProgress {
	if s.claudeScreening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	models := s.GetAvailableClaudeModels()
	if modelCount <= 0 {
		modelCount = len(models)
	}
	s.claudeScreening.PrepareScreening(s.accountStore.GetAccounts(), defaultRounds, modelCount)
	return s.claudeScreening.GetProgress()
}

// ToggleClaudeScreeningAccount 切换筛查单个账号的选中态
func (s *StudioService) ToggleClaudeScreeningAccount(accountID string, isSelected bool) {
	if s.claudeScreening != nil {
		s.claudeScreening.ToggleAccountSelection(accountID, isSelected)
	}
}

// SetAllClaudeScreeningSelected 批量切换筛查账号全选/全不选
func (s *StudioService) SetAllClaudeScreeningSelected(selected bool) {
	if s.claudeScreening != nil {
		s.claudeScreening.SetAllSelected(selected)
	}
}

// StartClaudeScreening 启动 Claude 批量发信筛查
func (s *StudioService) StartClaudeScreening(modelIDs []string, rounds, concurrency int) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.claudeScreening == nil {
		return fmt.Errorf("筛查服务未初始化")
	}
	allOptions := s.GetAvailableClaudeModels()
	var selectedOptions []auth.ClaudeModelOption
	if len(modelIDs) > 0 {
		lookup := make(map[string]bool, len(modelIDs))
		for _, id := range modelIDs {
			lookup[id] = true
		}
		for _, opt := range allOptions {
			if lookup[opt.ID] {
				selectedOptions = append(selectedOptions, opt)
			}
		}
	} else {
		selectedOptions = allOptions
	}

	opts := auth.ScreeningOptions{
		Models:      selectedOptions,
		Rounds:      rounds,
		Concurrency: concurrency,
	}

	ctx := s.lifecycleCtx
	if ctx == nil {
		ctx = context.Background()
	}
	return s.claudeScreening.StartScreening(ctx, s.accountStore.GetAccounts(), opts)
}

// StopClaudeScreening 中止正在进行的 Claude 筛查
func (s *StudioService) StopClaudeScreening() {
	if s.claudeScreening != nil {
		s.claudeScreening.StopScreening()
	}
}

// ApplyClaudeScreeningResults 将筛查出的状态结果批量持久化回写账号库
func (s *StudioService) ApplyClaudeScreeningResults() (int, error) {
	if s.claudeScreening == nil {
		return 0, fmt.Errorf("筛查服务未初始化")
	}
	count, err := s.claudeScreening.ApplyScreeningResults()
	if count > 0 && s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
	}
	return count, err
}

// GetClaudeScreeningProgress 查询当前 Claude 筛查的实时进度
func (s *StudioService) GetClaudeScreeningProgress() auth.ClaudeScreeningProgress {
	if s.claudeScreening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	return s.claudeScreening.GetProgress()
}

// GetHostActiveEmails 返回宿主当前（含 60s 宽限期）的活跃登录邮箱。
func (s *StudioService) GetHostActiveEmails() map[string]string {
	if s.hostAccountSync != nil {
		return s.hostAccountSync.ActiveHostEmails()
	}
	return map[string]string{"ide": "", "app_cli": "", "app": "", "cli": "", "vscode": ""}
}

// SyncHostAccounts 立即触发一次宿主账号同步（对齐 KMP syncHostAccounts）。
func (s *StudioService) SyncHostAccounts() []model.AccountInfo {
	if s.hostAccountSync != nil {
		if err := s.hostAccountSync.SyncContext(s.operationContext()); err != nil {
			log.Printf("[Host] sync accounts: %v", err)
		}
	}
	accounts := s.accountStore.GetAccounts()
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(accounts)
		s.eventBus.EmitAccountPoolServingChanged()
	}
	return accountsForIPC(accounts)
}

// SwitchAccount 逐项更新认证并处理宿主，单项失败不撤销其他已完成项。
func (s *StudioService) SwitchAccount(req model.AccountSwitchRequest) (*model.AccountSwitchReport, error) {
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return nil, context.Canceled
	}
	if s.lifecycleCtx == nil {
		s.lifecycleCtx, s.lifecycleCancel = context.WithCancel(context.Background())
	}
	ctx := s.lifecycleCtx
	// Close waits for in-flight updates and any item-local recovery before releasing the app lock.
	s.backgroundWG.Add(1)
	s.lifecycleMu.Unlock()
	defer s.backgroundWG.Done()

	if s.configStore != nil {
		host.DefaultProcessManager.SetCustomPaths(s.configStore.Get().CustomHostPaths)
	}
	report, err := func() (report *model.AccountSwitchReport, switchErr error) {
		if s.hostAccountSync != nil {
			if err := s.hostAccountSync.BeginSwitch(ctx, req.ApplyToAppCli || req.ApplyToIDE, req.ApplyToIDE); err != nil {
				return nil, err
			}
			defer func() { s.hostAccountSync.EndSwitch(switchErr) }()
		}
		coordinator := host.NewAccountSwitchCoordinator(s.accountStore, s.clientRegistry)
		return coordinator.ExecuteSwitchContext(ctx, req, func(phase string) {
			if s.eventBus != nil && ctx.Err() == nil {
				s.eventBus.Emit("account_switch_progress", map[string]any{"phase": phase})
			}
		})
	}()
	if report != nil {
		projected := *report
		projected.AppliedAccount = accountForIPC(report.AppliedAccount)
		report = &projected
	}

	if err == nil && s.hostAccountSync != nil {
		if syncErr := s.hostAccountSync.SyncContext(ctx); syncErr != nil {
			log.Printf("[Host] sync after switch: %v", syncErr)
		}
	}
	if ctx.Err() != nil {
		return report, err
	}
	if s.accountPool != nil {
		s.accountPool.CheckAndRestoreHostRelay()
	}
	if s.eventBus != nil {
		s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
		s.eventBus.Emit(EventHostActiveEmailsChanged, s.GetHostActiveEmails())
		s.eventBus.EmitAccountPoolServingChanged()
	}
	s.notifySwitchResult(report, err)
	return report, err
}

// notifySwitchResult 在开启桌面通知时汇报切号结果。
//
// 只显示简短结果，文件和进程细节不进入桌面通知。
func (s *StudioService) notifySwitchResult(report *model.AccountSwitchReport, err error) {
	if err != nil {
		s.notifyDesktop("账号切换失败，请重试")
		return
	}
	if report == nil {
		return
	}
	if report.OverallStatus == model.SwitchOverallError {
		s.notifyDesktop("账号切换失败，请重试")
		return
	}
	if !report.PrimaryAccountUpdated {
		s.notifyDesktop("切号未完成，部分登录信息已更新，请重试")
		return
	}
	for _, target := range report.Targets {
		if target.Status == model.SwitchTargetFailed {
			s.notifyDesktop("账号已切换，部分应用更新未完成。启动或重启后请确认账号")
			return
		}
	}
	s.notifyDesktop("账号已切换，启动或重启应用后生效")
}

// GetQuotas 获取所有账号配额快照
func (s *StudioService) GetQuotas() map[string]model.AccountQuotaSnapshot {
	return s.accountStore.GetQuotas()
}

// GetQuotaRefreshStates 获取后台调度的真实倒计时和在途状态，不请求上游。
func (s *StudioService) GetQuotaRefreshStates() map[string]model.QuotaRefreshState {
	if s.quotaPoller == nil {
		return map[string]model.QuotaRefreshState{}
	}
	return s.quotaPoller.RefreshStates()
}

// RefreshQuotas 向 Google 官方上游真实拉取所有账号的最新配额。
func (s *StudioService) RefreshQuotas() (map[string]model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAll(s.operationContext())
}

// RefreshAccountQuota 单独向 Google 官方上游真实拉取指定账号的最新配额。
func (s *StudioService) RefreshAccountQuota(accountID string) (*model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAccount(s.operationContext(), accountID)
}

// refreshAccountToken 用 refreshToken 换取新的 accessToken，并回写到账号存储。
//
// 供 `SyncOfficialModels` 与代理链路的 401 自动续期复用。
func (s *StudioService) refreshAccountToken(refreshToken string) (string, error) {
	return s.refreshAccountTokenContext(s.operationContext(), refreshToken)
}

func (s *StudioService) refreshAccountTokenContext(ctx context.Context, refreshToken string) (string, error) {
	var acc *model.AccountInfo
	if s.accountStore != nil {
		for _, a := range s.accountStore.GetAccounts() {
			if a.Tokens.RefreshToken == refreshToken {
				copyA := a
				acc = &copyA
				break
			}
		}
	}
	accessToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, refreshToken, acc, s.clientRegistry)
	if err != nil {
		return "", err
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// 回写新 token 到对应账号
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].Tokens.RefreshToken == refreshToken {
			accounts[i].Tokens.AccessToken = accessToken
			accounts[i].Tokens.ExpiryTimestamp = expiresAt
			if saveErr := s.accountStore.SaveAccount(accounts[i]); saveErr == nil && s.eventBus != nil {
				s.eventBus.EmitAccountListChanged(s.accountStore.GetAccounts())
			}
			break
		}
	}
	return accessToken, nil
}
