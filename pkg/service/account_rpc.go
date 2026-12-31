package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/accountmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
)

func SkipBatchQuotaRefresh(account model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	return quotas.SkipBatchRefresh(account, snap)
}

func (s *StudioService) accounts() *accountmgr.Service {
	if s != nil && s.accountsSvc != nil {
		return s.accountsSvc
	}
	return s.buildAccountsService()
}

func (s *StudioService) buildAccountsService() *accountmgr.Service {
	a := &accountmgr.Service{
		Accounts: s.accountStore, Config: s.configStore, Identities: s.identities, Pool: s.accountPool,
		Clients: s.clientRegistry, OAuth: s.oauthManager, Wake: s.accountWake, Screening: s.claudeScreening,
		HostSync: s.hostAccountSync, NewSwitchCoordinator: s.newAccountSwitchCoordinator, VisibleModels: s.visibleOfficialModels,
		Sync: &s.syncCoord, Tasks: &s.lifecycle, Quotas: s.quotaService,
		Window: s.window, UserAgent: s.officialUserAgentProvider, GatewayPort: s.gatewayPort, EnforceRelay: s.enforceRelayAccountCountGuard,
		RefreshScheduling: func() {
			if s.quotaPoller != nil {
				s.quotaPoller.Wake()
			}
			s.hud.EnqueuePush(s.cdpManager, "")
		},
		HostChanged: func() { s.upstream().HostAccountChanged() }, Notify: s.notifyDesktop,
		OpenBrowserURL:        s.browserManager().OpenURL,
		SetPendingOAuthBind:   s.browserCoord.SetPendingOAuthBinding,
		ClearPendingOAuthBind: s.browserCoord.ClearPendingOAuthBinding,
		ApplyPendingOAuthBind: s.applyPendingOAuthBrowserBind,
		UnbindAccountBrowser:  s.browserManager().UnbindAccount,
		ScanProxyHints:        s.browserManager().PasswordProxyHints,
		NodeCheckSnapshot:     s.GetNodeCheckSnapshot,
		BoundBrowserSummary:   s.browserManager().GetBoundManagedProfileSummary,
		SyncBoundBrowser:      s.browserManager().SyncBoundProfileProxy,
	}
	if s.eventBus != nil {
		a.Events = s.eventBus
	}
	return a
}

// GetAccounts 获取所有账号列表（Token 脱敏，附带实时凭据可用性）。
func (s *StudioService) GetAccounts() []model.AccountInfo {
	return accountmgr.ListForIPC(s.accountStore.AccountsSnapshotReadOnly())
}

// DebugAccountAPI 调试指定账号的白名单上游接口，仅开发者模式可用。
// targetModel 为可选的目标模型 ID（当 endpoint 为 streamGenerateContent 时生效；为空时自动选用账号实际可用模型）。
func (s *StudioService) DebugAccountAPI(accountID string, endpoint string, targetModel ...string) (*model.AccountAPIDebugResult, error) {
	return s.accounts().DebugAccountAPI(accountID, endpoint, targetModel...)
}

// GetTopRelayBackupAccounts 返回模型或模型族的接力候选预览，不修改配置或服务绑定。
func (s *StudioService) GetTopRelayBackupAccounts(hostAccountID string, modelID string) []model.AccountInfo {
	return s.accounts().GetTopRelayBackupAccounts(hostAccountID, modelID)
}

// GetActiveRelayAssignments 获取当前活跃的代跑接力绑定清单
// 结果附带宿主让位原因，供账号卡片区分“官方限流 / 额度告急 / 待命中”。
func (s *StudioService) GetActiveRelayAssignments() []model.RelayServingAssignment {
	return s.accounts().GetActiveRelayAssignments()
}

// GetAccountPoolCooldownScopes 返回各账号当前因 429 限流冷却、配额版本锁或断路器熔断而不可用的作用域映射。
func (s *StudioService) GetAccountPoolCooldownScopes() map[string][]string {
	return s.accounts().GetAccountPoolCooldownScopes()
}

// GetAccountProxyRisks 返回连续上游传输故障达到风险阈值的账号映射（账号 ID -> 连续失败次数）。
func (s *StudioService) GetAccountProxyRisks() map[string]int {
	return s.accounts().GetProxyRiskAccounts()
}

// GetAccountProxyRecoveryPlan 聚合指定账号的代理故障信号、本机健康代理候选、最近节点体检结果与托管浏览器绑定状态。
func (s *StudioService) GetAccountProxyRecoveryPlan(accountID string) (model.AccountProxyRecoveryPlan, error) {
	return s.accounts().GetAccountProxyRecoveryPlan(accountID)
}

