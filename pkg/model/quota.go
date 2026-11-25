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

// IsMisclassifiedSharedGeminiGroup 识别历史快照中因描述文本命中 "argon" 而被误标为
// gemini-argon 的普通 Gemini 共享组。
func (g QuotaGroup) IsMisclassifiedSharedGeminiGroup(isArgon func(ModelQuotaInfo) bool) bool {
	if !strings.EqualFold(strings.TrimSpace(g.ID), QuotaGroupGeminiArgon) {
		return false
	}
	displayName := strings.TrimSpace(g.DisplayName)
	if displayName == "" || strings.Contains(strings.ToLower(displayName), "argon") {
		return false
	}
	if len(g.Buckets) == 0 {
		return false
	}
	for _, b := range g.Buckets {
		if b.HasArgonIdentity() || (isArgon != nil && isArgon(b)) {
			return false
		}
	}
	return true
}

// IsIndependentArgonGroup 判断分组是否为真正的独立 Argon 配额组。
func (g QuotaGroup) IsIndependentArgonGroup(isArgon func(ModelQuotaInfo) bool) bool {
	return strings.EqualFold(strings.TrimSpace(g.ID), QuotaGroupGeminiArgon) && !g.IsMisclassifiedSharedGeminiGroup(isArgon)
}

// BucketMatchesScope 按桶而非整组匹配，兼容旧快照在普通 Gemini 组内存放独立 Argon 周桶，
// 以及历史快照中被误标为 gemini-argon 的普通 Gemini 共享组。
func (g QuotaGroup) BucketMatchesScope(b ModelQuotaInfo, scope string, isArgon func(ModelQuotaInfo) bool) bool {
	if g.IsIndependentArgonGroup(isArgon) || b.HasArgonIdentity() || (isArgon != nil && isArgon(b)) {
		return scope == QuotaGroupGeminiArgon
	}
	family := strings.TrimSpace(g.Family)
	if family == "" {
		family = strings.TrimSpace(g.ID)
	}
	if strings.EqualFold(family, QuotaGroupGeminiArgon) {
		family = "gemini"
	}
	return scope != QuotaGroupGeminiArgon && strings.EqualFold(family, scope)
}

// HasIndependentArgonQuota 优先使用 summary；只有 Models 的旧快照才用 Argon 周槽判断。
func (s *AccountQuotaSnapshot) HasIndependentArgonQuota(isArgon func(ModelQuotaInfo) bool) bool {
	if s == nil {
		return false
	}
	for _, g := range s.Groups {
		if g.IsIndependentArgonGroup(isArgon) {
			return true
		}
		for _, b := range g.Buckets {
			if b.HasArgonIdentity() || (isArgon != nil && isArgon(b)) {
				return true
			}
		}
	}
	if len(s.Groups) == 0 {
		for _, q := range s.Models {
			if q.Window == QuotaWindowWeekly && (q.HasArgonIdentity() || (isArgon != nil && isArgon(q))) {
				return true
			}
		}
	}
	return false
}

// NormalizeLegacySharedGeminiPools 修正历史快照中因描述文本含 "argon" 而被误标为
// gemini-argon 的普通 Gemini 共享分组，并同步修复共享池下 Argon 模型的误判窗口。
func (s *AccountQuotaSnapshot) NormalizeLegacySharedGeminiPools() bool {
	if s == nil {
		return false
	}
	changed := false
	for i := range s.Groups {
		g := &s.Groups[i]
		if !g.IsMisclassifiedSharedGeminiGroup(nil) {
			continue
		}
		g.ID = "gemini"
		if strings.TrimSpace(g.Family) == "" || strings.EqualFold(strings.TrimSpace(g.Family), QuotaGroupGeminiArgon) {
			g.Family = "gemini"
		}
		if strings.TrimSpace(g.Label) == "" || strings.EqualFold(strings.TrimSpace(g.Label), "Gemini Argon") {
			g.Label = "Gemini"
		}
		changed = true
	}
	if !changed {
		return false
	}
	if !s.HasIndependentArgonQuota(nil) {
		for i := range s.Models {
			m := &s.Models[i]
			if m.Window == QuotaWindowWeekly && m.HasArgonIdentity() {
				m.Window = QuotaWindowFiveHour
			}
		}
	}
	return true
}

const minAdvancedOpusScore = 1550 // Claude Opus 5.5+（排除旧世代 Claude Opus 4.x）

var (
	argonWordRe          = regexp.MustCompile(`(?i)\bargon\b`)
	advancedGeminiWordRe = regexp.MustCompile(`(?i)\b(?:neon|carbon|hydrogen|argon)\b`)
	sonarWordRe          = regexp.MustCompile(`(?i)\bsonar\b`)
	argonNegatedRe       = regexp.MustCompile(`(?i)^not[-_\s]`)
	windowSuffixRe       = regexp.MustCompile(`(?i)(?:-weekly|-5h|-daily)$`)
	placeholderIDRe      = regexp.MustCompile(`(?i)^model_placeholder_m\d+$`)
	capabilityTierTailRe = regexp.MustCompile(`(?i)(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)$`)
	argonModelIDRe       = regexp.MustCompile(`(?i)^(?:models/)?(?:gemini|[\w.-]+)-[\w.-]*\bargon\b(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)?$`)
	advancedGeminiIDRe   = regexp.MustCompile(`(?i)^(?:models/)?(?:gemini-(?:[4-9]|\d{2,})-(?:neon|carbon|hydrogen|argon)|(?:gemini-pro-)?orchestrator-(?:neon|carbon|hydrogen|argon|g1-pro))(?:-(?:low|minimal|medium|mid|high|xhigh|x-high|x_high|max|tiered|thinking|disabled)|@default)?$`)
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
	normalizedID := strings.TrimPrefix(lowerID, "models/")
	display := strings.ToLower(strings.TrimSpace(q.DisplayName))
	if display == "" || display == normalizedID || argonNegatedRe.MatchString(display) || sonarWordRe.MatchString(display) {
		return false
	}
	return argonWordRe.MatchString(display)
}

func isAdvancedGeminiCohortModel(q ModelQuotaInfo) bool {
	if isArgonCapabilityModel(q) {
		return true
	}
	lowerID := strings.ToLower(strings.TrimSpace(q.ID))
	if lowerID == "" || q.IsInternal || windowSuffixRe.MatchString(lowerID) || placeholderIDRe.MatchString(lowerID) || argonNegatedRe.MatchString(lowerID) {
		return false
	}
	if advancedGeminiIDRe.MatchString(lowerID) {
		return true
	}
	normalizedID := strings.TrimPrefix(lowerID, "models/")
	display := strings.ToLower(strings.TrimSpace(q.DisplayName))
	if display == "" || display == normalizedID || argonNegatedRe.MatchString(display) || sonarWordRe.MatchString(display) {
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

// QuotaRefreshResult 单个账号配额刷新的结果明细。
//
// 供 `StudioService.RefreshQuotas` 向前端返回每个账号的真实拉取结果，
// 让 UI 能明确提示「哪些账号成功、哪些失败、哪些已跳过及原因」。
type QuotaRefreshResult struct {
	AccountID   string  `json:"accountId"`
	Email       string  `json:"email"`
	Success     bool    `json:"success"`
	Skipped     bool    `json:"skipped,omitempty"`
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
