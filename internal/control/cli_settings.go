package control

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 设置只提交显式传入的参数。保留 flag 的标准解析、错误和帮助信息。
type settingsFlags struct {
	*flag.FlagSet
	assign map[string]func()
}

func printSettingsHelp(w io.Writer, fs *flag.FlagSet) {
	fmt.Fprintln(w, "studioctl settings get          查看当前设置")
	fmt.Fprintln(w, "studioctl settings [参数]       仅更新指定项，布尔值用 --参数=true 或 --参数=false")
	fs.VisitAll(func(f *flag.Flag) {
		value, usage := flag.UnquoteUsage(f)
		name := "--" + f.Name
		if value != "" {
			name += " " + value
		}
		fmt.Fprintf(w, "  %-38s %s\n", name, usage)
	})
}

func (c *cliContext) cmdSettings(args []string) int {
	if len(args) == 0 || (len(args) == 1 && args[0] == "get") {
		return c.callAndEmit(http.MethodGet, wire.PathSettings, nil)
	}
	fs, request := newSettingsFlags()
	if len(args) == 1 && args[0] == "help" {
		args = []string{"--help"}
	}
	if err := fs.Parse(args); err == flag.ErrHelp {
		printSettingsHelp(c.stdout, fs.FlagSet)
		return 0
	} else if err != nil {
		return c.emitFlagError(err)
	}
	req, err := request()
	if err != nil {
		return c.emitArgError(err.Error())
	}
	return postAndEmit(c, wire.PathSettings, req)
}

func newSettingsFlags() (*settingsFlags, func() (wire.SettingsRequest, error)) {
	fs := &settingsFlags{FlagSet: newQuietFlagSet("settings"), assign: make(map[string]func())}
	var req wire.SettingsRequest
	var role, host, hostPath *string
	var subagent wire.SubagentPolicyRequest
	var guardian wire.GuardianPolicyRequest
	fs.optionalString(&role, "role", "仅调整一条角色或类型规则")
	fs.BoolVar(&subagent.Remove, "remove-rule", false, "删除指定角色规则")
	fs.optionalString(&req.Language, "language", "界面语言（"+strings.Join(model.StudioLanguages(), "、")+"）")
	fs.optionalString(&req.TitleModel, "title-model", "AI 起名模型；空字符串恢复默认")
	fs.optionalString(&req.HUDOptimizeModel, "hud-model", "提示词优化模型")
	fs.optionalString(&subagent.Mode, "subagent-mode", "official_default | inherit | custom")
	fs.optionalString(&subagent.ModelID, "subagent-model", "子代理自定义模型")
	fs.optionalString(&guardian.Mode, "guardian-mode", "official_default | inherit | custom")
	fs.optionalString(&guardian.ModelID, "guardian-model", "工具审查自定义模型")
	fs.optionalString(&host, "host", "要设置安装路径的宿主")
	fs.optionalString(&hostPath, "host-path", "宿主安装路径")
	clearHost := fs.Bool("clear-host-path", false, "清除宿主自定义路径")
	fs.optionalString(&req.CatalogHost, "catalog-host", "官方目录宿主")
	fs.optionalString(&req.CatalogAccount, "catalog-account", "官方目录账号")
	fs.BoolVar(&req.ClearCatalogAccount, "clear-catalog-account", false, "官方目录跟随宿主当前账号")
	applyGeneral := bindGeneralSettingsFlags(fs, &req)
	applyDesktop := bindDesktopPrefFlags(fs)
	return fs, func() (wire.SettingsRequest, error) {
		fs.Visit(func(f *flag.Flag) {
			if set := fs.assign[f.Name]; set != nil {
				set()
			}
		})
		if fs.NArg() != 0 || subagent.Remove && role == nil || role != nil && strings.TrimSpace(*role) == "" {
			return wire.SettingsRequest{}, fmt.Errorf("请核对设置参数，指定角色时使用 --role research 或 --role type:名称")
		}
		if role != nil || subagent.Mode != nil || subagent.ModelID != nil {
			subagent.Role = model.StringOrEmpty(role)
			req.Subagent = &subagent
		}
		if guardian.Mode != nil || guardian.ModelID != nil {
			req.Guardian = &guardian
		}
		applyGeneral(model.StringOrEmpty(host))
		if hostPath != nil || *clearHost || (host != nil && req.HostLaunchArgs == nil && req.HostLaunchExclusions == nil) {
			req.HostPath = &wire.HostPathRequest{Host: model.StringOrEmpty(host), Path: model.StringOrEmpty(hostPath), Clear: *clearHost}
		}
		applyDesktop(&req)
		return req, nil
	}
}

