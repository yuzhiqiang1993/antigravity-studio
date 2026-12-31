package control

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func (c *cliContext) cmdAccountProxy(args []string) int {
	if len(args) == 0 {
		return c.emitArgError("用法: studioctl account proxy <set|clear|test> <id|email> [参数]")
	}
	action := strings.ToLower(args[0])
	target, flags := splitLeadingPositional(args[1:])
	fs := newQuietFlagSet("account proxy " + action)
	verify := fs.Bool("test", false, "保存前验证指定线路和账号会话")
	protocol := fs.String("protocol", "", "代理协议: http | socks5")
	host := fs.String("host", "", "代理主机")
	port := fs.Int("port", 0, "代理端口")
	user := fs.String("username", "", "代理用户名")
	passEnv := fs.String("password-env", "", "从环境变量读取代理密码")
	passStdin := fs.Bool("password-stdin", false, "从标准输入读取代理密码")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("请指定一个账号 ID 或邮箱，不能同时指定多个账号")
	}
	req := wire.AccountProxyRequest{TestBeforeSave: *verify, Target: target, Protocol: *protocol, Host: *host, Port: *port, Username: *user}
	switch action {
	case "set", "test":
		req.Enabled = new(true)
		if req.Protocol == "" && req.Host != "" {
			req.Protocol = "http"
		}
		password, err := proxyPassword(*passEnv, *passStdin, c.stdin)
		if err != nil {
			return c.emitArgError(err.Error())
		}
		req.Password = password
		if action == "test" {
			return postAndEmit(c, wire.PathAccountsProxyTest, req)
		}
		return postAndEmit(c, wire.PathAccountsProxy, req)
	case "clear":
		if fs.NFlag() != 0 {
			return c.emitArgError("清除代理时只需指定账号")
		}
		return postAndEmit(c, wire.PathAccountsProxy, wire.AccountProxyRequest{Target: target, Enabled: new(false)})
	default:
		return c.emitArgError(fmt.Sprintf("未知 account proxy 子命令 %q", action))
	}
}

func (c *cliContext) cmdAccountSwitch(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account switch")
	confirm := fs.Bool("confirm", false, "确认切换共享登录和所选重启范围")
	ide := fs.Bool("ide", false, "切换 IDE 和共享登录（App、CLI、VS Code）")
	app := fs.Bool("app", false, "切换共享登录（App、CLI、VS Code）")
	restartIDE := fs.Bool("restart-ide", false, "确认后重启 IDE")
	restartApp := fs.Bool("restart-app", false, "确认后重启 App")
	restartCode := fs.Bool("restart-vscode", false, "确认后重启 VS Code")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("请指定一个账号 ID 或邮箱，不能同时指定多个账号")
	}
	return postAndEmit(c, wire.PathAccountsSwitch, wire.AccountSwitchRequest{
		Target: target, Confirm: *confirm, ApplyIDE: *ide, ApplyAppCLI: *app,
		RestartIDE: *restartIDE, RestartApp: *restartApp, RestartVSCode: *restartCode,
	})
}

func (c *cliContext) cmdAccountMeta(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account meta")
	primary := fs.Bool("primary", false, "设为主号")
	pin := fs.Bool("pin", false, "置顶")
	unpin := fs.Bool("unpin", false, "取消置顶")
	enable := fs.Bool("enable", false, "启用账号")
	disable := fs.Bool("disable", false, "手动禁用账号")
	tags := fs.String("tags", "", "替换标签，逗号分隔；传空字符串可清空")
	note := fs.String("note", "", "替换备注；传空字符串可清空")
	tier := fs.String("tier", "", "Ultra 档位: 5x | 20x | auto")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("请指定一个账号 ID 或邮箱，不能同时指定多个账号")
	}
	req := wire.AccountMetaRequest{Target: target}
	if *primary {
		req.Primary = new(true)
	}
	if *pin && *unpin {
		return c.emitArgError("--pin 与 --unpin 不能同时指定")
	}
	if *pin {
		req.Pinned = new(true)
	} else if *unpin {
		req.Pinned = new(false)
	}
	if *enable && *disable {
		return c.emitArgError("--enable 与 --disable 不能同时指定")
	}
	if *disable {
		req.Disabled = new(true)
	} else if *enable {
		req.Disabled = new(false)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "tags":
			req.Tags = new(splitComma(*tags))
		case "note":
			req.Note = note
		}
	})
	if strings.TrimSpace(*tier) != "" {
		value := strings.TrimSpace(*tier)
		if value == "auto" {
			value = ""
		}
		req.Tier = &value
	}
	return postAndEmit(c, wire.PathAccountsMeta, req)
}

