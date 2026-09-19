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
    override val accountsBadgeHostSuspendedTooltip = "当前账号挂起，由接力账号继续服务"
    override val accountsBadgeStandbyReady = "待命"
    override val accountsBadgeDisabled = "未开启"
    override val accountsBadgeRelayServing = "接力中"
    override val accountsRelaySwitchToHost = "切回主账号"
    override val accountsRelayConfigSaved = "账号接力配置已保存"
    override val accountsRelayAutomaticRestored = "已恢复自动接力；主号受限时仍会自动调用备用账号"
    override fun accountsRelayNotice(from: String, to: String, reason: String) = "$from：$reason，已自动切至 $to 接力。客户端登录状态不变。"
    override fun accountsRelayReasonThreshold(threshold: Int) = "模型配额达到接力阈值（≤$threshold%）"
    override val accountsRelayReasonRateLimit = "遇到限流（429）"
    override val accountsRelayReasonAuth = "凭据刷新失败"
    override val accountsRelayTokenRefreshed = "凭据已刷新，正在重试请求"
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
    override val relayDialogTitle = "账号接力设置"
    override val relayDialogSubtitle = "主账号额度告急时自动切备用号接力，仅对走 Studio 本地代理的请求生效。"
    override val relayDialogThresholdLabel = "主账号额度低于："
    override val relayDialogRecommendedSuffix = "(推荐)"
    override val relayDialogCandidateMinLabel = "备用账号额度不低于："
    override val relayDialogAllowedAccountsLabel = "参与接力的备用账号："
    override val relayDialogResetDefault = "恢复默认设置"

    // Tray Dynamic Status
    override fun trayTooltipRelaying(servingEmail: String, hostEmail: String) = "Antigravity Studio - ⚡️ 正在接力: 由 $servingEmail 代跑 (主号: $hostEmail)"
    override fun trayTooltipNormal(hostEmail: String) = "Antigravity Studio - 代理正常: $hostEmail"

    // Aggregate Capacity Pool & Relay Runway
    override val accountsAggregatePoolTitle = "账号接力"
    override val accountsRelayTooltip = "当前登录账号额度低于设定阈值时，请求自动转由备用账号承接，避免会话因额度耗尽中断；宿主账号额度恢复后自动切回继续服务，全程无感。"
    override val accountsRelayDisabledGuide = "额度告急时由备用账号自动代跑，编码不中断"
    override fun accountsRelayDetectAccounts(count: Int) = "检测到 $count 个账号"
    override val accountsRelayEnabledNotice = "已开启账号接力，额度告急时将自动无感代跑"
    override val accountsRelayDisabledNotice = "已关闭账号接力"
    override val accountsRelayConfigureBtn = "规则配置"
    override val accountsRelayEnableBtn = "开启接力"
    override val accountsRelayDisableBtn = "关闭接力"
    override fun relayDashboardThresholdChip(threshold: Int) = "触发阈值: 余量 ≤ $threshold%"
    override fun relayDashboardThresholdTooltip(threshold: Int) = "当前策略：服务账号余量低于 $threshold% 时自动无感接力 (点击修改规则)"
    override val accountsPipelineRolePrimaryStandby = "待命"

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
    override val hostExtensionTitle = "Antigravity Extensions"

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

    override val hostIdeRunning = "Antigravity IDE 正在运行"
    override val hostIdeReady = "Antigravity IDE 已安装"
    override val hostIdeNotDetected = "未检测到 Antigravity IDE 安装目录"
    override fun hostIdePendingUpdate(port: Int) = "代理端口已变更为 $port，待更新"
    override val hostIdeActiveDesc = "已接入代理模式"
    override val hostOfficialDirectDesc = "当前处于官方直连模式"

    override val ecosystemCockpitTitle = "搭配 Antigravity Cockpit 插件，打造 IDE 沉浸式开发体验"
    override val ecosystemCockpitSubtitle = "Antigravity IDE 专属驾驶舱扩展：在编辑器状态栏实时监控配额与 Token 用量、支持一键无感热切号，并与 Studio 本地代理无缝握手协同。"
    override val ecosystemCockpitFeature1 = "状态栏实时配额"
    override val ecosystemCockpitFeature2 = "IDE 内快捷热切号"
    override val ecosystemCockpitFeature3 = "本地代理无缝协同"
    override val ecosystemCockpitOpenVsxBtn = "Open VSX 市场 ↗"
    override val ecosystemCockpitWebsiteBtn = "官方网站 ↗"

    override val hostAppRunning = "Antigravity App 正在运行"
    override val hostAppReady = "Antigravity App 已安装"
    override val hostAppNotDetected = "未检测到 Antigravity App 安装"
    override fun hostAppPendingUpdate(port: Int) = "代理端口已变更为 $port，待更新"
    override val hostAppActiveDesc = "已接入代理，从 Studio 点击启动即可生效"
    override val hostAppOfficialDirectDesc = "当前处于官方直连模式"

    override val hostCliInstalledDesc = "Antigravity CLI (agy) 已安装"
    override val hostCliNotDetected = "未检测到 agy CLI 可执行文件"
    override fun hostCliPendingUpdate(port: Int) = "代理端口已变更为 $port，待更新"
    override val hostCliActiveDesc = "已接入代理，在终端运行 agy-studio 即可生效"
    override val hostCliOfficialDirectDesc = "当前处于官方直连模式"
    override val hostCopyCliLaunchCommand = "复制启动命令"
    override val hostCliLaunchCommandCopied = "启动命令已复制，在终端运行 agy-studio 即可"
    override val hostCliLaunchCommandRequiresProxy = "请先启动本地代理，再复制启动命令"
    override val hostCliLaunchCommandRequiresIntegration = "请先点击「接入代理」，再复制启动命令"
 
    override val hostExtensionRunning = "扩展核心进程正在运行"
    override val hostExtensionReady = "IDE 扩展插件已安装"
    override val hostExtensionNotDetected = "未检测到官方扩展插件"
    override fun hostExtensionPendingUpdate(port: Int) = "代理端口已变更为 $port，待更新"
    override val hostExtensionActiveDesc = "已接入代理，在 VS Code 中使用即可生效"
    override val hostExtensionOfficialDirectDesc = "当前处于官方直连模式"
    override val hostIdeSubtitle = "官方深度定制独立开发环境"
    override val hostAppSubtitle = "官方独立桌面客户端"
    override val hostCliSubtitle = "命令行与终端自动化工具"
    override val hostExtensionSubtitle = "VS Code / JetBrains / Zed 插件生态"

    override val hostIdeUpdateConfirmTitle = "更新 IDE 代理配置"
    override fun hostIdeUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "本地代理端口已变更为 $port。更新配置并自动重启 IDE 生效，是否继续？"

    override fun hostIdeUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        "本地代理端口已变更为 $port。是否更新 IDE 代理配置？"

    override val hostIdeEnableConfirmTitle = "接入 IDE 代理"
    override val hostIdeEnableConfirmMessageRunning =
        "接入后 IDE 将使用 Studio 代理的模型。保存后将自动重启 IDE 生效，是否继续？"
    override val hostIdeEnableConfirmMessageStopped = "接入后 IDE 将使用 Studio 代理的模型，下次打开 IDE 时生效。是否继续？"
    override val hostIdeDisableConfirmTitle = "恢复 IDE 官方直连"
    override val hostIdeDisableConfirmMessageRunning =
        "将清除代理配置并自动重启 IDE，恢复官方直连。是否继续？"
    override val hostIdeDisableConfirmMessageStopped = "将清除代理配置，下次打开 IDE 时恢复官方直连。是否继续？"
    override val hostIdeUpdatedAndRestarted = "IDE 代理配置已更新并重启"
    override val hostIdeEnabledAndRestarted = "已接入代理模式并重启 IDE"
    override val hostIdeEnabledPendingStart = "已接入代理模式，下次打开 IDE 生效"
    override val hostIdeConfigUpdatedRestartFailed = "配置已更新，但自动重启 IDE 失败，请手动打开"
    override val hostIdeEnableFailed = "IDE 代理接入配置失败"
    override val hostIdeRestoredAndRestarted = "已恢复官方直连并重启 IDE"
    override val hostIdeRestored = "已恢复官方直连"
    override val hostIdeDisableFailed = "恢复官方直连失败"

    override val hostAppUpdateConfirmTitle = "更新 App 代理配置"
    override fun hostAppUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "代理端口已变更为 $port。更新后从 Studio 重新启动 App 即可生效，不会影响当前窗口。是否继续？"

    override fun hostAppUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        hostAppUpdateConfirmMessageRunning(endpoint, port)

    override val hostAppEnableConfirmTitle = "接入 App 代理"
    override val hostAppEnableConfirmMessageRunning =
        "开启后，从 Studio 点击「启动」即可接入代理，不会影响系统环境和已打开的窗口。是否继续？"
    override val hostAppEnableConfirmMessageStopped = hostAppEnableConfirmMessageRunning
    override val hostAppDisableConfirmTitle = "恢复 App 官方直连"
    override val hostAppDisableConfirmMessageRunning =
        "将恢复官方直连模式，后续从 Studio 启动不再使用代理。是否继续？"
    override val hostAppDisableConfirmMessageStopped = hostAppDisableConfirmMessageRunning
    override val hostAppEnabledPendingStart = "App 代理已配置，点击「启动」即可生效"
    override val hostAppEnableFailed = "App 代理配置失败"
    override val hostAppRestored = "App 已恢复官方直连"
    override val hostAppDisableFailed = "恢复 App 官方直连失败"
    override val hostAppNotInstalled = "未检测到 Antigravity App 安装"

    override val hostCliUpdateConfirmTitle = "更新 CLI 代理配置"
    override fun hostCliUpdateConfirmMessage(endpoint: String, port: Int) =
        "代理端口已变更为 $port。更新后在终端重新运行 agy-studio 即可生效。是否继续？"

    override val hostCliEnableConfirmTitle = "接入 CLI 代理"
    override val hostCliEnableConfirmMessage =
        "开启后在终端运行 agy-studio 即可接入代理，原有 agy 命令依然保持官方直连。是否继续？"
    override val hostCliDisableConfirmTitle = "恢复 CLI 官方直连"
    override val hostCliDisableConfirmMessage =
        "将移除 agy-studio 代理配置，恢复官方直连。是否继续？"
    override val hostCliEnabledNotice = "CLI 代理已配置，点击复制命令在终端运行即可"
    override val hostCliDisabledNotice = "CLI 已恢复官方直连"
    override val hostCliEnableFailed = "CLI 代理配置失败"
    override val hostCliDisableFailed = "恢复 CLI 官方直连失败"
    override val hostCliNotInstalled = "未检测到 agy CLI 安装"

    override val hostExtensionUpdateConfirmTitle = "更新 IDE 扩展代理配置"
    override fun hostExtensionUpdateConfirmMessage(port: Int) =
        "代理端口已变更为 $port。更新配置后生效，是否继续？"
    override val hostExtensionEnableConfirmTitle = "接入 IDE 扩展代理"
    override val hostExtensionEnableConfirmMessage =
        "接入后官方 IDE 插件将通过 Studio 本地代理请求模型。是否继续？"
    override val hostExtensionDisableConfirmTitle = "恢复 IDE 扩展官方直连"
    override val hostExtensionDisableConfirmMessage =
        "将清除 VS Code 插件代理配置，恢复官方直连。是否继续？"
    override val hostExtensionEnabledNotice = "IDE 扩展插件已接入代理"
    override val hostExtensionDisabledNotice = "IDE 扩展插件已恢复官方直连"
    override val hostExtensionEnableFailed = "IDE 扩展代理配置失败"
    override val hostExtensionDisableFailed = "恢复 IDE 扩展官方直连失败"
    override val hostExtensionNotInstalled = "未检测到官方 IDE 扩展插件"

    override fun hostStartProxyFirstNotice(hostName: String) = "请先启动本地代理服务，再接入 $hostName"
    override fun hostForceResetConfirmTitle(hostName: String) = "强制重置 $hostName 为官方直连"
    override fun hostForceResetConfirmMessage(hostName: String) =
        "将强制清除 $hostName 的代理配置并恢复官方直连。是否继续？"

    override fun hostForceResetSuccess(hostName: String) = "$hostName 已恢复官方直连"
    override val hostMigrateSharedEnvironment = "清理旧共享接入"
    override val hostMigrateSharedEnvironmentConfirmMessage = "此操作独立清理旧版 Studio 共享接入。仅当旧收据与当前环境值匹配时恢复旧环境，否则保留外部环境；不会改变 App / CLI 专属启动开关。已运行进程不会即时生效。是否继续？"
    override val hostMigrateSharedEnvironmentSuccess = "旧共享接入清理完成；外部环境与专属启动开关保持不变，已运行进程不受影响"
    override fun hostLaunchResetConfirmTitle(hostName: String) = "重置 $hostName 代理配置"
    override fun hostLaunchResetConfirmMessage(hostName: String) =
        "将清除 $hostName 的代理配置并恢复官方直连。是否继续？"
    override fun hostExternalEnvironmentNotice(endpoint: String) =
        "检测到共享环境中的 CLOUD_CODE_URL=$endpoint；非 Studio 专属启动的 App / CLI 可能仍受该外部环境控制。本地开关不会覆盖此设置。"
    override fun hostRestartConfirmTitle(hostName: String) = "确认重启 $hostName"
    override fun hostRestartConfirmMessage(hostName: String) =
        "确定要重启 $hostName 吗？重启将关闭当前运行中的实例并重新打开。是否继续？"

    override fun hostRestartSuccess(hostName: String) = "已重启 $hostName"
    override fun hostRestartFailed(hostName: String) = "重启 $hostName 失败"
    override fun hostLaunchSuccess(hostName: String) = "已打开 $hostName"
    override fun hostLaunchFailed(hostName: String) = "打开 $hostName 失败"
    override fun hostLaunchProxyNotRunning(hostName: String) = "当前 $hostName 已接入代理，请先启动本地代理服务"
    override fun hostKillConfirmTitle(hostName: String) = "确认终止 $hostName 进程"
    override fun hostKillConfirmMessage(hostName: String) =
        "确定要强制终止 $hostName 及其所有相关子进程吗？未保存的内容可能会丢失。是否继续？"
    override fun hostKillSuccess(hostName: String) = "已终止 $hostName 进程"
    override fun hostKillFailed(hostName: String) = "终止 $hostName 进程失败"
    override fun hostVersionUpdateAvailable(version: String) = "可更新至 $version"
    override fun hostVersionUpToDate(version: String) = "已是最新版本 ($version)"

    override fun hostPathDialogTitle(hostTitle: String) = "配置 $hostTitle 路径"
    override val hostPathDialogDesc =
        "未检测到默认安装时，可在此指定安装目录（如 .app 目录、安装文件夹）或主可执行文件的绝对路径。"
    override val hostPathInputLabel = "安装目录或可执行文件路径"
    override val hostPathStatusValid = "路径已检测到并存在于文件系统中"
    override val hostPathStatusNotFound = "该路径在当前文件系统中不存在，请确认路径无误"
    override val hostPathStatusEmpty = "留空保存将清除自定义配置，恢复为自动检测。"
    override val hostPathResetDefault = "重置为默认"
    override val hostPathSavedCustom = "已保存自定义路径并重新检测"
    override val hostPathResetNotice = "已重置为默认自动检测路径"
    override val hostPathSuggestedTitle = "推荐 / 发现的候选路径"
    override val hostPathSelectFile = "浏览"

    override val onboardingSkip = "跳过"
    override val onboardingPrev = "上一步"
    override val onboardingNext = "下一步"
    override val onboardingFinish = "开始使用 Studio"
    override val onboardingReopen = "新手指引"
    override val onboardingReopenDesc = "重新打开向导，回顾各个页面的具体功能与操作技巧"
    override val onboardingCompletedToast = "新手指引已完成，祝你使用愉快！"

    override val tourStep1Title = "概览"
    override val tourStep1Desc = "这里是首页中枢，能一眼看到本地代理有没有正常跑起来，以及你的 IDE、App 等工具是否已经成功接管。"

    override val tourStep2Title = "账号"
    override val tourStep2Desc = "在这里添加和管理你的多个账号，随时查看各个模型的剩余额度和恢复倒计时，还能随时换号使用。"

    override val tourStep3Title = "模型"
    override val tourStep3Desc = "如果你有自己的大模型 API，可以在这里接进来并直接加入到宿主模型列表中，还能根据需要自由调整上下文窗口配置。"

    override val tourStep4Title = "用量"
    override val tourStep4Desc = "全面统计各模型的 Token 消耗量、调用频次与费用预估，支持按天/按小时走势分析及多端来源过滤。"

    override val tourStep5Title = "日志"
    override val tourStep5Desc = "IDE 发出的每一笔代码补全和问答请求都会记录在这里，请求耗时、用了多少 Token、有没有报错一查便知。"

    override val tourStep6Title = "设置"
    override val tourStep6Desc = "在这里修改代理端口、配置公司网络代理、切换主题颜色和语言。如果忘了怎么用，随时能在这重看新手指引。"

    override val tourStep7Title = "本地代理服务"
    override val tourStep7Desc = "Studio 会在本地启动一个代理中转服务。你可以在这启动或停止服务、查看实时延迟，遇到网络问题点健康诊断就能一键体检。"

    override val tourStep8Title = "客户端一键接入"
    override val tourStep8Desc = "系统会自动扫描你电脑上装好的 IDE 和客户端。直接点「接入代理」，就会自动配置好网络，不用你手动去改端口。"

    override val tourStep9Title = "添加与管理账号"
    override val tourStep9Desc = "点「添加账号」可以用浏览器登录或直接粘贴 Token。上方还支持一键按剩余额度排序、隐藏邮箱防窥，以及把账号配置导出备份。"

    override val tourStep10Title = "接入第三方服务与上下文窗口"
    override val tourStep10Desc = "点「添加提供商」就能接入你自备的模型服务，直接加入到宿主的模型列表中使用。还可以自由调整上下文窗口配置，灵活掌控会话长度。"

    override val tourStep11Title = "费用预估与用量走势"
    override val tourStep11Desc = "顶部可快速切换时间范围与筛选模型/来源。下方看板清晰展示 Token 五维分布、每日消耗走势图以及热门模型消耗排行。"

    override val tourStep12Title = "实时请求审计流"
    override val tourStep12Desc = "这里会按时间列出所有请求。你可以按关键词搜索或按状态码过滤，点开就能查看具体的耗时与数据流，排查报错非常方便。"

    override val tourStep13Title = "端口、网络与主题设置"
    override val tourStep13Desc = "如果默认端口被占用了可以在这修改，公司需要挂上游代理也可以在这填。下面还准备了多种深浅色主题，挑一个你喜欢的风格。"

    override val tourStep14Title = "检查更新与重看指引"
    override val tourStep14Desc = "在这里可以检查最新版本，也能直接打开配置文件夹。如果你以后想重温功能用法，随时点击「新手指引」卡片就能重新打开！"

    override val tourStepSessionsSidebarTitle = "会话"
    override val tourStepSessionsSidebarDesc = "集中管理各 IDE、桌面端与 CLI 工具的历史会话，支持会话重命名、工作区归类、清理与智能标题生成。"

    override val tourStepSessionsPanelTitle = "会话智能管理与归类"
    override val tourStepSessionsPanelDesc = "在这里可以浏览所有会话并按来源过滤。支持批量移动会话到指定工作区、自定义历史清理规则，还能使用 AI 为会话自动生成易懂的标题。"
}
