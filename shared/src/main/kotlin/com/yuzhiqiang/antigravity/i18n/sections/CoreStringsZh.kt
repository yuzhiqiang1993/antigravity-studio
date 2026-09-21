package com.yuzhiqiang.antigravity.i18n.sections

object CoreStringsZh : CoreStrings {
    override val appName = "Antigravity Studio"
    override val appSubtitle = "Antigravity 账号管理、本地代理与自定义模型工具"

    override val navOverview = "概览"
    override val navAccounts = "账号"
    override val navModels = "模型"
    override val navSessions = "会话"
    override val navActivity = "日志"
    override val navSettings = "设置"
    override val sidebarCollapse = "折叠侧边栏"
    override val sidebarExpand = "展开侧边栏"

    override val accountsSubtitle = "集中管理多个 Google 账号，实时监控配额余量并支持无缝一键切换"
    override val accountsAddAccount = "添加账号"
    override val accountsCopyToken = "复制凭据"
    override val accountsEmptyState = "暂无托管账号"
    override val accountsEmptyDesc = "点击右上角「添加账号」以登录 Google 账号或导入 Refresh Token"
    override val accountsAddDialogTitle = "添加 Google 账号"
    override val accountsAddDialogBrowserDesc = "将在系统默认浏览器中打开 Google 授权页面，授权后自动返回并录入。"
    override val accountsWaitingBrowserAuth = "正在等待浏览器授权回调..."
    override val accountsAuthSuccess = "账号授权成功！"
    override val accountsAuthFailed = "账号授权失败"
    override val accountsCopiedEmail = "已复制账号邮箱"
    override fun accountsEmailTooltip(email: String) = "账号邮箱: $email (点击复制)"
    override val accountsBadgeSuspended = "挂起"
    override val accountsBadgeHostSuspendedTooltip = "主号额度不足，当前由备用账号接力服务"
    override val accountsBadgeStandbyReady = "待命"
    override val accountsBadgeDisabled = "未开启"
    override val accountsBadgeRelayServing = "接力中"
    override val accountsBadgeRoundRobinPool = "均衡池"
    override val accountsBadgeRoundRobinPoolTooltip = "负载均衡成员，参与请求轮流分发"
    override fun accountsBadgeSessionBound(count: Int) = "$count 个会话"
    override fun accountsBadgeSessionBoundTooltip(count: Int) = "当前已绑定 $count 个会话"
    override val accountsBadgeStandbyIdle = "待分配"
    override val accountsBadgeStandbyIdleTooltip = "会话隔离候选账号，待命中"
    override val accountsRelaySwitchToHost = "切回主账号"
    override val accountsRelayConfigSaved = "调度配置已保存"
    override val accountsRelayAutomaticRestored = "已切回主账号，后续额度不足时仍会自动切换备用账号"
    override fun accountsRelayNotice(from: String, to: String, reason: String) = "$from $reason，已自动切换至 $to 接力服务。"
    override fun accountsRoundRobinNotice(from: String, to: String, reason: String) = "账号 $from 遇到限流($reason)，已切换至 $to 继续服务。"
    override fun accountsStickyNotice(from: String, to: String, reason: String) = "会话绑定账号 $from 遇到限流($reason)，已自动切换至 $to 继续服务。"
    override fun accountsRelayReasonThreshold(threshold: Int) = if (threshold <= 0) "模型配额已耗尽" else "模型配额达到接力阈值（≤$threshold%）"
    override val accountsRelayReasonRateLimit = "遇到限流（429）"
    override val accountsRelayReasonAuth = "凭据刷新失败"
    override val accountsRelayReasonForbidden = "权限受限（403）"
    override val accountsRelayTokenRefreshed = "凭据已刷新，正在重试请求"
    override val accountsClaudeScreeningTitle = "Claude 可用性检测"
    override val accountsClaudeScreeningDesc = "检测账号池对 Claude 模型的可用情况，自动标记健康状态。"
    override val accountsClaudeScreeningStart = "开始检测"
    override val accountsClaudeScreeningStop = "停止检测"
    override val accountsClaudeScreeningRounds = "检测轮数"
    override val accountsClaudeScreeningModels = "检测模型"
    override val accountsClaudeScreeningSelectAtLeastOneModel = "请至少选择一个检测模型"
    override fun accountsClaudeScreeningSuccessCount(passed: Int, failed: Int) = "$passed 个可用，${failed} 个异常"
    override val accountsClaudeScreeningApply = "保存检测结果"
    override fun accountsClaudeScreeningStatusTesting(current: Int, total: Int) = "检测中 ($current/$total)"
    override val accountsClaudeScreeningStatusSuccess = "稳定可用"
    override val accountsClaudeScreeningStatusFailed = "不可用"
    override val accountsClaudeStatusAvailable = "可用"
    override val accountsClaudeStatusRestricted = "受限"
    override val accountsClaudeStatusUntested = "未检测"
    override val accountsProxyConfigTitle = "专属网络代理"
    override val accountsProxyConfigDesc = "为该账号配置独立的出网代理"
    override val accountsProxyInheritGlobal = "跟随全局网络代理 (默认)"
    override val accountsProxyCustomDedicated = "配置独立专属代理"
    override val accountsProxyProtocol = "代理协议"
    override val accountsProxyHost = "代理主机 / IP"
    override val accountsProxyPort = "代理端口"
    override val accountsProxyUsername = "用户名 (选填)"
    override val accountsProxyPassword = "密码 (选填)"
    override val accountsProxyTestBtn = "测试代理连通性"
    override val accountsProxyTesting = "正在测试代理..."
    override val accountsProxyTestSuccess = "代理连接正常"
    override fun accountsProxyTestFailed(reason: String) = "代理连接失败: $reason"
    override val relayDialogTitle = "账号池调度设置"
    override val relayDialogSubtitle = "支持主备接力、负载均衡与会话隔离等多种策略，仅对走 Studio 本地代理的请求生效。"
    override val relayDialogThresholdLabel = "触发接力阈值"
    override val relayDialogRecommendedSuffix = "(系统推荐)"
    override val relayDialogCandidateMinLabel = "备用准入门槛"
    override val relayDialogCandidateMinLabelForPool = "最低可用额度"
    override val relayDialogAllowedAccountsLabel = "参与调度的备用账号："
    override val relayDialogResetDefault = "恢复默认设置"

