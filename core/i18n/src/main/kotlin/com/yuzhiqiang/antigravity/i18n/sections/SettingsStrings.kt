package com.yuzhiqiang.antigravity.i18n.sections

interface SettingsStrings {
    val settingsTitle: String
    val settingsGeneral: String
    val settingsNetwork: String
    val settingsData: String
    val settingsLanguage: String
    val settingsLanguageDescription: String
    val settingsReduceMotion: String
    val settingsReduceMotionDescription: String
    val settingsTheme: String
    val settingsThemeDescription: String
    val settingsThemeSystem: String
    val settingsThemeLight: String
    val settingsThemeDark: String
    val settingsThemePalette: String
    val settingsThemePaletteDescription: String
    val settingsAiTitleModel: String
    val settingsAiTitleModelDescription: String
    // 子代理模型策略
    val settingsSubagentModel: String
    val settingsSubagentModelDescription: String
    val settingsSubagentModeTitle: String
    val settingsSubagentModeDesc: String
    val settingsSubagentModeOfficial: String
    val settingsSubagentModeInherit: String
    val settingsSubagentModeCustom: String
    val settingsSubagentModeOfficialDesc: String
    val settingsSubagentModeInheritDesc: String
    val settingsSubagentModeCustomDesc: String
    val settingsSubagentTargetModel: String
    val settingsSubagentTargetModelDesc: String
    val settingsSubagentOfficialTargetDesc: String
    val settingsSubagentModelNotFound: String
    // Theme Palette (赤橙黄绿青蓝紫 + 白)
    val paletteWhite: String
    val paletteRed: String
    val paletteOrange: String
    val paletteAmber: String
    val paletteGreen: String
    val paletteTeal: String
    val paletteBlue: String
    val palettePurple: String
    val settingsPort: String
    val settingsPortDescription: String
    val settingsPortInvalid: String
    fun settingsPortUpdated(port: Int): String
    fun settingsPortRestartFailed(error: String): String
    fun settingsPortUpdateFailed(error: String): String
    val settingsLocalProxyTitle: String
    val settingsOutboundProxyTitle: String
    val settingsOutboundMode: String
    val settingsOutboundAuto: String
    val settingsOutboundAutoDescription: String
    val settingsOutboundDirect: String
    val settingsOutboundDirectDescription: String
    val settingsOutboundSystem: String
    val settingsOutboundSystemDescription: String
    val settingsOutboundManual: String
    val settingsOutboundManualDescription: String
    val settingsOutboundRecommended: String
    val settingsOutboundHost: String
    val settingsOutboundPort: String
    val settingsOutboundFallback: String
    val settingsOutboundFallbackDescription: String
    val settingsOutboundNotConfigured: String
    val settingsOutboundDirectRoute: String
    val settingsOutboundTest: String
    val settingsOutboundTesting: String
    val settingsOutboundSystemUnavailable: String
    val settingsOutboundProxySaved: String
    fun settingsOutboundProxySaveFailed(error: String): String
    fun settingsOutboundTestSuccess(route: String, latencyMs: Long): String
    fun settingsOutboundTestFallback(latencyMs: Long): String
    fun settingsOutboundTestFailed(error: String): String
    val settingsOpenNetworkSettings: String
    val settingsOutboundDirectActiveDesc: String
    fun settingsOutboundAutoActiveWithProxyDesc(proxy: String): String
    val settingsOutboundAutoActiveNoProxyDesc: String
    fun settingsOutboundSystemActiveDesc(proxy: String, fallback: Boolean): String
    fun settingsOutboundSystemNoProxyDesc(fallback: Boolean): String
    fun settingsOutboundManualActiveDesc(endpoint: String, fallback: Boolean): String
    val settingsOutboundManualInvalidDesc: String
    val settingsHostPathsTitle: String
    val settingsHostPathsDesc: String
    val settingsDefaultSwitchTargetTitle: String
    val settingsDefaultSwitchTargetDesc: String
    val settingsDefaultSwitchTargetAll: String
    val settingsDefaultSwitchTargetIdeOnly: String
    val settingsDefaultSwitchTargetAppCliOnly: String
    val settingsDefaultSwitchTargetRemember: String
    fun settingsHostPathCustom(title: String): String
    fun settingsHostPathAuto(title: String): String
    val settingsStorageDescription: String
    val settingsOpenDirectory: String
    val settingsUnsupportedPlatform: String
    fun settingsOpenDirFailed(error: String): String
    val settingsAbout: String
    val settingsRepo: String
    val settingsConfigDir: String
    val settingsOpenConfigDir: String
    val settingsFeedback: String
    val settingsFeedbackDesc: String

