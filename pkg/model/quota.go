package model

import (
	"regexp"
	"strconv"
	"strings"
)

// QuotaWindow 配额统计时间窗口
type QuotaWindow = string

const (
	QuotaWindowFiveHour QuotaWindow = "5h"
	QuotaWindowWeekly   QuotaWindow = "weekly"
	QuotaWindowDaily    QuotaWindow = "daily"
	QuotaWindowUnknown  QuotaWindow = "unknown"
)

// ProChannelTier 渠道分级
type ProChannelTier = string

const (
	ProChannelCommercialPaid ProChannelTier = "COMMERCIAL_PAID"
	ProChannelPromoExpiring  ProChannelTier = "PROMO_EXPIRING"
	ProChannelPromoGemini    ProChannelTier = "PROMO_GEMINI_ONLY"
	ProChannelFree           ProChannelTier = "FREE"
)

// QuotaSnapshotStoreFile 对应 quotas.v1.json
type QuotaSnapshotStoreFile struct {
	Version   int                             `json:"version"`
	Snapshots map[string]AccountQuotaSnapshot `json:"snapshots"`
}

// QuotasData 保持向后兼容别名
type QuotasData = QuotaSnapshotStoreFile

// AccountQuotaSnapshot 账号配额全量快照
type AccountQuotaSnapshot struct {
	AccountID string      `json:"accountId"`
	Email     string      `json:"email"`
	FetchedAt int64       `json:"fetchedAt"`
	TierName  *string     `json:"tierName,omitempty"`
	Tier      AccountTier `json:"tier"`
	IsPro     bool        `json:"isPro"`
	// CurrentTierID 产品当前层级 id（free-tier / standard-tier）。
	// 注意：付费用户也可能仍是 free-tier，不能作为订阅判据。
	CurrentTierID string `json:"currentTierId,omitempty"`
	// PaidTierID/PaidTierName 当前生效的付费计划（如 g1-pro-tier / Google AI Pro），
	// 这是订阅层级的权威判据。
	PaidTierID   string `json:"paidTierId,omitempty"`
	PaidTierName string `json:"paidTierName,omitempty"`
	// IneligibleTiers 无可用层级时上游给出的原因（如 UNSUPPORTED_LOCATION）。
	IneligibleTierID  string           `json:"ineligibleTierId,omitempty"`
	IneligibleReason  string           `json:"ineligibleReason,omitempty"`
	IneligibleMessage string           `json:"ineligibleMessage,omitempty"`
	ProChannelTier    ProChannelTier   `json:"proChannelTier"`
	// HasAdvancedModelsCohort 记录最近一次有效模型列表是否同时开放高级模型（Argon 与高阶 Claude Opus）。
	// 仅用于在账号被封禁或凭据过期导致 models 清空后保留金色 Pro 徽章区分，不参与调度准入或能力筛选。
	HasAdvancedModelsCohort bool       `json:"hasAdvancedModelsCohort,omitempty"`
	AICredits         *float64         `json:"aiCredits,omitempty"`
	Models            []ModelQuotaInfo `json:"models"`
	Groups            []QuotaGroup     `json:"groups"`
	IsForbidden       bool             `json:"isForbidden"`
	IsError           bool             `json:"isError"`
	ErrorMessage      *string          `json:"errorMessage,omitempty"`
}

// QuotaGroupGeminiArgon 标识独立 Argon 配额池；其模型族仍为 gemini。
const QuotaGroupGeminiArgon = "gemini-argon"

// QuotaGroup 配额分组。ID 区分同族独立配额池；旧快照可能没有 ID。
type QuotaGroup struct {
	ID          string           `json:"id,omitempty"`
	Family      string           `json:"family"`
	Label       string           `json:"label"`
	DisplayName string           `json:"displayName"`
	Buckets     []ModelQuotaInfo `json:"buckets"`
}

// HasArgonIdentity 只识别额度身份，不代表账号拥有任何具体变体的权限。
func (q ModelQuotaInfo) HasArgonIdentity() bool {
	return (q.Family != nil && strings.EqualFold(strings.TrimSpace(*q.Family), QuotaGroupGeminiArgon)) ||
		strings.Contains(strings.ToLower(q.ID+" "+q.RuntimeModelID+" "+q.DisplayName), "argon")
}

