package model

import "strings"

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
