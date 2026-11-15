package auth

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// Claude 资格筛查服务。
//
// 1:1 对齐 Kotlin `application/.../account/ClaudeScreeningService.kt` 与
// `proxy/.../screening/DefaultClaudeScreeningPort.kt`：
//   - 候选模型从官方目录动态提取 Claude 族；
//   - 多轮发信 + 并发度受控；
//   - 四态判定：AVAILABLE / RATE_LIMITED / UNTESTED / RESTRICTED，
//     网络抖动与 5xx 一律保持 UNTESTED，绝不误判为受限。
//
// 本服务填补 Go 侧"ClaudeStatus 字段已存在但永不被真实填充"的空洞。

const (
	claudeDefaultProjectID = "aicode-consumers"
	claudeClientHeader     = "antigravity-cockpit"
	claudeRoundDelayMs     = 50
	claudeRateLimitRetries = 3
	claudeProjectResolveTo = 3 * time.Second
	claudeMaxOutputTokens  = 16
)

// ClaudeModelOption 一个可参与筛查的 Claude 族模型候选。
type ClaudeModelOption struct {
	ID           string   `json:"id"`
	DisplayName  string   `json:"display_name"`
	CandidateIDs []string `json:"candidate_ids"`
}

// ClaudeScreeningStatus 单账号筛查状态。
type ClaudeScreeningStatus string

const (
	ClaudeScreeningPending ClaudeScreeningStatus = "PENDING"
	ClaudeScreeningTesting ClaudeScreeningStatus = "TESTING"
	ClaudeScreeningSuccess ClaudeScreeningStatus = "SUCCESS"
	ClaudeScreeningFailed  ClaudeScreeningStatus = "FAILED"
)

// AccountClaudeScreeningState 单账号筛查进度。
type AccountClaudeScreeningState struct {
	AccountID      string                `json:"account_id"`
	Email          string                `json:"email"`
	Status         ClaudeScreeningStatus `json:"status"`
	CurrentAttempt int                   `json:"current_attempt"`
	TotalAttempts  int                   `json:"total_attempts"`
	Message        string                `json:"message"`
	IsSelected     bool                  `json:"is_selected"`
	IsRateLimited  bool                  `json:"is_rate_limited"`
	AssignedStatus model.ProviderStatus  `json:"assigned_status"`
}

// ClaudeScreeningProgress 整体筛查进度快照。
type ClaudeScreeningProgress struct {
	IsRunning     bool                                   `json:"is_running"`
	TotalCount    int                                    `json:"total_count"`
	FinishedCount int                                    `json:"finished_count"`
	SuccessCount  int                                    `json:"success_count"`
	FailedCount   int                                    `json:"failed_count"`
	States        map[string]AccountClaudeScreeningState `json:"states"`
}

var errScreeningTokenCommit = errors.New("筛查凭据未保存，未执行探测")

// RateLimitedError 429 限流错误：仅当首轮即失败才判定为 RESTRICTED。
type RateLimitedError struct{ Msg string }

func (e *RateLimitedError) Error() string { return e.Msg }

// ClaudeScreeningDeps 筛查服务依赖。
type ClaudeScreeningDeps struct {
	// ScreenAccount 可注入的单账号筛查实现；为空时执行真实上游探测。
	ScreenAccount func(ctx context.Context, account model.AccountInfo, models []ClaudeModelOption, rounds int, onProgress func(step, total int, message string)) error
	// UpdateClaudeStatus 单账号状态回写。
	UpdateClaudeStatus func(accountID string, status model.ProviderStatus) error
	// UpdateClaudeStatuses 批量状态回写。
	UpdateClaudeStatuses func(statuses map[string]model.ProviderStatus) error
	// UpdateTokensIfUnchanged 仅在凭据未变化时保存续签结果。
	UpdateTokensIfUnchanged func(accountID string, expected, tokens model.OAuthTokens) (bool, error)
	// RefreshAccessToken 令牌续期。
	RefreshAccessToken func(ctx context.Context, refreshToken string) (string, int64, error)
	// ClientRegistry 账号级网络客户端注册表（可为 nil，回退全局客户端）。
	ClientRegistry *network.Registry
	// OnProgress 筛查进度与状态变动回调通知。
	OnProgress func(progress ClaudeScreeningProgress)
}