    // Account Pool Relay Config Dialog Refactoring (G1 - G7)
    override val relayDialogMasterSwitchLabel = "自动调度总开关"
    override val relayDialogStatusEnabled = "待命中"
    override val relayDialogStatusDisabled = "未开启"
    override val relayDialogStatusRelaying = "接力服务中"
    override val relayDialogHostSectionTitle = "宿主环境主账号"
    override val relayDialogHostSectionSubtitle = "IDE / App 活跃登录账号，根据所选策略参与调度与协同分发。"
    override val relayDialogHostStatusDirect = "直接代理服务中"
    override val relayDialogHostStatusRelayed = "已接力代跑中"
    override val relayDialogHostEmpty = "未检测到活跃的宿主主账号"
    override val relayDialogHostRoleIde = "IDE 登录"
    override val relayDialogHostRoleAppCli = "App & CLI 登录"
    override val relayDialogHostRoleDual = "IDE & App & CLI 登录"
    override val relayDialogHostRoleDefault = "系统主账号"
    override val relayDialogHostBadge = "宿主主号"
    override val relayDialogStrategyLabel = "调度策略"
    override val relayDialogStrategyFailover = "主备接力"
    override val relayDialogStrategySticky = "会话隔离"
    override val relayDialogStrategyRoundRobin = "负载均衡"
    override val relayDialogStrategyFailoverTooltip = "优先使用主账号；遇到限流或额度用尽时自动切换备用账号，主账号恢复后再切回"
    override val relayDialogStrategyStickyTooltip = "为每个项目或会话分配独立账号并保持绑定，多任务并行不打架"
    override val relayDialogStrategyRoundRobinTooltip = "请求在健康账号之间轮流分发，均匀分摊配额，减少触发限流"
    override val relayDialogStrategyFailoverDesc = "优先使用主账号，额度不足时自动切到备用账号"
    override val relayDialogStrategyStickyDesc = "每个会话绑定独立账号，互不冲突"
    override val relayDialogStrategyRoundRobinDesc = "请求在健康账号之间轮流分发，均匀分摊压力"
    override val relayDialogNotifyLabel = "换号桌面通知"
    override val relayDialogNotifyDesc = "发生账号接力或切号时，弹出桌面通知提醒"
    override val relayDialogCandidateSectionTitle = "账号池"
    override fun relayDialogCandidateCount(selected: Int, total: Int) = "已选 $selected / $total 个账号"
    override val relayDialogSelectAll = "全选"
    override val relayDialogDeselectAll = "全不选"
    override val relayDialogFilterClaudeAvailable = "Claude 稳定可用"
    override val relayDialogFilterClaudeAvailableTooltip = "仅筛选通过检测、Claude 稳定可用的账号"
    override val relayDialogSearchPlaceholder = "搜索邮箱或备注..."
    override val relayDialogCandidateEmptySearch = "未找到匹配的账号"
    override val relayDialogCandidateEmptyList = "暂无可调度的备用账号（宿主账号已在独立运行）"
    override val relayDialogEmptyClaudeAvailable = "未找到 Claude 稳定可用的账号"
    override val relayDialogEmptyCandidateWarning = "未选择任何账号，调度策略将无法生效"
    override val relayDialogStandbyPrimary = "待命备用"
    override val relayDialogStandbySecondary = "待命次选"
    override val relayDialogStandbyNormal = "待命"
    override val relayDialogPoolMember = "均衡成员"
    override val relayDialogSessionCandidate = "会话候选"
    override val relayDialogStandbyLowQuota = "已耗尽"
    override val relayDialogStandbyInvalidToken = "凭据失效"
    override val relayDialogStandbyExcluded = "未启用"

