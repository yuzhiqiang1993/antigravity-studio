package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
	states := make(map[string]AccountClaudeScreeningState, len(s.progress.States))
	for k, v := range s.progress.States {
		states[k] = v
	}
	out := s.progress
	out.States = states
	return out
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

	totalSteps := defaultRounds * modelCount
	if totalSteps < 1 {
		totalSteps = 1
	}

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
	if opts.Concurrency < 1 {
		opts.Concurrency = 1
	}
	if opts.Rounds < 1 {
		opts.Rounds = 1
	}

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
	states := make(map[string]AccountClaudeScreeningState, len(s.progress.States))
	for k, v := range s.progress.States {
		states[k] = v
	}
	p := s.progress
	p.States = states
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

// testAccountClaude 对单账号执行多模型多轮发信检测。
func (s *ClaudeScreeningService) testAccountClaude(
	ctx context.Context,
	account model.AccountInfo,
	models []ClaudeModelOption,
	rounds int,
	onProgress func(step, total int, message string),
) (model.ProviderStatus, error) {
	if len(models) == 0 {
		return model.ProviderStatusUntested, fmt.Errorf("未从官方模型探针获取到 Claude 族模型，请确保已登录官方账号并同步模型")
	}

	token := strings.TrimSpace(account.Tokens.AccessToken)
	expired := store.IsOAuthTokenExpiringSoon(account.Tokens, 60)
	if (token == "" || expired) && strings.TrimSpace(account.Tokens.RefreshToken) != "" {
		onProgress(0, len(models)*rounds, "正在刷新 Access Token...")
		if s.deps.RefreshAccessToken == nil {
			return model.ProviderStatusUntested, fmt.Errorf("未注入令牌续期依赖")
		}
		newToken, expiry, err := s.deps.RefreshAccessToken(ctx, account.Tokens.RefreshToken)
		if err != nil {
			return model.ProviderStatusUntested, fmt.Errorf("Token 刷新失败: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return model.ProviderStatusUntested, err
		}
		if s.deps.UpdateTokensIfUnchanged != nil {
			committed, err := s.deps.UpdateTokensIfUnchanged(account.ID, account.Tokens, model.OAuthTokens{
				AccessToken:     newToken,
				ExpiryTimestamp: expiry,
			})
			if err != nil {
				return model.ProviderStatusUntested, fmt.Errorf("%w: %w", errScreeningTokenCommit, err)
			}
			if !committed {
				return model.ProviderStatusUntested, fmt.Errorf("%w: 账号凭据已变化，请重新筛查", errScreeningTokenCommit)
			}
		}
		token = newToken
	}
	if token == "" {
		return model.ProviderStatusUntested, fmt.Errorf("账号缺少可用 Access Token")
	}

	projectID := s.resolveProjectID(ctx, account, token)

	total := len(models) * rounds
	step := 0
	for _, m := range models {
		for round := 1; round <= rounds; round++ {
			if ctx.Err() != nil {
				return model.ProviderStatusUntested, ctx.Err()
			}
			step++
			msg := fmt.Sprintf("正在进行第 %d/%d 次发信测试...", round, rounds)
			if len(models) > 1 {
				msg = fmt.Sprintf("正在测试 %s (第 %d/%d 轮)...", m.DisplayName, round, rounds)
			}
			onProgress(step, total, msg)

			if err := s.executeRound(ctx, account, m, round, token, projectID); err != nil {
				return model.ProviderStatusUntested, fmt.Errorf("%s 第 %d 轮测试失败 (%w)", m.DisplayName, round, err)
			}
			if step < total {
				select {
				case <-ctx.Done():
					return model.ProviderStatusUntested, ctx.Err()
				case <-time.After(claudeRoundDelayMs * time.Millisecond):
				}
			}
		}
	}
	return model.ProviderStatusAvailable, nil
}

// executeRound 执行单轮发信（1:1 对齐 Kotlin ClaudeTestExecutor.executeRound）。
func (s *ClaudeScreeningService) executeRound(ctx context.Context, account model.AccountInfo, m ClaudeModelOption, round int, token, projectID string) error {
	client := s.clientFor(&account)
	var lastErr error
	rateLimitRetries := 0

	endpoints := claudeEndpoints()
	for _, endpoint := range endpoints {
		for _, candidateModel := range m.CandidateIDs {
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				status, body, err := s.postClaudeProbe(ctx, client, endpoint, candidateModel, token, projectID)
				if err != nil {
					lastErr = fmt.Errorf("网络异常: %w", err)
					break
				}
				switch status {
				case http.StatusOK:
					if isValidClaudeResponse(body) {
						return nil
					}
					lastErr = fmt.Errorf("响应内容异常")
				case http.StatusForbidden:
					return fmt.Errorf("403 Forbidden: 无 Claude 访问权限")
				case http.StatusTooManyRequests:
					if rateLimitRetries < claudeRateLimitRetries {
						rateLimitRetries++
						backoff := time.Duration(rateLimitRetries*3) * time.Second
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(backoff):
						}
						attempt--
						continue
					}
					return &RateLimitedError{Msg: fmt.Sprintf("429: 触发限流（已重试 %d 次仍受限）", claudeRateLimitRetries)}
				case http.StatusNotFound:
					if lastErr == nil {
						label := strings.TrimSpace(m.ID)
						if label == "" {
							label = candidateModel
						}
						lastErr = fmt.Errorf("404: 模型未就绪 (%s)", label)
					}
				case http.StatusUnauthorized:
					lastErr = fmt.Errorf("401: Token 失效")
				default:
					lastErr = fmt.Errorf("HTTP %d", status)
				}
				break
			}
		}
		// 若显式配置了自定义环境变量端点且已产生错误，不再回退公网端点以避免向真实 Google 泄露测试/代理流量
		if strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")) != "" && lastErr != nil {
			break
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("发信未响应")
	}
	return lastErr
}

