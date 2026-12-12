package nodecheck

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type candidate struct {
	node   Node
	result model.NodeCheckResult
	exit   string // 任务内 HMAC，不进入事件和 RPC
}

// 与 frontend/src/domain/quota/egressRegions.ts 的 Terms / FAQ 拼写兼容规则保持一致。
var regionAliases = map[string]string{
	"macao": "macau", "hong kong sar china": "hong kong", "macao sar china": "macau",
	"korea": "south korea", "turkey": "türkiye", "bahamas": "the bahamas",
	"gambia": "the gambia", "czech republic": "czechia",
}

func countryKey(name string) string {
	key := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "’", "'")
	if alias := regionAliases[key]; alias != "" {
		return alias
	}
	return key
}

func regionStatus(code, country string, countries []string) string {
	key := countryKey(country)
	if key == "" || len(countries) == 0 {
		return "region_unknown"
	}
	for _, entry := range countries {
		switch countryKey(entry) {
		case key:
			return "candidate"
		case key + " (supported territories)":
			return "region_unknown"
		}
	}
	if code == "" {
		return "region_unknown"
	}
	return "unsupported"
}

func shortlist(all []*candidate) []*candidate {
	var sorted []*candidate
	for _, c := range all {
		if c.result.Status == "candidate" {
			sorted = append(sorted, c)
		}
	}
	slices.SortStableFunc(sorted, func(a, b *candidate) int {
		return cmp.Compare(a.result.LatencyMS, b.result.LatencyMS)
	})
	// 同一出口大量别名不应占满复测名额。未知出口仍可参与复测。
	seen := map[string]bool{}
	var distinct, repeats []*candidate
	for _, c := range sorted {
		if c.exit != "" && seen[c.exit] {
			repeats = append(repeats, c)
		} else {
			distinct = append(distinct, c)
			seen[c.exit] = true
		}
	}
	return append(distinct, repeats...)[:min(12, len(sorted))]
}

func compareQuality(a, b *candidate) int {
	return cmp.Or(
		cmp.Compare(a.result.WorstMS, b.result.WorstMS),
		cmp.Compare(b.result.BytesPerSec, a.result.BytesPerSec),
		cmp.Compare(a.result.MeanMS, b.result.MeanMS),
	)
}

func exitPriority(c *candidate, used map[string]bool) int {
	if c.exit == "" || c.result.ExitChanged {
		return 1
	}
	if used[c.exit] {
		return 2
	}
	return 0
}

// 推荐主力严格按性能；备用优先独立出口，最慢耗时相差不超过 20% 时兼顾传输方式。
func recommendations(all []*candidate) []model.NodeCheckResult {
	groups := map[string]string{}
	var passed []*candidate
	for _, c := range all {
		if c.exit != "" {
			if groups[c.exit] == "" {
				groups[c.exit] = fmt.Sprintf("E%02d", len(groups)+1)
			}
			c.result.ExitGroup = groups[c.exit]
		}
		if c.result.Status == "passed" && c.result.Success == probeRounds && c.result.Transfers == transferRounds {
			passed = append(passed, c)
		}
	}
	slices.SortStableFunc(passed, compareQuality)
	used, transports := map[string]bool{}, map[string]bool{}
	out := make([]model.NodeCheckResult, 0, len(all))
	for rank := 1; rank <= 3 && len(passed) > 0; rank++ {
		best := 0
		if rank > 1 {
			for i, c := range passed {
				if exitPriority(c, used) < exitPriority(passed[best], used) {
					best = i
				}
			}
			first := passed[best]
			if transports[first.node.Transport] {
				for i, c := range passed {
					if exitPriority(c, used) == exitPriority(first, used) && c.node.Transport != "" &&
						!transports[c.node.Transport] && c.result.WorstMS*5 <= first.result.WorstMS*6 {
						best = i
						break
					}
				}
			}
		}
		c := passed[best]
		c.result.Rank = rank
		used[c.exit], transports[c.node.Transport] = true, true
		out = append(out, c.result)
		passed = slices.Delete(passed, best, best+1)
	}
	for _, c := range all {
		if c.result.Rank == 0 {
			out = append(out, c.result)
		}
	}
	return out
}
