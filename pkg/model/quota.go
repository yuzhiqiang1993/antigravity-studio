package model

import (
	"regexp"
	"strconv"
	"strings"
	"time"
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
	ProChannelPromoGemini    ProChannelTier = "PROMO_GEMINI_ONLY"
	ProChannelFree           ProChannelTier = "FREE"
)

// ModelAvailabilityState 官方汇总接口下发的单模型实时可用性/拥堵状态。
type ModelAvailabilityState = string

const (
	ModelAvailabilityOperational ModelAvailabilityState = "OPERATIONAL"
	ModelAvailabilityHighTraffic ModelAvailabilityState = "HIGH_TRAFFIC"
	ModelAvailabilityCongested   ModelAvailabilityState = "CONGESTED"
)

// BankedQuotaReset 上游返回的账号配额重置券信息。
type BankedQuotaReset struct {
	ResetID                string   `json:"resetId"`
	DisplayLabel           string   `json:"displayLabel,omitempty"`
	ExpireTimeIso          string   `json:"expireTimeIso,omitempty"`
	ExpireTimeEpochSeconds int64    `json:"expireTimeEpochSeconds,omitempty"`
	Claimable              bool     `json:"claimable"`
	IneligibleReason       string   `json:"ineligibleReason,omitempty"`
	RemainingCount         int      `json:"remainingCount"`
	BucketIDs              []string `json:"bucketIds,omitempty"`
}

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
	IneligibleTierID  string `json:"ineligibleTierId,omitempty"`
	IneligibleReason  string `json:"ineligibleReason,omitempty"`
	IneligibleMessage string `json:"ineligibleMessage,omitempty"`
	// ValidationURL 账号触发安全验证时上游返回的验证链接（如 ineligibleTiers[].validationUrl）。
	ValidationURL  string         `json:"validationUrl,omitempty"`
	ProChannelTier ProChannelTier `json:"proChannelTier"`
	// HasAdvancedModelsCohort 记录最近一次有效模型列表是否同时开放高级模型（新一代 Gemini 4+ 与高阶 Claude Opus）。
	// 仅用于在账号被封禁或凭据过期导致 models 清空后保留金色 Pro 徽章区分，不参与调度准入或能力筛选。
	HasAdvancedModelsCohort bool                              `json:"hasAdvancedModelsCohort,omitempty"`
	AICredits               *float64                          `json:"aiCredits,omitempty"`
	Models                  []ModelQuotaInfo                  `json:"models"`
	Groups                  []QuotaGroup                      `json:"groups"`
	BankedResets            []BankedQuotaReset                `json:"bankedResets,omitempty"`
	ModelAvailabilities     map[string]ModelAvailabilityState `json:"modelAvailabilities,omitempty"`
	IsForbidden             bool                              `json:"isForbidden"`
	IsError                 bool                              `json:"isError"`
	ErrorMessage            *string                           `json:"errorMessage,omitempty"`
}

// QuotaGroup 配额分组。ID 区分配额组；旧快照可能没有 ID。
type QuotaGroup struct {
	ID          string           `json:"id,omitempty"`
	Family      string           `json:"family"`
	Label       string           `json:"label"`
	DisplayName string           `json:"displayName"`
	Buckets     []ModelQuotaInfo `json:"buckets"`
}

// BucketMatchesScope 判断配额分组是否属于目标模型族（兼容仅填 ID 的旧快照）。
func (g QuotaGroup) BucketMatchesScope(scope string) bool {
	family := strings.TrimSpace(g.Family)
	if family == "" {
		family = strings.TrimSpace(g.ID)
	}
	return strings.EqualFold(family, strings.TrimSpace(scope))
}

const minAdvancedOpusScore = 1550 // Claude Opus 5.5+（排除旧世代 Claude Opus 4.x）

var (
	advancedGeminiWordRe = regexp.MustCompile(`(?i)\b(?:neon|carbon|hydrogen|argon|helium)\b`)
	sonarWordRe          = regexp.MustCompile(`(?i)\bsonar\b`)
	negatedModelRe       = regexp.MustCompile(`(?i)^not[-_\s]`)
	windowSuffixRe       = regexp.MustCompile(`(?i)(?:-weekly|-5h|-daily)$`)
	placeholderIDRe      = regexp.MustCompile(`(?i)^model_placeholder_m\d+$`)
	capabilityTierTailRe = regexp.MustCompile(`(?i)(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)$`)
	advancedGeminiIDRe   = regexp.MustCompile(`(?i)^(?:models/)?(?:gemini-(?:(?:[4-9]|\d{2,})-(?:neon|carbon|hydrogen|argon|helium)|helium)|(?:gemini-pro-)?orchestrator-(?:neon|carbon|hydrogen|argon|helium|g1-pro))(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)*$`)
	claudeOpusModelRe    = regexp.MustCompile(`(?i)^(?:models/)?claude-opus-(\d+)(?:[.-](\d+))?(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)?$`)
)