    val updateUpToDate: String
    val updateAvailableTitle: String
    fun updateAvailableSubtitle(version: String): String
    val updateChangelogTitle: String
    val updateCurrentVersionLabel: String
    val updateLatestVersionLabel: String
    val updateDownloadNow: String
    val updateLater: String
    val updateIgnoreThisVersion: String
    val updateIgnoredNotice: String
    fun updateCheckFailed(error: String): String
    val updateNoChangelog: String
    fun updateDownloadProgress(downloaded: String, total: String, percent: Int): String
    val updateDownloading: String
    val updateDownloadCompleted: String
    val updateInstallNow: String
    val updatePackageReady: String
    val updateQuitAndInstall: String
    val updateMacDmgGuide: String
    val updateChangelogTabZh: String
    val updateChangelogTabEn: String
    val updateNewVersionNotice: String
    val updateShowInFolder: String
    fun updateDownloadFailed(error: String): String
    val updateRetryDownload: String
    val updateOpenInBrowser: String
    val updateCancelDownload: String
    val updateRestrictedTitle: String
    val updateRestrictedDesc: String
    val updateRestrictedOpenGithub: String
    val updateRestrictedOpenReleases: String
    val updateRestrictedErrorLabel: String
    val settingsAutoCheckUpdate: String
    val settingsAutoCheckUpdateDesc: String
    val settingsCheckUpdateBtn: String
    val settingsCheckingUpdate: String
    val settingsLatestVersionBadge: String
    val settingsNewVersionBadge: String
    val settingsDeveloperModeDesc: String
    val settingsDeveloperModeEnabled: String
    val settingsDeveloperModeDisabled: String
    val developerModeDialogTitle: String
    val developerModeUnlockPrompt: String
    val developerModeTurnOn: String
    val developerModeTurnOff: String
    val developerModeWrongPassword: String
    val developerModeKeepEnabled: String
    val developerModeCancel: String
    val settingsCollectNonChatLogs: String
    val settingsCollectNonChatLogsDesc: String
    val settingsUsageAndLogsTitle: String
    val settingsStorageCardTitle: String
    val settingsActivityHistoryCleared: String
    val settingsActivityPersistenceTitle: String
    val settingsActivityPersistenceDesc: String
    val settingsActivityRetentionTitle: String
    fun settingsActivityRetentionDesc(databaseSize: String): String
    val settingsActivityClearDatabase: String
    val settingsCustomPricingFileDialogTitle: String
    val settingsRuntimePerfTitle: String
    val settingsRuntimePerfDesc: String
    val settingsMemoryUsedLabel: String
    val settingsMemoryMaxLabel: String
    val settingsMemoryTrimBtn: String
    val settingsMemoryTrimSuccess: String
    val settingsMemoryStrategyLabel: String
    val settingsMemoryStrategyDesc: String
    val settingsMemoryStatusHealthy: String

    val settingsPerformance: String
    val settingsProcessCpuLabel: String
    val settingsProcessCpuNormalizedLabel: String
    val settingsProcessCpuPerCoreLabel: String
    val settingsSystemCpuLabel: String
    val settingsProcessRssLabel: String
    val settingsProcessRssDesc: String
    val settingsJvmHeapLabel: String
    val settingsJvmHeapDesc: String
    val settingsJvmHeapCommittedLabel: String
    val settingsMetaspaceLabel: String
    val settingsCpuStatusIdle: String
    val settingsCpuStatusActive: String
    val settingsPerfRealtimeTitle: String
    val settingsPerfRealtimeDesc: String
    val settingsPerfOptimizationCardTitle: String
    val settingsPerfOptimizationCardDesc: String
    val settingsPerfArchG1Title: String
    val settingsPerfArchG1Desc: String
    val settingsPerfArchGpuTitle: String
    val settingsPerfArchGpuDesc: String
    val settingsPerfArchProbeTitle: String
    val settingsPerfArchProbeDesc: String
    val settingsPerfCoreCountLabel: String
}

