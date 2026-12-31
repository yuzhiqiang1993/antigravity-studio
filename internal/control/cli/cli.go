// Package cli 实现独立 studioctl 和桌面程序共用的本机控制客户端、命令行及 MCP 服务。
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type cliContext struct {
	client     *Client
	jsonOutput bool
	stdout     io.Writer
	stderr     io.Writer
	stdin      io.Reader
}

// MaybeRunCLI 在桌面主程序入口尽早拦截 CLI/MCP 子命令（先于单实例锁与 GUI 初始化）。
func MaybeRunCLI(args []string) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(args[0]), ".exe"))
	if base == "studioctl" {
		attachParentConsoleIfNeeded()
		return true, RunCLI(args[1:], os.Stdout, os.Stderr, os.Stdin)
	}
	if len(args) >= 2 {
		switch strings.ToLower(strings.TrimSpace(args[1])) {
		case "ctl":
			attachParentConsoleIfNeeded()
			return true, RunCLI(args[2:], os.Stdout, os.Stderr, os.Stdin)
		case "mcp":
			attachParentConsoleIfNeeded()
			return true, RunCLI(args[1:], os.Stdout, os.Stderr, os.Stdin)
		}
	}
	return false, 0
}

// RunCLI 执行 studioctl 命令行（不含程序名），返回进程退出码。
func RunCLI(args []string, stdout, stderr io.Writer, stdin io.Reader, clientOpts ...ClientOption) int {
	filtered, jsonOut, noAutoStart, statePath := extractGlobalFlags(args)
	if len(filtered) == 0 || isHelpToken(filtered[0]) {
		printRootHelp(stdout)
		return 0
	}

	opts := make([]ClientOption, 0, len(clientOpts)+2)
	if statePath != "" {
		opts = append(opts, WithStatePath(statePath))
	}
	if noAutoStart {
		opts = append(opts, WithAutoStart(false))
	}
	opts = append(opts, clientOpts...)

	cctx := &cliContext{
		client:     NewClient(opts...),
		jsonOutput: jsonOut,
		stdout:     stdout,
		stderr:     stderr,
		stdin:      stdin,
	}

	cmd := strings.ToLower(strings.TrimSpace(filtered[0]))
	rest := filtered[1:]
	switch cmd {
	case "version", "--version", "-v":
		data, _ := json.Marshal(map[string]string{"product": "studioctl", "version": model.AppVersion})
		return cctx.emit(wire.Envelope{OK: true, Data: data})
	case "help":
		printRootHelp(stdout)
		return 0
	case "mcp":
		return cctx.cmdMCP(rest)
	case "status":
		return cctx.cmdStatus(rest)
	case "failure":
		return cctx.cmdFailure(rest)
	case "maintenance":
		return cctx.cmdMaintenance(rest)
	case "verify":
		return cctx.cmdVerify(rest)
	case "usage":
		return cctx.cmdUsage(rest)
	case "session":
		return cctx.cmdSession(rest)
	case "doctor":
		return cctx.cmdDoctor(rest)
	case "account", "accounts":
		return cctx.cmdAccount(rest)
	case "host", "hosts":
		return cctx.cmdHost(rest)
	case "hud":
		return cctx.cmdHUD(rest)
	case "experiments", "exp":
		return cctx.cmdExperiments(rest)
	case "byok":
		return cctx.cmdBYOK(rest)
	case "theme", "themes":
		return cctx.cmdTheme(rest)
	case "browser", "browsers":
		return cctx.cmdBrowser(rest)
	case "vault":
		return cctx.cmdVault(rest)
	case "proxy":
		return cctx.cmdProxy(rest)
	case "network":
		return cctx.cmdNetwork(rest)
	case "sync":
		return cctx.cmdSync(rest)
	case "pricing":
		return cctx.cmdPricing(rest)
	case "update", "updates":
		return cctx.cmdUpdate(rest)
	case "activity":
		return cctx.cmdActivity(rest)
	case "system":
		return cctx.cmdSystem(rest)
	case "settings":
		return cctx.cmdSettings(rest)
	case "models":
		return cctx.cmdModels(rest)
	case "issue":
		return cctx.cmdIssue(rest)
	default:
		return cctx.emit(wire.Envelope{
			OK:          false,
			Error:       fmt.Sprintf("未知命令 %q", cmd),
			ErrorCode:   "UNKNOWN_COMMAND",
			NextActions: []string{"运行 studioctl --help 查看所有可用命令"},
		})
	}
}