    // Tray Dynamic Status
    override fun trayTooltipRelaying(servingEmail: String, hostEmail: String) = "Antigravity Studio - ⚡️ 正在接力: 由 $servingEmail 服务 (主号: $hostEmail)"
    override fun trayTooltipRoundRobin(servingEmail: String, totalAccounts: Int) = "Antigravity Studio - 🔄 负载均衡: 当前出口 $servingEmail (全池共 $totalAccounts 个账号)"
    override fun trayTooltipSticky(servingEmail: String, hostEmail: String) =
        if (servingEmail == hostEmail || hostEmail == "--") "Antigravity Studio - 🔗 会话隔离: 当前响应 $servingEmail"
        else "Antigravity Studio - 🔗 会话隔离: 当前响应 $servingEmail (主号: $hostEmail)"
    override fun trayTooltipNormal(hostEmail: String) = "Antigravity Studio - 代理正常: $hostEmail"

    // Aggregate Capacity Pool & Relay Runway
    override val accountsAggregatePoolTitle = "账号池调度"
    override val accountsRelayTooltip = "账号池调度：支持主备接力（额度不足自动换号）、负载均衡（请求按序平摊）与会话隔离（多会话独立用号），避免写代码时配额中断。"
    override val accountsRelayDisabledGuide = "支持主备接力、负载均衡与会话隔离，保持编码不中断"
    override fun accountsRelayDetectAccounts(count: Int) = "检测到 $count 个账号"
    override val accountsRelayEnabledNotice = "已开启账号池调度"
    override val accountsRelayDisabledNotice = "已停用账号池调度"
    override val accountsRelayConfigureBtn = "调度配置"
    override val accountsRelayEnableBtn = "开启调度"
    override val accountsRelayDisableBtn = "停用调度"
    override fun relayDashboardThresholdChip(threshold: Int) = "触发阈值: 余量 ≤ $threshold%"
    override fun relayDashboardThresholdTooltip(threshold: Int) = "服务账号余量低于 $threshold% 时自动切换备用账号"
    override val accountsPipelineRolePrimaryStandby = "待命"

    // Multi-Strategy Dispatch Runway & Badges
    override val accountsPoolStrategyRelay = "主备接力"
    override val accountsPoolStrategyRoundRobin = "负载均衡"
    override val accountsPoolStrategySticky = "会话隔离"
    override val accountsPoolStatusRelayStandby = "主号正常"
    override val accountsPoolStatusRelaying = "备用账号服务中"
    override val accountsPoolStatusRoundRobin = "轮流分发中"
    override val accountsPoolStatusSticky = "会话绑定中"
    override val accountsPoolRunwayRoundRobinTag = "轮流服务 · 均匀分摊"
    override val accountsPoolRunwayStickyTag = "会话绑定 · 独立用号"
    override fun accountsPoolRunwayRoundRobinDesc(count: Int) = "共 $count 个健康账号协同服务"
    override fun accountsPoolRunwayStickyDesc(count: Int) = "共 $count 个账号参与会话隔离池"
    override fun accountsPoolStrategyTooltip(strategyName: String) = "当前调度策略：$strategyName (点击调整规则)"
    override val accountsPoolRoleActive = "活跃"

