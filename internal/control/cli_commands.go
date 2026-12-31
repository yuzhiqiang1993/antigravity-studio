package control

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func postAndEmit[T wire.Request](c *cliContext, path string, request T) int {
	raw, err := json.Marshal(request)
	if err != nil {
		return c.emitArgError(err.Error())
	}
	return c.callAndEmit(http.MethodPost, path, raw)
}

func (c *cliContext) callAndEmit(method, path string, body json.RawMessage) int {
	env, _, _ := c.client.Do(context.Background(), method, path, body)
	return c.emit(env)
}

func (c *cliContext) cmdStatus(_ []string) int {
	return c.callAndEmit(http.MethodGet, wire.PathStatus, nil)
}

func (c *cliContext) cmdDoctor(args []string) int {
	fs := newQuietFlagSet("doctor")
	host := fs.String("host", "", "指定要重点校验启动链路的宿主 (app|ide|vscode|cli)")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	path := wire.PathDoctor
	if h := strings.TrimSpace(*host); h != "" {
		path += "?host=" + url.QueryEscape(h)
	}
	return c.callAndEmit(http.MethodGet, path, nil)
}

func (c *cliContext) cmdAccount(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl account <list|check|availability|login|login-status|submit-code|cancel-login|pool|proxy|switch|meta|tags|sync-host|clean-invalid|quota|claim-reset|wake|claude-screen|revoke|delete> [参数]")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "list":
		return c.callAndEmit(http.MethodGet, wire.PathAccounts, nil)
	case "login":
		return c.cmdAccountLogin(rest)
	case "login-status":
		return c.callAndEmit(http.MethodGet, wire.PathAccountsLoginStatus, nil)
	case "submit-code":
		if len(rest) == 0 {
			return c.emitArgError("用法: studioctl account submit-code <callback_url_or_code>")
		}
		return postAndEmit(c, wire.PathAccountsLoginSubmit, wire.CodeRequest{Input: rest[0]})
	case "cancel-login":
		return c.callAndEmit(http.MethodPost, wire.PathAccountsLoginCancel, nil)
	case "check":
		return c.cmdAccountCheck(rest)
	case "availability":
		return c.cmdAccountAvailability(rest)
	case "pool":
		return c.cmdAccountPool(rest)
	case "proxy":
		return c.cmdAccountProxy(rest)
	case "switch":
		return c.cmdAccountSwitch(rest)
	case "meta":
		return c.cmdAccountMeta(rest)
	case "tags":
		return c.cmdAccountTags(rest)
	case "sync-host":
		return c.callAndEmit(http.MethodPost, wire.PathAccountsSyncHost, nil)
	case "clean-invalid":
		return c.cmdAccountCleanInvalid(rest)
	case "quota":
		return c.cmdAccountQuota(rest)
	case "claim-reset":
		return c.cmdAccountClaimReset(rest)
	case "wake":
		return c.cmdAccountWake(rest)
	case "claude-screen":
		return c.cmdAccountClaudeScreen(rest)
	case "revoke":
		return c.cmdAccountRevoke(rest)
	case "delete":
		return c.cmdAccountDelete(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 account 子命令 %q", sub))
	}
}

func (c *cliContext) cmdAccountLogin(args []string) int {
	fs := newQuietFlagSet("account login")
	target := fs.String("target", "", "可选：指定已有账号 ID 或邮箱发起补授权")
	waitSec := fs.Int("wait", 120, "最多阻塞等待浏览器授权秒数（0 表示立即返回 auth_url）")
	noBrowser := fs.Bool("no-browser", false, "只生成授权链接，不自动拉起系统浏览器")
	bMode, profileID, browserID, profileDir, autoBind := bindLoginBrowserTargetFlags(fs)
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	openBrowser := !*noBrowser
	return postAndEmit(c, wire.PathAccountsLogin, wire.LoginRequest{
		Target:          strings.TrimSpace(*target),
		OpenBrowser:     &openBrowser,
		WaitSeconds:     *waitSec,
		BrowserTarget:   buildLoginBrowserTarget(*bMode, *profileID, *browserID, *profileDir),
		AutoBindBrowser: *autoBind,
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
	minPercent := fs.Int("min-percent", -1, "同时设置两个窗口的换号门槛 (1~100)")
	fiveHour := fs.Int("five-hour-min-percent", -1, "5 小时窗口换号门槛 (1~100)")
	weekly := fs.Int("weekly-min-percent", -1, "周额度窗口换号门槛 (1~100)")
	cooldown := fs.Int("cooldown", -1, "429 冷却秒数")
	exclude := fs.String("exclude", "", "追加排除的账号 ID 或邮箱，逗号分隔")
	replace := fs.String("replace-excluded", "", "明确替换整个排除名单，空字符串清空")
	include := fs.String("include", "", "从排除名单恢复的账号 ID 或邮箱，逗号分隔")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	var payload wire.PoolRequest
	if *enable && *disable {
		return c.emitArgError("--enable 与 --disable 不能同时指定")
	}
	if *enable {
		payload.Enabled = new(true)
	} else if *disable {
		payload.Enabled = new(false)
	}
	if s := strings.TrimSpace(*strategy); s != "" {
		payload.Strategy = &s
	}
	if *cooldown >= 0 {
		payload.RateLimitCooldownSeconds = cooldown
	}
	invalid := fs.NArg() != 0
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "min-percent":
			payload.CandidateMinPercent = minPercent
		case "five-hour-min-percent":
			payload.FiveHourMinPercent = fiveHour
		case "weekly-min-percent":
			payload.WeeklyMinPercent = weekly
		case "replace-excluded":
			ids := wire.SplitComma(*replace)
			payload.ExcludedAccountIDs = &ids
			payload.ReplaceExcluded = true
			invalid = invalid || (*replace != "" && len(ids) == 0)
		case "exclude":
			payload.Exclude = wire.SplitComma(*exclude)
			invalid = invalid || len(payload.Exclude) == 0
		case "include":
			payload.Include = wire.SplitComma(*include)
			invalid = invalid || len(payload.Include) == 0
		}
	})
	if invalid {
		return c.emitArgError("请指定账号，多个账号用逗号分隔。清空请传 --replace-excluded ''")
	}
	return postAndEmit(c, wire.PathAccountsPool, payload)
}

