package control

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func (c *cliContext) cmdActivity(args []string) int {
	const usage = "用法: studioctl activity <logs [--range 7d] [--facets] | clear --confirm> [--json]"
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "logs":
		return c.cmdActivityLogs(args[1:])
	case "clear":
		fs := newQuietFlagSet("activity clear")
		confirm := fs.Bool("confirm", false, "确认清空历史日志")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError("用法: studioctl activity clear --confirm")
		}
		return postAndEmit(c, wire.PathActivityClear, wire.ConfirmOnlyRequest{Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdActivityLogs(args []string) int {
	fs := newQuietFlagSet("activity logs")
	timeRange := fs.String("range", "7d", "时间范围: today|1d|24h|7d|14d|30d|all")
	page := fs.Int("page", 1, "页码")
	pageSize := fs.Int("page-size", 20, "每页条数（最大 50）")
	modelFilter := fs.String("model", "", "模型 ID，逗号分隔")
	clientFilter := fs.String("client", "", "客户端来源，逗号分隔")
	statusFilter := fs.String("status", "", "状态: success|failed|pending|retried|2xx|4xx|5xx")
	sessionFilter := fs.String("session", "", "会话 ID，逗号分隔")
	onlyChat := fs.Bool("only-chat", false, "仅看 AI 对话请求")
	facets := fs.Bool("facets", false, "同时返回各维度筛选计数")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl activity logs [--range 7d] [--page 1] [--page-size 20] [--model ID] [--client C] [--status S] [--session ID] [--only-chat] [--facets]")
	}
	q := url.Values{
		"time_range": {strings.TrimSpace(*timeRange)},
		"page":       {strconv.Itoa(*page)},
		"page_size":  {strconv.Itoa(*pageSize)},
	}
	if strings.TrimSpace(*modelFilter) != "" {
		q.Set("model", strings.TrimSpace(*modelFilter))
	}
	if strings.TrimSpace(*clientFilter) != "" {
		q.Set("client", strings.TrimSpace(*clientFilter))
	}
	if strings.TrimSpace(*statusFilter) != "" {
		q.Set("status", strings.TrimSpace(*statusFilter))
	}
	if strings.TrimSpace(*sessionFilter) != "" {
		q.Set("session", strings.TrimSpace(*sessionFilter))
	}
	if *onlyChat {
		q.Set("only_ai_chat", "true")
	}
	if *facets {
		q.Set("facets", "true")
	}
	return c.callAndEmit(http.MethodGet, wire.PathActivityLogs+"?"+q.Encode(), nil)
}

func (c *cliContext) cmdFailure(args []string) int {
	fs := newQuietFlagSet("failure")
	query := url.Values{}
	for _, key := range []string{"id", "host", "model"} {
		fs.Func(key, "", func(v string) error { query.Add(key, v); return nil })
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法：studioctl failure [--id ID] [--host app] [--model ID] --json")
	}
	return c.callAndEmit(http.MethodGet, wire.PathFailure+"?"+query.Encode(), nil)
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
			if _, err := wire.ParseUsageOptions(q); err != nil {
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
	if _, err := wire.ParseUsageOptions(q); err != nil {
		return c.emitArgError(err.Error())
	}
	return c.callAndEmit(http.MethodGet, wire.PathUsage+"?"+q.Encode(), nil)
}
