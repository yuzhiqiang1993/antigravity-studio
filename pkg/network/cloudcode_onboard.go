package network

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxOnboardResponseBytes = 1 << 20
	maxOnboardPollAttempts  = 5
)

// ErrUserDefinedProjectRequired 表示该账号所在订阅层级（如企业/Workspace）要求显式绑定用户自有 GCP 项目，无法自动分配托管项目。
var ErrUserDefinedProjectRequired = fmt.Errorf("%w（当前账号层级要求绑定自有 GCP 项目，请先在官方 Antigravity 客户端完成项目绑定）", ErrMissingCloudCodeProjectID)

// CloudCodeHTTPDoer 抽象发送上游 HTTP 请求的最小客户端能力（兼容 *http.Client 与测试 mock）。
type CloudCodeHTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type loadCodeAssistTier struct {
	ID                                 string `json:"id"`
	TierID                             string `json:"tierId"`
	IsDefault                          bool   `json:"isDefault"`
	UserDefinedCloudaicompanionProject bool   `json:"userDefinedCloudaicompanionProject"`
}

func (t loadCodeAssistTier) resolvedID() string {
	if id := strings.TrimSpace(t.ID); id != "" {
		return id
	}
	return strings.TrimSpace(t.TierID)
}

type loadCodeAssistOnboardMeta struct {
	CurrentTier     *loadCodeAssistTier  `json:"currentTier"`
	PaidTier        *loadCodeAssistTier  `json:"paidTier"`
	AllowedTiers    []loadCodeAssistTier `json:"allowedTiers"`
	IneligibleTiers []json.RawMessage    `json:"ineligibleTiers"`
}

// SelectAutoOnboardTier 从 loadCodeAssist 响应中判定是否应走官方 onboardUser 自动分配托管项目。
// 返回：可自动开通的 tierID、是否要求用户自建 GCP 项目、以及账号是否因 ineligibleTiers 明确受限。
func SelectAutoOnboardTier(loadCodeAssistBody []byte) (tierID string, userDefinedRequired bool, ineligible bool) {
	trimmed := bytes.TrimSpace(loadCodeAssistBody)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return "", false, false
	}
	var wrapper struct {
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(trimmed, &wrapper); err != nil {
		return "", false, false
	}
	target := trimmed
	if trimmedResp := bytes.TrimSpace(wrapper.Response); len(trimmedResp) > 0 && trimmedResp[0] == '{' {
		target = trimmedResp
	}
	var meta loadCodeAssistOnboardMeta
	if err := json.Unmarshal(target, &meta); err != nil {
		return "", false, false
	}
	hasActiveTier := (meta.CurrentTier != nil && meta.CurrentTier.resolvedID() != "") ||
		(meta.PaidTier != nil && meta.PaidTier.resolvedID() != "")
	if len(meta.IneligibleTiers) > 0 && !hasActiveTier {
		return "", false, true
	}
	if len(meta.AllowedTiers) == 0 {
		return "", false, false
	}

	var chosen *loadCodeAssistTier
	for i := range meta.AllowedTiers {
		if meta.AllowedTiers[i].IsDefault && meta.AllowedTiers[i].resolvedID() != "" {
			chosen = &meta.AllowedTiers[i]
			break
		}
	}
	if chosen == nil {
		for i := range meta.AllowedTiers {
			id := strings.ToLower(meta.AllowedTiers[i].resolvedID())
			if (id == "free-tier" || id == "legacy-tier") && !meta.AllowedTiers[i].UserDefinedCloudaicompanionProject {
				chosen = &meta.AllowedTiers[i]
				break
			}
		}
	}
	if chosen == nil {
		return "", false, false
	}
	if chosen.UserDefinedCloudaicompanionProject {
		return chosen.resolvedID(), true, false
	}
	return chosen.resolvedID(), false, false
}

var (
	onboardGate       = make(chan struct{}, 1)
	onboardLastMu     sync.Mutex
	onboardLastFinish time.Time

	onboardPacingDelayFn = defaultOnboardPacingDelay
	onboardPollDelayFn   = defaultOnboardPollDelay
)

func defaultOnboardPacingDelay(ctx context.Context, sinceLast time.Duration) bool {
	minGap := time.Duration(2000+rand.IntN(3001)) * time.Millisecond
	wait := minGap - sinceLast
	if wait <= 0 {
		return true
	}
	return sleepContext(ctx, wait)
}