object SettingsStringsZh : SettingsStrings {
    override val settingsTitle = "应用偏好与配置"
    override val settingsGeneral = "常规偏好"
    override val settingsNetwork = "网络代理"
    override val settingsData = "数据与日志"
    override val settingsLanguage = "界面语言"
    override val settingsLanguageDescription = "切换应用显示语言"
    override val settingsReduceMotion = "减少动态效果"
    override val settingsReduceMotionDescription = "减少位移、缩放和持续动画，保留状态提示"
    override val settingsTheme = "外观主题"
    override val settingsThemeDescription = "选择系统、浅色或深色外观"
    override val settingsThemeSystem = "跟随系统"
    override val settingsThemeLight = "浅色模式"
    override val settingsThemeDark = "深色模式"
    override val settingsThemePalette = "配色方案"
    override val settingsThemePaletteDescription = "选择应用核心主题色系 (Material Design 3)"
    override val settingsAiTitleModel = "会话标题提炼模型"
    override val settingsAiTitleModelDescription = "指定由 AI 智能概括会话标题时优先使用的官方 Gemini 模型"
    override val settingsSubagentModel = "子代理模型"
    override val settingsSubagentModelDescription = "决定 Antigravity 拉起子代理时用哪个模型"
    override val settingsSubagentModeTitle = "执行策略"
    override val settingsSubagentModeDesc = "选子代理用哪个模型，官方默认是兜底"
    override val settingsSubagentModeOfficial = "官方默认 (兜底)"
    override val settingsSubagentModeInherit = "跟随主模型"
    override val settingsSubagentModeCustom = "全局指定模型"
    override val settingsSubagentModeOfficialDesc = "不干预，按 Antigravity 官方原本的档位来。"
    override val settingsSubagentModeInheritDesc = "主会话用什么，子代理就用什么。"
    override val settingsSubagentModeCustomDesc = "不管主会话用什么，子代理统一走下面选的模型。"
    override val settingsSubagentTargetModel = "目标子代理模型"
    override val settingsSubagentTargetModelDesc = "只能选宿主当前已启用的模型"
    override val settingsSubagentOfficialTargetDesc = "官方当前档位指向的模型"
    override val settingsSubagentModelNotFound = "这个模型已被禁用或不存在，已回退到官方默认"
    override val paletteWhite = "白曜极简"
    override val paletteRed = "赤霞绯红"
    override val paletteOrange = "橙光落日"
    override val paletteAmber = "黄昏金珀"
    override val paletteGreen = "绿岚翡翠"
    override val paletteTeal = "青碧苍黛"
    override val paletteBlue = "蓝海清冽"
    override val palettePurple = "紫霞晨光"
    override val settingsPort = "Studio 本地监听端口"
    override val settingsPortDescription = "IDE、App 和 CLI 连接 Studio 使用的端口；修改后会重启本地代理服务"
    override val settingsPortInvalid = "端口必须在 1024 到 65535 之间"
    override fun settingsPortUpdated(port: Int) = "代理端口已更新为 $port"
    override fun settingsPortRestartFailed(error: String) = "代理端口更新后启动失败：$error"
    override fun settingsPortUpdateFailed(error: String) = "更新代理端口失败：$error"
    override val settingsLocalProxyTitle = "本地代理服务"
    override val settingsOutboundProxyTitle = "上游网络代理"
    override val settingsOutboundMode = "连接方式"
    override val settingsOutboundAuto = "智能选择"
    override val settingsOutboundAutoDescription = "系统或环境代理不可用时自动回退直连"
    override val settingsOutboundDirect = "始终直连"
    override val settingsOutboundDirectDescription = "忽略系统代理和代理环境变量"
    override val settingsOutboundSystem = "系统代理"
    override val settingsOutboundSystemDescription = "仅使用操作系统配置的网络代理"
    override val settingsOutboundManual = "手动代理"
    override val settingsOutboundManualDescription = "指定 HTTP 或 SOCKS5 代理节点"
    override val settingsOutboundRecommended = "推荐"
    override val settingsOutboundHost = "服务器地址"
    override val settingsOutboundPort = "端口"
    override val settingsOutboundFallback = "代理不可用时允许回退直连"
    override val settingsOutboundFallbackDescription = "关闭后代理连接失败将直接结束请求，不会绕过代理"
    override val settingsOutboundNotConfigured = "未配置"
    override val settingsOutboundDirectRoute = "直连"
    override val settingsOutboundTest = "测试连接"
    override val settingsOutboundTesting = "正在测试"
    override val settingsOutboundSystemUnavailable = "未检测到系统代理；关闭直连回退后请求将无法发送"
    override val settingsOutboundProxySaved = "上游网络代理设置已保存并立即生效"
    override fun settingsOutboundProxySaveFailed(error: String) = "保存上游网络代理失败：$error"
    override fun settingsOutboundTestSuccess(route: String, latencyMs: Long) = "连接成功 · $route · ${latencyMs}ms"
    override fun settingsOutboundTestFallback(latencyMs: Long) = "代理不可用，已通过直连连接成功 · ${latencyMs}ms"
    override fun settingsOutboundTestFailed(error: String) = "连接失败：$error"
    override val settingsOpenNetworkSettings = "打开网络设置"
    override val settingsOutboundDirectActiveDesc = "当前出站路径: 始终直连（已忽略操作系统网络代理）"
    override fun settingsOutboundAutoActiveWithProxyDesc(proxy: String) =
        "智能调度: 优先代理 ($proxy) → 失败自动回退直连"

    override val settingsOutboundAutoActiveNoProxyDesc = "智能调度: 未检测到系统代理 · 自动直连"
    override fun settingsOutboundSystemActiveDesc(proxy: String, fallback: Boolean) =
        "系统代理: $proxy" + if (fallback) " → 失败回退直连" else " (严格仅走代理)"

    override fun settingsOutboundSystemNoProxyDesc(fallback: Boolean) =
        if (fallback) "⚠️ 未检测到系统代理 · 已回退直连" else "⚠️ 未检测到系统代理，公网请求将被阻断"

    override fun settingsOutboundManualActiveDesc(endpoint: String, fallback: Boolean) =
        "手动代理: $endpoint" + if (fallback) " → 失败回退直连" else " (严格仅走代理)"

