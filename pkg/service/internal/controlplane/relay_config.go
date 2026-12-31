package controlplane

import (
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func applyRelayThresholds(in model.ControlRelayConfigInput, next *model.AccountPoolRelayConfig) error {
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