func (c *cliContext) cmdMCP(args []string) int {
	if len(args) > 0 && isHelpToken(args[0]) {
		fmt.Fprintf(c.stdout, "用法: studioctl mcp [--profile core|standard|full] [--domains d1,d2] [--exclude-domains d1,d2]\n可选工具域: %s\n环境变量: STUDIO_MCP_PROFILE / STUDIO_MCP_DOMAINS / STUDIO_MCP_EXCLUDE_DOMAINS\n", strings.Join(validMCPDomains, ","))
		return 0
	}
	fs := newQuietFlagSet("mcp")
	profile := fs.String("profile", "", "暴露档位: core | standard | full（默认 full）")
	domains := fs.String("domains", "", "仅暴露指定工具域（逗号分隔）")
	excludeDomains := fs.String("exclude-domains", "", "排除指定工具域（逗号分隔）")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(c.stderr, "mcp flag error: %v\n", err)
		return 1
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.stderr, "mcp error: 存在未识别参数 %q\n", strings.Join(fs.Args(), " "))
		return 1
	}
	filter, err := parseMCPFilterFromEnvAndFlags(*profile, *domains, *excludeDomains)
	if err != nil {
		fmt.Fprintf(c.stderr, "mcp config error: %v\n", err)
		return 1
	}
	if err := ServeMCPStdioWithFilter(context.Background(), c.client, c.stdin, c.stdout, filter); err != nil {
		fmt.Fprintf(c.stderr, "mcp server error: %v\n", err)
		return 1
	}
	return 0
}

func extractGlobalFlags(args []string) (rest []string, jsonOut bool, noAutoStart bool, statePath string) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			jsonOut = true
		case arg == "--no-autostart":
			noAutoStart = true
		case arg == "--state-file" && i+1 < len(args):
			statePath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--state-file="):
			statePath = strings.TrimPrefix(arg, "--state-file=")
		default:
			rest = append(rest, arg)
		}
	}
	return rest, jsonOut, noAutoStart, statePath
}

func isHelpToken(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "-h", "--help", "help":
		return true
	default:
		return false
	}
}

func printRootHelp(w io.Writer) {
	fmt.Fprint(w, rootHelpText)
}