    override val settingsOutboundManualInvalidDesc = "未配置有效的手动代理服务器"
    override val settingsHostPathsTitle = "应用安装路径"
    override val settingsHostPathsDesc = "自定义 Antigravity IDE、App 与 CLI 的安装目录或可执行文件路径"
    override val settingsDefaultSwitchTargetTitle = "切号默认目标应用"
    override val settingsDefaultSwitchTargetDesc = "配置在账号列表切换账号时，默认勾选生效的目标应用"
    override val settingsDefaultSwitchTargetAll = "全部应用 (推荐)"
    override val settingsDefaultSwitchTargetIdeOnly = "仅 IDE"
    override val settingsDefaultSwitchTargetAppCliOnly = "仅 App & CLI"
    override val settingsDefaultSwitchTargetRemember = "记住上次选择"
    override fun settingsHostPathCustom(title: String) = "$title: 自定义"
    override fun settingsHostPathAuto(title: String) = "$title: 自动"
    override val settingsStorageDescription = "查看或备份本地持久化的服务商配置与策略数据"
    override val settingsOpenDirectory = "打开目录"
    override val settingsUnsupportedPlatform = "当前平台不支持直接打开文件夹"
    override fun settingsOpenDirFailed(error: String) = "打开配置目录失败：$error"
    override val settingsAbout = "关于 Antigravity Studio"
    override val settingsRepo = "开源仓库"
    override val settingsConfigDir = "配置目录"
    override val settingsOpenConfigDir = "打开数据与模型配置文件"
    override val settingsFeedback = "反馈建议"
    override val settingsFeedbackDesc = "提交 Issue 或加入交流群"

    override val updateUpToDate = "当前已是最新版本"
    override val updateAvailableTitle = "发现新版本"
    override fun updateAvailableSubtitle(version: String) =
        "Antigravity Studio $version 已发布，建议立即更新以获得更佳体验。"

    override val updateChangelogTitle = "更新日志"
    override val updateCurrentVersionLabel = "当前版本"
    override val updateLatestVersionLabel = "最新版本"
    override val updateDownloadNow = "立即下载"
    override val updateLater = "稍后提醒"
    override val updateIgnoreThisVersion = "跳过此版本"
    override val updateIgnoredNotice = "已忽略此版本的后续启动提醒"
    override fun updateCheckFailed(error: String) = "检查更新失败：$error"
    override val updateNoChangelog = "暂无详细发布说明。"
    override fun updateDownloadProgress(downloaded: String, total: String, percent: Int) =
        "$downloaded / $total ($percent%)"

    override val updateDownloading = "正在下载更新…"
    override val updateDownloadCompleted = "下载完成，正在打开安装器…"
    override val updateInstallNow = "立即安装"
    override val updatePackageReady = "本地安装包已就绪，可直接安装"
    override val updateQuitAndInstall = "退出并完成安装"
    override val updateMacDmgGuide = "已挂载安装镜像，请将应用图标拖入 Applications 文件夹覆盖旧版并重启"
    override val updateChangelogTabZh = "🇨🇳 中文"
    override val updateChangelogTabEn = "🌐 English"
    override val updateNewVersionNotice = "发现新版本，点击查看更新详情"
    override val updateShowInFolder = "打开文件位置"
    override fun updateDownloadFailed(error: String) = "下载失败：$error"
    override val updateRetryDownload = "重试下载"
    override val updateOpenInBrowser = "在浏览器中下载"
    override val updateCancelDownload = "取消"
    override val updateRestrictedTitle = "更新检测访问受限"
    override val updateRestrictedDesc = "由于 GitHub API 访问频次受限（常见于代理或共享节点）或网络连接问题，无法直接在应用内获取最新版本。建议您前往 GitHub 项目主页或 Releases 页面下载最新安装包。"
    override val updateRestrictedOpenGithub = "前往 GitHub 主页"
    override val updateRestrictedOpenReleases = "查看 Releases 发布页"
    override val updateRestrictedErrorLabel = "错误详情"
    override val settingsAutoCheckUpdate = "启动时自动检查更新"
    override val settingsAutoCheckUpdateDesc = "应用启动时在后台静默检查是否有新版本，并在有更新时提醒"
    override val settingsCheckUpdateBtn = "检查更新"
    override val settingsCheckingUpdate = "正在检测..."
    override val settingsLatestVersionBadge = "最新版本"
    override val settingsNewVersionBadge = "可更新"
    override val settingsDeveloperModeDesc = "显示官方模型原始 JSON、修改后 JSON 等协议调试入口，并在本地数据库中记录完整请求/响应正文（可能包含提示词、代码或模型输出）"
    override val settingsDeveloperModeEnabled = "已开启开发者调试模式"
    override val settingsDeveloperModeDisabled = "已关闭开发者调试模式"
    override val developerModeDialogTitle = "开发者调试模式"
    override val developerModeUnlockPrompt = "开启后将启用协议调试入口，并可能将包含提示词、代码片段或模型输出的完整请求/响应正文记录至本地日志。请输入密码确认开启："
    override val developerModeTurnOn = "确认开启"
    override val developerModeTurnOff = "关闭开发者模式"
    override val developerModeWrongPassword = "密码错误，请重新输入"
    override val developerModeKeepEnabled = "保持开启"
    override val developerModeCancel = "取消"
    override val settingsCollectNonChatLogs = "收集非会话接口日志"
    override val settingsCollectNonChatLogsDesc = "默认仅收集模型对话与代码补全生成日志；开启后将额外记录模型目录拉取、埋点打点与配额同步等系统请求"
    override val settingsUsageAndLogsTitle = "用量与日志"
    override val settingsStorageCardTitle = "数据存储"
    override val settingsActivityHistoryCleared = "已清空本地历史调用日志"
    override val settingsActivityPersistenceTitle = "本地调用日志持久化 (Room)"
    override val settingsActivityPersistenceDesc = "默认将调用日志持久化至本机 SQLite 数据库（默认保留 7 天，支持 1~30 天滚动清理），重启后依然可查"
    override val settingsActivityRetentionTitle = "日志最多保留天数"
    override fun settingsActivityRetentionDesc(databaseSize: String) = "超出设定天数的历史数据将自动清理（当前数据库文件：$databaseSize）"
    override val settingsActivityClearDatabase = "清空数据库"
    override val settingsCustomPricingFileDialogTitle = "选择 LiteLLM 定价 JSON 文件"
    override val settingsRuntimePerfTitle = "运行时性能与内存管控"
    override val settingsRuntimePerfDesc = "应用真实内存由 JVM G1 引擎精细管控，闲置 3 秒主动向操作系统归还物理内存"
    override val settingsMemoryUsedLabel = "当前业务堆占用"
    override val settingsMemoryMaxLabel = "堆内存上限"
    override val settingsMemoryTrimBtn = "深度整理内存"
    override val settingsMemoryTrimSuccess = "已完成内存整理，物理空间已向系统归还"
    override val settingsMemoryStrategyLabel = "动态收缩策略"
    override val settingsMemoryStrategyDesc = "空闲 3s 自动 Uncommit 物理内存至内核"
    override val settingsMemoryStatusHealthy = "健康运行 (平稳待机)"