// CapabilityModelBaseKey 剥离 models/ 前缀及思考档位/-disabled 后缀，提取具体基础模型键。
func CapabilityModelBaseKey(rawID string) string {
	lower := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(rawID)), "models/")
	for capabilityTierTailRe.MatchString(lower) {
		lower = capabilityTierTailRe.ReplaceAllString(lower, "")
	}
	return lower
}

func isAdvancedGeminiCohortModel(q ModelQuotaInfo) bool {
	lowerID := strings.ToLower(strings.TrimSpace(q.ID))
	if lowerID == "" || q.IsInternal || windowSuffixRe.MatchString(lowerID) || placeholderIDRe.MatchString(lowerID) || negatedModelRe.MatchString(lowerID) {
		return false
	}
	if advancedGeminiIDRe.MatchString(lowerID) {
		return true
	}
	normalizedID := strings.TrimPrefix(lowerID, "models/")
	display := strings.ToLower(strings.TrimSpace(q.DisplayName))
	if display == "" || display == normalizedID || negatedModelRe.MatchString(display) || sonarWordRe.MatchString(display) {
		return false
	}
	return advancedGeminiWordRe.MatchString(display)
}

func isModelsCapabilitySupported(models []ModelQuotaInfo) bool {
	if len(models) == 0 {
		return false
	}
	disabledBases := make(map[string]bool)
	for _, m := range models {
		lowerID := strings.ToLower(strings.TrimSpace(m.ID))
		if m.Disabled && strings.HasSuffix(lowerID, "-disabled") {
			if base := CapabilityModelBaseKey(lowerID); base != "" {
				disabledBases[base] = true
			}
		}
	}
	for _, m := range models {
		if m.Disabled {
			continue
		}
		base := CapabilityModelBaseKey(m.ID)
		if !disabledBases[base] {
			return true
		}
	}
	return false
}