    override val overviewProxyCardTitle = "本地代理服务"
    override val overviewProxyRunning = "运行中"
    override val overviewProxyStopped = "已停止"
    override val overviewStartProxy = "启动代理"
    override val overviewStopProxy = "停止代理"
    override val overviewCopyAddress = "复制地址"
    override val overviewDiagnostics = "健康诊断"
    override val overviewCopiedProxyAddress = "已复制代理地址"

    override val hostIdeTitle = "Antigravity IDE"
    override val hostAppTitle = "Antigravity 2.0"
    override val hostCliTitle = "Antigravity CLI"
    override val hostExtensionTitle = "Antigravity for VS Code"

    override val hostStatusActive = "已接入"
    override val hostStatusInactive = "官方直连"
    override val hostStatusNotInstalled = "未安装"
    override val hostStatusInstalled = "已安装"
    override val hostStatusRunning = "运行中"
    override val hostStatusNeedsUpdate = "配置待更新"

    override val hostEnable = "接入代理"
    override val hostDisable = "恢复官方直连"
    override val hostLaunch = "打开"
    override val hostRestart = "重启"
    override val hostKill = "杀掉进程"
    override val hostUpdateAction = "更新配置"
    override val hostConfigurePath = "配置路径"
    override val hostForceReset = "重置为官方模式"
    override val hostProxyMode = "代理模式"
    override val hostQuitTooltip = "关闭进程"

    // Host Adaptive & Discovery
    override val hostDiscoverMoreTitle = "接入更多客户端"
    override val hostDiscoverMoreSubtitle = "支持 VS Code、JetBrains、桌面客户端与命令行"
    override val hostDiscoverMoreAction = "查看接入生态"
    override val hostAvailableCollapse = "收起未安装客户端"
    override fun hostAvailableExpand(count: Int) = "发现更多可用客户端 ($count)"
    override val hostOnboardingTitle = "欢迎使用 Antigravity Studio"
    override val hostOnboardingDesc = "尚未检测到本地已安装的 Antigravity 宿主环境。选择下方任意一种你熟悉的方式快速接入："
    override val hostDiscoveryDialogTitle = "Antigravity 宿主生态全景"
    override val hostDiscoveryDialogSubtitle = "统一驱动各端开发体验，自由接入你熟悉的 IDE 与开发工具"

    override val hostIdeRunning = "Antigravity IDE 正在运行"
    override val hostIdeReady = "Antigravity IDE 已安装"
    override val hostIdeNotDetected = "未检测到 Antigravity IDE 安装目录"
    override fun hostIdePendingUpdate(port: Int) = "代理端口已变更为 $port，需更新配置"
    override val hostIdeActiveDesc = "已接入本地代理，点击「打开」启动"
    override val hostIdeActiveRunningDesc = "正在通过本地代理运行"
    override val hostOfficialDirectDesc = "官方直连，未经过本地代理"

    override val ecosystemCockpitTitle = "推荐安装 Antigravity Cockpit 插件，在编辑器状态栏实时查看配额与切号"
    override val ecosystemCockpitSubtitle = "IDE 扩展插件，在底部状态栏直接显示账号余量与 Token 消耗，支持快捷切号，并与 Studio 保持同步。"
    override val ecosystemCockpitFeature1 = "状态栏实时额度"
    override val ecosystemCockpitFeature2 = "IDE 内快捷切号"
    override val ecosystemCockpitFeature3 = "与 Studio 本地协同"
    override val ecosystemCockpitOpenVsxBtn = "Open VSX 市场 ↗"
    override val ecosystemCockpitWebsiteBtn = "官方网站 ↗"

