package controlplane

import (
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// RelayConfigInput 未传字段保留原值，统一阈值和窗口阈值每次只能选择一种。
type RelayConfigInput struct {
	Exclude                  []string  `json:"exclude,omitempty"`
	Include                  []string  `json:"include,omitempty"`
	Enabled                  *bool     `json:"enabled,omitempty"`
	Strategy                 *string   `json:"strategy,omitempty"`
	CandidateMinPercent      *int      `json:"candidate_min_percent,omitempty"`
	FiveHourMinPercent       *int      `json:"five_hour_min_percent,omitempty"`
	WeeklyMinPercent         *int      `json:"weekly_min_percent,omitempty"`
	RateLimitCooldownSeconds *int      `json:"rate_limit_cooldown_seconds,omitempty"`
	ExcludedAccountIDs       *[]string `json:"excluded_account_ids,omitempty"`
	ReplaceExcluded          bool      `json:"replace_excluded,omitempty"`
}

func (in RelayConfigInput) applyThresholds(next *model.AccountPoolRelayConfig) error {
	if in.CandidateMinPercent != nil && (in.FiveHourMinPercent != nil || in.WeeklyMinPercent != nil) {
		return fmt.Errorf("统一阈值与独立窗口阈值不能同时指定")
	}
	for _, value := range []*int{in.CandidateMinPercent, in.FiveHourMinPercent, in.WeeklyMinPercent} {
		if value != nil && (*value < 1 || *value > 100) {
			return fmt.Errorf("换号门槛须为 1 到 100 的整数百分数")
		}
	}
	if in.CandidateMinPercent != nil {
		next.SetQuotaThresholds(*in.CandidateMinPercent, *in.CandidateMinPercent)
	} else if in.FiveHourMinPercent != nil || in.WeeklyMinPercent != nil {
		thresholds := next.QuotaThresholds()
		if in.FiveHourMinPercent != nil {
			thresholds.FiveHour = *in.FiveHourMinPercent
		}
		if in.WeeklyMinPercent != nil {
			thresholds.Weekly = *in.WeeklyMinPercent
		}
		next.SetQuotaThresholds(thresholds.FiveHour, thresholds.Weekly)
	}
	return nil
}