// ApplyAccountProxyFix 应用新的账号专属代理、清除代理风险计数，并按需同步其绑定的托管浏览器代理与时区。
func (s *StudioService) ApplyAccountProxyFix(req model.ApplyAccountProxyFixRequest) (model.ApplyAccountProxyFixResult, error) {
	return s.accounts().ApplyAccountProxyFix(req)
}

// PickAccountImportFiles 弹出原生多选文件选择器挑选一个或多个 RT / JSON 凭据文件。
func (s *StudioService) PickAccountImportFiles(title string) ([]string, error) {
	return s.desktop().PickAccountImportFiles(title)
}

// SaveAccount 新增或更新账号
func (s *StudioService) SaveAccount(acc model.AccountInfo) error {
	return s.accounts().SaveAccount(acc)
}

// DeleteAccount 删除指定账号
func (s *StudioService) DeleteAccount(id string) error {
	return s.accounts().DeleteAccount(id)
}

// SetPrimaryAccount 设为主账号
func (s *StudioService) SetPrimaryAccount(id string) error {
	return s.accounts().SetPrimaryAccount(id)
}

// SetAccountDisabled 设置本机账号的手动禁用状态。
func (s *StudioService) SetAccountDisabled(id string, disabled bool) error {
	return s.accounts().SetAccountDisabled(id, disabled)
}

// TogglePinAccount 切换账号的置顶状态
func (s *StudioService) TogglePinAccount(id string) error {
	return s.accounts().TogglePinAccount(id)
}

// CleanInvalidAccounts 清理所有错误或过期的失效账号
func (s *StudioService) CleanInvalidAccounts() (int, error) {
	return s.accounts().CleanInvalidAccounts()
}

// GetCustomTags 获取全局自定义分类标签列表
func (s *StudioService) GetCustomTags() []string {
	return s.accounts().GetCustomTags()
}

// GetSuppressedHostSyncEmails 获取用户主动删除后暂停宿主自动同步的邮箱列表
func (s *StudioService) GetSuppressedHostSyncEmails() []string {
	return s.accounts().GetSuppressedHostSyncEmails()
}

// CreateCustomTag 创建全局自定义分类标签
func (s *StudioService) CreateCustomTag(tag string) error {
	return s.accounts().CreateCustomTag(tag)
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *StudioService) RenameCustomTag(oldTag, newTag string) error {
	return s.accounts().RenameCustomTag(oldTag, newTag)
}

// DeleteCustomTag 删除全局自定义分类标签并级联移除
func (s *StudioService) DeleteCustomTag(tag string) error {
	return s.accounts().DeleteCustomTag(tag)
}

// BatchUpdateAccountTags 根据确认时的账号身份追加或移除标签，保留最新备注。
func (s *StudioService) BatchUpdateAccountTags(confirmed map[string]string, tags []string, remove bool) (int, error) {
	return s.accounts().BatchUpdateAccountTags(confirmed, tags, remove)
}

// UpdateAccountTags 更新账号标签与备注
func (s *StudioService) UpdateAccountTags(id string, tags []string, note string) error {
	return s.accounts().UpdateAccountTags(id, tags, note)
}

// UpdateAccountNote 单独更新账号自定义备注（空串清除），保留既有标签不变
func (s *StudioService) UpdateAccountNote(id string, note string) error {
	return s.accounts().UpdateAccountNote(id, note)
}

// UpdateAccountUltraTier 更新账号的 Ultra 倍率档位标记（"5x" | "20x" | ""，空串恢复自动识别）
func (s *StudioService) UpdateAccountUltraTier(id string, ultraTier string) error {
	return s.accounts().UpdateAccountUltraTier(id, ultraTier)
}

// UpdateAccountProxyConfig 更新单个账号的专属出站代理配置
func (s *StudioService) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	return s.accounts().UpdateAccountProxyConfig(id, proxyConfig)
}

// StartAccountReauthorization 重新授权指定账号，在换票时核验邮箱。
func (s *StudioService) StartAccountReauthorization(accountID string, openBrowser bool) (*auth.OAuthURLResponse, error) {
	return s.accounts().StartAccountReauthorization(accountID, openBrowser)
}

// StartAccountReauthorizationWithOptions 按指定或已绑定的浏览器 Profile 拉起账号重新授权。
func (s *StudioService) StartAccountReauthorizationWithOptions(accountID string, opts model.StartOAuthBrowserOptions) (*auth.OAuthURLResponse, error) {
	return s.accounts().StartAccountReauthorizationWithOptions(accountID, opts)
}

// StartGoogleOAuth 启动本地回调监听并生成 Google 授权 URL
func (s *StudioService) StartGoogleOAuth(openBrowser bool) (*auth.OAuthURLResponse, error) {
	return s.accounts().StartGoogleOAuth(openBrowser)
}