    override val hostAppRunning = "Antigravity 2.0 正在运行"
    override val hostAppReady = "Antigravity 2.0 已就绪"
    override val hostAppNotDetected = "未检测到 Antigravity 2.0"
    override fun hostAppPendingUpdate(port: Int) = "代理端口已变更为 $port，需更新配置"
    override val hostAppActiveDesc = "已接入代理，点击「打开」启动"
    override val hostAppActiveRunningDesc = "正在通过本地代理运行"
    override val hostAppOfficialDirectDesc = "官方直连，未经过本地代理"

    override val hostCliInstalledDesc = "Antigravity CLI 已就绪"
    override val hostCliNotDetected = "未检测到 Antigravity CLI"
    override fun hostCliPendingUpdate(port: Int) = "代理端口已变更为 $port，需更新配置"
    override val hostCliActiveDesc = "已接入代理，在终端运行 agy-studio 即可"
    override val hostCliOfficialDirectDesc = "官方直连，终端运行原有 agy 即可"
    override val hostCopyCliLaunchCommand = "复制启动命令"
    override val hostCliLaunchCommandCopied = "启动命令已复制，在终端运行 agy-studio 即可"
    override val hostCliLaunchCommandRequiresProxy = "请先启动本地代理，再复制启动命令"
    override val hostCliLaunchCommandRequiresIntegration = "请先点击「接入代理」，再复制启动命令"
 
    override val hostExtensionRunning = "Antigravity for VS Code 正在运行"
    override val hostExtensionReady = "Antigravity for VS Code 已就绪"
    override val hostExtensionNotDetected = "未检测到 Antigravity for VS Code"
    override fun hostExtensionPendingUpdate(port: Int) = "代理端口已变更为 $port，需更新配置"
    override val hostExtensionActiveDesc = "已接入代理，点击「打开」启动"
    override val hostExtensionActiveRunningDesc = "正在通过本地代理运行"
    override val hostExtensionOfficialDirectDesc = "官方直连，未经过本地代理"
    override val hostIdeSubtitle = "官方定制 IDE"
    override val hostAppSubtitle = "官方桌面客户端"
    override val hostCliSubtitle = "命令行终端工具"
    override val hostExtensionSubtitle = "VS Code 编辑器插件"

    override val hostIdeUpdateConfirmTitle = "更新 Antigravity IDE 代理配置"
    override fun hostIdeUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "本地代理端口已变更为 $port。更新配置后请重启 Antigravity IDE 生效，是否继续？"

    override fun hostIdeUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        "本地代理端口已变更为 $port。是否更新 Antigravity IDE 代理配置？"

    override val hostIdeEnableConfirmTitle = "接入 Antigravity IDE 代理"
    override val hostIdeEnableConfirmMessageRunning =
        "接入后 Antigravity IDE 请求将经由本地代理分发，当前运行中的实例需重启后生效，是否继续？"
    override val hostIdeEnableConfirmMessageStopped = "接入后 Antigravity IDE 请求将经由本地代理分发，下次打开时生效。是否继续？"
    override val hostIdeDisableConfirmTitle = "恢复 Antigravity IDE 官方直连"
    override val hostIdeDisableConfirmMessageRunning =
        "将清除代理配置并切回官方直连，当前运行中的实例需重启后生效，是否继续？"
    override val hostIdeDisableConfirmMessageStopped = "将清除代理配置，下次打开 Antigravity IDE 时切回官方直连。是否继续？"
    override val hostIdeUpdatedAndRestarted = "Antigravity IDE 代理配置已更新，请重启 IDE 生效"
    override val hostIdeEnabledAndRestarted = "已接入代理，请重启 Antigravity IDE 生效"
    override val hostIdeEnabledPendingStart = "已接入代理，下次打开 Antigravity IDE 生效"
    override val hostIdeConfigUpdatedRestartFailed = "配置已更新，但自动重启 Antigravity IDE 失败，请手动打开"
    override val hostIdeEnableFailed = "Antigravity IDE 代理配置失败"
    override val hostIdeRestoredAndRestarted = "已配置为官方直连，请重启 Antigravity IDE 生效"
    override val hostIdeRestored = "已恢复官方直连"
    override val hostIdeDisableFailed = "恢复官方直连失败"

    override val hostAppUpdateConfirmTitle = "更新 Antigravity 2.0 代理配置"
    override fun hostAppUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "代理端口已变更为 $port。更新配置后请重启 Antigravity 2.0 生效，是否继续？"

