package auth

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// Claude 资格筛查服务：
//   - 候选模型从官方目录动态提取 Claude 族；
//   - 多轮发信 + 并发度受控；
//   - 操作可报告临时限流或未测；只有模型成功或明确拒绝才回写账号资格。
//
// 本服务填补 Go 侧"ClaudeStatus 字段已存在但永不被真实填充"的空洞。

const (
	claudeRateLimitRetries = 3
	claudeProjectResolveTo = 3 * time.Second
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

var errClaudeModelDenied = errors.New("403 Forbidden: 无 Claude 访问权限")

var errClaudeAccountSuspended = errors.New("403 Forbidden: 反重力服务因违反服务条款已被封禁 (TOS_VIOLATION)")

// RateLimitedError 表示本轮模型调用限流，不代表账号缺少 Claude 资格。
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
	// GetQuotaSnapshot 读取被测账号的配额快照，用于优先选取该账号自身可用的 Claude 模型探测（可选）。
	GetQuotaSnapshot func(accountID string) (model.AccountQuotaSnapshot, bool)
	// ClientRegistry 账号级网络客户端注册表（可为 nil，回退全局客户端）。
	ClientRegistry *network.Registry
	// OnProjectIDResolved 真实 cloudaicompanionProject 解析回调（可选）。
	OnProjectIDResolved network.ProjectIDWriter
	// MarkAccountSuspended 当探测确认账号已被 Google 停用/封禁时同步更新账号状态（可选）。
	MarkAccountSuspended func(accountID, reason string) error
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

// PrepareScreening 初始化筛查状态。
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
			isSelected = strings.TrimSpace(acc.Tokens.RefreshToken) != "" && !acc.IsSuspended()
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

// StartScreening 启动筛查。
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
	opts.Concurrency = min(max(opts.Concurrency, 1), 2)
	opts.Rounds = max(opts.Rounds, 1)

	totalSteps := len(models) * opts.Rounds
	// 未执行或排队中的账号没有本轮证据，批量应用不可重放上一轮结果。
	for id, st := range s.progress.States {
		s.progress.States[id] = AccountClaudeScreeningState{
			AccountID: id, Email: st.Email, IsSelected: st.IsSelected,
			Status: ClaudeScreeningPending, TotalAttempts: totalSteps,
		}
	}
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

// StopScreening 中止筛查。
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

	for i, acc := range targets {
		wg.Add(1)
		go func(idx int, acc model.AccountInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if idx > 0 && len(targets) > 1 && !waitAuthPacing(ctx, claudeAccountJitterFn) {
				return
			}
			if ctx.Err() != nil {
				return
			}
			s.screenOne(ctx, acc, models, rounds, totalSteps)
		}(i, acc)
	}
	wg.Wait()
}