    override val settingsPerformance = "性能与资源"
    override val settingsProcessCpuLabel = "Studio 进程 CPU 负载"
    override val settingsProcessCpuNormalizedLabel = "整机占比"
    override val settingsProcessCpuPerCoreLabel = "活动监视器单核等效"
    override val settingsSystemCpuLabel = "系统总体 CPU 负载"
    override val settingsProcessRssLabel = "系统常驻物理内存 (RSS)"
    override val settingsProcessRssDesc = "与系统活动监视器 / 任务管理器完全一致的实际物理常驻足迹，含 Native 显存与图形缓冲区"
    override val settingsJvmHeapLabel = "JVM 业务对象堆"
    override val settingsJvmHeapDesc = "当前活跃业务对象实际占用的 Java 堆空间"
    override val settingsJvmHeapCommittedLabel = "JVM 物理提交页"
    override val settingsMetaspaceLabel = "元空间 (Metaspace)"
    override val settingsCpuStatusIdle = "待机空闲 (极低功耗)"
    override val settingsCpuStatusActive = "处理任务中"
    override val settingsPerfRealtimeTitle = "实时资源监控"
    override val settingsPerfRealtimeDesc = "指标完全对齐底层操作系统与 JVM 运行时统计，真实透明"
    override val settingsPerfOptimizationCardTitle = "内核级性能管控与机制保障"
    override val settingsPerfOptimizationCardDesc = "从底层设计根绝资源泄露与无谓空转，保障小工具轻快长效运行"
    override val settingsPerfArchG1Title = "G1 动态 Uncommit 物理内存归还"
    override val settingsPerfArchG1Desc = "空闲 15 秒触发并发轻量 GC 并直接向操作系统归还未使用的物理页，保障低后台负载"
    override val settingsPerfArchGpuTitle = "图形管线限额与按需 0 FPS 待机"
    override val settingsPerfArchGpuDesc = "Metal/DirectX 显存紧凑限额 16MB，窗口失焦与待机时彻底停表，GPU 0 FPS 零开销"
    override val settingsPerfArchProbeTitle = "事件驱动与进程探针防抖"
    override val settingsPerfArchProbeDesc = "告别盲轮询与自激死循环，所有拓扑与状态刷新均受重入保护与防抖约束"
    override val settingsPerfCoreCountLabel = "逻辑处理器"
}