    override fun hostAppUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        hostAppUpdateConfirmMessageRunning(endpoint, port)

    override val hostAppEnableConfirmTitle = "接入 Antigravity 2.0 代理"
    override val hostAppEnableConfirmMessageRunning =
        "接入后 Antigravity 2.0 请求将经由本地代理分发，当前运行中的实例需重启后生效，是否继续？"
    override val hostAppEnableConfirmMessageStopped =
        "开启后，从 Studio 点击「打开」即可让 Antigravity 2.0 走代理，不影响系统其他程序。是否继续？"
    override val hostAppDisableConfirmTitle = "恢复 Antigravity 2.0 官方直连"
    override val hostAppDisableConfirmMessageRunning =
        "切回官方直连后，当前运行中的实例需重启后生效，是否继续？"
    override val hostAppDisableConfirmMessageStopped =
        "切回官方直连后，从 Studio 启动 Antigravity 2.0 将不再走代理。是否继续？"
    override val hostAppEnabledPendingStart = "Antigravity 2.0 代理已就绪，点击「打开」启动即可"
    override val hostAppEnabledRunning = "已接入代理，请重启 Antigravity 2.0 生效"
    override val hostAppEnableFailed = "Antigravity 2.0 代理配置失败"
    override val hostAppRestored = "已恢复官方直连"
    override val hostAppRestoredRunning = "已配置为官方直连，请重启 Antigravity 2.0 生效"
    override val hostAppDisableFailed = "恢复官方直连失败"
    override val hostAppNotInstalled = "未检测到 Antigravity 2.0 安装"

    override val hostCliUpdateConfirmTitle = "更新 Antigravity CLI 代理配置"
    override fun hostCliUpdateConfirmMessage(endpoint: String, port: Int) =
        "代理端口已变更为 $port。更新后在终端重新运行 agy-studio 即可生效。是否继续？"

    override val hostCliEnableConfirmTitle = "接入 Antigravity CLI 代理"
    override val hostCliEnableConfirmMessage =
        "开启后在终端运行 agy-studio 即可走代理；原有 agy 命令依然保持官方直连。是否继续？"
    override val hostCliDisableConfirmTitle = "恢复 Antigravity CLI 官方直连"
    override val hostCliDisableConfirmMessage =
        "将移除 agy-studio 代理配置，切回官方直连。是否继续？"
    override val hostCliEnabledNotice = "Antigravity CLI 代理已配置，复制命令后在终端运行即可"
    override val hostCliDisabledNotice = "Antigravity CLI 已恢复官方直连"
    override val hostCliEnableFailed = "Antigravity CLI 代理配置失败"
    override val hostCliDisableFailed = "恢复官方直连失败"
    override val hostCliNotInstalled = "未检测到 Antigravity CLI 安装"

    override val hostExtensionUpdateConfirmTitle = "更新 Antigravity for VS Code 代理配置"
    override fun hostExtensionUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "代理端口已变更为 $port。更新配置后请重启 Visual Studio Code 或重载窗口生效，是否继续？"
    override fun hostExtensionUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        hostExtensionUpdateConfirmMessageRunning(endpoint, port)
    override fun hostExtensionUpdateConfirmMessage(port: Int) =
        "代理端口已变更为 $port。更新配置后请重启 Visual Studio Code 或重载窗口生效，是否继续？"
    override val hostExtensionEnableConfirmTitle = "接入 Antigravity for VS Code 代理"
    override val hostExtensionEnableConfirmMessageRunning =
        "接入后，VS Code 请求将走 Studio 本地代理；当前运行中的实例需重启 VS Code 或重载窗口生效，是否继续？"
    override val hostExtensionEnableConfirmMessageStopped =
        "接入后，从 Studio 点击「打开」启动 Visual Studio Code 即可走代理。是否继续？"
    override val hostExtensionEnableConfirmMessage =
        hostExtensionEnableConfirmMessageRunning
    override val hostExtensionDisableConfirmTitle = "恢复 Antigravity for VS Code 官方直连"
    override val hostExtensionDisableConfirmMessageRunning =
        "恢复官方直连后，当前运行中的实例需重启 VS Code 或重载窗口生效，是否继续？"
    override val hostExtensionDisableConfirmMessageStopped =
        "恢复官方直连后，启动 Visual Studio Code 将直连官方服务。是否继续？"
    override val hostExtensionDisableConfirmMessage =
        hostExtensionDisableConfirmMessageRunning
    override val hostExtensionEnabledPendingStart = "Antigravity for VS Code 代理已就绪，点击「打开」启动即可"
    override val hostExtensionEnabledRunning = "已接入代理，请重启 Visual Studio Code 或重载窗口生效"
    override val hostExtensionEnabledNotice = hostExtensionEnabledRunning
    override val hostExtensionRestored = "已恢复官方直连"
    override val hostExtensionRestoredRunning = "已配置为官方直连，请重启 Visual Studio Code 或重载窗口生效"
    override val hostExtensionDisabledNotice = hostExtensionRestoredRunning
    override val hostExtensionEnableFailed = "Antigravity for VS Code 代理配置失败"
    override val hostExtensionDisableFailed = "恢复官方直连失败"
    override val hostExtensionNotInstalled = "未检测到 Antigravity for VS Code 安装"

