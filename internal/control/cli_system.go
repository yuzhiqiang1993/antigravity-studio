package control

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func (c *cliContext) cmdSystem(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl system <install-status|sync-assets --confirm|perf|gc> [--json]")
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "install-status":
		return c.callAndEmit(http.MethodGet, wire.PathControlInstallStatus, nil)
	case "sync-assets":
		return c.cmdSystemSyncAssets(args[1:])
	case "perf":
		return c.callAndEmit(http.MethodGet, wire.PathSystemPerformance, nil)
	case "gc":
		return postAndEmit(c, wire.PathSystemPerformance, wire.SystemPerfRequest{TriggerGC: true})
	default:
		return c.emitArgError("用法: studioctl system <install-status|sync-assets --confirm|perf|gc>")
	}
}

func (c *cliContext) cmdSystemSyncAssets(args []string) int {
	fs := newQuietFlagSet("system sync-assets")
	confirm := fs.Bool("confirm", false, "确认同步更新过期的 CLI 与 Skill 文件")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl system sync-assets --confirm")
	}
	return postAndEmit(c, wire.PathControlSyncAssets, wire.ConfirmOnlyRequest{Confirm: *confirm})
}

func (c *cliContext) cmdMaintenance(args []string) int {
	const usage = "studioctl maintenance [--storage | --preview-sync | --check-update | --open-update] [--json]"
	if len(args) == 1 && isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	var req wire.MaintenanceRequest
	fs := newQuietFlagSet("maintenance")
	fs.BoolVar(&req.Storage, "storage", false, "汇总会话列表的占用")
	fs.BoolVar(&req.PreviewSync, "preview-sync", false, "与已配置的同步目标比对")
	fs.BoolVar(&req.CheckUpdate, "check-update", false, "联网检查更新")
	fs.BoolVar(&req.OpenUpdate, "open-update", false, "在 Studio 中查看已发现的更新")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || len(args) > 1 {
		return c.emitArgError(usage)
	}
	return postAndEmit(c, wire.PathMaintenance, req)
}

func (c *cliContext) cmdVerify(args []string) int {
	fs := newQuietFlagSet("verify")
	q := url.Values{}
	for _, k := range []string{"host", "model", "since"} {
		fs.Func(k, "", func(v string) error { q.Add(k, v); return nil })
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || q.Get("host") == "" {
		return c.emitArgError("用法: studioctl verify --host app|ide|vscode|cli [--model ID] [--since 毫秒]")
	}
	return c.callAndEmit(http.MethodGet, wire.PathVerify+"?"+q.Encode(), nil)
}

func (c *cliContext) cmdUpdate(args []string) int {
	const usage = "用法: studioctl update <status|check|changelog [latest|current|ver] [--list] [--limit N] [--lang zh|en|all] [--fresh]|download [ver]|cancel|ignore <ver>|clear-ignore|open> [--json]"
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if sub == "changelog" {
		return c.cmdUpdateChangelog(args[1:])
	}
	ver := ""
	if len(args) > 1 {
		ver = strings.TrimSpace(args[1])
	}
	action := sub
	if sub == "cancel" {
		action = "cancel_download"
	} else if sub == "clear-ignore" {
		action = "clear_ignore"
	}
	return postAndEmit(c, wire.PathUpdates, wire.UpdateActionRequest{Action: action, Version: ver})
}

func (c *cliContext) cmdUpdateChangelog(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("update changelog")
	versionFlag := fs.String("version", "", "目标版本（latest | current | 具体版本号）")
	list := fs.Bool("list", false, "列出最近版本摘要清单")
	limit := fs.Int("limit", 0, "列出版本数量（默认 10，最大 50）")
	lang := fs.String("lang", "", "语言筛选（zh | en | all）")
	fresh := fs.Bool("fresh", false, "跳过本地缓存联网拉取远端最新版本说明")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	ver := strings.TrimSpace(*versionFlag)
	if ver == "" {
		ver = singleTarget(target, fs.Args())
	}
	q := url.Values{}
	if ver != "" {
		q.Set("version", ver)
	}
	if *list {
		q.Set("list", "true")
	}
	if *limit > 0 {
		q.Set("limit", strconv.Itoa(*limit))
	}
	if strings.TrimSpace(*lang) != "" {
		q.Set("lang", strings.TrimSpace(*lang))
	}
	if *fresh {
		q.Set("fresh", "true")
	}
	path := wire.PathUpdatesChangelog
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	return c.callAndEmit(http.MethodGet, path, nil)
}
