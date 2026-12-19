package network

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
)

const (
	maxOnboardPollAttempts = 5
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

func defaultOnboardPacingDelay(ctx context.Context, sinceLast time.Duration) bool {
	minGap := time.Duration(2000+rand.IntN(3001)) * time.Millisecond
	wait := minGap - sinceLast
	if wait <= 0 {
		return true
	}
	return SleepContext(ctx, wait)
}

func defaultOnboardPollDelay(ctx context.Context) bool {
	return SleepContext(ctx, 2*time.Second)
}

func (p *CloudCodeProjects) acquireOnboardSlot(ctx context.Context) (func(), error) {
	select {
	case p.onboardGate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if !p.lastFinish.IsZero() && !defaultOnboardPacingDelay(ctx, time.Since(p.lastFinish)) {
		<-p.onboardGate
		return nil, ctx.Err()
	}
	return func() {
		p.lastFinish = time.Now()
		<-p.onboardGate
	}, nil
}

// TryAutoOnboardFromLoadCodeAssist 在 loadCodeAssist 缺少 cloudaicompanionProject 时，
// 仅对存在可自动开通 allowedTiers 的未初始化消费级账号按需调用官方 v1internal:onboardUser 获取真实托管项目 ID。
func (p *CloudCodeProjects) TryAutoOnboardFromLoadCodeAssist(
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
	return p.onboardCloudCodeProject(ctx, client, baseURL, token, ua, tierID)
}

// onboardCloudCodeProject 串行节流调用官方 v1internal:onboardUser 并按 LRO 轮询直到返回真实的 cloudaicompanionProject。
func (p *CloudCodeProjects) onboardCloudCodeProject(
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
		return "", errors.New("未配置项目开通客户端")
	}

	if p == nil {
		p = newCloudCodeProjects()
	}
	release, err := p.acquireOnboardSlot(ctx)
	if err != nil {
		return "", err
	}
	defer release()

	reqBody, err := json.Marshal(struct {
		Metadata map[string]string `json:"metadata"`
		TierID   string            `json:"tierId"`
	}{Metadata: map[string]string{"ideType": "ANTIGRAVITY"}, TierID: tierID})
	if err != nil {
		return "", err
	}

	for attempt := 0; attempt < maxOnboardPollAttempts; attempt++ {
		if attempt > 0 {
			if !defaultOnboardPollDelay(ctx) {
				return "", ctx.Err()
			}
		}
		projectID, done, err := executeOnboardUserOnce(ctx, client, base+CloudCodeOnboardPath, token, ua, reqBody)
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
	trimmed, err := postCloudCodeJSON(
		ctx, client, endpoint, token, ua, reqBody,
		"onboardUser", maxProjectResponseBytes, "onboardUser 不是有效 JSON 对象",
	)
	if err != nil {
		return "", false, err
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

// IsCloudCodeProjectHTTPError 提取 loadCodeAssist/onboardUser 的结构化 HTTP 错误。
func IsCloudCodeProjectHTTPError(err error) (*CloudCodeProjectHTTPError, bool) {
	var httpErr *CloudCodeProjectHTTPError
	if errors.As(err, &httpErr) && httpErr != nil {
		return httpErr, true
	}
	return nil, false
}