    override fun hostStartProxyFirstNotice(hostName: String) = "请先启动本地代理服务，再接入 $hostName"
    override fun hostForceResetConfirmTitle(hostName: String) = "强制重置 $hostName 为官方直连"
    override fun hostForceResetConfirmMessage(hostName: String) =
        "将强制清除 $hostName 的代理配置并切回官方直连。是否继续？"

    override fun hostForceResetSuccess(hostName: String) = "$hostName 已恢复官方直连"
    override val hostMigrateSharedEnvironment = "清除系统残留变量"
    override val hostMigrateSharedEnvironmentConfirmMessage =
        "将从系统全局配置中移除该环境变量，恢复系统环境干净。已经在跑的程序不受影响，重新打开即可生效。确定清除吗？"
    override val hostMigrateSharedEnvironmentSuccess = "已清除系统环境变量残留"
    override fun hostLaunchResetConfirmTitle(hostName: String) = "重置 $hostName 代理配置"
    override fun hostLaunchResetConfirmMessage(hostName: String) =
        "将清除 $hostName 的代理配置并切回官方直连。是否继续？"
    override fun hostExternalEnvironmentNotice(endpoint: String) =
        "检测到系统环境变量残留 CLOUD_CODE_URL=$endpoint。从系统直接打开的 Antigravity 2.0 与 Antigravity CLI 仍会被强制走此代理，在 Studio 里关掉也无法覆盖。"
    override fun hostRestartConfirmTitle(hostName: String) = "确认重启 $hostName"
    override fun hostRestartConfirmMessage(hostName: String) =
        "确定要重启 $hostName 吗？将关闭当前实例并重新打开。是否继续？"

    override fun hostRestartSuccess(hostName: String) = "已重启 $hostName"
    override fun hostRestartFailed(hostName: String) = "重启 $hostName 失败"
    override fun hostLaunchSuccess(hostName: String) = "已打开 $hostName"
    override fun hostLaunchFailed(hostName: String) = "打开 $hostName 失败"
    override fun hostLaunchProxyNotRunning(hostName: String) = "当前 $hostName 已接入代理，请先启动本地代理服务"
    override fun hostKillConfirmTitle(hostName: String) = "确认终止 $hostName 进程"
    override fun hostKillConfirmMessage(hostName: String) =
        "确定要强制终止 $hostName 进程吗？未保存的工作可能会丢失。是否继续？"
    override fun hostKillSuccess(hostName: String) = "已终止 $hostName 进程"
    override fun hostKillFailed(hostName: String) = "终止 $hostName 进程失败"
    override fun hostVersionUpdateAvailable(version: String) = "可更新至 $version"
    override fun hostVersionUpToDate(version: String) = "已是最新版本 ($version)"

    override fun hostPathDialogTitle(hostTitle: String) = "配置 $hostTitle 路径"
    override val hostPathDialogDesc =
        "如果没检测到安装，可在此填入安装目录（如 .app 文件、应用文件夹）或可执行文件的绝对路径。"
    override val hostPathInputLabel = "安装目录或可执行文件路径"
    override val hostPathStatusValid = "路径有效，已找到该文件"
    override val hostPathStatusNotFound = "该路径不存在，请检查是否拼写错误"
    override val hostPathStatusEmpty = "留空并保存将恢复为自动检测。"
    override val hostPathResetDefault = "重置为默认"
    override val hostPathSavedCustom = "已保存自定义路径并重新检测"
    override val hostPathResetNotice = "已恢复为默认自动检测路径"
    override val hostPathSuggestedTitle = "推荐候选路径"
    override val hostPathSelectFile = "浏览"