func (c *cliContext) cmdAccountDelete(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account delete")
	confirm := fs.Bool("confirm", false, "确认删除该账号")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("用法: studioctl account delete <id_or_email> --confirm")
	}
	return postAndEmit(c, wire.PathAccountsDelete, wire.DeleteAccountRequest{Target: target, Confirm: *confirm})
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
		versions := fs.Bool("versions", false, "检查四端最新版本")
		if err := fs.Parse(rest); err != nil {
			return c.emitFlagError(err)
		}
		q := url.Values{}
		if *fresh {
			q.Set("fresh", "true")
		}
		if *versions {
			q.Set("versions", "true")
		}
		path := wire.PathHosts
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
		return c.callAndEmit(http.MethodGet, path, nil)
	case "launch-preview":
		return c.cmdHostLaunchPreview(rest)
	case "migrate-env":
		return c.cmdHostMigrateEnv(rest)
	case "connect", "disconnect":
		if len(rest) != 1 || strings.HasPrefix(rest[0], "-") || strings.TrimSpace(rest[0]) == "" {
			return c.emitArgError("请指定一个客户端 app / ide / vscode / cli，全部客户端请显式指定 all")
		}
		path := wire.PathHostsConnect
		if sub == "disconnect" {
			path = wire.PathHostsDisconnect
		}
		return postAndEmit(c, path, wire.HostRequest{Host: rest[0]})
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
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError(fmt.Sprintf("用法: studioctl host %s <app|ide|vscode> [--confirm]", action))
	}
	return postAndEmit(c, wire.PathHostsControl, wire.HostControlRequest{Host: target, Action: action, Confirm: *confirm, SkipPreflight: *skipPreflight})
}

func (c *cliContext) cmdHostClearLocalKey(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("host clear-local-key")
	confirm := fs.Bool("confirm", false, "确认清除宿主本地 Gemini API Key")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("用法: studioctl host clear-local-key app --confirm")
	}
	return postAndEmit(c, wire.PathHostsClearLocalKey, wire.HostClearRequest{Host: target, Confirm: *confirm})
}

func (c *cliContext) cmdHUD(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl hud <status|enable|disable|tune> （启停需 --host all|app|ide|vscode）")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathHUD, nil)
	case "enable":
		fs := newQuietFlagSet("hud enable")
		host := fs.String("host", "", "目标宿主 (all|app|ide|vscode)")
		optModel := fs.String("optimize-model", "", "可选：提示词优化使用的模型 ID")
		if err := fs.Parse(rest); err != nil {
			return c.emitFlagError(err)
		}
		if fs.NArg() != 0 || strings.TrimSpace(*host) == "" {
			return c.emitArgError("请用 --host 指定 app / ide / vscode，全部客户端请指定 all")
		}
		payload := wire.EnableHUDRequest{Host: *host}
		if strings.TrimSpace(*optModel) != "" {
			payload.OptimizeModel = new(strings.TrimSpace(*optModel))
		}
		return postAndEmit(c, wire.PathHUDEnable, payload)
	case "disable":
		fs := newQuietFlagSet("hud disable")
		host := fs.String("host", "", "目标宿主 (all|app|ide|vscode)")
		if err := fs.Parse(rest); err != nil {
			return c.emitFlagError(err)
		}
		if fs.NArg() != 0 || strings.TrimSpace(*host) == "" {
			return c.emitArgError("请用 --host 指定 app / ide / vscode，全部客户端请指定 all")
		}
		return postAndEmit(c, wire.PathHUDDisable, wire.HostRequest{Host: *host})
	case "tune":
		return c.cmdHUDTune(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 hud 子命令 %q", sub))
	}
}