func (fs *settingsFlags) optionalBool(dst **bool, name, usage string) {
	v := fs.Bool(name, false, usage)
	fs.assign[name] = func() { *dst = v }
}

func (fs *settingsFlags) optionalString(dst **string, name, usage string) {
	v := fs.String(name, "", usage)
	fs.assign[name] = func() { *dst = v }
}

func (fs *settingsFlags) optionalInt(dst **int, name, usage string) {
	v := fs.Int(name, 0, usage)
	fs.assign[name] = func() { *dst = v }
}

func bindGeneralSettingsFlags(fs *settingsFlags, req *wire.SettingsRequest) func(host string) {
	var tray model.ControlTraySettingsInput
	var hostLaunchArgs, hostExclusions, sidebarOrder *string
	fs.optionalString(&req.Preset, "preset", "应用预设 light | saver | default")
	fs.optionalBool(&req.ReduceMotion, "reduce-motion", "减少界面动效")
	fs.optionalBool(&req.DesktopNotificationsEnabled, "notifications", "允许桌面通知")
	fs.optionalBool(&req.AutoCheckUpdate, "auto-check-update", "自动检查更新")
	fs.optionalBool(&req.AutoDownloadUpdate, "auto-download-update", "自动下载更新")
	fs.optionalBool(&req.DeveloperMode, "developer-mode", "启用开发者模式")
	fs.optionalBool(&req.LightweightMode, "lightweight-mode", "启用轻量模式")
	fs.optionalString(&req.GraphicsRenderMode, "graphics-render-mode", "渲染模式 auto | software | no_partial（仅 Windows 支持 no_partial）")
	fs.optionalInt(&req.SessionAutoRefreshSeconds, "session-refresh", "会话自动刷新间隔（0 到 3600 秒，0 关闭）")
	fs.optionalBool(&req.ActivityAutoScroll, "activity-auto-scroll", "活动日志自动滚动")
	fs.optionalBool(&req.CollectNonChatLogs, "collect-non-chat", "收集非对话请求日志")
	fs.optionalBool(&req.ActivityPersistenceEnabled, "activity-persistence", "将活动日志保存到磁盘")
	fs.optionalInt(&req.ActivityRetentionDays, "activity-retention", "活动日志保留天数（1 到 30）")
	fs.optionalBool(&req.CommunityQuotaBenchmarkShareEnabled, "community-share", "参与社区额度基准分享")
	fs.optionalBool(&req.HostLaunchProxyEnvEnabled, "host-proxy-env", "向宿主启动环境注入代理变量")
	fs.optionalString(&req.CustomPricingPath, "custom-pricing-path", "自定义费率文件绝对路径，空字符串恢复默认")
	fs.optionalString(&req.GlobalShowWindowShortcut, "window-shortcut", "显示主窗口的全局快捷键")
	fs.optionalString(&req.GlobalToggleTrayShortcut, "tray-shortcut", "切换托盘浮窗的全局快捷键")
	fs.BoolVar(&req.RetryGlobalShortcuts, "retry-shortcuts", false, "重试注册全局快捷键")
	fs.optionalBool(&tray.ShowOnlyIcon, "tray-icon-only", "托盘仅显示图标")
	fs.optionalString(&tray.Style, "tray-style", "托盘样式 compact | labeled")
	fs.optionalBool(&tray.ShowActiveSessions, "tray-sessions", "托盘显示活跃会话数")
	fs.optionalBool(&tray.ShowAvgDuration, "tray-duration", "托盘显示请求耗时")
	fs.optionalBool(&tray.ShowTPS, "tray-tps", "托盘显示生成速度")
	fs.optionalBool(&tray.ShowLatestModel, "tray-model", "托盘显示模型")
	fs.optionalString(&hostLaunchArgs, "host-launch-args", "与 --host 一起指定宿主启动参数")
	clearHostArgs := fs.Bool("clear-host-launch-args", false, "清除 --host 指定宿主的自定义启动参数")
	fs.optionalString(&hostExclusions, "host-exclude-injections", "与 --host 一起指定要排除的注入项，逗号分隔")
	fs.optionalString(&sidebarOrder, "sidebar-order", "按逗号分隔的入口 ID 设置侧栏顺序")
	fs.optionalBool(&req.PinAccountManager, "pin-account-manager", "在侧栏固定账号管理")
	return func(host string) {
		if tray != (model.ControlTraySettingsInput{}) {
			req.Tray = &tray
		}
		if hostLaunchArgs != nil || *clearHostArgs {
			req.HostLaunchArgs = &model.ControlHostLaunchArgsInput{Host: host, Args: model.StringOrEmpty(hostLaunchArgs), Clear: *clearHostArgs}
		}
		if hostExclusions != nil {
			req.HostLaunchExclusions = &model.ControlHostLaunchExclusionsInput{Host: host, Excluded: wire.SplitComma(*hostExclusions)}
		}
		if sidebarOrder != nil {
			req.SidebarOrder = new(wire.SplitComma(*sidebarOrder))
		}
	}
}