object SettingsStringsEn : SettingsStrings {
    override val settingsTitle = "Preferences & Settings"
    override val settingsGeneral = "General"
    override val settingsNetwork = "Network Proxy"
    override val settingsData = "Data & Logs"
    override val settingsLanguage = "Language"
    override val settingsLanguageDescription = "Choose the application display language"
    override val settingsReduceMotion = "Reduce motion"
    override val settingsReduceMotionDescription = "Reduce movement, scaling and repeating effects while keeping status feedback"
    override val settingsTheme = "Appearance Theme"
    override val settingsThemeDescription = "Use the system, light or dark appearance"
    override val settingsThemeSystem = "System Default"
    override val settingsThemeLight = "Light Theme"
    override val settingsThemeDark = "Dark Theme"
    override val settingsThemePalette = "Color Palette"
    override val settingsThemePaletteDescription = "Choose core theme color scheme (Material Design 3)"
    override val settingsAiTitleModel = "Session Title Model"
    override val settingsAiTitleModelDescription = "Official Gemini model used for summarizing session titles"
    override val settingsSubagentModel = "Subagent Model"
    override val settingsSubagentModelDescription = "Which model Antigravity uses for subagents"
    override val settingsSubagentModeTitle = "Execution Policy"
    override val settingsSubagentModeDesc = "Pick the model for subagents; official default is the fallback"
    override val settingsSubagentModeOfficial = "Official Default (Fallback)"
    override val settingsSubagentModeInherit = "Follow Main Model"
    override val settingsSubagentModeCustom = "Global Fixed Model"
    override val settingsSubagentModeOfficialDesc = "Leave it alone and use Antigravity's own tiering."
    override val settingsSubagentModeInheritDesc = "Subagents use whatever the main session uses."
    override val settingsSubagentModeCustomDesc = "Subagents always use the model picked below, no matter what the main session runs."
    override val settingsSubagentTargetModel = "Target Subagent Model"
    override val settingsSubagentTargetModelDesc = "Only models enabled in the host client"
    override val settingsSubagentOfficialTargetDesc = "Model the official tier currently points to"
    override val settingsSubagentModelNotFound = "This model is disabled or missing; fell back to the official default."
    override val paletteWhite = "Pure White"
    override val paletteRed = "Crimson Red"
    override val paletteOrange = "Sunset Orange"
    override val paletteAmber = "Amber Gold"
    override val paletteGreen = "Emerald Green"
    override val paletteTeal = "Teal Cyan"
    override val paletteBlue = "Ocean Blue"
    override val palettePurple = "Dawn Purple"
    override val settingsPort = "Studio Local Listening Port"
    override val settingsPortDescription =
        "Used by IDE, App and CLI to connect to Studio; saving restarts the local proxy service"
    override val settingsPortInvalid = "Port must be between 1024 and 65535"
    override fun settingsPortUpdated(port: Int) = "Proxy port updated to $port"
    override fun settingsPortRestartFailed(error: String) = "Failed to restart proxy on new port: $error"
    override fun settingsPortUpdateFailed(error: String) = "Failed to update proxy port: $error"
    override val settingsLocalProxyTitle = "Local Proxy Service"
    override val settingsOutboundProxyTitle = "Upstream Network Proxy"
    override val settingsOutboundMode = "Connection mode"
    override val settingsOutboundAuto = "Smart Select"
    override val settingsOutboundAutoDescription = "Use system or environment proxies, then fall back to direct"
    override val settingsOutboundDirect = "Always Direct"
    override val settingsOutboundDirectDescription = "Ignore system proxies and proxy environment variables"
    override val settingsOutboundSystem = "System Proxy"
    override val settingsOutboundSystemDescription = "Only use the proxy configured by the operating system"
    override val settingsOutboundManual = "Manual Proxy"
    override val settingsOutboundManualDescription = "Specify an HTTP or SOCKS5 proxy endpoint"
    override val settingsOutboundRecommended = "Recommended"
    override val settingsOutboundHost = "Server address"
    override val settingsOutboundPort = "Port"
    override val settingsOutboundFallback = "Allow direct fallback when the proxy is unavailable"
    override val settingsOutboundFallbackDescription =
        "When disabled, a proxy connection failure ends the request without bypassing the proxy"
    override val settingsOutboundNotConfigured = "Not configured"
    override val settingsOutboundDirectRoute = "Direct"
    override val settingsOutboundTest = "Test Connection"
    override val settingsOutboundTesting = "Testing"
    override val settingsOutboundSystemUnavailable =
        "No system proxy detected; requests cannot be sent with direct fallback disabled"
    override val settingsOutboundProxySaved = "Upstream network proxy settings saved and applied"
    override fun settingsOutboundProxySaveFailed(error: String) = "Failed to save upstream network proxy: $error"
    override fun settingsOutboundTestSuccess(route: String, latencyMs: Long) = "Connected · $route · ${latencyMs}ms"
    override fun settingsOutboundTestFallback(latencyMs: Long) =
        "Proxy unavailable; connected directly · ${latencyMs}ms"

    override fun settingsOutboundTestFailed(error: String) = "Connection failed: $error"
    override val settingsOpenNetworkSettings = "Open Network Settings"
    override val settingsOutboundDirectActiveDesc =
        "Current outbound route: Always direct (system & env proxies bypassed)"

