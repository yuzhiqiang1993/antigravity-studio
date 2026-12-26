package store

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// RepriceActivityLogs 用同一份费率快照重估查询结果，只替换返回行的计价字段，不回写日志库。
func (pc *PricingCatalog) RepriceActivityLogs(logs []model.ActivityLog) {
	if pc == nil || len(logs) == 0 {
		return
	}
	if !pc.frozen {
		pc = pc.Snapshot()
	}
	revision := pc.Revision()
	for i := range logs {
		row := &logs[i]
		if row.StatusCode < 200 || row.StatusCode >= 400 {
			continue
		}
		if row.InputTokens == nil && row.OutputTokens == nil && row.CacheReadTokens == nil &&
			row.CacheWriteTokens == nil && row.ReasoningTokens == nil {
			continue
		}
		var meta jsonwire.Object
		source := model.StringOrEmpty(row.ExtraMetadataJSON)
		if strings.TrimSpace(source) != "" && strings.Trim(source, " \r\t\n") != "null" {
			meta = jsonwire.ParseObject([]byte(source))
			if meta == nil {
				continue
			}
		}
		oldRevision, hasRevision := meta.String("pricing_revision")
		if hasRevision && oldRevision == revision {
			continue
		}

		var identity *model.ActivityModelIdentity
		if row.ModelIdentityJSON != nil {
			var parsed model.ActivityModelIdentity
			if json.Unmarshal([]byte(*row.ModelIdentityJSON), &parsed) == nil {
				identity = &parsed
			}
		}
		keys := pc.ModelIdentities().UsagePriceKeys(strings.TrimSpace(model.StringOrEmpty(row.ModelID)), row.IsOfficialPassthrough, identity)
		if len(keys) == 0 {
			continue
		}
		estimate := pc.EstimateActivityCost(keys, row)
		if !estimate.Matched && !hasRevision {
			continue
		}
		complete, _ := meta.Bool("usage_complete")
		usage := NewActivityUsage(complete)
		usage.ApplyEstimate(revision, estimate)
		if meta == nil {
			meta = make(jsonwire.Object)
		}
		meta["pricing_revision"] = jsonwire.Scalar(usage.PricingRevision)
		meta["pricing_matched"] = jsonwire.Scalar(usage.PricingMatched)
		meta["cost_lower_bound"] = jsonwire.Scalar(!usage.PricingMatched || usage.CostLowerBound)
		if usage.PricingMatched {
			cost, err := json.Marshal(usage.CostUSD)
			if err != nil {
				continue
			}
			savings, err := json.Marshal(usage.SavingsUSD)
			if err != nil {
				continue
			}
			meta["pricing_key"] = jsonwire.Scalar(usage.PricingKey)
			meta["cost_usd"], meta["savings_usd"] = cost, savings
		} else {
			delete(meta, "pricing_key")
			delete(meta, "cost_usd")
			delete(meta, "savings_usd")
		}
		if encoded, err := json.Marshal(meta); err == nil {
			row.ExtraMetadataJSON = new(string(encoded))
		}
	}
}