func bindDesktopPrefFlags(fs *settingsFlags) func(*wire.SettingsRequest) {
	var dp wire.DesktopPreferencesPatch
	var card wire.AccountCardViewPatch
	fs.optionalBool(&dp.RefreshBatchCheckAvailability, "refresh-batch-availability", "批量刷新额度时默认检查账号可用性")
	fs.optionalBool(&dp.RefreshSingleCheckAvailability, "refresh-single-availability", "单个刷新额度时默认检查账号可用性")
	fs.optionalString(&dp.ActivityListMode, "activity-list-mode", "活动列表模式 cluster | timeline")
	fs.optionalString(&dp.OverviewListMode, "overview-list-mode", "总览列表模式 cluster | timeline")
	fs.optionalBool(&dp.ThemePreviewAutoplay, "theme-preview-autoplay", "自动播放主题预览")
	fs.optionalString(&card.Density, "card-density", "账号卡片密度 standard | compact")
	fs.optionalString(&card.QuotaStyle, "card-quota-style", "额度样式 ring | bar")
	fs.optionalString(&card.ResetTime, "card-reset-time", "额度重置时间 countdown | full | hidden")
	fs.optionalString(&card.FeatureModels, "card-feature-models", "特性模型显示方式 summary | all | hidden")
	fs.optionalString(&card.NoteMode, "card-note-mode", "备注显示方式 filled | always | hidden")
	fs.optionalBool(&card.ShowTierBadge, "card-show-tier", "显示套餐标识")
	fs.optionalBool(&card.ShowRuntimeRow, "card-show-runtime", "显示运行状态")
	fs.optionalBool(&card.ShowCustomTags, "card-show-tags", "显示自定义标签")
	fs.optionalBool(&card.ShowProxy, "card-show-proxy", "显示账号代理")
	fs.optionalBool(&card.ShowBankedReset, "card-show-banked", "显示可用重置次数")
	fs.optionalBool(&card.ShowSyncTime, "card-show-sync-time", "显示同步时间")
	fs.optionalBool(&card.ShowDiagnostics, "card-show-diagnostics", "显示诊断信息")
	return func(req *wire.SettingsRequest) {
		if card != (wire.AccountCardViewPatch{}) {
			dp.CardView = &card
		}
		if dp != (wire.DesktopPreferencesPatch{}) {
			req.DesktopPreferences = &dp
		}
	}
}
