package control

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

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
		return cctx.emit(Envelope{OK: true, Data: responseData(map[string]string{"product": "studioctl", "version": model.AppVersion})})
	case "help":
		printRootHelp(stdout)
		return 0
	case "mcp":
		if err := ServeMCPStdio(context.Background(), cctx.client, stdin, stdout); err != nil {
			fmt.Fprintf(stderr, "mcp server error: %v\n", err)
			return 1
		}
		return 0
	case "status":
		return cctx.cmdStatus(rest)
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
	case "proxy":
		return cctx.cmdProxy(rest)
	case "settings":
		return cctx.cmdSettings(rest)
	case "models":
		return cctx.cmdModels(rest)
	case "issue":
		return cctx.cmdIssue(rest)
	default:
		return cctx.emit(Envelope{
			OK:          false,
			Error:       fmt.Sprintf("未知命令 %q", cmd),
			ErrorCode:   "UNKNOWN_COMMAND",
			NextActions: []string{"运行 studioctl --help 查看所有可用命令"},
		})
	}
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
	fmt.Fprint(w, `studioctl - Antigravity Studio 本机 AI / 命令行控制工具

用法:
  studioctl <命令> [子命令] [参数] [--json]

全局参数:
  --json               以统一 JSON 信封输出（推荐外部 AI 始终开启）
  --no-autostart       Studio 未运行时不自动在后台拉起

核心命令:
  status               查看网关、四个宿主、脱敏账号额度、BYOK 与 HUD 全局状态
  doctor               网络体检、启动链路校验与脱敏异常日志排障 [--host app|ide|vscode|cli]
  account              账号登录、查看额度与多账号池调度:
    list               列出脱敏账号与 5h/周额度
    login              启动 Google OAuth 登录 [--wait 120] [--no-browser]
    login-status       查询当前 OAuth 授权状态
    submit-code <url>  提交回调 URL 或授权码完成登录
    cancel-login       取消进行中的 OAuth 流程
    pool set           配置账号池 [--enable|--disable] [--strategy ...] [--min-percent N] [--cooldown N] [--exclude a,b] [--include a,b]
    proxy set          设置账号专属代理 <id|email> --protocol http|socks5 --host H --port N [--username U] [--password-env NAME|--password-stdin]
    proxy clear        清除账号专属代理 <id|email>
    proxy test         探测账号专属代理，不保存
    switch             切换账号 <id|email> [--ide] [--app] [--restart-ide] [--restart-app] [--restart-vscode]
    meta               整理账号 <id|email> [--primary] [--pin|--unpin] [--tags a,b] [--note TEXT] [--tier 5x|20x|auto]
    quota              刷新额度 [--target id|email] 或调整自动刷新 [--enable|--disable] [--active N] [--background N] [--idle|--no-idle]
    delete <id|email>  移除账号（需 --confirm）
  proxy                全局出站代理:
    set                [--mode auto|direct|system|manual] [--protocol http|socks5] [--host H] [--port N] [--fallback|--no-fallback]
    test               探测尚未保存的全局代理
  settings             局部更新语言、AI 起名模型、子代理/审查策略、宿主路径和官方目录来源
  models               官方模型启停与已有压缩阈值:
    official           --enable|--disable --id model1,model2
    compression        --target-type T --target-id ID [--enable|--disable] [--threshold N] [--clear]
  host                 四个宿主（app / ide / vscode / cli / all）中枢接入与控制:
    status             扫描宿主安装、接管与冲突状态 [--fresh]
    connect <host>     接入中枢代理
    disconnect <host>  断开接管恢复直连
    start <host>       启动宿主（含启动前节点与目录预检，可传 --skip-preflight）
    restart <host>     重启宿主（需 --confirm，可传 --skip-preflight）
    stop <host>        关闭宿主（需 --confirm）
    clear-local-key    清除宿主本地 Gemini API Key 冲突（需 --confirm）
  hud                  宿主界面增强 (Composer HUD):
    status             查看 HUD 配置与各端注入状态
    enable             开启自动注入与调试端口 [--host all|app|ide|vscode] [--optimize-model <id>]
    disable            关闭自动注入并卸载注入 [--host all|app|ide|vscode]
  experiments          宿主实验标志覆写:
    get                查看当前覆写配置与拦截统计
    set                更新覆写 [--enable|--disable] [--flag key=true] [--remove key] [--replace]
  byok                 第三方与本地自定义模型管理:
    presets            查看内置 30+ 服务商预设 ID、协议与默认地址
    list               查看已配置 BYOK 服务商与模型（API Key 自动脱敏）
    add                一键添加/更新服务商及模型（支持 --preset / --api-key-stdin / --api-key-env / --models / --auto-fetch / --test）
    test <target>      测试指定 provider_id / binding_id / model_id [--tools]
    toggle <binding>   切换单个自定义模型启停
    remove <provider>  删除服务商及其模型（需 --confirm）
  theme                Studio 外观与 Antigravity 宿主主题管理（兼容 /theme 规范）:
    list               列出 Studio 外观、宿主当前生效主题、本地主题包与已安装插件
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
  mcp                  以 stdio MCP Server 模式运行（供无终端 AI 客户端接入）
`)
}