// BucketMatchesScope 按桶而非整组匹配，兼容旧快照在普通 Gemini 组内存放独立 Argon 周桶。
func (g QuotaGroup) BucketMatchesScope(b ModelQuotaInfo, scope string, isArgon func(ModelQuotaInfo) bool) bool {
	if strings.EqualFold(strings.TrimSpace(g.ID), QuotaGroupGeminiArgon) || isArgon(b) {
		return scope == QuotaGroupGeminiArgon
	}
	family := strings.TrimSpace(g.Family)
	if family == "" {
		family = strings.TrimSpace(g.ID)
	}
	return scope != QuotaGroupGeminiArgon && strings.EqualFold(family, scope)
}

// HasIndependentArgonQuota 优先使用 summary；只有 Models 的旧快照才用 Argon 周槽判断。
func (s *AccountQuotaSnapshot) HasIndependentArgonQuota(isArgon func(ModelQuotaInfo) bool) bool {
	if s == nil {
		return false
	}
	for _, g := range s.Groups {
		if strings.EqualFold(strings.TrimSpace(g.ID), QuotaGroupGeminiArgon) {
			return true
		}
		for _, b := range g.Buckets {
			if isArgon(b) {
				return true
			}
		}
	}
	if len(s.Groups) == 0 {
		for _, q := range s.Models {
			if q.Window == QuotaWindowWeekly && isArgon(q) {
				return true
			}
		}
	}
	return false
}

var (
	argonWordRe       = regexp.MustCompile(`(?i)\bargon\b`)
	argonNegatedRe    = regexp.MustCompile(`(?i)^not[-_\s]`)
	windowSuffixRe    = regexp.MustCompile(`(?i)(?:-weekly|-5h|-daily)$`)
	placeholderIDRe   = regexp.MustCompile(`(?i)^model_placeholder_m\d+$`)
	argonModelIDRe    = regexp.MustCompile(`(?i)^(?:models/)?(?:gemini|[\w.-]+)-[\w.-]*\bargon\b(?:-(?:low|minimal|medium|mid|high|tiered|thinking|disabled))?$`)
	claudeOpusModelRe = regexp.MustCompile(`(?i)^(?:models/)?claude-opus-(\d+)(?:[.-](\d+))?(?:-(?:low|minimal|medium|mid|high|tiered|thinking|disabled))?$`)
)

func isArgonCapabilityModel(q ModelQuotaInfo) bool {
	lowerID := strings.ToLower(strings.TrimSpace(q.ID))
	if lowerID == "" || windowSuffixRe.MatchString(lowerID) || placeholderIDRe.MatchString(lowerID) || argonNegatedRe.MatchString(lowerID) {
		return false
	}
	if q.Family != nil && strings.EqualFold(strings.TrimSpace(*q.Family), QuotaGroupGeminiArgon) {
		return true
	}
	if argonModelIDRe.MatchString(lowerID) {
		return true
	}
	display := strings.ToLower(strings.TrimSpace(q.DisplayName))
	return display != "" && !argonNegatedRe.MatchString(display) && argonWordRe.MatchString(display)
}

func isModelsCapabilitySupported(models []ModelQuotaInfo) bool {
	hasEnabled := false
	for _, m := range models {
		lowerID := strings.ToLower(strings.TrimSpace(m.ID))
		if m.Disabled && strings.HasSuffix(lowerID, "-disabled") {
			return false
		}
		if !m.Disabled {
			hasEnabled = true
		}
	}
	return hasEnabled
}

