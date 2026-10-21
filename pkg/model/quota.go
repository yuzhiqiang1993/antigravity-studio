package model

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
	AccountID      string           `json:"accountId"`
	Email          string           `json:"email"`
	FetchedAt      int64            `json:"fetchedAt"`
	TierName       *string          `json:"tierName,omitempty"`
	Tier           AccountTier      `json:"tier"`
	IsPro          bool             `json:"isPro"`
	ProChannelTier ProChannelTier   `json:"proChannelTier"`
	AICredits      *float64         `json:"aiCredits,omitempty"`
	Models         []ModelQuotaInfo `json:"models"`
	Groups         []QuotaGroup     `json:"groups"`
	IsForbidden    bool             `json:"isForbidden"`
	IsError        bool             `json:"isError"`
	ErrorMessage   *string          `json:"errorMessage,omitempty"`
}

// QuotaGroup 配额分组（模型族）
type QuotaGroup struct {
	Family      string           `json:"family"`
	Label       string           `json:"label"`
	DisplayName string           `json:"displayName"`
	Buckets     []ModelQuotaInfo `json:"buckets"`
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

// ModelQuotaInfo 单个模型或模型族的配额槽位
type ModelQuotaInfo struct {
	ID                    string      `json:"id"`
	DisplayName           string      `json:"displayName"`
	Family                *string     `json:"family,omitempty"`
	Window                QuotaWindow `json:"window"`            // 5h, weekly, daily
	RemainingFraction     float64     `json:"remainingFraction"` // 0.0 ~ 1.0
	Percentage            int         `json:"percentage"`        // 0 ~ 100
	ResetTimeIso          *string     `json:"resetTimeIso,omitempty"`
	ResetTimeEpochSeconds *int64      `json:"resetTimeEpochSeconds,omitempty"`
	IsExhausted           bool        `json:"isExhausted"`
}