func (c *cliContext) cmdAccountQuota(args []string) int {
	fs := newQuietFlagSet("account quota")
	target := fs.String("target", "", "只刷新这个账号")
	all := fs.Bool("all", false, "明确刷新全部账号")
	checkAvail := fs.Bool("check-availability", false, "刷新时附带真实可用性探测")
	enable := fs.Bool("enable", false, "开启自动刷新")
	disable := fs.Bool("disable", false, "关闭自动刷新")
	active := fs.Int("active", -1, "活跃刷新间隔秒数")
	background := fs.Int("background", -1, "闲置刷新间隔秒数")
	idle := fs.Bool("idle", false, "开启闲置账号刷新")
	noIdle := fs.Bool("no-idle", false, "关闭闲置账号刷新")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() != 0 {
		return c.emitArgError("请用 --target 指定一个账号，刷新全部请用 --all")
	}
	req := wire.QuotaRefreshRequest{Target: strings.TrimSpace(*target), All: *all, CheckAvailability: *checkAvail, RefreshNow: *all || *target != ""}
	if *enable && *disable {
		return c.emitArgError("--enable 与 --disable 不能同时指定")
	}
	if *enable {
		req.Enabled = new(true)
	} else if *disable {
		req.Enabled = new(false)
	}
	if *active >= 0 {
		req.ActiveSeconds = active
	}
	if *background >= 0 {
		req.BackgroundSeconds = background
	}
	if *idle && *noIdle {
		return c.emitArgError("--idle 与 --no-idle 不能同时指定")
	}
	if *idle {
		req.IdleRefreshEnabled = new(true)
	} else if *noIdle {
		req.IdleRefreshEnabled = new(false)
	}
	return postAndEmit(c, wire.PathAccountsQuotaRefresh, req)
}

func (c *cliContext) cmdProxy(args []string) int {
	if len(args) == 0 {
		return c.emitArgError("用法: studioctl proxy <set|test> [参数]")
	}
	fs := newQuietFlagSet("proxy " + args[0])
	verify := fs.Bool("test", false, "保存前验证指定线路和账号会话")
	mode := fs.String("mode", "", "auto | direct | system | manual")
	protocol := fs.String("protocol", "", "http | socks5")
	host := fs.String("host", "", "手动代理主机")
	port := fs.Int("port", 0, "手动代理端口")
	fallback := fs.Bool("fallback", false, "代理失败时允许直连探测")
	noFallback := fs.Bool("no-fallback", false, "代理失败时不直连")
	user := fs.String("username", "", "代理用户名")
	passEnv := fs.String("password-env", "", "从环境变量读取代理密码")
	passStdin := fs.Bool("password-stdin", false, "从标准输入读取代理密码")
	clearAuth := fs.Bool("clear-auth", false, "清除代理认证")
	if err := fs.Parse(args[1:]); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() != 0 {
		return c.emitArgError("代理地址请分别使用 --host 和 --port 指定")
	}
	password, err := proxyPassword(*passEnv, *passStdin, c.stdin)
	if err != nil {
		return c.emitArgError(err.Error())
	}
	req := wire.OutboundProxyRequest{
		TestBeforeSave: *verify,
		Mode:           *mode, Protocol: *protocol, Host: *host, Port: *port, Username: *user, Password: password, ClearAuth: *clearAuth,
	}
	if *fallback && *noFallback {
		return c.emitArgError("--fallback 与 --no-fallback 不能同时指定")
	}
	if *fallback {
		req.Fallback = new(true)
	} else if *noFallback {
		req.Fallback = new(false)
	}
	switch strings.ToLower(args[0]) {
	case "set":
		return postAndEmit(c, wire.PathNetworkProxy, req)
	case "test":
		return postAndEmit(c, wire.PathNetworkProxyTest, req)
	default:
		return c.emitArgError(fmt.Sprintf("未知 proxy 子命令 %q", args[0]))
	}
}