// StartGoogleOAuthWithOptions 按指定浏览器/Profile 拉起 Google OAuth，并在授权成功后可选自动绑定给新账号。
func (s *StudioService) StartGoogleOAuthWithOptions(opts model.StartOAuthBrowserOptions) (*auth.OAuthURLResponse, error) {
	return s.accounts().StartGoogleOAuthWithOptions(opts)
}

// CancelOAuthFlow 取消当前正在进行的 Google OAuth 流程
func (s *StudioService) CancelOAuthFlow() {
	s.accounts().CancelOAuthFlow()
}

// WaitForOAuthResult 供前端显式挂起等待 OAuth 结果
func (s *StudioService) WaitForOAuthResult(timeoutSeconds int) (*model.AccountInfo, error) {
	return s.accounts().WaitForOAuthResult(timeoutSeconds)
}

// SubmitOAuthCode 提交授权码换取 Token 并保存新账号
//
// 入参既可能是纯 code，也可能是浏览器地址栏里的完整回调 URL，
// 必须统一提取后再向 Google 换票。
func (s *StudioService) SubmitOAuthCode(rawInput string) (*model.AccountInfo, error) {
	return s.accounts().SubmitOAuthCode(rawInput)
}

// ImportBatchInput 批量解析并并发导入输入内容（支持多行 Token、email:token、JSON 及备份数据）
func (s *StudioService) ImportBatchInput(rawText string) (*auth.BatchImportResult, error) {
	return s.accounts().ImportBatchInput(rawText)
}

// GetAccountToken 仅在用户明确复制凭据时读取指定账号的 Token，不通过列表或事件下发。
func (s *StudioService) GetAccountToken(accountID string) (string, error) {
	return s.accounts().GetAccountToken(accountID)
}

// RevokeAccountRefreshToken 向 Google 撤销指定账号的反重力 OAuth 授权以使所有历史 RT 失效，并清空本机旧凭据。
func (s *StudioService) RevokeAccountRefreshToken(accountID string) (*model.RevokeRefreshTokenResult, error) {
	return s.accounts().RevokeAccountRefreshToken(accountID)
}

// ExportAccounts 将当前全部账号安全导出为紧凑 JSON 格式
func (s *StudioService) ExportAccounts() (string, error) {
	return s.accounts().ExportAccounts()
}

// ExportAccountsForFormat 按目标格式导出凭据；refresh_tokens 仅用于复制，CPA 多账号须使用文件导出。
func (s *StudioService) ExportAccountsForFormat(format string) (string, error) {
	return s.accounts().ExportAccountsForFormat(format)
}

// ExportAccountsToFile 安全导出凭据文件；CPA 多账号返回新建目录路径，取消时返回空路径。
func (s *StudioService) ExportAccountsToFile(format string, title string) (string, error) {
	return s.accounts().ExportAccountsToFile(format, title)
}

// ImportAccounts 批量导入外部账号 JSON
func (s *StudioService) ImportAccounts(jsonContent string) (int, error) {
	return s.accounts().ImportAccounts(jsonContent)
}

// QuickWakeAccount 快捷唤醒指定单账号（支持 targets 并发探测与独立生命周期）。
func (s *StudioService) QuickWakeAccount(accountID string, targets []model.AccountWakeTarget, prompt string) (*model.AccountWakeItemState, error) {
	return s.accounts().QuickWakeAccount(accountID, targets, prompt)
}

// StopQuickWakeAccount 中止指定单账号的快捷唤醒任务。
func (s *StudioService) StopQuickWakeAccount(accountID string) error {
	return s.accounts().StopQuickWakeAccount(accountID)
}

// PrepareAccountWake 初始化账号唤醒选择态与进度快照。
func (s *StudioService) PrepareAccountWake(accounts []model.AccountWakeSelectionAccount) model.AccountWakeProgress {
	return s.accounts().PrepareAccountWake(accounts)
}

// SetAccountWakeSelection 设置唤醒账号的选中态；传空 accountIDs 表示全选或全不选。
func (s *StudioService) SetAccountWakeSelection(accountIDs []string, selected bool) model.AccountWakeProgress {
	return s.accounts().SetAccountWakeSelection(accountIDs, selected)
}

// StartAccountWake 启动后端托管的批量账号唤醒任务。
func (s *StudioService) StartAccountWake(req model.AccountWakeRequest) error {
	return s.accounts().StartAccountWake(req)
}

// StopAccountWake 中止当前批量唤醒任务。
func (s *StudioService) StopAccountWake() model.AccountWakeProgress {
	return s.accounts().StopAccountWake()
}

// GetAccountWakeProgress 返回当前批量唤醒进度。
func (s *StudioService) GetAccountWakeProgress() model.AccountWakeProgress {
	return s.accounts().GetAccountWakeProgress()
}

// GetAvailableClaudeModels 获取候选 Claude 官方模型
func (s *StudioService) GetAvailableClaudeModels() []auth.ClaudeModelOption {
	return s.accounts().GetAvailableClaudeModels()
}

