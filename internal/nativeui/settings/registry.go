package settings

import (
	"cmp"
	"runtime"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type settingEntry struct {
	id, domain, key      string
	tab                  int
	title, desc          string
	defaultText, current string
	modified, overview   bool
	accentOK             bool
	openAction           func()
	reset                func()
}

func activeRoleRules(rules []model.SubagentRoleRule) []model.SubagentRoleRule {
	var out []model.SubagentRoleRule
	for _, r := range rules {
		if r.Enabled {
			out = append(out, r)
		}
	}
	return out
}

func effectiveRetentionDays(days int) int {
	if days <= 0 {
		return 7
	}
	return days
}

func (e *editor) entries() []settingEntry {
	c := e.preview()
	if c == nil {
		return nil
	}
	var out []settingEntry
	out = append(out, e.workspaceEntries(c)...)
	out = append(out, e.aiEntries(c)...)
	out = append(out, e.networkEntries(c)...)
	out = append(out, e.dataEntries(c)...)
	out = append(out, e.systemEntries(c)...)
	return out
}

func (e *editor) trayEntry(c *model.AppConfig) settingEntry {
	trayCfg := model.NormalizeTrayTitleConfig(c.TrayConfig)
	traySummary := e.T("settingsTrayStyleCompact")
	if trayCfg.ShowOnlyIcon {
		traySummary = e.T("settingsTrayOnlyIcon")
	} else if trayCfg.Style == model.TrayTitleStyleLabeled {
		traySummary = e.T("settingsTrayStyleLabeled")
	}
	trayMod := trayCfg.ShowOnlyIcon || trayCfg.Style != model.TrayTitleStyleCompact || !trayCfg.ShowActiveSessions ||
		trayCfg.ShowAvgDuration || trayCfg.ShowTPS || trayCfg.ShowLatestModel
	return settingEntry{
		id: "tray", domain: "workspace", key: "workspace.tray", tab: generalTab,
		title: e.T("settingsTrayCardTitle"), desc: e.T("settingsTrayPreviewDesc"),
		defaultText: e.T("settingsTrayStyleCompact"), current: traySummary, modified: trayMod, overview: true,
		reset: func() {
			def := model.TrayTitleConfig{ShowActiveSessions: true, Style: model.TrayTitleStyleCompact}
			e.submit(field(c, func(x *model.AppConfig) *model.TrayTitleConfig { return &x.TrayConfig }, def))
		},
	}
}

func (e *editor) workspaceEntries(c *model.AppConfig) []settingEntry {
	sec := c.SessionAutoRefreshSeconds
	if sec < 0 {
		sec = 60
	}
	refreshVal := e.T("settingsSessionAutoRefreshOff")
	if sec > 0 {
		refreshVal = e.T("sessionsAutoRefreshSeconds", "seconds", strconv.Itoa(sec))
	}
	onOff := func(on bool) string {
		if on {
			return e.T("hostReadyLabel")
		}
		return e.T("settingsSessionAutoRefreshOff")
	}
	entries := []settingEntry{
		{
			id: "lightweight", domain: "workspace", key: "workspace.lightweight_mode", tab: generalTab,
			title: e.T("settingsLightweightModeTitle"), desc: e.T("settingsLightweightModeDesc"),
			defaultText: onOff(false), current: onOff(c.LightweightMode), modified: c.LightweightMode, overview: true,
			reset: func() { e.submit(field(c, func(x *model.AppConfig) *bool { return &x.LightweightMode }, false)) },
		},
	}
	if runtime.GOOS == "darwin" {
		entries = append(entries, e.trayEntry(c))
	}
	return append(entries, []settingEntry{
		{
			id: "windowShortcut", domain: "workspace", key: "workspace.global_show_window_shortcut", tab: generalTab,
			title: e.T("settingsGlobalShortcutWindowTitle"), desc: e.T("settingsGlobalShortcutWindowDesc"),
			defaultText: e.T("settingsSessionAutoRefreshOff"), current: cmp.Or(formatShortcutText(c.GlobalShowWindowShortcut), e.T("settingsSessionAutoRefreshOff")),
			modified: c.GlobalShowWindowShortcut != "", overview: true,
			reset: func() {
				e.submit(field(c, func(x *model.AppConfig) *string { return &x.GlobalShowWindowShortcut }, ""))
			},
		},
		{
			id: "trayShortcut", domain: "workspace", key: "workspace.global_toggle_tray_shortcut", tab: generalTab,
			title: e.T("settingsGlobalShortcutTrayTitle"), desc: e.T("settingsGlobalShortcutTrayDesc"),
			defaultText: e.T("settingsSessionAutoRefreshOff"), current: cmp.Or(formatShortcutText(c.GlobalToggleTrayShortcut), e.T("settingsSessionAutoRefreshOff")),
			modified: c.GlobalToggleTrayShortcut != "", overview: true,
			reset: func() {
				e.submit(field(c, func(x *model.AppConfig) *string { return &x.GlobalToggleTrayShortcut }, ""))
			},
		},
		{
			id: "language", domain: "workspace", key: "workspace.language", tab: generalTab,
			title: e.T("settingsLanguage"), desc: e.T("settingsLanguageDescription"),
			current: languageLabel(model.ResolveStudioDefaultLanguage(c.Language)), overview: true,
		},
		{
			id: "refresh", domain: "workspace", key: "workspace.session_refresh_s", tab: generalTab,
			title: e.T("settingsSessionAutoRefreshTitle"), desc: e.T("settingsSessionAutoRefreshDesc"),
			defaultText: e.T("sessionsAutoRefreshSeconds", "seconds", "60"), current: refreshVal, modified: sec != 60, overview: true,
			reset: func() { e.submit(field(c, func(x *model.AppConfig) *int { return &x.SessionAutoRefreshSeconds }, 60)) },
		},
		{
			id: "motion", domain: "workspace", key: "workspace.reduce_motion", tab: generalTab,
			title: e.T("settingsReduceMotion"), desc: e.T("settingsReduceMotionDescription"),
			defaultText: onOff(false), current: onOff(c.ReduceMotion), modified: c.ReduceMotion,
			reset: func() { e.submit(field(c, func(x *model.AppConfig) *bool { return &x.ReduceMotion }, false)) },
		},
		{
			id: "graphics", domain: "workspace", key: "workspace.graphics_render_mode", tab: generalTab,
			title: e.T("settingsGraphicsRenderTitle"), desc: e.T("settingsGraphicsRenderDesc"),
			defaultText: e.graphicsRenderLabel(model.GraphicsRenderModeAuto), current: e.graphicsRenderLabel(c.EffectiveGraphicsRenderMode()),
			modified: c.EffectiveGraphicsRenderMode() != model.GraphicsRenderModeAuto,
			reset: func() {
				d := graphicsRenderChange(c, model.GraphicsRenderModeAuto)
				d.done = func() { e.Toast(e.T("settingsGraphicsRenderSavedRestart")) }
				e.submit(d)
			},
		},
		{
			id: "notifications", domain: "workspace", key: "workspace.desktop_notifications", tab: generalTab,
			title: e.T("settingsDesktopNotifications"), desc: e.T("settingsDesktopNotificationsDesc"),
			defaultText: onOff(true), current: onOff(c.DesktopNotificationsEnabled), modified: !c.DesktopNotificationsEnabled,
			reset: func() {
				e.submit(field(c, func(x *model.AppConfig) *bool { return &x.DesktopNotificationsEnabled }, true))
			},
		},
	}...)
}

func (e *editor) aiEntries(c *model.AppConfig) []settingEntry {
	active := activeRoleRules(c.SubagentModelPolicy.RoleRules)
	roles, types := 0, 0
	for _, r := range active {
		if strings.HasPrefix(model.NormalizeSubagentRuleMatch(r.Match), "type:") {
			types++
		} else {
			roles++
		}
	}
	ruleVal := e.T("settingsRulesAllFallback")
	if len(active) > 0 {
		ruleVal = e.T("settingsRulesActiveSummary", "roles", strconv.Itoa(roles), "types", strconv.Itoa(types))
	}
	subVal := e.policySummary(c.SubagentModelPolicy.Mode, c.SubagentModelPolicy.ModelID)
	guardVal := e.policySummary(c.PolicyGuardianModelPolicy.Mode, c.PolicyGuardianModelPolicy.ModelID)
	return []settingEntry{
		{
			id: "subagent", domain: "ai", key: "ai.subagent.mode", tab: routingTab,
			title: e.T("settingsSubagentModel"), desc: e.T("settingsSubagentModeDesc"),
			defaultText: e.T("settingsSubagentModeOfficialDefault"), current: subVal,
			modified: c.SubagentModelPolicy.Mode != "" && c.SubagentModelPolicy.Mode != model.SubagentModelModeOfficialDefault, overview: true,
			reset: func() {
				before := policyRead(c, false)
				e.submit(policyChange(false, before, model.PolicyGuardianModelPolicy{Mode: model.SubagentModelModeOfficialDefault}))
			},
		},
		{
			id: "subagentRules", domain: "ai", key: "ai.subagent.role_rules", tab: routingTab,
			title: e.T("settingsSubagentRoleRulesTitle"), desc: e.T("settingsSubagentRoleRulesDesc"),
			defaultText: e.T("settingsRulesAllFallback"), current: ruleVal,
			modified: len(active) > 0, overview: true,
			openAction: func() { e.locateTab(routingTab, "subagentRules"); e.rulesOpen.Set(true) },
			reset:      func() { e.submit(clearRoleRules(c.SubagentModelPolicy.RoleRules)) },
		},
		{
			id: "guardian", domain: "ai", key: "ai.policy_guardian", tab: routingTab,
			title: e.T("settingsPolicyGuardianCardTitle"), desc: e.T("settingsPolicyGuardianModeDesc"),
			defaultText: e.T("settingsSubagentModeOfficialDefault"), current: guardVal,
			modified: c.PolicyGuardianModelPolicy.Mode != "" && c.PolicyGuardianModelPolicy.Mode != model.SubagentModelModeOfficialDefault, overview: true,
			reset: func() {
				before := policyRead(c, true)
				e.submit(policyChange(true, before, model.PolicyGuardianModelPolicy{Mode: model.SubagentModelModeOfficialDefault}))
			},
		},
	}
}

func (e *editor) networkEntries(c *model.AppConfig) []settingEntry {
	mode := cmp.Or(c.OutboundProxy.Mode, model.OutboundProxyModeAuto)
	modeLabel := e.T("settingsOutboundAuto")
	switch mode {
	case model.OutboundProxyModeDirect:
		modeLabel = e.T("settingsOutboundDirect")
	case model.OutboundProxyModeSystem:
		modeLabel = e.T("settingsOutboundSystem")
	case model.OutboundProxyModeManual:
		modeLabel = e.T("settingsOutboundManual")
	}
	port := c.EffectiveGoProxyPort()
	portText := model.LoopbackAddress(port)
	if e.Private {
		portText = "127.0.0.1:•••"
	}
	netStatus := e.T("settingsNetworkDiagTitle")
	netOK := false
	if e.Network != nil {
		if cur := e.Network.Get(); cur != nil && cur.Status == model.CurrentNetworkAvailable {
			netStatus = e.T("sidebarNetworkStatusAvailable")
			if cur.AntigravityLatencyMs > 0 {
				netStatus += " · " + strconv.FormatInt(cur.AntigravityLatencyMs, 10) + " ms"
			}
			netOK = true
		}
	}
	forward := c.IsHostLaunchProxyEnvEnabled()
	fwdVal := e.T("hostReadyLabel")
	if !forward {
		fwdVal = e.T("settingsSessionAutoRefreshOff")
	}
	return []settingEntry{
		{
			id: "networkDiag", domain: "network", key: "network.health", tab: networkTab,
			title: e.T("settingsNetworkDiagTitle"), desc: e.T("settingsNetworkDiagSubtitle"),
			current: netStatus, accentOK: netOK, overview: true,
		},
		{
			id: "outbound", domain: "network", key: "network.outbound_proxy", tab: networkTab,
			title: e.T("settingsOutboundCardTitle"), desc: e.T("settingsOutboundFallbackDescription"),
			defaultText: e.T("settingsOutboundAuto"), current: modeLabel,
			modified: mode != model.OutboundProxyModeAuto, overview: true,
			reset: func() {
				e.submit(field(e.preview(), func(cfg *model.AppConfig) *model.OutboundProxyConfig { return &cfg.OutboundProxy }, model.OutboundProxyConfig{
					Mode: model.OutboundProxyModeAuto, Protocol: model.OutboundProxyProtocolHTTP, FallbackToDirect: true,
				}))
			},
		},
		{
			id: "hostForward", domain: "network", key: "network.host_launch_proxy_env", tab: networkTab,
			title: e.T("settingsHostLaunchProxyEnvTitle"), desc: e.T("settingsHostLaunchProxyEnvDesc"),
			defaultText: e.T("hostReadyLabel"), current: fwdVal,
			modified: !forward, overview: true,
			reset: func() {
				e.submit(field(e.preview(), func(cfg *model.AppConfig) **bool { return &cfg.HostLaunchProxyEnvEnabled }, new(true)))
			},
		},
		{
			id: "port", domain: "network", key: "network.gateway_port", tab: networkTab,
			title: e.T("settingsPort"), desc: e.T("settingsPortDescription"),
			defaultText: model.LoopbackAddress(model.DefaultGoProxyPort), current: portText,
			modified: port != model.DefaultGoProxyPort, overview: true,
		},
	}
}

func (e *editor) dataEntries(c *model.AppConfig) []settingEntry {
	days := effectiveRetentionDays(c.ActivityRetentionDays)
	logVal := e.T("settingsSessionAutoRefreshOff")
	if c.ActivityPersistenceEnabled {
		logVal = e.T("formatCountdownDays", "days", strconv.Itoa(days)) + " · " + dbSizeText(e.dbSize.Get())
	}
	logMod := !c.ActivityPersistenceEnabled || days != 7
	nonChatVal := e.T("settingsSessionAutoRefreshOff")
	if c.CollectNonChatLogs {
		nonChatVal = e.T("hostReadyLabel")
	}
	pathVal := strings.TrimSpace(stringValue(c.CustomPricingPath))
	pathDisplay := e.T("commonNotSet")
	if pathVal != "" {
		if e.Private {
			pathDisplay = e.T("privacyModeOn")
		} else {
			pathDisplay = pathVal
		}
	}
	return []settingEntry{
		{
			id: "logs", domain: "data", key: "data.activity_persistence", tab: dataTab,
			title: e.T("settingsActivityPersistenceTitle"), desc: e.T("settingsActivityPersistenceDesc"),
			defaultText: e.T("formatCountdownDays", "days", "7"), current: logVal, modified: logMod, overview: true,
			reset: func() {
				e.submit(combine(
					field(c, func(x *model.AppConfig) *bool { return &x.ActivityPersistenceEnabled }, true),
					field(c, func(x *model.AppConfig) *int { return &x.ActivityRetentionDays }, 7),
				))
			},
		},
		{
			id: "nonChat", domain: "data", key: "data.collect_non_chat_logs", tab: dataTab,
			title: e.T("settingsCollectNonChatLogs"), desc: e.T("settingsCollectNonChatLogsDesc"),
			defaultText: e.T("settingsSessionAutoRefreshOff"), current: nonChatVal, modified: c.CollectNonChatLogs, overview: true,
			reset: func() { e.submit(field(c, func(x *model.AppConfig) *bool { return &x.CollectNonChatLogs }, false)) },
		},
		{
			id: "pricingPath", domain: "data", key: "data.custom_pricing_path", tab: dataTab,
			title: e.T("settingsDataPricingTitle"), desc: e.T("settingsDataPricingDesc"),
			defaultText: e.T("commonNotSet"), current: pathDisplay, modified: pathVal != "", overview: true,
			reset: func() { e.savePath("") },
		},
	}
}

func (e *editor) systemEntries(c *model.AppConfig) []settingEntry {
	if !c.DeveloperMode {
		return nil
	}
	return []settingEntry{
		{
			id: "devMode", domain: "system", key: "system.developer_mode", tab: aboutTab,
			title: e.T("settingsDeveloperBadge"), desc: e.T("settingsDeveloperActiveHint"),
			defaultText: e.T("settingsSessionAutoRefreshOff"), current: e.T("settingsDeveloperActiveTitle"),
			modified: true,
			reset:    func() { e.submit(field(c, func(x *model.AppConfig) *bool { return &x.DeveloperMode }, false)) },
		},
	}
}

func (e *editor) policySummary(mode string, id *string) string {
	switch mode {
	case model.SubagentModelModeInherit:
		return e.T("settingsSubagentModeInherit")
	case model.SubagentModelModeCustom:
		v := stringValue(id)
		return cmp.Or(e.choices().routes.labels[v], e.Mask(v), e.T("settingsSubagentModeCustom"))
	default:
		return e.T("settingsSubagentModeOfficialDefault")
	}
}

func (e *editor) modifiedCount() int {
	n := 0
	for _, item := range e.entries() {
		if item.modified {
			n++
		}
	}
	return n
}

func (e *editor) domainModifiedCount(domain string) int {
	n := 0
	for _, item := range e.entries() {
		if item.domain == domain && item.modified {
			n++
		}
	}
	return n
}