func (c *cliContext) cmdModels(args []string) int {
	if len(args) == 0 {
		return c.emitArgError("用法: studioctl models <list|sync|official|compression> [参数]")
	}
	switch strings.ToLower(args[0]) {
	case "list":
		return c.cmdModelsList(args[1:])
	case "sync":
		return c.cmdModelsSync(args[1:])
	case "official":
		fs := newQuietFlagSet("models official")
		enable := fs.Bool("enable", false, "启用")
		disable := fs.Bool("disable", false, "停用")
		ids := fs.String("id", "", "模型 ID，逗号分隔")
		if err := fs.Parse(args[1:]); err != nil {
			return c.emitFlagError(err)
		}
		if *enable == *disable {
			return c.emitArgError("请指定 --enable 或 --disable")
		}
		return postAndEmit(c, wire.PathModelsOfficial, wire.OfficialModelsRequest{ModelIDs: splitComma(*ids), Enable: enable})
	case "compression":
		fs := newQuietFlagSet("models compression")
		targetType := fs.String("target-type", "provider_model_binding", "official_catalog_model | provider_model_binding | model_route_variant")
		targetID := fs.String("target-id", "", "策略目标 ID")
		enable := fs.Bool("enable", false, "开启")
		disable := fs.Bool("disable", false, "关闭")
		maxLimit := fs.Int64("max-limit", -1, "生效工作上限 max_token_limit")
		threshold := fs.Int64("threshold", -1, "透传保留字段 token_threshold（当前宿主未作为提前触发线读取，生效上限请设 --max-limit）")
		clear := fs.Bool("clear", false, "移除该目标的压缩策略")
		if err := fs.Parse(args[1:]); err != nil {
			return c.emitFlagError(err)
		}
		req := wire.CompressionRequest{TargetType: *targetType, TargetID: *targetID, Clear: *clear}
		if *enable && *disable {
			return c.emitArgError("--enable 与 --disable 不能同时指定")
		}
		if *enable {
			req.Enabled = new(true)
		} else if *disable {
			req.Enabled = new(false)
		}
		if *maxLimit >= 0 {
			req.MaxTokenLimit = maxLimit
		}
		if *threshold >= 0 {
			req.TokenThreshold = threshold
		}
		return postAndEmit(c, wire.PathModelsCompression, req)
	default:
		return c.emitArgError(fmt.Sprintf("未知 models 子命令 %q", args[0]))
	}
}

func splitComma(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if item := strings.TrimSpace(part); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func proxyPassword(env string, fromStdin bool, in io.Reader) (string, error) {
	if env != "" && fromStdin {
		return "", fmt.Errorf("代理密码只选一种输入方式")
	}
	if env != "" {
		value := os.Getenv(env)
		if value == "" {
			return "", fmt.Errorf("代理密码环境变量为空或未设置")
		}
		return value, nil
	}
	if !fromStdin {
		return "", nil
	}
	if in == nil {
		return "", fmt.Errorf("标准输入不可用")
	}
	const limit = 4096
	line, err := bufio.NewReader(io.LimitReader(in, limit+1)).ReadString('\n')
	if err != nil && err != io.EOF || len(line) > limit || strings.TrimRight(line, "\r\n") == "" {
		return "", fmt.Errorf("代理密码为空、过长或读取失败")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func readIssueBodyText(in io.Reader, source string) (string, error) {
	if in == nil {
		return "", fmt.Errorf("未收到 %s 内容", source)
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(in, limit+1))
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败: %w", source, err)
	}
	if len(data) > limit {
		return "", fmt.Errorf("%s 内容过长，请精简至 6000 字符以内", source)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
}

func (c *cliContext) cmdIssue(args []string) int {
	fs := newQuietFlagSet("issue")
	id := fs.String("id", "", "用本机失败记录生成公开摘要")
	title := fs.String("title", "", "issue 标题")
	body := fs.String("body", "", "issue 正文")
	bodyFile := fs.String("body-file", "", "从本地 UTF-8 文件读取多行正文")
	bodyStdin := fs.Bool("body-stdin", false, "从标准输入读取多行正文")
	repo := fs.String("repo", "studio", "studio 或 themes")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() != 0 {
		return c.emitArgError("用法：studioctl issue [--id ID] [--title TEXT] [--body TEXT | --body-file PATH | --body-stdin] [--repo studio|themes]")
	}
	sources := 0
	if *body != "" {
		sources++
	}
	if strings.TrimSpace(*bodyFile) != "" {
		sources++
	}
	if *bodyStdin {
		sources++
	}
	if sources > 1 {
		return c.emitArgError("--body、--body-file 和 --body-stdin 只能同时指定一个")
	}
	bodyText := *body
	switch {
	case strings.TrimSpace(*bodyFile) != "":
		f, err := os.Open(strings.TrimSpace(*bodyFile))
		if err != nil {
			return c.emitArgError("无法读取 --body-file 指定的文件")
		}
		defer f.Close()
		bodyText, err = readIssueBodyText(f, "--body-file")
		if err != nil {
			return c.emitArgError(err.Error())
		}
	case *bodyStdin:
		var err error
		bodyText, err = readIssueBodyText(c.stdin, "--body-stdin")
		if err != nil {
			return c.emitArgError(err.Error())
		}
	}
	return postAndEmit(c, wire.PathIssuesDraft, wire.IssueDraftRequest{ID: *id, Title: *title, Body: bodyText, Repo: *repo})
}
