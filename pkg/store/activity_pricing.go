package store

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

// ActivityUsage 记录一次请求的用量完整性和同一计价快照的估算。
// 未命中价格时不输出金额，显式的零价不能丢失。
type ActivityUsage struct {
	UsageSemanticsVersion int      `json:"usage_semantics_version"`
	UsageComplete         bool     `json:"usage_complete"`
	PricingMatched        bool     `json:"pricing_matched"`
	CostLowerBound        bool     `json:"cost_lower_bound"`
	PricingRevision       *string  `json:"pricing_revision,omitempty"`
	PricingKey            *string  `json:"pricing_key,omitempty"`
	CostUSD               *float64 `json:"cost_usd,omitempty"`
	SavingsUSD            *float64 `json:"savings_usd,omitempty"`
}

func NewActivityUsage(complete bool) *ActivityUsage {
	return &ActivityUsage{UsageSemanticsVersion: 1, UsageComplete: complete, CostLowerBound: true}
}

func (u *ActivityUsage) ApplyEstimate(revision string, estimate PricingEstimate) {
	u.PricingRevision = &revision
	u.PricingMatched = estimate.Matched
	u.CostLowerBound = !u.UsageComplete || !estimate.Complete
	if estimate.Matched {
		u.PricingKey, u.CostUSD, u.SavingsUSD = &estimate.Key, &estimate.CostUSD, &estimate.SavingsUSD
	} else {
		u.PricingKey, u.CostUSD, u.SavingsUSD = nil, nil, nil
	}
}

// EstimateActivityCost 只为有计价维度的活动行调用，未返回的单项按零处理。
func (pc *PricingCatalog) EstimateActivityCost(keys []string, row *model.ActivityLog) PricingEstimate {
	value := func(p *int) int64 {
		if p == nil {
			return 0
		}
		return int64(*p)
	}
	return pc.EstimateCostWithKeys(keys, value(row.InputTokens), value(row.OutputTokens),
		value(row.CacheReadTokens), value(row.CacheWriteTokens), value(row.ReasoningTokens))
}