    override val onboardingSkip = "跳过"
    override val onboardingPrev = "上一步"
    override val onboardingNext = "下一步"
    override val onboardingFinish = "开始使用 Studio"
    override val onboardingReopen = "新手指引"
    override val onboardingReopenDesc = "重新打开向导，回顾各个页面的具体功能与操作技巧"
    override val onboardingCompletedToast = "向导已完成，祝你使用愉快！"

    override val tourStep1Title = "概览"
    override val tourStep1Desc = "首页控制台：一眼看清本地代理服务是否正常运行，以及各个宿主工具的接入状态。"

    override val tourStep2Title = "账号"
    override val tourStep2Desc = "添加与管理你的多个账号，随时查看各模型的剩余额度与恢复倒计时，支持随时切号。"

    override val tourStep3Title = "模型"
    override val tourStep3Desc = "如果你有自己的模型 API，可以在这里接入并映射到宿主模型列表中，还能调整上下文窗口长度。"

    override val tourStep4Title = "用量"
    override val tourStep4Desc = "统计各模型的 Token 消耗量、调用次数与费用预估，支持按天或按小时看消耗趋势。"

    override val tourStep5Title = "日志"
    override val tourStep5Desc = "记录每一次代码补全与对话请求，耗时多少、用了多少 Token、有无报错，一查便知。"

    override val tourStep6Title = "设置"
    override val tourStep6Desc = "修改本地代理端口、配置上游网络代理、切换主题外观与语言。如果忘了怎么用，随时可在这里重看指引。"

    override val tourStep7Title = "本地代理服务"
    override val tourStep7Desc = "Studio 在本地运行一个轻量代理网关。你可以随时启停服务、查看网络延迟，遇到异常点「健康诊断」即可排查。"

    override val tourStep8Title = "客户端一键接入"
    override val tourStep8Desc = "自动扫描电脑上安装的 IDE 与工具。点「接入代理」即可自动配置，无需手动改端口或环境变量。"

    override val tourStep9Title = "添加与管理账号"
    override val tourStep9Desc = "点「添加账号」可用浏览器登录或粘贴 Token。支持按剩余额度排序、隐藏邮箱防窥，以及导出备份配置。"

    override val tourStep10Title = "接入自定义服务与上下文"
    override val tourStep10Desc = "点「添加提供商」即可接入自备的模型服务，并直接加入到宿主列表中使用，还能自由微调上下文窗口。"

    override val tourStep11Title = "费用预估与用量走势"
    override val tourStep11Desc = "可切换时间范围与筛选模型来源。看板直观展示 Token 分布、每日消耗走势图以及热门模型消耗榜。"

    override val tourStep12Title = "实时请求记录"
    override val tourStep12Desc = "按时间倒序列出所有请求。支持关键词搜索与状态码筛选，点开可看耗时明细、请求内容和错误堆栈。"

    override val tourStep13Title = "端口、网络与外观设置"
    override val tourStep13Desc = "默认端口冲突时可在此更换，需要上游代理也可在此填写，还内置了多套深浅色主题供切换。"

    override val tourStep14Title = "检查更新与重看指引"
    override val tourStep14Desc = "在这里可以检查软件更新、直接打开数据目录。如果想重温功能用法，随时点击「新手指引」卡片即可重放向导。"

    override val tourStepSessionsSidebarTitle = "会话"
    override val tourStepSessionsSidebarDesc = "集中查看 Antigravity 2.0、Antigravity IDE 与 Antigravity CLI 的历史对话，支持改名、按工作区归类、清理旧记录，也能由 AI 自动提炼标题。"

    override val tourStepSessionsPanelTitle = "会话归类与整理"
    override val tourStepSessionsPanelDesc = "浏览所有历史对话并按来源筛选。支持批量移动到指定工作区、自定义清理规则，或一键智能重命名。"
}
