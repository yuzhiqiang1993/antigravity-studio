package control

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (c *cliContext) callAndEmit(method, path string, body any) int {
	env, _, _ := c.client.Do(context.Background(), method, path, body)
	return c.emit(env)
}

func (c *cliContext) cmdStatus(_ []string) int {
	return c.callAndEmit(http.MethodGet, "/v1/status", nil)
}

func (c *cliContext) cmdDoctor(args []string) int {
	fs := newQuietFlagSet("doctor")
	host := fs.String("host", "", "指定要重点校验启动链路的宿主 (app|ide|vscode|cli)")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	path := "/v1/doctor"
	if h := strings.TrimSpace(*host); h != "" {
		path += "?host=" + url.QueryEscape(h)
	}
	return c.callAndEmit(http.MethodGet, path, nil)
}

func (c *cliContext) cmdAccount(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl account <list|login|login-status|submit-code|cancel-login|pool|delete> [参数]")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "list":
		return c.callAndEmit(http.MethodGet, "/v1/accounts", nil)
	case "login":
		return c.cmdAccountLogin(rest)
	case "login-status":
		return c.callAndEmit(http.MethodGet, "/v1/accounts/login/status", nil)
	case "submit-code":
		if len(rest) == 0 {
			return c.emitArgError("用法: studioctl account submit-code <callback_url_or_code>")
		}
		return c.callAndEmit(http.MethodPost, "/v1/accounts/login/submit", map[string]any{"input": rest[0]})
	case "cancel-login":
		return c.callAndEmit(http.MethodPost, "/v1/accounts/login/cancel", nil)
	case "pool":
		return c.cmdAccountPool(rest)
	case "delete":
		return c.cmdAccountDelete(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 account 子命令 %q", sub))
	}
}

func (c *cliContext) cmdAccountLogin(args []string) int {
	fs := newQuietFlagSet("account login")
	waitSec := fs.Int("wait", 120, "最多阻塞等待浏览器授权秒数（0 表示立即返回 auth_url）")
	noBrowser := fs.Bool("no-browser", false, "只生成授权链接，不自动拉起系统浏览器")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	openBrowser := !*noBrowser
	return c.callAndEmit(http.MethodPost, "/v1/accounts/login", map[string]any{
		"open_browser": openBrowser,
		"wait_seconds": *waitSec,
	})
}

func (c *cliContext) cmdAccountPool(args []string) int {
	if len(args) > 0 && strings.EqualFold(args[0], "set") {
		args = args[1:]
	}
	fs := newQuietFlagSet("account pool set")
	enable := fs.Bool("enable", false, "开启多账号池自动调度")
	disable := fs.Bool("disable", false, "关闭多账号池自动调度")
	strategy := fs.String("strategy", "", "调度策略: FAILOVER_RELAY | RESET_FIRST | STICKY_SESSION | ROUND_ROBIN")
	minPercent := fs.Int("min-percent", -1, "换号剩余额度门槛 (1~100)")
	cooldown := fs.Int("cooldown", -1, "429 冷却秒数")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	payload := map[string]any{}
	if *enable && *disable {
		return c.emitArgError("--enable 与 --disable 不能同时指定")
	}
	if *enable {
		payload["enabled"] = true
	} else if *disable {
		payload["enabled"] = false
	}
	if s := strings.TrimSpace(*strategy); s != "" {
		payload["strategy"] = s
	}
	if *minPercent >= 0 {
		payload["candidate_min_percent"] = *minPercent
	}
	if *cooldown >= 0 {
		payload["rate_limit_cooldown_seconds"] = *cooldown
	}
	return c.callAndEmit(http.MethodPost, "/v1/accounts/pool", payload)
}

func (c *cliContext) cmdAccountDelete(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account delete")
	confirm := fs.Bool("confirm", false, "确认删除该账号")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" {
		return c.emitArgError("用法: studioctl account delete <id_or_email> --confirm")
	}
	return c.callAndEmit(http.MethodPost, "/v1/accounts/delete", map[string]any{
		"target":  target,
		"confirm": *confirm,
	})
}

func (c *cliContext) cmdHost(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl host <status|connect|disconnect|start|restart|stop|clear-local-key> [host] [参数]")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "status":
		fs := newQuietFlagSet("host status")
		fresh := fs.Bool("fresh", false, "绕过缓存强制重新扫描")
		if err := fs.Parse(rest); err != nil {
			return c.emitFlagError(err)
		}
		path := "/v1/hosts"
		if *fresh {
			path += "?fresh=true"
		}
		return c.callAndEmit(http.MethodGet, path, nil)
	case "connect":
		host := "all"
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			host = rest[0]
		}
		return c.callAndEmit(http.MethodPost, "/v1/hosts/connect", map[string]any{"host": host})
	case "disconnect":
		host := "all"
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			host = rest[0]
		}
		return c.callAndEmit(http.MethodPost, "/v1/hosts/disconnect", map[string]any{"host": host})
	case "start", "restart", "stop":
		return c.cmdHostControl(sub, rest)
	case "clear-local-key":
		return c.cmdHostClearLocalKey(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 host 子命令 %q", sub))
	}
}