// ClaudeScreeningService 账号 Claude 资格筛查服务。
type ClaudeScreeningService struct {
	deps ClaudeScreeningDeps

	mu       sync.Mutex
	progress ClaudeScreeningProgress
	// models 由外部（官方目录探针）注入的候选模型集合。
	models []ClaudeModelOption

	cancel context.CancelFunc

	notifyMu       sync.Mutex
	progressSeq    uint64
	lastEmittedSeq uint64
}

// NewClaudeScreeningService 创建筛查服务。
func NewClaudeScreeningService(deps ClaudeScreeningDeps) *ClaudeScreeningService {
	return &ClaudeScreeningService{
		deps: deps,
		progress: ClaudeScreeningProgress{
			States: map[string]AccountClaudeScreeningState{},
		},
	}
}

// SetAvailableModels 设置从官方目录提取到的 Claude 族候选模型。
func (s *ClaudeScreeningService) SetAvailableModels(models []ClaudeModelOption) {
	s.mu.Lock()
	s.models = models
	s.mu.Unlock()
}

// GetProgress 返回进度快照。
func (s *ClaudeScreeningService) GetProgress() ClaudeScreeningProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cloneProgressLocked()
}

// PrepareScreening 初始化筛查状态（1:1 对齐 Kotlin prepareScreening）。
//
// 默认选中条件：已有状态沿用其选中态，否则以 refreshToken 非空为准。
func (s *ClaudeScreeningService) PrepareScreening(accounts []model.AccountInfo, defaultRounds, modelCount int) {
	s.mu.Lock()
	if s.progress.IsRunning {
		s.mu.Unlock()
		return
	}

	totalSteps := max(defaultRounds*modelCount, 1)

	states := make(map[string]AccountClaudeScreeningState, len(accounts))
	selectedCount := 0
	for _, acc := range accounts {
		existing, has := s.progress.States[acc.ID]
		isSelected := has && existing.IsSelected
		if !has {
			isSelected = strings.TrimSpace(acc.Tokens.RefreshToken) != ""
		}
		if isSelected {
			selectedCount++
		}
		states[acc.ID] = AccountClaudeScreeningState{
			AccountID:     acc.ID,
			Email:         acc.Profile.Email,
			Status:        ClaudeScreeningPending,
			TotalAttempts: totalSteps,
			IsSelected:    isSelected,
		}
	}

	s.progress = ClaudeScreeningProgress{
		IsRunning:  false,
		TotalCount: selectedCount,
		States:     states,
	}
	prog, seq, ok := s.snapshotProgressLocked()
	s.mu.Unlock()
	s.emitProgress(prog, seq, ok)
}

// ToggleAccountSelection 切换单账号选中态。
func (s *ClaudeScreeningService) ToggleAccountSelection(accountID string, isSelected bool) {
	s.mu.Lock()
	state, ok := s.progress.States[accountID]
	if !ok {
		s.mu.Unlock()
		return
	}
	state.IsSelected = isSelected
	s.progress.States[accountID] = state
	s.recountLocked()
	prog, seq, emitOk := s.snapshotProgressLocked()
	s.mu.Unlock()
	s.emitProgress(prog, seq, emitOk)
}

// SetAllSelected 全选/全不选。
func (s *ClaudeScreeningService) SetAllSelected(selected bool) {
	s.mu.Lock()
	for id, state := range s.progress.States {
		state.IsSelected = selected
		s.progress.States[id] = state
	}
	s.recountLocked()
	prog, seq, ok := s.snapshotProgressLocked()
	s.mu.Unlock()
	s.emitProgress(prog, seq, ok)
}

// recountLocked 重算计数（调用方需持锁）。
func (s *ClaudeScreeningService) recountLocked() {
	selected := 0
	for _, state := range s.progress.States {
		if state.IsSelected {
			selected++
		}
	}
	s.progress.TotalCount = selected
}

// ScreeningOptions 一次筛查的运行参数。
type ScreeningOptions struct {
	Models      []ClaudeModelOption
	Rounds      int
	Concurrency int
}