func (c *cliContext) cmdHUDTune(args []string) int {
	fs := newQuietFlagSet("hud tune")
	size := fs.Int("size", -1, "精灵大小百分比，75 到 150，100 为默认")
	speed := fs.Int("speed", -1, "精灵速度百分比，50 到 200，100 为默认")
	stages := fs.String("stages", "", "三阶段分界，例如 30,70；传 default 恢复默认")
	show := fs.Bool("show", false, "显示精灵")
	hide := fs.Bool("hide", false, "隐藏精灵")
	reset := fs.Bool("reset", false, "恢复精灵大小、速度和阶段默认值")
	files := fs.Bool("file-actions", false, "显示文件操作按钮，传 --file-actions=false 隐藏")
	extra := bindHUDExtraFlags(fs)
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() != 0 {
		return c.emitArgError("HUD 调节参数格式无效，请用 --size、--speed 等选项")
	}
	req := wire.EnableHUDRequest{ResetPet: *reset}
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		seen[f.Name] = true
		switch f.Name {
		case "file-actions":
			req.ShowFileActions = files
		case "size":
			req.PetSize = size
		case "speed":
			req.PetSpeed = speed
		}
	})
	extra.apply(&req, seen)
	if *show && *hide {
		return c.emitArgError("--show 与 --hide 不能同时指定")
	}
	if *show {
		req.ShowPet = new(true)
	} else if *hide {
		req.ShowPet = new(false)
	}
	if strings.TrimSpace(*stages) != "" {
		if strings.EqualFold(strings.TrimSpace(*stages), "default") {
			empty := []int{}
			req.PetStages = &empty
		} else {
			values := strings.Split(*stages, ",")
			parsed := make([]int, 0, len(values))
			for _, value := range values {
				n, err := strconv.Atoi(strings.TrimSpace(value))
				if err != nil {
					return c.emitArgError("阶段分界必须是整数，例如 30,70")
				}
				parsed = append(parsed, n)
			}
			req.PetStages = &parsed
		}
	}
	return postAndEmit(c, wire.PathHUDTune, req)
}

func (c *cliContext) cmdExperiments(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl experiments <get|set> [--enable|--disable] [--flag key=true] [--remove key] [--enable-all --confirm|--disable-all]")
		return 0
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "get":
		return c.callAndEmit(http.MethodGet, wire.PathExperiments, nil)
	case "set":
		return c.cmdExperimentsSet(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 experiments 子命令 %q", sub))
	}
}

func (c *cliContext) cmdExperimentsSet(args []string) int {
	fs := newQuietFlagSet("experiments set")
	enable := fs.Bool("enable", false, "启用实验标志覆写")
	disable := fs.Bool("disable", false, "暂停用户覆写并保留已选标志")
	replace := fs.Bool("replace", false, "清空旧覆写并完全替换")
	enableAll := fs.Bool("enable-all", false, "开启全部 28 项内置实验特性")
	confirm := fs.Bool("confirm", false, "确认开启全部实验特性")
	disableAll := fs.Bool("disable-all", false, "清空全部实验覆写并恢复默认")
	var flags, items, removes multiStringFlag
	fs.Var(&flags, "flag", "覆写项 key=true|false（可重复）")
	fs.Var(&items, "item", "按内置实验项 ID 开关 id=true|false（可重复）")
	fs.Var(&removes, "remove", "要移除的标志名（可重复）")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() != 0 || (*enable || *enableAll) && (*disable || *disableAll) {
		return c.emitArgError("请核对实验开关参数，启用和停用不能同时指定")
	}
	overrides, err := parseBoolPairs(flags, "--flag")
	if err != nil {
		return c.emitArgError(err.Error())
	}
	itemMap, err := parseBoolPairs(items, "--item")
	if err != nil {
		return c.emitArgError(err.Error())
	}
	payload := wire.ExperimentsRequest{
		Overrides: overrides, Items: itemMap, Remove: []string(removes), Replace: *replace,
		EnableAll: *enableAll, DisableAll: *disableAll, Confirm: *confirm,
	}
	if *enable {
		payload.Enabled = new(true)
	} else if *disable {
		payload.Enabled = new(false)
	}
	return postAndEmit(c, wire.PathExperiments, payload)
}

func parseBoolPairs(entries []string, flagName string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, entry := range entries {
		k, v, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("无效的 %s 格式 %q，应为 key=true 或 key=false", flagName, entry)
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes", "on":
			out[strings.TrimSpace(k)] = true
		case "false", "0", "no", "off":
			out[strings.TrimSpace(k)] = false
		default:
			return nil, fmt.Errorf("无效的布尔值 %q（在 %q 中）", v, entry)
		}
	}
	return out, nil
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

// 兼容目标写在选项前或最后，拒绝多个目标及未解析的尾随参数。
func singleTarget(first string, rest []string) string {
	if first == "" && len(rest) == 1 {
		return strings.TrimSpace(rest[0])
	}
	if len(rest) != 0 {
		return ""
	}
	return strings.TrimSpace(first)
}