// DetectAdvancedModelsCohort 判断有效模型列表是否同时开放 Argon 与最高阶 Claude Opus 能力。
// 与前端 accountCapabilities().cohort === 'enabled' 保持同口径；封禁或错误快照始终返回 false。
func (s *AccountQuotaSnapshot) DetectAdvancedModelsCohort() bool {
	if s == nil || s.IsForbidden || s.IsError || len(s.Models) == 0 {
		return false
	}
	var argonModels []ModelQuotaInfo
	maxOpusScore := 0
	type scoredOpus struct {
		model ModelQuotaInfo
		score int
	}
	var opusCandidates []scoredOpus

	for _, m := range s.Models {
		if isArgonCapabilityModel(m) {
			argonModels = append(argonModels, m)
		}
		lowerID := strings.ToLower(strings.TrimSpace(m.ID))
		if lowerID == "" || windowSuffixRe.MatchString(lowerID) || placeholderIDRe.MatchString(lowerID) {
			continue
		}
		match := claudeOpusModelRe.FindStringSubmatch(lowerID)
		if match == nil {
			continue
		}
		major, _ := strconv.Atoi(match[1])
		minor := 0
		if len(match) > 2 && match[2] != "" {
			minor, _ = strconv.Atoi(match[2])
		}
		if major <= 0 || major >= 20 || minor >= 20 {
			continue
		}
		score := 1000 + major*100 + minor*10
		if score > maxOpusScore {
			maxOpusScore = score
		}
		opusCandidates = append(opusCandidates, scoredOpus{model: m, score: score})
	}

	if !isModelsCapabilitySupported(argonModels) || maxOpusScore == 0 {
		return false
	}
	var topOpus []ModelQuotaInfo
	for _, c := range opusCandidates {
		if c.score == maxOpusScore {
			topOpus = append(topOpus, c.model)
		}
	}
	return isModelsCapabilitySupported(topOpus)
}

// QuotaRefreshResult 单个账号配额刷新的结果明细。
//
// 供 `StudioService.RefreshQuotas` 向前端返回每个账号的真实拉取结果，
// 让 UI 能明确提示「哪些账号成功、哪些失败、失败原因是什么」。
type QuotaRefreshResult struct {
	AccountID   string  `json:"accountId"`
	Email       string  `json:"email"`
	Success     bool    `json:"success"`
	Message     string  `json:"message,omitempty"`
	GroupCount  int     `json:"groupCount"`
	ModelCount  int     `json:"modelCount"`
	IsForbidden bool    `json:"isForbidden"`
	TierName    *string `json:"tierName,omitempty"`
	FetchedAt   int64   `json:"fetchedAt"`
}

// QuotaRefreshState 是调度器的实时状态；时间戳为 Unix 毫秒，不触发上游请求。
// NextRefreshAt 为 0 表示自动刷新关闭或正在刷新；到期但尚未执行时显示等待调度。
type QuotaRefreshState struct {
	AccountID          string `json:"accountId"`
	IsRefreshing       bool   `json:"isRefreshing"`
	AutoRefreshEnabled bool   `json:"autoRefreshEnabled"`
	IsActive           bool   `json:"isActive"`
	IntervalSeconds    int    `json:"intervalSeconds"`
	NextRefreshAt      int64  `json:"nextRefreshAt"`
	LastAttemptAt      int64  `json:"lastAttemptAt"`
	LastError          string `json:"lastError,omitempty"`
}

// ModelQuotaInfo 单个模型或模型族的配额槽位
type ModelQuotaInfo struct {
	ID                    string      `json:"id"`
	RuntimeModelID        string      `json:"runtimeModelId,omitempty"`
	DisplayName           string      `json:"displayName"`
	Family                *string     `json:"family,omitempty"`
	Window                QuotaWindow `json:"window"`            // 5h, weekly, daily
	RemainingFraction     float64     `json:"remainingFraction"` // 0.0 ~ 1.0
	Percentage            int         `json:"percentage"`        // 0 ~ 100
	ResetTimeIso          *string     `json:"resetTimeIso,omitempty"`
	ResetTimeEpochSeconds *int64      `json:"resetTimeEpochSeconds,omitempty"`
	IsExhausted           bool        `json:"isExhausted"`
	Disabled              bool        `json:"disabled,omitempty"`
	TagTitle              string      `json:"tagTitle,omitempty"`
	TagDescription        string      `json:"tagDescription,omitempty"`
	AgentSortOrder        *int        `json:"agentSortOrder,omitempty"`
	IsInternal            bool        `json:"isInternal,omitempty"`
	IsDeprecated          bool        `json:"isDeprecated,omitempty"`
	IsRecommended         *bool       `json:"isRecommended,omitempty"`
}