// PrepareClaudeScreening 初始化 Claude 批量筛查进度状态
func (s *StudioService) PrepareClaudeScreening(defaultRounds, modelCount int) auth.ClaudeScreeningProgress {
	return s.accounts().PrepareClaudeScreening(defaultRounds, modelCount)
}

// ToggleClaudeScreeningAccount 切换筛查单个账号的选中态
func (s *StudioService) ToggleClaudeScreeningAccount(accountID string, isSelected bool) {
	s.accounts().ToggleClaudeScreeningAccount(accountID, isSelected)
}

// SetAllClaudeScreeningSelected 批量切换筛查账号全选/全不选
func (s *StudioService) SetAllClaudeScreeningSelected(selected bool) {
	s.accounts().SetAllClaudeScreeningSelected(selected)
}

// StartClaudeScreening 启动 Claude 批量发信筛查
func (s *StudioService) StartClaudeScreening(modelIDs []string, rounds, concurrency int) error {
	return s.accounts().StartClaudeScreening(modelIDs, rounds, concurrency)
}

// StopClaudeScreening 中止正在进行的 Claude 筛查
func (s *StudioService) StopClaudeScreening() {
	s.accounts().StopClaudeScreening()
}

// ApplyClaudeScreeningResults 将筛查出的状态结果批量持久化回写账号库
func (s *StudioService) ApplyClaudeScreeningResults() (int, error) {
	return s.accounts().ApplyClaudeScreeningResults()
}

// GetClaudeScreeningProgress 查询当前 Claude 筛查的实时进度
func (s *StudioService) GetClaudeScreeningProgress() auth.ClaudeScreeningProgress {
	return s.accounts().GetClaudeScreeningProgress()
}

// GetHostActiveEmails 返回宿主当前（含 60s 宽限期）的活跃登录邮箱。
func (s *StudioService) GetHostActiveEmails() map[string]string {
	return accountmgr.ActiveEmails(s.hostAccountSync)
}

// SyncHostAccounts 立即触发一次宿主账号同步。
func (s *StudioService) SyncHostAccounts() []model.AccountInfo {
	return s.accounts().SyncHostAccounts()
}

// SwitchAccount 逐项更新认证并处理宿主，单项失败不撤销其他已完成项。
func (s *StudioService) SwitchAccount(req model.AccountSwitchRequest) (*model.AccountSwitchReport, error) {
	return s.accounts().SwitchAccount(req)
}

// GetQuotas 获取所有账号配额快照
func (s *StudioService) GetQuotas() map[string]model.AccountQuotaSnapshot {
	return s.accountStore.GetQuotas()
}

// GetQuotaRefreshStates 获取后台调度的真实倒计时和在途状态，不请求上游。
func (s *StudioService) GetQuotaRefreshStates() map[string]model.QuotaRefreshState {
	return s.quotaPoller.RefreshStates()
}

// RefreshQuotas 向 Google 官方上游真实拉取所有账号的最新配额。
func (s *StudioService) RefreshQuotas() (map[string]model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAll(s.operationContext())
}

// RefreshQuotasWithOptions 向 Google 官方上游拉取全部可刷新账号配额，并按需附带 TOS 服务可用性检测。
func (s *StudioService) RefreshQuotasWithOptions(checkAvailability bool) (map[string]model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAllWithOptions(s.operationContext(), checkAvailability)
}

func (s *StudioService) RefreshQuotaAfterWake(accountID string) (*model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAfterWake(s.operationContext(), accountID)
}

// RefreshAccountQuota 单独向 Google 官方上游真实拉取指定账号的最新配额。
func (s *StudioService) RefreshAccountQuota(accountID string) (*model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAccount(s.operationContext(), accountID)
}

// RefreshAccountQuotaWithOptions 单独拉取指定账号最新配额，并按需附带 TOS 服务可用性检测。
func (s *StudioService) RefreshAccountQuotaWithOptions(accountID string, checkAvailability bool) (*model.QuotaRefreshResult, error) {
	return s.quotaService.RefreshAccountWithOptions(s.operationContext(), accountID, checkAvailability)
}

// CheckAccountAvailability 单独对指定账号发送一次推理探针，检测反重力 TOS 服务是否可用。
func (s *StudioService) CheckAccountAvailability(accountID string) (*model.AccountAvailabilityCheckResult, error) {
	return s.quotaService.CheckAccountAvailability(s.operationContext(), accountID)
}

// ClaimAccountBankedQuotaReset 为指定账号核销一枚预存配额重置券并返回最新配额快照。
func (s *StudioService) ClaimAccountBankedQuotaReset(accountID string, resetID string) (*model.AccountQuotaSnapshot, error) {
	return s.quotaService.ClaimBankedQuotaReset(s.operationContext(), accountID, resetID)
}
