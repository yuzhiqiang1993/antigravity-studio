package control

import (
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func (c *cliContext) cmdNetwork(args []string) int {
	const usage = `用法:
  studioctl network status [--probe] [--diagnose] [--regions] [--account-egress]
  studioctl network diagnose
  studioctl network gateway-port <port> --confirm
  studioctl network node-check status
  studioctl network node-check start [--direct | --sources id1,id2 | --ports 7890,7891] [--kernel ID]
  studioctl network node-check cancel [run_id]`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "status":
		fs := newQuietFlagSet("network status")
		probe := fs.Bool("probe", false, "联网探测当前网络可达性与出口地区")
		diagnose := fs.Bool("diagnose", false, "运行 DNS/TLS/代理链路体检并生成结构化研判")
		regions := fs.Bool("regions", false, "返回官方支持地区名单")
		accEgress := fs.Bool("account-egress", false, "探测各账号专属代理出口地区")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		q := url.Values{}
		if *probe {
			q.Set("probe", "true")
		}
		if *diagnose {
			q.Set("diagnose", "true")
		}
		if *regions {
			q.Set("regions", "true")
		}
		if *accEgress {
			q.Set("account_egress", "true")
		}
		path := wire.PathNetworkStatus
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
		return c.callAndEmit(http.MethodGet, path, nil)
	case "diagnose":
		if len(args) > 1 {
			return c.emitArgError(usage)
		}
		return c.callAndEmit(http.MethodGet, wire.PathNetworkStatus+"?probe=true&diagnose=true", nil)
	case "gateway-port":
		pos, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("network gateway-port")
		confirm := fs.Bool("confirm", false, "确认切换端口并重启本地网关")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		portStr := singleTarget(pos, fs.Args())
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return c.emitArgError("用法: studioctl network gateway-port <port> --confirm")
		}
		return postAndEmit(c, wire.PathNetworkGatewayPort, wire.GatewayPortRequest{Port: port, Confirm: *confirm})
	case "node-check":
		return c.cmdNodeCheck(args[1:], usage)
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdNodeCheck(args []string, usage string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathNetworkNodeCheck, nil)
	case "start":
		fs := newQuietFlagSet("network node-check start")
		direct := fs.Bool("direct", false, "直连检测")
		sources := fs.String("sources", "", "配置来源 ID，逗号分隔")
		kernel := fs.String("kernel", "", "已发现内核 ID")
		ports := fs.String("ports", "", "本机代理端口列表，逗号分隔")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathNetworkNodeCheck, wire.NodeCheckActionRequest{
			Action: "start", Direct: *direct, SourceIDs: wire.SplitComma(*sources), KernelID: *kernel, Ports: *ports,
		})
	case "cancel":
		var runID int64
		if len(args) > 1 {
			n, err := strconv.ParseInt(strings.TrimSpace(args[1]), 10, 64)
			if err != nil {
				return c.emitArgError("run_id 必须为整数")
			}
			runID = n
		}
		return postAndEmit(c, wire.PathNetworkNodeCheck, wire.NodeCheckActionRequest{Action: "cancel", RunID: runID})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdModelsList(args []string) int {
	fs := newQuietFlagSet("models list")
	q := url.Values{}
	fs.Func("query", "模型名称、ID、别名或服务商", func(v string) error { q.Add("query", strings.TrimSpace(v)); return nil })
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || !wire.ValidModelQuery(q) {
		return c.emitArgError("用法：studioctl models list [--query NAME] --json")
	}
	path := wire.PathModelsList
	if len(q) != 0 {
		path += "?" + q.Encode()
	}
	return c.callAndEmit(http.MethodGet, path, nil)
}

func (c *cliContext) cmdPricing(args []string) int {
	const usage = `用法:
  studioctl pricing list [--query TEXT]
  studioctl pricing set <target_key> --mode alias --alias-key KEY
  studioctl pricing set <target_key> --mode custom [--input N] [--output N] [--cache-read N] [--cache-write N] [--reasoning N]
  studioctl pricing set <target_key> --mode free
  studioctl pricing clear <target_key>`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "list":
		fs := newQuietFlagSet("pricing list")
		query := fs.String("query", "", "检索参考费率目录关键词")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		path := wire.PathPricing
		if strings.TrimSpace(*query) != "" {
			path += "?query=" + url.QueryEscape(strings.TrimSpace(*query))
		}
		return c.callAndEmit(http.MethodGet, path, nil)
	case "clear":
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return c.emitArgError("用法: studioctl pricing clear <target_key>")
		}
		return postAndEmit(c, wire.PathPricing, wire.PricingSetRequest{TargetKey: strings.TrimSpace(args[1]), Clear: true})
	case "set":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("pricing set")
		mode := fs.String("mode", "", "alias | custom | free")
		aliasKey := fs.String("alias-key", "", "参考费率键")
		in := fs.Float64("input", 0, "")
		out := fs.Float64("output", 0, "")
		cr := fs.Float64("cache-read", 0, "")
		cw := fs.Float64("cache-write", 0, "")
		rs := fs.Float64("reasoning", 0, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		req := wire.PricingSetRequest{TargetKey: target, Mode: *mode, AliasKey: *aliasKey}
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "input":
				req.Input = in
			case "output":
				req.Output = out
			case "cache-read":
				req.CacheRead = cr
			case "cache-write":
				req.CacheWrite = cw
			case "reasoning":
				req.Reasoning = rs
			}
		})
		return postAndEmit(c, wire.PathPricing, req)
	default:
		return c.emitArgError(usage)
	}
}