// StartScreening 启动筛查（1:1 对齐 Kotlin startScreening）。
//
// accounts 为候选账号全集，实际只跑其中被选中的账号。
// 返回 nil 表示未能启动（已在运行 / 无候选模型 / 无选中账号）。
func (s *ClaudeScreeningService) StartScreening(ctx context.Context, accounts []model.AccountInfo, opts ScreeningOptions) error {
	s.mu.Lock()
	if s.progress.IsRunning {
		s.mu.Unlock()
		return fmt.Errorf("筛查正在进行中")
	}
	models := opts.Models
	if len(models) == 0 {
		models = append([]ClaudeModelOption{}, s.models...)
	}
	if len(models) == 0 {
		s.mu.Unlock()
		return fmt.Errorf("未获取到任何官方 Claude 族模型，无法开始筛查")
	}

	var targets []model.AccountInfo
	for _, acc := range accounts {
		if state, ok := s.progress.States[acc.ID]; ok && state.IsSelected {
			targets = append(targets, acc)
		}
	}
	if len(targets) == 0 {
		s.mu.Unlock()
		return fmt.Errorf("没有选中任何待筛查账号")
	}
	opts.Concurrency = max(opts.Concurrency, 1)
	opts.Rounds = max(opts.Rounds, 1)

	totalSteps := len(models) * opts.Rounds
	s.progress.IsRunning = true
	s.progress.TotalCount = len(targets)
	s.progress.FinishedCount = 0
	s.progress.SuccessCount = 0
	s.progress.FailedCount = 0

	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	prog, seq, ok := s.snapshotProgressLocked()
	s.mu.Unlock()
	s.emitProgress(prog, seq, ok)

	go s.run(runCtx, targets, models, opts.Rounds, opts.Concurrency, totalSteps)
	return nil
}

// StopScreening 中止筛查（1:1 对齐 Kotlin stopScreening）。
func (s *ClaudeScreeningService) StopScreening() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	s.mu.Lock()
	for id, state := range s.progress.States {
		if state.Status == ClaudeScreeningTesting {
			state.Status = ClaudeScreeningPending
			state.Message = "测试已中止"
			s.progress.States[id] = state
		}
	}
	s.progress.IsRunning = false
	prog, seq, ok := s.snapshotProgressLocked()
	s.mu.Unlock()
	s.emitProgress(prog, seq, ok)
}

// run 执行并发筛查主循环。
func (s *ClaudeScreeningService) run(ctx context.Context, targets []model.AccountInfo, models []ClaudeModelOption, rounds, concurrency, totalSteps int) {
	defer func() {
		s.mu.Lock()
		s.progress.IsRunning = false
		s.mu.Unlock()
	}()

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for _, acc := range targets {
		wg.Add(1)
		go func(acc model.AccountInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if ctx.Err() != nil {
				return
			}
			s.screenOne(ctx, acc, models, rounds, totalSteps)
		}(acc)
	}
	wg.Wait()
}

// screenOne 筛查单个账号并回写真实状态。
func (s *ClaudeScreeningService) screenOne(ctx context.Context, acc model.AccountInfo, models []ClaudeModelOption, rounds, totalSteps int) {
	s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningTesting
		st.CurrentAttempt = 0
		st.TotalAttempts = totalSteps
		st.Message = "准备测试..."
		return st
	})

	screen := func(
		ctx context.Context,
		account model.AccountInfo,
		models []ClaudeModelOption,
		rounds int,
		onProgress func(step, total int, message string),
	) (model.ProviderStatus, error) {
		if s.deps.ScreenAccount != nil {
			return model.ProviderStatusUntested, s.deps.ScreenAccount(ctx, account, models, rounds, onProgress)
		}
		return s.testAccountClaude(ctx, account, models, rounds, onProgress)
	}
	_, err := screen(ctx, acc, models, rounds, func(step, total int, msg string) {
		s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.CurrentAttempt = step
			st.TotalAttempts = total
			st.Message = msg
			return st
		})
	})

	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.Status = ClaudeScreeningPending
			st.Message = "测试已中止"
			return st
		})
		return
	}

	if err != nil {
		var assigned model.ProviderStatus
		// 四态判定：与 Kotlin 完全一致
		var rateLimitErr *RateLimitedError
		isRateLimited := errors.As(err, &rateLimitErr) || strings.Contains(err.Error(), "429")
		isNetworkOrServer := isNetworkOrServerError(err)

		lastStep := s.currentAttemptOf(acc.ID)
		switch {
		case errors.Is(err, errScreeningTokenCommit):
			assigned = model.ProviderStatusUntested
		case isRateLimited:
			// 首轮即 429 视为受限；后续轮次 429 只是临时流控
			if lastStep <= 1 {
				assigned = model.ProviderStatusRestricted
			} else {
				assigned = model.ProviderStatusRateLimited
			}
		case isNetworkOrServer:
			// 网络抖动保持未测状态，绝不误判为受限
			assigned = model.ProviderStatusUntested
		default:
			assigned = model.ProviderStatusRestricted
		}

		if s.deps.UpdateClaudeStatus != nil && !errors.Is(err, errScreeningTokenCommit) {
			_ = s.deps.UpdateClaudeStatus(acc.ID, assigned)
		}
		s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.Status = ClaudeScreeningFailed
			st.Message = err.Error()
			st.IsRateLimited = isRateLimited
			st.AssignedStatus = assigned
			return st
		})
		return
	}

	if s.deps.UpdateClaudeStatus != nil {
		_ = s.deps.UpdateClaudeStatus(acc.ID, model.ProviderStatusAvailable)
	}
	s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningSuccess
		st.CurrentAttempt = totalSteps
		st.TotalAttempts = totalSteps
		st.Message = formatClaudeScreeningSuccessMessage(models, rounds)
		st.AssignedStatus = model.ProviderStatusAvailable
		return st
	})
}