// postClaudeProbe 发送一次探针请求。
func (s *ClaudeScreeningService) postClaudeProbe(ctx context.Context, client *http.Client, endpoint, candidateModel, token, projectID string) (int, string, error) {
	payload := map[string]any{
		"project": projectID,
		"model":   candidateModel,
		"request": map[string]any{
			"contents": []any{
				map[string]any{
					"role": "user",
					"parts": []any{
						map[string]any{"text": "ping"},
					},
				},
			},
			"generationConfig": map[string]any{
				"candidateCount":  1,
				"maxOutputTokens": claudeMaxOutputTokens,
			},
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return 0, "", err
	}

	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", network.DefaultCloudCodeHostUserAgent())
	req.Header.Set("X-Goog-Api-Client", claudeClientHeader)

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "", err
	}
	return resp.StatusCode, string(data), nil
}

// resolveProjectID 解析 CloudCode 项目 ID（1:1 对齐 Kotlin resolveProjectId）。
func (s *ClaudeScreeningService) resolveProjectID(ctx context.Context, account model.AccountInfo, token string) string {
	client := s.clientFor(&account)

	ctx2, cancel := context.WithTimeout(ctx, claudeProjectResolveTo)
	defer cancel()

	for _, endpoint := range claudeEndpoints() {
		host := endpoint
		if idx := strings.Index(endpoint, "/v1internal"); idx >= 0 {
			host = endpoint[:idx]
		}
		project, err := s.loadCodeAssistProject(ctx2, client, host, token)
		if err == nil && project != "" {
			return project
		}
	}
	return claudeDefaultProjectID
}

// loadCodeAssistProject 调用 loadCodeAssist 提取项目 ID。
func (s *ClaudeScreeningService) loadCodeAssistProject(ctx context.Context, client *http.Client, host, token string) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, claudeProjectResolveTo)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, host+"/v1internal:loadCodeAssist",
		strings.NewReader(`{"metadata":{"ideType":"ANTIGRAVITY"}}`))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", network.DefaultCloudCodeHostUserAgent())
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return "", err
	}
	if p, ok := root["cloudaicompanionProject"].(string); ok && strings.TrimSpace(p) != "" {
		return p, nil
	}
	return "", nil
}

// clientFor 返回账号生效的 HTTP 客户端。
func (s *ClaudeScreeningService) clientFor(account *model.AccountInfo) *http.Client {
	if s.deps.ClientRegistry == nil {
		if defaultHTTPClient == nil {
			defaultHTTPClient = &http.Client{Timeout: 30 * time.Second}
		}
		return defaultHTTPClient
	}
	return s.deps.ClientRegistry.GetAPIClient(account)
}

var defaultHTTPClient *http.Client

// claudeEndpoints 返回待尝试的上游端点（1:1 对齐 Kotlin getEndpoints）。
func claudeEndpoints() []string {
	const defaultEndpoint = "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent"
	if envURL := strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLOUD_CODE_URL")); envURL != "" {
		envURL = strings.TrimRight(envURL, "/")
		primary := envURL + "/v1internal:streamGenerateContent"
		if primary != defaultEndpoint {
			return []string{primary, defaultEndpoint}
		}
	}
	return []string{defaultEndpoint}
}

// isValidClaudeResponse 校验响应是否包含有效候选内容
// （1:1 对齐 Kotlin isValidClaudeResponse + hasCandidateContent）。
func isValidClaudeResponse(bodyText string) bool {
	trimmed := strings.TrimSpace(bodyText)
	if trimmed == "" {
		return false
	}

	var element any
	if err := json.Unmarshal([]byte(trimmed), &element); err == nil {
		// 数组形态需逐元素校验（对齐 Kotlin `element is JsonArray -> element.any { hasCandidateContent(it) }`）
		if arr, ok := element.([]any); ok {
			for _, item := range arr {
				if hasCandidateContent(item) {
					return true
				}
			}
			return false
		}
		return hasCandidateContent(element)
	}

	// SSE 形态：逐行解析 data: 前缀
	for _, line := range strings.Split(trimmed, "\n") {
		clean := strings.TrimSpace(line)
		clean = strings.TrimPrefix(clean, "data:")
		clean = strings.TrimSpace(clean)
		if clean == "" || clean == "[DONE]" {
			continue
		}
		var el any
		if err := json.Unmarshal([]byte(clean), &el); err == nil {
			if hasCandidateContent(el) {
				return true
			}
		}
	}
	return false
}