func (c *cliContext) cmdHostControl(action string, args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("host " + action)
	confirm := fs.Bool("confirm", false, "确认关闭/重启宿主进程")
	skipPreflight := fs.Bool("skip-preflight", false, "跳过启动前节点与模型目录预检")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" {
		return c.emitArgError(fmt.Sprintf("用法: studioctl host %s <app|ide|vscode> [--confirm]", action))
	}
	return c.callAndEmit(http.MethodPost, "/v1/hosts/control", map[string]any{
		"host":           target,
		"action":         action,
		"confirm":        *confirm,
		"skip_preflight": *skipPreflight,
	})
}

func (c *cliContext) cmdHostClearLocalKey(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("host clear-local-key")
	confirm := fs.Bool("confirm", false, "确认清除宿主本地 Gemini API Key")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" {
		target = "app"
	}
	return c.callAndEmit(http.MethodPost, "/v1/hosts/clear-local-key", map[string]any{
		"host":    target,
		"confirm": *confirm,
	})
}

func (c *cliContext) cmdHUD(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl hud <status|enable|disable> [--host all|app|ide|vscode] [--optimize-model <id>]")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "status":
		return c.callAndEmit(http.MethodGet, "/v1/hud", nil)
	case "enable":
		fs := newQuietFlagSet("hud enable")
		host := fs.String("host", "all", "目标宿主 (all|app|ide|vscode)")
		optModel := fs.String("optimize-model", "", "可选：提示词优化使用的模型 ID")
		if err := fs.Parse(rest); err != nil {
			return c.emitFlagError(err)
		}
		payload := map[string]any{"host": *host}
		if strings.TrimSpace(*optModel) != "" {
			payload["optimize_model"] = strings.TrimSpace(*optModel)
		}
		return c.callAndEmit(http.MethodPost, "/v1/hud/enable", payload)
	case "disable":
		fs := newQuietFlagSet("hud disable")
		host := fs.String("host", "all", "目标宿主 (all|app|ide|vscode)")
		if err := fs.Parse(rest); err != nil {
			return c.emitFlagError(err)
		}
		return c.callAndEmit(http.MethodPost, "/v1/hud/disable", map[string]any{"host": *host})
	default:
		return c.emitArgError(fmt.Sprintf("未知 hud 子命令 %q", sub))
	}
}

func (c *cliContext) cmdExperiments(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl experiments <get|set> [--enable|--disable] [--flag key=true] [--remove key]")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "get":
		return c.callAndEmit(http.MethodGet, "/v1/experiments", nil)
	case "set":
		return c.cmdExperimentsSet(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 experiments 子命令 %q", sub))
	}
}

func (c *cliContext) cmdExperimentsSet(args []string) int {
	fs := newQuietFlagSet("experiments set")
	enable := fs.Bool("enable", false, "启用实验标志覆写")
	disable := fs.Bool("disable", false, "关闭实验标志覆写")
	replace := fs.Bool("replace", false, "清空旧覆写并完全替换")
	var flags, removes multiStringFlag
	fs.Var(&flags, "flag", "覆写项 key=true|false（可重复）")
	fs.Var(&removes, "remove", "要移除的标志名（可重复）")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	overrides := map[string]bool{}
	for _, entry := range flags {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return c.emitArgError(fmt.Sprintf("无效的 --flag 格式 %q，应为 key=true 或 key=false", entry))
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes", "on":
			overrides[strings.TrimSpace(k)] = true
		case "false", "0", "no", "off":
			overrides[strings.TrimSpace(k)] = false
		default:
			return c.emitArgError(fmt.Sprintf("无效的布尔值 %q（在 %q 中）", v, entry))
		}
	}
	payload := map[string]any{
		"overrides": overrides,
		"remove":    []string(removes),
		"replace":   *replace,
	}
	if *enable {
		payload["enabled"] = true
	} else if *disable {
		payload["enabled"] = false
	}
	return c.callAndEmit(http.MethodPost, "/v1/experiments", payload)
}

type multiStringFlag []string

func (m *multiStringFlag) String() string { return strings.Join(*m, ",") }
func (m *multiStringFlag) Set(value string) error {
	*m = append(*m, value)
	return nil
}

func newQuietFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func splitLeadingPositional(args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return "", args
}
