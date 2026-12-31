package control

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/redact"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type usageOptions struct {
	Days  int    `json:"days"`
	Model string `json:"model,omitempty"`
	Host  string `json:"host,omitempty"`
}

type usageResponse struct {
	usageOptions
	Start    string         `json:"start"`
	End      string         `json:"end"`
	Usage    *usageCosts    `json:"usage"`
	Activity *usageActivity `json:"activity"`
}

type usageCosts struct {
	TotalCalls       int64       `json:"total_calls"`
	TotalTokens      int64       `json:"total_tokens"`
	EstimatedCostUSD float64     `json:"estimated_cost_usd"`
	CostLowerBound   bool        `json:"cost_lower_bound"`
	UnpricedCalls    int64       `json:"unpriced_calls"`
	UnpricedTokens   int64       `json:"unpriced_tokens"`
	UncertainCalls   int64       `json:"uncertain_calls"`
	ExcludedCalls    int64       `json:"excluded_calls"`
	TopModels        []usageRank `json:"top_models"`
	TopProjects      []usageRank `json:"top_projects"`
}

type usageRank struct {
	Name           string  `json:"name"`
	Calls          int64   `json:"calls"`
	TotalTokens    int64   `json:"total_tokens"`
	CostUSD        float64 `json:"cost_usd"`
	CostLowerBound bool    `json:"cost_lower_bound"`
	UnpricedCalls  int64   `json:"unpriced_calls"`
}

type usageActivity struct {
	TotalCount          int     `json:"total_count"`
	FailedCount         int     `json:"failed_count"`
	AverageDurationMs   float64 `json:"average_duration_ms,omitempty"`
	DurationSamples     int     `json:"duration_samples"`
	AverageFirstTokenMs float64 `json:"average_first_token_ms,omitempty"`
	FirstTokenSamples   int     `json:"first_token_samples"`
	AverageTPS          float64 `json:"average_tps,omitempty"`
	TPSSamples          int     `json:"tps_samples"`
	ExactP50TPS         float64 `json:"exact_p50_tps,omitempty"`
	ExactTPSSamples     int     `json:"exact_tps_samples"`
	EstimatedP50TPS     float64 `json:"estimated_p50_tps,omitempty"`
	EstimatedTPSSamples int     `json:"estimated_tps_samples"`
}

func (c *cliContext) cmdUsage(args []string) int {
	if len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "quota-value":
			fs := newQuietFlagSet("usage quota-value")
			refresh := fs.Bool("refresh", false, "强制刷新社区基准汇总")
			if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
				return c.emitArgError("用法: studioctl usage quota-value [--refresh]")
			}
			path := wire.PathUsageQuotaValue
			if *refresh {
				path += "?refresh=true"
			}
			return c.callAndEmit(http.MethodGet, path, nil)
		case "latency":
			fs := newQuietFlagSet("usage latency")
			q := url.Values{}
			for _, key := range []string{"days", "model", "host"} {
				fs.Func(key, "", func(v string) error { q.Add(key, v); return nil })
			}
			if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
				return c.emitArgError("用法：studioctl usage latency [--days 1|7|30] [--model ID] [--host app|ide|vscode|cli]")
			}
			if _, err := parseUsageOptions(q); err != nil {
				return c.emitArgError(err.Error())
			}
			return c.callAndEmit(http.MethodGet, wire.PathUsageLatency+"?"+q.Encode(), nil)
		}
	}
	fs := newQuietFlagSet("usage")
	q := url.Values{}
	for _, key := range []string{"days", "model", "host"} {
		fs.Func(key, "", func(v string) error { q.Add(key, v); return nil })
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法：studioctl usage [--days 1|7|30] [--model ID] [--host app|ide|vscode|cli] | quota-value [--refresh] | latency [...]")
	}
	if _, err := parseUsageOptions(q); err != nil {
		return c.emitArgError(err.Error())
	}
	return c.callAndEmit(http.MethodGet, wire.PathUsage+"?"+q.Encode(), nil)
}

// 保留服务商命名空间和 #fast 等档位，禁止回显路径、邮箱或自由文本。
var usageModelPattern = regexp.MustCompile(`^[\pL\pN_][\pL\pN_+#.:-]*(/[\pL\pN_][\pL\pN_+#.:-]*)*(@default|@[0-9]{8})?$`)

func validUsageModel(id string) bool {
	return len(id) <= 256 && !strings.Contains(id, ":/") && usageModelPattern.MatchString(id) && redact.ModelLabel(id) != ""
}