    override fun settingsOutboundAutoActiveWithProxyDesc(proxy: String) =
        "Smart select: Preferred proxy ($proxy) → Direct fallback"

    override val settingsOutboundAutoActiveNoProxyDesc = "Smart select: No system proxy detected · Direct connection"
    override fun settingsOutboundSystemActiveDesc(proxy: String, fallback: Boolean) =
        "System proxy: $proxy" + if (fallback) " → Direct fallback" else " (Strict proxy only)"

    override fun settingsOutboundSystemNoProxyDesc(fallback: Boolean) =
        if (fallback) "⚠️ No system proxy detected · Fell back to direct" else "⚠️ No system proxy detected, requests will be blocked"

    override fun settingsOutboundManualActiveDesc(endpoint: String, fallback: Boolean) =
        "Manual proxy: $endpoint" + if (fallback) " → Direct fallback" else " (Strict proxy only)"

    override val settingsOutboundManualInvalidDesc = "No valid manual proxy configured"
    override val settingsHostPathsTitle = "Host Installation Paths"
    override val settingsHostPathsDesc = "Custom installation or executable paths for Antigravity IDE, App and CLI"
    override val settingsDefaultSwitchTargetTitle = "Default Switch Target"
    override val settingsDefaultSwitchTargetDesc = "Default target applications selected when switching accounts"
    override val settingsDefaultSwitchTargetAll = "All Apps (Recommended)"
    override val settingsDefaultSwitchTargetIdeOnly = "IDE Only"
    override val settingsDefaultSwitchTargetAppCliOnly = "App & CLI Only"
    override val settingsDefaultSwitchTargetRemember = "Remember Last Choice"
    override fun settingsHostPathCustom(title: String) = "$title: Custom"
    override fun settingsHostPathAuto(title: String) = "$title: Auto"
    override val settingsStorageDescription = "Inspect or back up persisted providers and compression policies"
    override val settingsOpenDirectory = "Open Directory"
    override val settingsUnsupportedPlatform = "Opening folder is not supported on this platform"
    override fun settingsOpenDirFailed(error: String) = "Failed to open config directory: $error"
    override val settingsAbout = "About Antigravity Studio"
    override val settingsRepo = "GitHub Repository"
    override val settingsConfigDir = "Config Directory"
    override val settingsOpenConfigDir = "Open data and model configuration files"
    override val settingsFeedback = "Feedback & Issues"
    override val settingsFeedbackDesc = "Submit issues or join community discussions"

    override val updateUpToDate = "You are up to date"
    override val updateAvailableTitle = "Update Available"
    override fun updateAvailableSubtitle(version: String) =
        "Antigravity Studio $version is now available. We recommend updating for the best experience."

    override val updateChangelogTitle = "Release Notes"
    override val updateCurrentVersionLabel = "Current Version"
    override val updateLatestVersionLabel = "Latest Version"
    override val updateDownloadNow = "Download Now"
    override val updateLater = "Remind Me Later"
    override val updateIgnoreThisVersion = "Skip This Version"
    override val updateIgnoredNotice = "This version will be skipped in future startup checks"
    override fun updateCheckFailed(error: String) = "Failed to check for updates: $error"
    override val updateNoChangelog = "No release notes provided."
    override fun updateDownloadProgress(downloaded: String, total: String, percent: Int) =
        "$downloaded / $total ($percent%)"