func defaultOnboardPollDelay(ctx context.Context) bool {
	return sleepContext(ctx, 2*time.Second)
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	if ctx == nil {
		time.Sleep(d)
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func acquireOnboardSlot(ctx context.Context) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case onboardGate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	onboardLastMu.Lock()
	last := onboardLastFinish
	onboardLastMu.Unlock()

	if !last.IsZero() {
		if fn := onboardPacingDelayFn; fn != nil && !fn(ctx, time.Since(last)) {
			<-onboardGate
			return nil, ctx.Err()
		}
	}

	return func() {
		onboardLastMu.Lock()
		onboardLastFinish = time.Now()
		onboardLastMu.Unlock()
		<-onboardGate
	}, nil
}

// TryAutoOnboardFromLoadCodeAssist 在 loadCodeAssist 缺少 cloudaicompanionProject 时，
// 仅对存在可自动开通 allowedTiers 的未初始化消费级账号按需调用官方 v1internal:onboardUser 获取真实托管项目 ID。
func TryAutoOnboardFromLoadCodeAssist(
	ctx context.Context,
	client CloudCodeHTTPDoer,
	baseURL, token, ua string,
	loadCodeAssistBody []byte,
) (string, error) {
	tierID, userDefinedRequired, ineligible := SelectAutoOnboardTier(loadCodeAssistBody)
	if ineligible {
		return "", ErrMissingCloudCodeProjectID
	}
	if userDefinedRequired {
		return "", ErrUserDefinedProjectRequired
	}
	if tierID == "" {
		return "", ErrMissingCloudCodeProjectID
	}
	return OnboardCloudCodeProject(ctx, client, baseURL, token, ua, tierID)
}

// OnboardCloudCodeProject 串行节流调用官方 v1internal:onboardUser 并按 LRO 轮询直到返回真实的 cloudaicompanionProject。
func OnboardCloudCodeProject(
	ctx context.Context,
	client CloudCodeHTTPDoer,
	baseURL, token, ua, tierID string,
) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	tierID = strings.TrimSpace(tierID)
	if tierID == "" {
		return "", ErrMissingCloudCodeProjectID
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultCloudCodeBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	release, err := acquireOnboardSlot(ctx)
	if err != nil {
		return "", err
	}
	defer release()

	reqBody, err := json.Marshal(map[string]any{
		"tierId": tierID,
		"metadata": map[string]string{
			"ideType": "ANTIGRAVITY",
		},
	})
	if err != nil {
		return "", err
	}

	for attempt := 0; attempt < maxOnboardPollAttempts; attempt++ {
		if attempt > 0 {
			if fn := onboardPollDelayFn; fn != nil && !fn(ctx) {
				return "", ctx.Err()
			}
		}
		projectID, done, err := executeOnboardUserOnce(ctx, client, base+"/v1internal:onboardUser", token, ua, reqBody)
		if err != nil {
			return "", err
		}
		if projectID != "" {
			return projectID, nil
		}
		if done {
			return "", ErrMissingCloudCodeProjectID
		}
	}
	return "", fmt.Errorf("%w（onboardUser 轮询超时，未分配托管项目）", ErrMissingCloudCodeProjectID)
}

func executeOnboardUserOnce(
	ctx context.Context,
	client CloudCodeHTTPDoer,
	endpoint, token, ua string,
	reqBody []byte,
) (projectID string, done bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		if resp == nil && isProjectNetworkError(err) {
			return "", false, fmt.Errorf("%w: %w", ErrCloudCodeProjectTransport, err)
		}
		return "", false, fmt.Errorf("onboardUser 请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxOnboardResponseBytes+1))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw := string(body)
		httpErr := &CloudCodeProjectHTTPError{
			StatusCode:        resp.StatusCode,
			Body:              SummarizeCloudCodeErrorBody(raw, 200),
			RawBody:           boundRawErrorBody(raw, maxProjectRawErrorBodyBytes),
			InsufficientScope: resp.StatusCode == http.StatusForbidden && IsCloudCodeInsufficientScope(raw),
		}
		if readErr != nil {
			return "", false, fmt.Errorf("%w（读取错误响应失败）: %w", httpErr, readErr)
		}
		return "", false, httpErr
	}
	if readErr != nil {
		if isProjectNetworkError(readErr) {
			return "", false, fmt.Errorf("%w: %w", ErrCloudCodeProjectTransport, readErr)
		}
		return "", false, fmt.Errorf("读取 onboardUser 响应失败: %w", readErr)
	}
	if len(body) > maxOnboardResponseBytes {
		return "", false, fmt.Errorf("%w: 超过 %d 字节限制", ErrInvalidCloudCodeProjectResponse, maxOnboardResponseBytes)
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return "", false, fmt.Errorf("%w: onboardUser 不是有效 JSON 对象", ErrInvalidCloudCodeProjectResponse)
	}

	return parseOnboardLRO(trimmed)
}

func parseOnboardLRO(trimmed []byte) (projectID string, done bool, err error) {
	var lro struct {
		Done  bool `json:"done"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if unmarshalErr := json.Unmarshal(trimmed, &lro); unmarshalErr != nil {
		return "", false, fmt.Errorf("%w: %w", ErrInvalidCloudCodeProjectResponse, unmarshalErr)
	}
	if lro.Error != nil && (lro.Error.Code != 0 || strings.TrimSpace(lro.Error.Message) != "") {
		msg := strings.TrimSpace(lro.Error.Message)
		if msg == "" {
			msg = fmt.Sprintf("code %d", lro.Error.Code)
		}
		return "", true, fmt.Errorf("%w（onboardUser 返回错误: %s）", ErrMissingCloudCodeProjectID, msg)
	}
	if pid := ParseCloudCodeProjectID(trimmed); pid != "" {
		return pid, true, nil
	}
	return "", lro.Done, nil
}

// ResetOnboardPacingForTest 仅用于测试隔离，重置节流时钟与延迟钩子。
func ResetOnboardPacingForTest(pacingFn func(context.Context, time.Duration) bool, pollFn func(context.Context) bool) func() {
	prevPacing, prevPoll := onboardPacingDelayFn, onboardPollDelayFn
	onboardPacingDelayFn = pacingFn
	onboardPollDelayFn = pollFn
	onboardLastMu.Lock()
	onboardLastFinish = time.Time{}
	onboardLastMu.Unlock()
	return func() {
		onboardPacingDelayFn = prevPacing
		onboardPollDelayFn = prevPoll
		onboardLastMu.Lock()
		onboardLastFinish = time.Time{}
		onboardLastMu.Unlock()
	}
}

// IsCloudCodeProjectHTTPError 提取 loadCodeAssist/onboardUser 的结构化 HTTP 错误。
func IsCloudCodeProjectHTTPError(err error) (*CloudCodeProjectHTTPError, bool) {
	var httpErr *CloudCodeProjectHTTPError
	if errors.As(err, &httpErr) && httpErr != nil {
		return httpErr, true
	}
	return nil, false
}