// screenOne 筛查单个账号并回写真实状态。
func (s *ClaudeScreeningService) screenOne(ctx context.Context, acc model.AccountInfo, models []ClaudeModelOption, rounds, totalSteps int) {
	effectiveModels := s.resolveAccountClaudeModels(acc, models)
	effectiveTotalSteps := max(len(effectiveModels)*rounds, 1)
	if len(models) == 0 {
		effectiveTotalSteps = totalSteps
	}
	s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningTesting
		st.CurrentAttempt = 0
		st.IsRateLimited = false
		st.AssignedStatus = model.ProviderStatusUntested
		st.TotalAttempts = effectiveTotalSteps
		st.Message = "准备测试..."
		return st
	})

	onProgress := func(step, total int, msg string) {
		s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.CurrentAttempt = step
			st.TotalAttempts = total
			st.Message = msg
			return st
		})
	}
	var assigned model.ProviderStatus
	var err error
	if s.deps.ScreenAccount == nil {
		assigned, err = s.testAccountClaude(ctx, acc, effectiveModels, rounds, onProgress)
	} else {
		err = s.deps.ScreenAccount(ctx, acc, effectiveModels, rounds, onProgress)
		assigned = claudeModelResult(err)
	}

	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.Status = ClaudeScreeningPending
			st.Message = "测试已中止"
			return st
		})
		return
	}

	if isClaudeQualification(assigned) && s.deps.UpdateClaudeStatus != nil {
		_ = s.deps.UpdateClaudeStatus(acc.ID, assigned)
	}
	if errors.Is(err, errClaudeAccountSuspended) && s.deps.MarkAccountSuspended != nil {
		_ = s.deps.MarkAccountSuspended(acc.ID, err.Error())
	}
	if err != nil {
		s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
			st.Status = ClaudeScreeningFailed
			st.Message = err.Error()
			st.IsRateLimited = assigned == model.ProviderStatusRateLimited
			st.AssignedStatus = assigned
			return st
		})
		return
	}

	s.updateState(acc.ID, func(st AccountClaudeScreeningState) AccountClaudeScreeningState {
		st.Status = ClaudeScreeningSuccess
		st.CurrentAttempt = effectiveTotalSteps
		st.TotalAttempts = effectiveTotalSteps
		st.Message = formatClaudeScreeningSuccessMessage(effectiveModels, rounds)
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

func isClaudeQualification(status model.ProviderStatus) bool {
	return status == model.ProviderStatusAvailable || status == model.ProviderStatusRestricted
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

// ApplyScreeningResults 批量回写筛查结果。
func (s *ClaudeScreeningService) ApplyScreeningResults() (int, error) {
	s.mu.Lock()
	updates := map[string]model.ProviderStatus{}
	for id, state := range s.progress.States {
		if (state.Status == ClaudeScreeningSuccess || state.Status == ClaudeScreeningFailed) && isClaudeQualification(state.AssignedStatus) {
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

func (s *ClaudeScreeningService) resolveAccountClaudeModels(account model.AccountInfo, requested []ClaudeModelOption) []ClaudeModelOption {
	if s.deps.GetQuotaSnapshot == nil {
		return requested
	}
	snap, ok := s.deps.GetQuotaSnapshot(account.ID)
	if !ok || snap.IsForbidden || snap.IsError || len(snap.Models) == 0 {
		return requested
	}
	allowedByID := make(map[string]model.ModelQuotaInfo)
	var snapshotOptions []ClaudeModelOption
	for _, q := range snap.Models {
		if !isClaudeQuotaModel(q) || isWakeModelDisabled(q.ID, q.Disabled) {
			continue
		}
		opt := buildClaudeOptionFromQuota(q)
		snapshotOptions = append(snapshotOptions, opt)
		for _, c := range opt.CandidateIDs {
			if norm := strings.ToLower(model.NormalizeModelID(c)); norm != "" {
				allowedByID[norm] = q
			}
		}
	}
	if len(snapshotOptions) == 0 {
		return requested
	}
	var matched []ClaudeModelOption
	for _, req := range requested {
		if q, ok := matchQuotaForClaudeOption(req, allowedByID); ok {
			merged := req
			merged.CandidateIDs = mergeClaudeCandidateIDs(q, req.CandidateIDs)
			matched = append(matched, merged)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	// 请求的模型不在该账号快照可用集中（如普通 Pro 无 5.5 但有 4.6）：优先回退账号自身可用基础款。
	sort.SliceStable(snapshotOptions, func(i, j int) bool {
		ri := wakeFallbackModelRank(model.AccountWakeTargetClaude, model.OfficialCatalogModel{CatalogModelID: snapshotOptions[i].ID})
		rj := wakeFallbackModelRank(model.AccountWakeTargetClaude, model.OfficialCatalogModel{CatalogModelID: snapshotOptions[j].ID})
		if ri != rj {
			return ri < rj
		}
		return snapshotOptions[i].ID < snapshotOptions[j].ID
	})
	return snapshotOptions[:1]
}

func matchQuotaForClaudeOption(opt ClaudeModelOption, allowed map[string]model.ModelQuotaInfo) (model.ModelQuotaInfo, bool) {
	if q, ok := allowed[strings.ToLower(model.NormalizeModelID(opt.ID))]; ok {
		return q, true
	}
	for _, c := range opt.CandidateIDs {
		if q, ok := allowed[strings.ToLower(model.NormalizeModelID(c))]; ok {
			return q, true
		}
	}
	return model.ModelQuotaInfo{}, false
}

func mergeClaudeCandidateIDs(q model.ModelQuotaInfo, existing []string) []string {
	var out []string
	for _, raw := range append([]string{q.ID, q.RuntimeModelID}, existing...) {
		v := strings.TrimSpace(raw)
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