    override val updateDownloading = "Downloading update…"
    override val updateDownloadCompleted = "Download complete. Opening installer…"
    override val updateInstallNow = "Install Now"
    override val updatePackageReady = "Update package is ready to install"
    override val updateQuitAndInstall = "Quit & Install"
    override val updateMacDmgGuide = "Disk image opened. Drag to Applications to overwrite and restart."
    override val updateChangelogTabZh = "🇨🇳 中文"
    override val updateChangelogTabEn = "🌐 English"
    override val updateNewVersionNotice = "New version available, click to view details"
    override val updateShowInFolder = "Show in Folder"
    override fun updateDownloadFailed(error: String) = "Download failed: $error"
    override val updateRetryDownload = "Retry Download"
    override val updateOpenInBrowser = "Download in Browser"
    override val updateCancelDownload = "Cancel"
    override val updateRestrictedTitle = "Update Check Restricted"
    override val updateRestrictedDesc = "Unable to check for updates directly in-app due to GitHub API rate limits (common on shared proxy nodes) or network issues. Please visit the GitHub project page or Releases to download the latest installer."
    override val updateRestrictedOpenGithub = "Visit GitHub Project"
    override val updateRestrictedOpenReleases = "View Releases"
    override val updateRestrictedErrorLabel = "Error Details"
    override val settingsAutoCheckUpdate = "Check for updates on startup"
    override val settingsAutoCheckUpdateDesc =
        "Silently check for new versions on startup and notify when updates are available"
    override val settingsCheckUpdateBtn = "Check Updates"
    override val settingsCheckingUpdate = "Checking..."
    override val settingsLatestVersionBadge = "Latest"
    override val settingsNewVersionBadge = "Update"
    override val settingsDeveloperModeDesc =
        "Show raw JSON and modified JSON inspection tools, and log full request/response bodies (which may include prompts, code, or model outputs) to local SQLite"
    override val settingsDeveloperModeEnabled = "Developer debug mode enabled"
    override val settingsDeveloperModeDisabled = "Developer debug mode disabled"
    override val developerModeDialogTitle = "Developer Debug Mode"
    override val developerModeUnlockPrompt =
        "Unlocks raw protocol inspection and records full request/response payloads (which may contain prompts, code snippets, or model outputs) to local logs. Enter password to confirm:"
    override val developerModeTurnOn = "Enable"
    override val developerModeTurnOff = "Disable Developer Mode"
    override val developerModeWrongPassword = "Incorrect password, please try again"
    override val developerModeKeepEnabled = "Keep Enabled"
    override val developerModeCancel = "Cancel"
    override val settingsCollectNonChatLogs = "Collect Non-Chat Logs"
    override val settingsCollectNonChatLogsDesc =
        "By default, only AI chat and code completions are recorded. Enable to also capture system calls like catalog queries, metrics, and quota syncs."
    override val settingsUsageAndLogsTitle = "Usage & Activity Logs"
    override val settingsStorageCardTitle = "Data Storage"
    override val settingsActivityHistoryCleared = "Local activity history logs cleared"
    override val settingsActivityPersistenceTitle = "Persist local activity logs (Room)"
    override val settingsActivityPersistenceDesc =
        "Persists activity logs to a local SQLite database by default (retained for 7 days by default, configurable 1-30 days), available across restarts"
    override val settingsActivityRetentionTitle = "Maximum log retention days"
    override fun settingsActivityRetentionDesc(databaseSize: String) = "History older than the retention period is automatically deleted (current database size: $databaseSize)"
    override val settingsActivityClearDatabase = "Clear database"
    override val settingsCustomPricingFileDialogTitle = "Select LiteLLM pricing JSON file"
    override val settingsRuntimePerfTitle = "Runtime Performance & Memory"
    override val settingsRuntimePerfDesc = "App heap is tightly managed by G1 engine, returning physical memory to OS after 3s idle"
    override val settingsMemoryUsedLabel = "Heap Memory Used"
    override val settingsMemoryMaxLabel = "Max Heap Limit"
    override val settingsMemoryTrimBtn = "Trim Memory"
    override val settingsMemoryTrimSuccess = "Memory trimmed successfully, physical memory returned to OS"
    override val settingsMemoryStrategyLabel = "Dynamic Shrink Policy"
    override val settingsMemoryStrategyDesc = "Auto uncommits idle physical pages to kernel after 3s"
    override val settingsMemoryStatusHealthy = "Healthy (Idle)"

    override val settingsPerformance = "Performance"
    override val settingsProcessCpuLabel = "Studio Process CPU"
    override val settingsProcessCpuNormalizedLabel = "Total CPU Ratio"
    override val settingsProcessCpuPerCoreLabel = "Activity Monitor Single-Core"
    override val settingsSystemCpuLabel = "System Total CPU"
    override val settingsProcessRssLabel = "Physical Memory (RSS)"
    override val settingsProcessRssDesc = "Actual physical footprint strictly aligned with Task Manager / Activity Monitor, including Native graphics buffer"
    override val settingsJvmHeapLabel = "JVM Heap Memory"
    override val settingsJvmHeapDesc = "Actual memory occupied by active business objects and data structures"
    override val settingsJvmHeapCommittedLabel = "Committed Pages"
    override val settingsMetaspaceLabel = "Metaspace"
    override val settingsCpuStatusIdle = "Standby (Low-Power)"
    override val settingsCpuStatusActive = "Processing"
    override val settingsPerfRealtimeTitle = "Real-Time Resource Monitor"
    override val settingsPerfRealtimeDesc = "Metrics transparently aligned with OS kernel & JVM runtime statistics"
    override val settingsPerfOptimizationCardTitle = "Kernel-Level Resource Optimization"
    override val settingsPerfOptimizationCardDesc = "Engineered for minimal footprint, zero busy-loops, and rapid idle memory reclamation"
    override val settingsPerfArchG1Title = "G1 Dynamic Uncommit Physical Reclamation"
    override val settingsPerfArchG1Desc = "Uncommits unused physical pages to kernel after 15s idle, releasing resources back to OS"
    override val settingsPerfArchGpuTitle = "GPU Memory Cap & On-Demand 0 FPS Standby"
    override val settingsPerfArchGpuDesc = "Metal/DirectX 16MB texture cache cap; rendering clock halts on idle & blur for true 0 FPS"
    override val settingsPerfArchProbeTitle = "Event-Driven & Debounced Probing"
    override val settingsPerfArchProbeDesc = "Zero blind polling loops; all status probes guarded by reentrancy locks and debouncing"
    override val settingsPerfCoreCountLabel = "Cores"
}
