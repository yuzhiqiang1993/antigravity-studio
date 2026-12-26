package accountmgr

import (
	"context"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// QuickWakeAccount 快捷唤醒指定单账号（支持 targets 并发探测与独立生命周期）。
func (s *Service) QuickWakeAccount(accountID string, targets []model.AccountWakeTarget, prompt string) (*model.AccountWakeItemState, error) {
	if s.Tasks.IsClosed() {
		return nil, fmt.Errorf("服务已关闭")
	}
	if s.Wake == nil {
		return nil, fmt.Errorf("账号唤醒服务未初始化")
	}
	return s.Wake.WakeSingle(s.Tasks.OperationContext(), accountID, targets, prompt)
}

// StopQuickWakeAccount 中止指定单账号的快捷唤醒任务。
func (s *Service) StopQuickWakeAccount(accountID string) error {
	if s.Wake == nil {
		return nil
	}
	s.Wake.StopSingle(accountID)
	return nil
}

// PrepareAccountWake 初始化账号唤醒选择态与进度快照。
func (s *Service) PrepareAccountWake(accounts []model.AccountWakeSelectionAccount) model.AccountWakeProgress {
	if s.Wake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	all := s.Accounts.GetAccounts()
	if len(accounts) == 0 {
		return s.Wake.Prepare(all)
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
	return s.Wake.Prepare(filtered)
}

// SetAccountWakeSelection 设置唤醒账号的选中态；传空 accountIDs 表示全选或全不选。
func (s *Service) SetAccountWakeSelection(accountIDs []string, selected bool) model.AccountWakeProgress {
	if s.Wake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.Wake.SetSelected(accountIDs, selected)
}

// StartAccountWake 启动后端托管的批量账号唤醒任务。
func (s *Service) StartAccountWake(req model.AccountWakeRequest) error {
	closed, ctx := s.Tasks.IsClosedAndContext()
	if closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.Wake == nil {
		return fmt.Errorf("账号唤醒服务未初始化")
	}
	return s.Wake.Start(ctx, req)
}

// StopAccountWake 中止当前批量唤醒任务。
func (s *Service) StopAccountWake() model.AccountWakeProgress {
	if s.Wake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.Wake.Stop()
}

// GetAccountWakeProgress 返回当前批量唤醒进度。
func (s *Service) GetAccountWakeProgress() model.AccountWakeProgress {
	if s.Wake == nil {
		return model.AccountWakeProgress{States: map[string]model.AccountWakeItemState{}}
	}
	return s.Wake.GetProgress()
}

// GetAvailableClaudeModels 获取候选 Claude 官方模型
func (s *Service) GetAvailableClaudeModels() []auth.ClaudeModelOption {
	if s.Screening == nil {
		return nil
	}
	var officialModels []model.OfficialCatalogModel
	if s.VisibleModels != nil {
		officialModels = s.VisibleModels()
	}
	var quotas map[string]model.AccountQuotaSnapshot
	if s.Accounts != nil {
		quotas = s.Accounts.QuotasSnapshotReadOnly()
	}
	models := auth.ExtractClaudeModelsWithQuotas(s.Identities, officialModels, quotas)
	s.Screening.SetAvailableModels(models)
	return models
}

// PrepareClaudeScreening 初始化 Claude 批量筛查进度状态
func (s *Service) PrepareClaudeScreening(defaultRounds, modelCount int) auth.ClaudeScreeningProgress {
	if s.Screening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	models := s.GetAvailableClaudeModels()
	if modelCount <= 0 {
		modelCount = len(models)
	}
	s.Screening.PrepareScreening(s.Accounts.GetAccounts(), defaultRounds, modelCount)
	return s.Screening.GetProgress()
}

// ToggleClaudeScreeningAccount 切换筛查单个账号的选中态
func (s *Service) ToggleClaudeScreeningAccount(accountID string, isSelected bool) {
	if s.Screening != nil {
		s.Screening.ToggleAccountSelection(accountID, isSelected)
	}
}

// SetAllClaudeScreeningSelected 批量切换筛查账号全选/全不选
func (s *Service) SetAllClaudeScreeningSelected(selected bool) {
	if s.Screening != nil {
		s.Screening.SetAllSelected(selected)
	}
}

// StartClaudeScreening 启动 Claude 批量发信筛查
func (s *Service) StartClaudeScreening(modelIDs []string, rounds, concurrency int) error {
	closed, ctx := s.Tasks.IsClosedAndContext()
	if closed {
		return fmt.Errorf("服务已关闭")
	}
	if s.Screening == nil {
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

	if ctx == nil {
		ctx = s.Tasks.OperationContext()
	}
	return s.Screening.StartScreening(ctx, s.Accounts.GetAccounts(), opts)
}

// StopClaudeScreening 中止正在进行的 Claude 筛查
func (s *Service) StopClaudeScreening() {
	if s.Screening != nil {
		s.Screening.StopScreening()
	}
}

// ApplyClaudeScreeningResults 将筛查出的状态结果批量持久化回写账号库
func (s *Service) ApplyClaudeScreeningResults() (int, error) {
	if s.Screening == nil {
		return 0, fmt.Errorf("筛查服务未初始化")
	}
	count, err := s.Screening.ApplyScreeningResults()
	if count > 0 && s.Events != nil {
		s.Events.EmitAccountListChanged(s.Accounts.AccountsSnapshotReadOnly())
	}
	return count, err
}

// GetClaudeScreeningProgress 查询当前 Claude 筛查的实时进度
func (s *Service) GetClaudeScreeningProgress() auth.ClaudeScreeningProgress {
	if s.Screening == nil {
		return auth.ClaudeScreeningProgress{}
	}
	return s.Screening.GetProgress()
}

// RefreshForScreening 筛查输入允许令牌两端有空白，沿用匹配账号的专属出站策略。
func (s *Service) RefreshForScreening(ctx context.Context, refreshToken string) (model.OAuthTokens, error) {
	var account *model.AccountInfo
	if token := strings.TrimSpace(refreshToken); token != "" {
		for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
			if strings.TrimSpace(acc.Tokens.RefreshToken) == token {
				account = new(store.SnapshotAccount(acc))
				break
			}
		}
	}
	return s.OAuth.RefreshAccessTokenContext(ctx, refreshToken, account, s.Clients)
}

func (s *Service) MarkSuspended(accountID, reason string) error {
	if err := s.Accounts.MarkAccountStatus(accountID, model.AccountStatusError, &reason); err != nil {
		return err
	}
	if s.Events != nil {
		s.Events.EmitAccountListChanged(s.Accounts.AccountsSnapshotReadOnly())
	}
	return nil
}