// DetectAdvancedModelsCohort 判断有效模型列表是否同时开放新一代 Gemini 4+ 主力模型与高阶 Claude Opus（5.5+）能力。
// 与前端 accountCapabilities().cohort === 'enabled' 保持同口径；封禁或错误快照始终返回 false。
func (s *AccountQuotaSnapshot) DetectAdvancedModelsCohort() bool {
	if s == nil || s.IsForbidden || s.IsError || len(s.Models) == 0 {
		return false
	}
	var advancedGeminiModels []ModelQuotaInfo
	var highTierOpusModels []ModelQuotaInfo

	for _, m := range s.Models {
		if isAdvancedGeminiCohortModel(m) {
			advancedGeminiModels = append(advancedGeminiModels, m)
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
		if score := 1000 + major*100 + minor*10; score >= minAdvancedOpusScore {
			highTierOpusModels = append(highTierOpusModels, m)
		}
	}

	return isModelsCapabilitySupported(advancedGeminiModels) && isModelsCapabilitySupported(highTierOpusModels)
}

// EffectiveAdvancedModelsCohort 返回快照的高阶模型队列归属：
// 正常且含模型列表的快照以实时 DetectAdvancedModelsCohort 为准（自动修正历史误标缓存）；
// 仅在封禁、报错或模型列表为空时回退到持久化的 HasAdvancedModelsCohort 标记。
func (s *AccountQuotaSnapshot) EffectiveAdvancedModelsCohort() bool {
	if s == nil {
		return false
	}
	if !s.IsForbidden && !s.IsError && len(s.Models) > 0 {
		return s.DetectAdvancedModelsCohort()
	}
	return s.HasAdvancedModelsCohort
}

// InheritTierMetadata 从已有快照继承订阅层级与配额附属元数据（指针字段创建独立副本）。
// includeCohort 为 true 时同步继承 EffectiveAdvancedModelsCohort，适用于模型列表被清空的封禁或错误快照。
func (s *AccountQuotaSnapshot) InheritTierMetadata(existing AccountQuotaSnapshot, includeCohort bool) {
	if s == nil {
		return
	}
	s.Tier = existing.Tier
	s.IsPro = existing.IsPro
	s.CurrentTierID = existing.CurrentTierID
	s.PaidTierID = existing.PaidTierID
	s.PaidTierName = existing.PaidTierName
	s.ProChannelTier = existing.ProChannelTier
	if s.TierName == nil && existing.TierName != nil {
		name := *existing.TierName
		s.TierName = &name
	}
	if s.AICredits == nil && existing.AICredits != nil {
		credits := *existing.AICredits
		s.AICredits = &credits
	}
	if includeCohort {
		s.HasAdvancedModelsCohort = existing.EffectiveAdvancedModelsCohort()
	}
}

// AvailabilityProbeStatus 描述反重力 TOS 服务可用性推理探针的判定结论。
type AvailabilityProbeStatus string

const (
	AvailabilityProbeNone                 AvailabilityProbeStatus = ""
	AvailabilityProbeAvailable            AvailabilityProbeStatus = "available"
	AvailabilityProbeSuspended            AvailabilityProbeStatus = "suspended"
	AvailabilityProbeVerificationRequired AvailabilityProbeStatus = "verification_required"
	AvailabilityProbeRestricted           AvailabilityProbeStatus = "restricted"
	AvailabilityProbeExpired              AvailabilityProbeStatus = "expired"
	AvailabilityProbeInconclusive         AvailabilityProbeStatus = "inconclusive"
)

// QuotaRefreshResult 单个账号配额刷新的结果明细。
//
// 供 `StudioService.RefreshQuotas` 向前端返回每个账号的真实拉取结果，
// 让 UI 能明确提示「哪些账号成功、哪些失败、哪些已跳过及原因」。
type QuotaRefreshResult struct {
	AccountID     string                  `json:"accountId"`
	Email         string                  `json:"email"`
	Success       bool                    `json:"success"`
	Skipped       bool                    `json:"skipped,omitempty"`
	Message       string                  `json:"message,omitempty"`
	GroupCount    int                     `json:"groupCount"`
	ModelCount    int                     `json:"modelCount"`
	IsForbidden   bool                    `json:"isForbidden"`
	TierName      *string                 `json:"tierName,omitempty"`
	FetchedAt     int64                   `json:"fetchedAt"`
	ProbeExecuted bool                    `json:"probeExecuted,omitempty"`
	ProbeStatus   AvailabilityProbeStatus `json:"probeStatus,omitempty"`
	ProbeMessage  string                  `json:"probeMessage,omitempty"`
}

// AccountAvailabilityCheckResult 单个账号反重力 TOS 服务可用性检测结果。
type AccountAvailabilityCheckResult struct {
	AccountID              string                  `json:"accountId"`
	Email                  string                  `json:"email"`
	Status                 AvailabilityProbeStatus `json:"status"`
	ModelID                string                  `json:"modelId,omitempty"`
	Message                string                  `json:"message,omitempty"`
	RawError               string                  `json:"rawError,omitempty"`
	RestoredFromSuspension bool                    `json:"restoredFromSuspension,omitempty"`
	CheckedAt              int64                   `json:"checkedAt"`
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

// DisplayRemaining 按耗尽标志展示真实余量，不能用取整后的百分比推断。
func (q *ModelQuotaInfo) DisplayRemaining() float64 {
	if q == nil || q.IsExhausted {
		return 0
	}
	return q.RemainingFraction
}

// ResetUnix 优先使用重置时间戳，旧快照回退到 ISO 时间，未知时返回 0。
func (q *ModelQuotaInfo) ResetUnix() int64 {
	if q == nil {
		return 0
	}
	if q.ResetTimeEpochSeconds != nil {
		return *q.ResetTimeEpochSeconds
	}
	if t, err := time.Parse(time.RFC3339, StringOrEmpty(q.ResetTimeIso)); err == nil {
		return t.Unix()
	}
	return 0
}

// MatchesFamilyForUsage 汇总用量和查找额度窗口时兼容带后缀的历史分组。
// target 为小写模型族，需精确匹配作用域时使用 BucketMatchesScope。
func (g QuotaGroup) MatchesFamilyForUsage(target string) bool {
	if g.BucketMatchesScope(target) {
		return true
	}
	fam := strings.ToLower(strings.TrimSpace(g.Family))
	if fam == "" {
		fam = strings.ToLower(strings.TrimSpace(g.ID))
	}
	return strings.HasPrefix(fam, target+"-")
}

// HasClaudeQuotaData 仅用于账号页和 HUD 判断是否展示 Claude，不能推断模型权限。
func (s *AccountQuotaSnapshot) HasClaudeQuotaData() bool {
	for _, g := range s.Groups {
		if g.MatchesFamilyForUsage("claude") {
			return true
		}
	}
	for _, m := range s.Models {
		if strings.EqualFold(strings.TrimSpace(StringOrEmpty(m.Family)), "claude") || strings.Contains(strings.ToLower(m.ID), "claude") {
			return true
		}
	}
	return false
}

// IsSpecialQuotaSubBucket 活动日志和估值都将独立奖励桶从常规额度中分离。
func IsSpecialQuotaSubBucket(bucketID string) bool {
	lower := strings.ToLower(strings.TrimSpace(bucketID))
	if lower == "" {
		return false
	}
	for _, marker := range []string{"argon", "wtu", "promo", "trial", "experimental", "bonus"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