const rootHelpText = `studioctl - Antigravity Studio 本机 AI / 命令行控制工具

用法:
  studioctl <命令> [子命令] [参数] [--json]

全局参数:
  --json               以统一 JSON 信封输出（推荐外部 AI 始终开启）
  --no-autostart       Studio 未运行时不自动在后台拉起

核心命令:
  status               查看网关、四个宿主、脱敏账号额度、BYOK 与 HUD 全局状态
  doctor               网络体检、启动链路校验与脱敏异常日志排障 [--host app|ide|vscode|cli]
  failure              本机排查指定或最近的失败记录 [--id ID] [--host app|ide|vscode|cli] [--model ID]
  issue                预览脱敏反馈，不会发布 [--id ID] 或 --title TEXT (--body TEXT|--body-file PATH|--body-stdin) [--repo studio|themes]
  verify               查指定客户端实际成功请求与脱敏执行账号 --host HOST [--model ID] [--since 毫秒]
  maintenance          本机维护检查 [--storage | --preview-sync | --check-update | --open-update]
  usage                用量、费用、套餐估值与模型延迟 [--days 1|7|30] [--host HOST] [--model ID] | quota-value [--refresh] | latency [...]
  session projects     列出可接力的本机项目
  session handoff <id> 预览跨端接力 --to app|cli [--project ID]，经同意再加 --confirm
  session list         查找会话 [--query TEXT] [--host HOST] [--days N]
  session set <id>     整理一条会话 --pin | --unpin | --title TEXT
  session subagents    查看指定会话的子代理谱系与开销分摊 <id>
  session generate-title 用 AI 为会话生成候选标题 <id>
  session move <id>    迁移会话工作区 --workspace /path --confirm
  session delete <ids> 永久删除指定会话 --confirm
  session workspace-import 扫描或导入 .code-workspace 到 App 原生项目 --path PATH [--apply --confirm]
  account              账号登录、标签、查看额度与多账号池调度:
    list               列出脱敏账号、全局标签、池聚合余量与 5h/周额度
    check <id|email>   核对账号与模型 [--model ID]
    login              启动 Google OAuth 登录 [--wait 120] [--no-browser]
    login-status       查询当前 OAuth 授权状态
    submit-code <url>  提交回调 URL 或授权码完成登录
    cancel-login       取消进行中的 OAuth 流程
    pool set           配置账号池 [--enable|--disable] [--strategy ...] [--min-percent N | --five-hour-min-percent N --weekly-min-percent N] [--cooldown N] [--exclude a,b | --include a,b | --replace-excluded a,b]
    proxy set          设置账号专属代理 <id|email> [--test] --protocol http|socks5 --host H --port N [--username U] [--password-env NAME|--password-stdin]
    proxy clear        清除账号专属代理 <id|email>
    proxy test         探测账号专属代理，不保存
    switch             切换共享登录 <id|email> --confirm [--ide] [--app] [--restart-ide] [--restart-app] [--restart-vscode]
    meta               整理账号 <id|email> [--primary] [--pin|--unpin] [--enable|--disable] [--tags a,b] [--note TEXT] [--tier 5x|20x|auto]
    tags               全局自定义标签管理 <list|create|rename|delete>
    sync-host          立即同步当前宿主登录账号
    clean-invalid      预览或清理失效账号 [--confirm]
    availability       检测账号可用性 <id|email> [--confirm]
    claim-reset        领取已存重置配额 <id|email> --reset-id ID --confirm
    revoke             重置并撤销账号 Refresh Token <id|email> --confirm
    wake               唤醒账号 <status|quick <id> --confirm|start --confirm|stop>
    claude-screen      批量筛查 Claude 资格 <status|start --confirm|stop|apply --confirm>
    quota              刷新额度 --target id|email 或 --all，或调整自动刷新 [--enable|--disable] [--active N] [--background N] [--idle|--no-idle]
    delete <id|email>  移除账号（需 --confirm）
  proxy                全局出站代理:
    set                [--test] [--username U] [--password-env NAME|--password-stdin] [--clear-auth] [--mode auto|direct|system|manual] [--protocol http|socks5] [--host H] [--port N] [--fallback|--no-fallback]
    test               探测尚未保存的全局代理
  network              网络状态、地区研判、链路诊断、网关端口与节点体检:
    status             查看网关、路由检查与上游健康 [--probe] [--diagnose] [--regions] [--account-egress]
    diagnose           联网执行完整探测、链路体检与地区不一致研判
    gateway-port <p>   修改本地网关监听端口并重启 --confirm
    node-check         节点体检 <status|start|cancel>
  pricing              自定义模型计价规则与参考费率目录:
    list               查看已有计价覆盖与检索参考目录 [--query TEXT]
    set <target_key>   设置覆盖 --mode alias|custom|free [--alias-key K | --input N --output N ...]
    clear <target_key> 恢复默认计价
  sync                 加密云同步与离线 .agysync 备份导出/恢复:
    status|preview     查看同步状态与资产统计，或预览云端双端差异
    scope              配置同步范围 [--accounts] [--credentials] [--proxy] [--browser] [--browser-profiles] [--password-book] [--password-secrets] [--byok]
    target             配置或测试同步存储目标（密钥/口令仅走 --secret-env / --passphrase-env）
    run                执行双向同步 [--byok-conflict use_remote|use_local] [--browser-conflict ...] [--book-password-env ENV] --confirm
    export|inspect|import 导出、预览或合并恢复 .agysync 离线备份文件（支持账号/RT、密码本/密码2FA、独立浏览器配置与 BYOK）
  update               检查/查版本更新内容/下载/忽略更新 <status|check|changelog [ver|--list]|download|cancel|ignore|clear-ignore|open>
  activity             本机脱敏活动日志查询与清理 <logs [--range 7d] [--facets] | clear --confirm>
  system               CLI 与 Skill 安装状态/同步、性能快照与内存回收 <install-status|sync-assets --confirm|perf|gc>
  settings --help      查看全部设置参数、卡片显示选项和可选值
  settings get         查看全部通用、动效、托盘、全局快捷键状态、通知、日志、侧栏、策略、目录、压缩、代理和刷新设置
  settings             局部更新 [--preset light|saver|default] [--language LANG] [--reduce-motion=true|false]
                       [--notifications=true|false] [--auto-check-update=true|false] [--auto-download-update=true|false]
                       [--developer-mode=true|false] [--lightweight-mode=true|false] [--graphics-render-mode auto|no_partial|software] [--session-refresh N]
                       [--window-shortcut ACCEL] [--tray-shortcut ACCEL] [--retry-shortcuts]
                       [--activity-auto-scroll=true|false] [--collect-non-chat=true|false]
                       [--activity-persistence=true|false] [--activity-retention 1..30]
                       [--community-share=true|false] [--custom-pricing-path PATH] [--host-proxy-env=true|false]
                       [--tray-icon-only=true|false] [--tray-style compact|labeled] [--tray-sessions/duration/tps/model=true|false]
                       [--sidebar-order overview,accounts,...] [--pin-account-manager=true|false]
                       [--title-model ID] [--hud-model ID] [--subagent-mode MODE --subagent-model ID]
                       [--role research --subagent-mode MODE --subagent-model ID] [--role research --remove-rule]
                       [--guardian-mode MODE --guardian-model ID] [--host HOST --host-path PATH | --host-launch-args ARGS | --host-exclude-injections ...]
                       [--catalog-host HOST] [--catalog-account ID]
  models               官方模型目录同步、启停与压缩策略:
    list               按显示名或 ID 核对本机模型目录 [--query NAME]
    sync               刷新官方模型目录 [--retry]
    official           --enable|--disable --id model1,model2
    compression        --target-type T --target-id ID [--enable|--disable] [--max-limit N] [--threshold N] [--clear]
  host                 四个宿主（app / ide / vscode / cli / all）中枢接入与控制:
    status             扫描宿主安装、接管、版本与冲突状态 [--fresh] [--versions]
    launch-preview <h> 查看宿主自动注入参数、代理透传与可选启动校验 [--verify]
    migrate-env        迁移冲突的外部共享代理环境变量 --confirm
    connect <host>     接入中枢代理
    disconnect <host>  断开接管恢复直连
    start <host>       启动宿主（含启动前节点与目录预检，可传 --skip-preflight）
    restart <host>     重启宿主（需 --confirm，可传 --skip-preflight）
    stop <host>        关闭宿主（需 --confirm）
    clear-local-key app 清除 App 本地 Gemini API Key 冲突（需 --confirm）
  hud                  宿主界面增强 (Composer HUD):
    status             查看 HUD 配置与各端注入状态
    tune               调整精灵、提示词优化器（模型/指令/快捷键/上下文）、下一句预测、侧栏额度卡与文件操作偏好
    enable             开启自动注入与调试端口 --host all|app|ide|vscode [--optimize-model <id>]
    disable            关闭自动注入并卸载注入 --host all|app|ide|vscode
  experiments          宿主实验标志覆写（含 28 项内置目录）:
    get                查看当前覆写配置、拦截统计与全部 28 项内置实验目录
    set                更新覆写 [--enable|--disable] [--item id=true|false] [--flag key=true] [--remove key] [--replace] [--enable-all --confirm|--disable-all]
  byok                 第三方与本地自定义模型管理:
    presets            查看内置 30+ 服务商预设 ID、协议与默认地址
    list               查看已配置 BYOK 服务商与模型（API Key 自动脱敏）
    fetch <provider>   刷新服务商模型目录，保留已有绑定
    add                一键添加/更新服务商及模型（支持 --preset / --enable|--disable / 端点与超时 / --models / --auto-fetch / --test）
    model              单模型精细配置与删除 <update <binding_id> ... | remove <binding_id> --confirm>
    test <target>      测试指定 provider_id / binding_id / model_id [--tools] [--stream] [--fast] [--all]
    toggle <binding>   切换单个自定义模型启停
    remove <provider>  删除服务商及其模型（需 --confirm）
  theme                Studio 外观与 Antigravity 宿主主题管理（兼容 /theme 规范）:
    list               列出 Studio 外观、宿主当前生效主题、本地主题包与已安装插件
    editable <id>      读取已安装主题包结构化编辑数据（manifest + variants），供增量保存 [--source ...]
    community          浏览公开社区主题广场 antigravity-themes [--fresh]
    install-community  从社区下载安装或更新主题 <id_or_uid> [--activate] [--mode light|dark]
    activate <id>      立即将指定主题设为 Antigravity 宿主生效主题 [--source ...] [--mode light|dark]
    apply              切换 Studio 自身明暗模式与内置色板 [--mode system|light|dark] [--palette white|red|green|blue]
    save               提交结构化草稿 JSON 创建或更新主题包 [--file <draft.json> | --stdin]
    validate <path>    校验主题目录或 .agtheme 压缩包安全性与结构
    install <path>     安装本地主题目录或 .agtheme [--host] [--activate] [--mode light|dark] [--apply]
    pack <dir>         将主题目录打包为单文件 .agtheme [--out <path>]
    export-app <id>    复制导出主题包到 Antigravity 插件目录
    uninstall <id>     卸载宿主纯主题插件或本地主题包 [--target host|studio] --confirm
  browser              外链浏览器、独立 Profile、代理防风控、硬件指纹与启动网址管理:
    list               扫描本机浏览器、系统/托管 Profile、生效代理/指纹状态、启动网址与本机代理端口线索
    proxy-candidates   管理各账号或独立密码本条目的备选代理 <list|add|update|delete> --account ID [--proxy 端口或本机URL] [--confirm]
    create             新建托管环境或零复制挂载已有目录 [--name N --browser chrome --region US|JP|SG|... --proxy-mode ... --fp-gpu ... --dir PATH --bind ACCOUNT]
    update <id|email>  局部修改区域（--region）、代理、硬件指纹（--fp-gpu/--fp-cores/--fp-memory/--fp-width/--fp-height/--reset-fp）、时区、语言或账号绑定
    bind <id|email>    为账号绑定浏览器/Profile（--mode system_default 解除绑定）
    default            设置全局默认外链打开浏览器
    launch-urls        设置主动拉起浏览器时默认打开的网址（默认 Google 首页）[--url https://... | --reset]
    open               按账号或指定 Profile 打开链接（支持多次 --url 同窗开多页，省略则用默认启动网址）[--account ID --profile-id ID --url URL]
    close              优雅关闭运行中的托管浏览器窗口 [<profile_id|email> | --all]
    clear-cache <id>   清理托管环境缓存但保留 Cookies 与登录态（支持 profile_id 或绑定邮箱）
    delete <id|email>  删除托管环境或移除外部目录引用（需 --confirm）
    custom add|remove  登记或移除自定义/便携版浏览器可执行路径 [--name N --path PATH --engine chromium|gecko|generic]
    root               修改或重置托管环境存储根目录 [--dir PATH | --reset]
  vault                密码本非凭据运维字段管理（不含密码/2FA明文）:
    list               查看密码本条目的状态、冷静期、独立浏览器绑定与备选代理数量 [--book-password-env ENV]
    set <target>       修改自定义状态、冷静期或独立条目浏览器绑定 [--status|--cooling-days|--browser-mode ...]
  mcp                  以 stdio MCP Server 模式运行 [--profile core|standard|full] [--domains ...] [--exclude-domains ...]
`