func hasCandidateContent(element any) bool {
	obj, ok := element.(map[string]any)
	if !ok {
		return false
	}
	target := obj
	if nested, ok := obj["response"].(map[string]any); ok {
		target = nested
	}

	if candidates, ok := target["candidates"].([]any); ok && len(candidates) > 0 {
		for _, c := range candidates {
			candObj, ok := c.(map[string]any)
			if !ok {
				continue
			}
			if content, ok := candObj["content"].(map[string]any); ok {
				if parts, ok := content["parts"].([]any); ok {
					for _, p := range parts {
						pObj, ok := p.(map[string]any)
						if !ok {
							continue
						}
						text, _ := pObj["text"].(string)
						thought, _ := pObj["thought"].(string)
						if strings.TrimSpace(text) != "" || strings.TrimSpace(thought) != "" {
							return true
						}
					}
				}
			}
			if _, exists := candObj["finishReason"]; exists {
				return true
			}
		}
	}

	if usage, ok := target["usageMetadata"].(map[string]any); ok {
		if count, ok := claudeNumericFromAny(usage["candidatesTokenCount"]); ok && count > 0 {
			return true
		}
	}
	return false
}

// isNetworkOrServerError 判定网络抖动或服务端偶发错误
// （1:1 对齐 Kotlin 的 SocketTimeout/Connect/UnknownHost + 5xx + timeout 文本判定）。
func isNetworkOrServerError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range []string{"timed out", "timeout", "超时", "connection refused", "no such host",
		"network is unreachable", "network is down", "eof", "reset by peer",
		"http 500", "http 502", "http 503", "http 504",
		"网络异常", "发信未响应"} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

// ExtractClaudeModels 从官方目录模型中提取 Claude 族候选
// （1:1 对齐 Kotlin `ClaudeModelCatalog.extractClaudeModels`）。
func ExtractClaudeModels(models []model.OfficialCatalogModel) []ClaudeModelOption {
	if len(models) == 0 {
		return nil
	}

	var claudeModels []model.OfficialCatalogModel
	for _, m := range models {
		if IsClaudeModel(m) {
			claudeModels = append(claudeModels, m)
		}
	}

	var targets []model.OfficialCatalogModel
	for _, m := range claudeModels {
		if !m.IsDeprecated {
			targets = append(targets, m)
		}
	}
	if len(targets) == 0 {
		targets = claudeModels
	}

	sort.SliceStable(targets, func(i, j int) bool {
		oi, oj := int64(1<<62), int64(1<<62)
		if targets[i].AgentSortOrder != nil {
			oi = *targets[i].AgentSortOrder
		}
		if targets[j].AgentSortOrder != nil {
			oj = *targets[j].AgentSortOrder
		}
		if oi != oj {
			return oi < oj
		}
		return targets[i].CatalogModelID < targets[j].CatalogModelID
	})

	seen := map[string]bool{}
	var out []ClaudeModelOption
	for _, m := range targets {
		if seen[m.CatalogModelID] {
			continue
		}
		seen[m.CatalogModelID] = true

		var candidates []string
		addUnique := func(v string) {
			v = strings.TrimSpace(v)
			if v == "" {
				return
			}
			for _, existing := range candidates {
				if existing == v {
					return
				}
			}
			candidates = append(candidates, v)
		}
		addUnique(m.CatalogModelID)
		addUnique(m.RuntimeModelID)
		addUnique(m.CanonicalModelID)
		addUnique(m.ProviderModelID)
		if len(candidates) == 0 {
			candidates = []string{m.CatalogModelID}
		}

		displayName := m.DisplayName
		if strings.TrimSpace(displayName) == "" {
			displayName = m.CatalogModelID
		}

		out = append(out, ClaudeModelOption{
			ID:           m.CatalogModelID,
			DisplayName:  displayName,
			CandidateIDs: candidates,
		})
	}
	return out
}

// IsClaudeModel 判定模型是否属于 Claude 族
// （1:1 对齐 Kotlin `ClaudeModelCatalog.isClaudeModel`）。
func IsClaudeModel(m model.OfficialCatalogModel) bool {
	if containsFold(m.ProviderVendor, "anthropic") || containsFold(m.CatalogAPIProvider, "anthropic") {
		return true
	}
	keywords := []string{"claude", "sonnet", "opus", "haiku"}
	matches := func(v string) bool {
		for _, kw := range keywords {
			if containsFold(v, kw) {
				return true
			}
		}
		return false
	}
	var title, desc string
	if m.Tags != nil {
		title = m.Tags.Title
		desc = m.Tags.Description
	}
	return matches(m.CatalogModelID) ||
		matches(m.DisplayName) ||
		matches(m.CanonicalModelID) ||
		matches(m.ProviderModelID) ||
		matches(m.BaseModelID) ||
		matches(m.RuntimeModelID) ||
		matches(title) ||
		matches(desc)
}

func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// claudeNumericFromAny 宽松地把任意 JSON 数值转成 int。
func claudeNumericFromAny(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
	}
	return 0, false
}