func parseUsageOptions(q url.Values) (usageOptions, error) {
	opts := usageOptions{Days: 7}
	for key, values := range q {
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return opts, errors.New("筛选条件不能为空或重复")
		}
		v := strings.TrimSpace(values[0])
		switch key {
		case "days":
			if v != "1" && v != "7" && v != "30" {
				return opts, errors.New("days 仅支持 1、7 或 30")
			}
			opts.Days, _ = strconv.Atoi(v)
		case "host":
			opts.Host = strings.ToLower(v)
			switch opts.Host {
			case "app", "ide", "vscode", "cli":
			default:
				return opts, errors.New("host 仅支持 app、ide、vscode 或 cli")
			}
		case "model":
			if !validUsageModel(v) || strings.EqualFold(v, "all") {
				return opts, errors.New("请传入具体模型 ID，查询全部模型时省略 model")
			}
			opts.Model = v
		default:
			return opts, errors.New("仅支持 days、model 和 host 筛选")
		}
	}
	return opts, nil
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "用量筛选参数格式无效")
		return
	}
	opts, err := parseUsageOptions(q)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	rangeKey := strconv.Itoa(opts.Days) + "d"
	filters := &model.UsageFilter{Model: opts.Model}
	if opts.Host != "" {
		filters.Sources = []string{opts.Host}
		if opts.Host == string(model.HostTypeVSCode) {
			filters.Sources = append(filters.Sources, string(model.HostTypeExtension))
		}
	}
	var warnings []string
	// 使用标准滚动窗口键命中用量汇总缓存，避免毫秒边界抖动击穿缓存。
	stats, err := s.studioService.GetUsageStats(rangeKey, nil, filters)
	start, end, _ := store.UsageTimeRange(rangeKey, nil, time.Now())
	out := usageResponse{usageOptions: opts, Start: time.UnixMilli(start).Format(time.RFC3339Nano), End: time.UnixMilli(end).Format(time.RFC3339Nano)}
	window := &model.CustomDateRange{StartDate: out.Start, EndDate: out.End}
	if err != nil {
		warnings = append(warnings, "无法读取本地用量或计价数据。")
	} else {
		out.Usage = summarizeUsageCosts(stats)
		warnings = append(warnings, "费用按本地费率估算，宿主记录与活动日志合并去重。模型和项目按已知费用各列前五，项目仅覆盖可关联的会话。")
		if stats.CostLowerBound {
			warnings = append(warnings, "计价或用量不完整，金额仅为已知下限，零金额不代表免费。")
		}
	}
	// Statistics 覆盖全部命中记录，分页只影响不对外返回的 Items。
	page, err := s.studioService.GetActivityLogs(&model.ActivityQuery{
		TimeRange: "custom", CustomRange: window, Clients: filters.Sources, ModelID: opts.Model,
		OnlyAiChat: true, Page: 1, PageSize: 1,
	})
	if err != nil {
		if out.Usage == nil {
			writeError(w, http.StatusInternalServerError, "USAGE_UNAVAILABLE", "无法读取本地用量和活动日志")
			return
		}
		warnings = append(warnings, "活动日志不可用，无法统计失败数、首 token、耗时和生成速度。")
	} else {
		a := page.Statistics
		out.Activity = &usageActivity{
			TotalCount: a.TotalCount, FailedCount: a.FailedCount,
			AverageDurationMs: a.AverageDuration, DurationSamples: a.DurationSamples,
			AverageFirstTokenMs: a.AverageFirstTokenMs, FirstTokenSamples: a.FirstTokenSamples,
			AverageTPS: a.AverageTps, TPSSamples: a.TpsSamples,
			ExactP50TPS: a.ExactP50Tps, ExactTPSSamples: a.ExactTpsSamples,
			EstimatedP50TPS: a.EstimatedP50Tps, EstimatedTPSSamples: a.EstimatedTpsSamples,
		}
		warnings = append(warnings, "活动统计仅覆盖保留的 AI 请求日志。耗时、首 token 和生成速度各自只取成功且可测的样本。首 token 可能早于可见正文。")
		if opts.Model != "" {
			warnings = append(warnings, "用量按归一化模型 ID 筛选，活动按日志原始 model_id 精确匹配，模型别名或服务档位可能导致差异。")
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out), Warnings: warnings})
}

func summarizeUsageCosts(stats *model.UsageStats) *usageCosts {
	costs := &usageCosts{
		TotalCalls: stats.TotalCalls, TotalTokens: stats.TotalTokens,
		EstimatedCostUSD: stats.EstimatedCostUsd, CostLowerBound: stats.CostLowerBound,
		UnpricedCalls: stats.UnpricedCalls, UnpricedTokens: stats.UnpricedTokens,
		UncertainCalls: stats.UncertainCalls, ExcludedCalls: stats.ExcludedCalls,
		TopModels: []usageRank{}, TopProjects: []usageRank{},
	}
	for _, b := range stats.ModelBuckets {
		name := b.ID
		if !validUsageModel(name) {
			name = "已隐藏模型名"
		}
		costs.TopModels = append(costs.TopModels, usageRank{name, b.Calls, b.TotalTokens, b.CostUsd, b.CostLowerBound, b.UnpricedCalls})
	}
	for _, b := range stats.ProjectBuckets {
		name := strings.TrimSpace(b.Name)
		if name == "" {
			name = "未关联项目"
		} else if len(name) > 256 || strings.ContainsAny(name, "/\\@") || redact.ModelLabel(name) == "" {
			name = "已隐藏项目名"
		}
		costs.TopProjects = append(costs.TopProjects, usageRank{name, b.Calls, b.TotalTokens, b.CostUsd, b.CostLowerBound, b.UnpricedCalls})
	}
	top := func(rows []usageRank) []usageRank {
		slices.SortFunc(rows, func(a, b usageRank) int {
			return cmp.Or(cmp.Compare(b.CostUSD, a.CostUSD), cmp.Compare(b.TotalTokens, a.TotalTokens), cmp.Compare(a.Name, b.Name))
		})
		return rows[:min(5, len(rows))]
	}
	costs.TopModels, costs.TopProjects = top(costs.TopModels), top(costs.TopProjects)
	return costs
}