func formatClaudeScreeningSuccessMessage(models []ClaudeModelOption, rounds int) string {
	switch len(models) {
	case 0:
		return fmt.Sprintf("通过 %d 次发信检测，确认稳定可用", rounds)
	case 1:
		return fmt.Sprintf("通过 %s %d 次发信检测，确认稳定可用", models[0].DisplayName, rounds)
	case 2:
		return fmt.Sprintf("通过 %s / %s 共 %d 次发信检测，确认稳定可用", models[0].DisplayName, models[1].DisplayName, len(models)*rounds)
	default:
		return fmt.Sprintf("通过 %s 等 %d 个模型共 %d 次发信检测，确认稳定可用", models[0].DisplayName, len(models), len(models)*rounds)
	}
}

func (s *ClaudeScreeningService) currentAttemptOf(accountID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress.States[accountID].CurrentAttempt
}

func (s *ClaudeScreeningService) updateState(accountID string, transform func(AccountClaudeScreeningState) AccountClaudeScreeningState) {
	s.mu.Lock()
	state, ok := s.progress.States[accountID]
	if !ok {
		s.mu.Unlock()
		return
	}
	s.progress.States[accountID] = transform(state)

	finished, success, failed := 0, 0, 0
	for _, st := range s.progress.States {
		switch st.Status {
		case ClaudeScreeningSuccess:
			finished++
			success++
		case ClaudeScreeningFailed:
			finished++
			failed++
		}
	}
	s.progress.FinishedCount = finished
	s.progress.SuccessCount = success
	s.progress.FailedCount = failed
	prog, seq, emitOk := s.snapshotProgressLocked()
	s.mu.Unlock()
	s.emitProgress(prog, seq, emitOk)
}

func (s *ClaudeScreeningService) cloneProgressLocked() ClaudeScreeningProgress {
	p := s.progress
	p.States = maps.Clone(s.progress.States)
	if p.States == nil {
		p.States = map[string]AccountClaudeScreeningState{}
	}
	return p
}

func (s *ClaudeScreeningService) snapshotProgressLocked() (ClaudeScreeningProgress, uint64, bool) {
	if s.deps.OnProgress == nil {
		return ClaudeScreeningProgress{}, 0, false
	}
	s.progressSeq++
	return s.cloneProgressLocked(), s.progressSeq, true
}

func (s *ClaudeScreeningService) emitProgress(prog ClaudeScreeningProgress, seq uint64, ok bool) {
	if !ok || s.deps.OnProgress == nil {
		return
	}
	s.notifyMu.Lock()
	defer s.notifyMu.Unlock()
	if seq <= s.lastEmittedSeq {
		return
	}
	s.lastEmittedSeq = seq
	s.deps.OnProgress(prog)
}

// ApplyScreeningResults 批量回写筛查结果（1:1 对齐 Kotlin applyScreeningResults）。
func (s *ClaudeScreeningService) ApplyScreeningResults() (int, error) {
	s.mu.Lock()
	updates := map[string]model.ProviderStatus{}
	for id, state := range s.progress.States {
		switch state.Status {
		case ClaudeScreeningSuccess:
			updates[id] = model.ProviderStatusAvailable
		case ClaudeScreeningFailed:
			updates[id] = state.AssignedStatus
		}
	}
	s.mu.Unlock()

	if len(updates) == 0 {
		return 0, nil
	}
	if s.deps.UpdateClaudeStatuses == nil {
		return 0, fmt.Errorf("未注入批量状态回写依赖")
	}
	if err := s.deps.UpdateClaudeStatuses(updates); err != nil {
		return 0, err
	}
	return len(updates), nil
}
