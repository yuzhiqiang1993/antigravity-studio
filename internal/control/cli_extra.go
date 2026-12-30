package control

import (
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (c *cliContext) cmdAccountTags(args []string) int {
	const usage = "用法: studioctl account tags <list|create <tag>|rename <old> <new>|delete <tag> --confirm>"
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "list":
		return c.callAndEmit(http.MethodGet, pathAccountsTags, nil)
	case "create":
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, pathAccountsTags, accountTagRequest{Action: "create", Tag: strings.TrimSpace(args[1])})
	case "rename":
		if len(args) != 3 || strings.TrimSpace(args[1]) == "" || strings.TrimSpace(args[2]) == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, pathAccountsTags, accountTagRequest{Action: "rename", Tag: strings.TrimSpace(args[1]), NewTag: strings.TrimSpace(args[2])})
	case "delete":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("account tags delete")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, pathAccountsTags, accountTagRequest{Action: "delete", Tag: target, Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdAccountCleanInvalid(args []string) int {
	fs := newQuietFlagSet("account clean-invalid")
	confirm := fs.Bool("confirm", false, "确认清理失效账号")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl account clean-invalid [--confirm]")
	}
	return postAndEmit(c, pathAccountsCleanInvalid, confirmOnlyRequest{Confirm: *confirm})
}

func (c *cliContext) cmdHostLaunchPreview(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("host launch-preview")
	verify := fs.Bool("verify", false, "同时执行启动配置真实探测")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("用法: studioctl host launch-preview <app|ide|vscode|cli> [--verify]")
	}
	q := url.Values{"host": {target}}
	if *verify {
		q.Set("verify", "true")
	}
	return c.callAndEmit(http.MethodGet, pathHostsLaunchPreview+"?"+q.Encode(), nil)
}

func (c *cliContext) cmdHostMigrateEnv(args []string) int {
	fs := newQuietFlagSet("host migrate-env")
	confirm := fs.Bool("confirm", false, "确认迁移共享外部环境变量")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl host migrate-env --confirm")
	}
	return postAndEmit(c, pathHostsMigrateEnv, confirmOnlyRequest{Confirm: *confirm})
}

func (c *cliContext) cmdModelsSync(args []string) int {
	fs := newQuietFlagSet("models sync")
	retry := fs.Bool("retry", false, "刷新代理连接池后重试上游同步")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl models sync [--retry]")
	}
	return postAndEmit(c, pathModelsSync, modelsSyncRequest{RetryUpstream: *retry})
}

func (c *cliContext) cmdBYOKModel(args []string) int {
	const usage = `用法:
  studioctl byok model update <binding_id> [--name TEXT] [--vendor TEXT] [--context-window N] [--output-limit N]
                               [--tools=true|false] [--vision=true|false] [--fast=true|false]
                               [--reasoning=true|false] [--reasoning-levels low,medium,high] [--auto-reasoning VALUE] [--thinking-budget N] [--min-thinking-budget N]
  studioctl byok model remove <binding_id> --confirm`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "update":
		return c.cmdBYOKModelUpdate(args[1:], usage)
	case "remove", "delete":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("byok model remove")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, pathBYOKModelRemove, removeModelRequest{BindingID: target, Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdBYOKModelUpdate(args []string, usage string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("byok model update")
	name := fs.String("name", "", "")
	vendor := fs.String("vendor", "", "")
	ctxWin := fs.Int64("context-window", 0, "")
	outLimit := fs.Int64("output-limit", 0, "")
	tools := fs.Bool("tools", false, "")
	vision := fs.Bool("vision", false, "")
	fast := fs.Bool("fast", false, "")
	reasoning := fs.Bool("reasoning", false, "")
	levels := fs.String("reasoning-levels", "", "")
	autoReasoning := fs.String("auto-reasoning", "", "")
	budget := fs.Int("thinking-budget", 0, "")
	minBudget := fs.Int("min-thinking-budget", 0, "")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError(usage)
	}
	req := model.ControlBYOKModelUpdateRequest{BindingID: target}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			req.DisplayName = name
		case "vendor":
			req.Vendor = vendor
		case "context-window":
			req.ContextWindow = ctxWin
		case "output-limit":
			req.OutputLimit = outLimit
		case "tools":
			req.Tools = tools
		case "vision":
			req.Vision = vision
		case "fast":
			req.ShowFast = fast
		case "reasoning":
			req.Reasoning = reasoning
		case "reasoning-levels":
			list := splitComma(*levels)
			req.ReasoningLevels = &list
		case "auto-reasoning":
			req.AutoReasoning = autoReasoning
		case "thinking-budget":
			req.ThinkingBudget = budget
		case "min-thinking-budget":
			req.MinThinkingBudget = minBudget
		}
	})
	return postAndEmit(c, pathBYOKModelUpdate, req)
}

func (c *cliContext) cmdSessionExtra(sub string, args []string, usage string) int {
	switch sub {
	case "subagents":
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			return c.emitArgError("用法: studioctl session subagents <session_id>")
		}
		return c.callAndEmit(http.MethodGet, pathSessionSubagents+"?id="+url.QueryEscape(strings.TrimSpace(args[0])), nil)
	case "generate-title":
		target, flags := splitLeadingPositional(args)
		fs := newQuietFlagSet("session generate-title")
		rejected := fs.String("rejected", "", "逗号分隔的已拒绝标题")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError("用法: studioctl session generate-title <session_id> [--rejected t1,t2]")
		}
		return postAndEmit(c, pathSessionGenerateTitle, sessionGenerateTitleRequest{ID: target, RejectedTitles: splitComma(*rejected)})
	case "move":
		target, flags := splitLeadingPositional(args)
		fs := newQuietFlagSet("session move")
		ws := fs.String("workspace", "", "目标工作区绝对路径")
		confirm := fs.Bool("confirm", false, "确认迁移工作区")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" || strings.TrimSpace(*ws) == "" {
			return c.emitArgError("用法: studioctl session move <session_id> --workspace /path/to/dir --confirm")
		}
		return postAndEmit(c, pathSessionMove, sessionMoveRequest{ID: target, Workspace: *ws, Confirm: *confirm})
	case "delete":
		target, flags := splitLeadingPositional(args)
		fs := newQuietFlagSet("session delete")
		confirm := fs.Bool("confirm", false, "确认永久删除会话")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		ids := splitComma(target)
		if len(ids) == 0 {
			return c.emitArgError("用法: studioctl session delete <id1[,id2]> --confirm")
		}
		return postAndEmit(c, pathSessionDelete, sessionDeleteRequest{IDs: ids, Confirm: *confirm})
	case "workspace-import":
		fs := newQuietFlagSet("session workspace-import")
		path := fs.String("path", "", ".code-workspace 文件或目录路径")
		apply := fs.Bool("apply", false, "按推荐方案写入 Antigravity App 原生项目配置")
		confirm := fs.Bool("confirm", false, "确认执行写入")
		if err := fs.Parse(args); err != nil || fs.NArg() != 0 || strings.TrimSpace(*path) == "" {
			return c.emitArgError("用法: studioctl session workspace-import --path /path/to/workspace [--apply --confirm]")
		}
		return postAndEmit(c, pathSessionWorkspaceImport, workspaceImportRequest{Path: *path, Apply: *apply, Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func bindGeneralSettingsFlags(fs *flag.FlagSet) *generalSettingsFlags {
	return &generalSettingsFlags{
		preset:             fs.String("preset", "", ""),
		reduceMotion:       fs.Bool("reduce-motion", false, ""),
		notifications:      fs.Bool("notifications", false, ""),
		autoCheckUpdate:    fs.Bool("auto-check-update", false, ""),
		autoDownloadUpdate: fs.Bool("auto-download-update", false, ""),
		developerMode:      fs.Bool("developer-mode", false, ""),
		lightweightMode:    fs.Bool("lightweight-mode", false, ""),
		graphicsRenderMode: fs.String("graphics-render-mode", "", ""),
		sessionRefresh:     fs.Int("session-refresh", 0, ""),
		activityAutoScroll: fs.Bool("activity-auto-scroll", false, ""),
		collectNonChat:     fs.Bool("collect-non-chat", false, ""),
		activityPersist:    fs.Bool("activity-persistence", false, ""),
		activityRetention:  fs.Int("activity-retention", 0, ""),
		communityShare:     fs.Bool("community-share", false, ""),
		hostProxyEnv:       fs.Bool("host-proxy-env", false, ""),
		customPricingPath:  fs.String("custom-pricing-path", "", ""),
		windowShortcut:     fs.String("window-shortcut", "", ""),
		trayShortcut:       fs.String("tray-shortcut", "", ""),
		retryShortcuts:     fs.Bool("retry-shortcuts", false, ""),
		trayIconOnly:       fs.Bool("tray-icon-only", false, ""),
		trayStyle:          fs.String("tray-style", "", ""),
		traySessions:       fs.Bool("tray-sessions", false, ""),
		trayDuration:       fs.Bool("tray-duration", false, ""),
		trayTPS:            fs.Bool("tray-tps", false, ""),
		trayModel:          fs.Bool("tray-model", false, ""),
		hostLaunchArgs:     fs.String("host-launch-args", "", ""),
		clearHostArgs:      fs.Bool("clear-host-launch-args", false, ""),
		hostExclusions:     fs.String("host-exclude-injections", "", ""),
		sidebarOrder:       fs.String("sidebar-order", "", ""),
		pinAccountMgr:      fs.Bool("pin-account-manager", false, ""),
	}
}

type generalSettingsFlags struct {
	preset                                                           *string
	reduceMotion, notifications, autoCheckUpdate, autoDownloadUpdate *bool
	developerMode, lightweightMode                                   *bool
	graphicsRenderMode                                               *string
	sessionRefresh, activityRetention                                *int
	activityAutoScroll, collectNonChat, activityPersist              *bool
	communityShare, hostProxyEnv                                     *bool
	customPricingPath, trayStyle, hostLaunchArgs, hostExclusions     *string
	windowShortcut, trayShortcut                                     *string
	retryShortcuts                                                   *bool
	clearHostArgs                                                    *bool
	trayIconOnly, traySessions, trayDuration, trayTPS, trayModel     *bool
	sidebarOrder                                                     *string
	pinAccountMgr                                                    *bool
}

func (f *generalSettingsFlags) apply(req *settingsRequest, seen map[string]bool, host string) {
	if seen["preset"] {
		req.Preset = f.preset
	}
	if seen["reduce-motion"] {
		req.ReduceMotion = f.reduceMotion
	}
	if seen["notifications"] {
		req.DesktopNotificationsEnabled = f.notifications
	}
	if seen["auto-check-update"] {
		req.AutoCheckUpdate = f.autoCheckUpdate
	}
	if seen["auto-download-update"] {
		req.AutoDownloadUpdate = f.autoDownloadUpdate
	}
	if seen["developer-mode"] {
		req.DeveloperMode = f.developerMode
	}
	if seen["lightweight-mode"] {
		req.LightweightMode = f.lightweightMode
	}
	if seen["graphics-render-mode"] {
		req.GraphicsRenderMode = f.graphicsRenderMode
	}
	if seen["session-refresh"] {
		req.SessionAutoRefreshSeconds = f.sessionRefresh
	}
	if seen["activity-auto-scroll"] {
		req.ActivityAutoScroll = f.activityAutoScroll
	}
	if seen["collect-non-chat"] {
		req.CollectNonChatLogs = f.collectNonChat
	}
	if seen["activity-persistence"] {
		req.ActivityPersistenceEnabled = f.activityPersist
	}
	if seen["activity-retention"] {
		req.ActivityRetentionDays = f.activityRetention
	}
	if seen["community-share"] {
		req.CommunityQuotaBenchmarkShareEnabled = f.communityShare
	}
	if seen["host-proxy-env"] {
		req.HostLaunchProxyEnvEnabled = f.hostProxyEnv
	}
	if seen["custom-pricing-path"] {
		req.CustomPricingPath = f.customPricingPath
	}
	if seen["window-shortcut"] {
		req.GlobalShowWindowShortcut = f.windowShortcut
	}
	if seen["tray-shortcut"] {
		req.GlobalToggleTrayShortcut = f.trayShortcut
	}
	if *f.retryShortcuts {
		req.RetryGlobalShortcuts = true
	}
	if seen["tray-icon-only"] || seen["tray-style"] || seen["tray-sessions"] || seen["tray-duration"] || seen["tray-tps"] || seen["tray-model"] {
		t := &service.ControlTraySettingsInput{}
		if seen["tray-icon-only"] {
			t.ShowOnlyIcon = f.trayIconOnly
		}
		if seen["tray-style"] {
			t.Style = f.trayStyle
		}
		if seen["tray-sessions"] {
			t.ShowActiveSessions = f.traySessions
		}
		if seen["tray-duration"] {
			t.ShowAvgDuration = f.trayDuration
		}
		if seen["tray-tps"] {
			t.ShowTPS = f.trayTPS
		}
		if seen["tray-model"] {
			t.ShowLatestModel = f.trayModel
		}
		req.Tray = t
	}
	if seen["host-launch-args"] || *f.clearHostArgs {
		req.HostLaunchArgs = &service.ControlHostLaunchArgsInput{Host: host, Args: *f.hostLaunchArgs, Clear: *f.clearHostArgs}
	}
	if seen["host-exclude-injections"] {
		req.HostLaunchExclusions = &service.ControlHostLaunchExclusionsInput{Host: host, Excluded: splitComma(*f.hostExclusions)}
	}
	if seen["sidebar-order"] {
		list := splitComma(*f.sidebarOrder)
		req.SidebarOrder = &list
	}
	if seen["pin-account-manager"] {
		req.PinAccountManager = f.pinAccountMgr
	}
}
