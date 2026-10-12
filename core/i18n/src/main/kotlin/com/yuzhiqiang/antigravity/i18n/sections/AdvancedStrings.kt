package com.yuzhiqiang.antigravity.i18n.sections

interface AdvancedStrings {
    val accountsSwitchDialogTitle: String
    val accountsSwitchSelectTargetTitle: String
    val accountsSwitchStatusIdeNotInstalled: String
    val accountsSwitchStatusIdeRunning: String
    val accountsSwitchStatusIdeStopped: String
    val accountsSwitchSharedTitleCli: String
    val accountsSwitchSharedTitleSystem: String
    val accountsSwitchStatusAppRunning: String
    val accountsSwitchStatusAppStopped: String
    val accountsSwitchStatusCliOnly: String
    val accountsSwitchStatusNone: String
    val accountsSwitchRememberChoice: String
    val accountsSwitching: String
    val accountsSwitchConfirmRestart: String
    val accountsSwitchConfirm: String
    val accountsSwitchTargetIde: String
    val accountsSwitchTargetAppCli: String
    val accountsSwitchTargetAllShared: String
    val accountsSwitchSharedTitleCliExtension: String
    val accountsSwitchSharedTitleExtension: String
    val accountsSwitchStatusExtensionRunning: String
    val accountsSwitchAutoRestartTitle: String
    val accountsSwitchAutoRestartSubtitle: String
    val accountsSwitchStatusAppAndExtensionRunning: String

    val hotSwitchTaskAlreadyRunning: String

    // Quota Auto-Refresh Dialog
    val quotaRefreshTitle: String
    val quotaRefreshSubtitle: String
    val quotaRefreshActiveIntervalTitle: String
    val quotaRefreshBackgroundIntervalTitle: String
    val quotaRefreshCustomOption: String
    val quotaRefreshPlaceholderActive: String
    val quotaRefreshPlaceholderBackground: String
    val quotaRefreshActiveHint: String
    val quotaRefreshBackgroundHint: String
    val quotaRefreshDefaultSummary: String
    val quotaRefreshResetDefault: String
    val quotaRefreshUnitSecond: String
    val quotaRefreshUnitMinute: String
    val quotaRefreshUnitHour: String
    fun quotaRefreshPresetRecommended(label: String): String
    val quotaRefreshOptionNever: String
    val quotaRefreshInputInvalid: String
    fun quotaRefreshMinActiveSeconds(sec: Int): String
    fun quotaRefreshMinBackgroundMinutes(min: Int): String
    fun quotaRefreshMaxHours(hr: Int): String

    // Account Cards & Screen
    fun accountsLastSyncTime(time: String): String
    val accountsSyncToOtherHost: String
    val accountsSetAsActiveTooltip: String
    val accountsRefreshThisTooltip: String
    val accountsRefreshingTooltip: String
    val accountsDeleteThisTooltip: String
    val accountsMoreActionsTooltip: String
    fun accountsModelFamily(label: String): String
    val accountsModelServing: String
    val accountsQuotaFiveHour: String
    val accountsQuotaWeekly: String
    val accountsFetchingQuota: String
    val accountsNoQuotaData: String
    val accountsQuotaResetSoon: String
    val accountsQuotaFull: String
    val accountsQuotaResetInSuffix: String

    // Time & Countdown formatting
    fun formatCountdownDaysHours(days: Long, hours: Long): String
    fun formatCountdownDays(days: Long): String
    fun formatCountdownHoursMinutes(hours: Long, minutes: Long): String
    fun formatCountdownHours(hours: Long): String
    fun formatCountdownMinutes(minutes: Long): String
    val formatCountdownLessThanMinute: String

    // Quota natural language descriptions
    val quotaDescFiveHourFull: String
    val quotaDescWeeklyFull: String
    val quotaDescGeneralFull: String
    fun quotaDescFiveHourResetting(timeStr: String): String
    fun quotaDescWeeklyResetting(timeStr: String): String
    fun quotaDescGeneralResetting(timeStr: String): String

    // Quota Window
    val quotaWindowFiveHour: String
    val quotaWindowWeekly: String
    val quotaWindowDaily: String
    val quotaWindowGeneral: String
    val accountsSearchPlaceholder: String
    val accountsSortByDefault: String
    val accountsDirectionSection: String
    fun accountsGeminiWindowField(weekly: Boolean, isQuota: Boolean): String
    val accountsSortSection: String
    val accountsSortSectionSmart: String
    val accountsSortSectionQuota: String
    val accountsSortSectionBasic: String
    val accountsSortRoutingOrder: String
    val accountsSortFiveHourQuota: String
    val accountsSortWeeklyQuota: String
    val accountsSortFiveHourReset: String
    val accountsSortWeeklyReset: String
    val accountsDirectionAsc: String
    val accountsDirectionDesc: String
    val accountsDisplayOnlyHint: String
    fun accountsDefaultSortHint(descending: Boolean): String
    fun accountsGeminiFieldSortHint(descending: Boolean, isQuota: Boolean): String
    fun accountsClaudeFieldSortHint(descending: Boolean, isQuota: Boolean): String
    val accountsGeminiStandbyHint: String
    val accountsSortByClaudePriority: String
    fun accountsSortByClaudePriorityTooltip(descending: Boolean): String
    val accountsSortByClaudeAvailability: String
    fun accountsSortByClaudeAvailabilityTooltip(descending: Boolean): String
    val accountsSortByEmailAsc: String
    val accountsSortFieldEmail: String
    val accountsSortByEmailAscTooltip: String
    fun accountsClaudeScreeningRunningTooltip(finished: Int, total: Int): String
    val accountsAddAccountTooltip: String
    val accountsRefreshAllTooltip: String
    fun accountsAutoRefreshTooltip(activeSec: Int, bgMin: Int): String
    val accountsPrivacyHideTooltip: String
    val accountsPrivacyShowTooltip: String
    val accountsExportSectionHeader: String
    val accountsExportCopyToClipboard: String
    val accountsExportSaveJson: String
    fun accountsExportCountBadge(count: Int): String
    fun accountsExportCopiedNotice(count: Int): String
    fun accountsExportSuccessNotice(count: Int, filename: String): String
    fun accountsExportFailedNotice(error: String): String
    val accountsExportDialogTitle: String
    fun accountsSearchNoMatch(query: String): String
    val accountsDeleteConfirmTitle: String
    fun accountsDeleteConfirmMsg(email: String): String
    val accountsDeleteConfirmBtn: String

    // Overview Screen & Hero Card
    val overviewTodayRequests: String
    fun overviewRequestsUnit(count: Long): String
    val overviewServiceUptime: String
    val overviewAvgLatency: String
    val overviewRouteUpstreamStatus: String
    val overviewOfficialDirect: String
    fun overviewCustomUpstreamSummary(providerCount: Int, modelCount: Int): String

    // Notices & ViewModel Messages
    val noticeAuthLinkCopied: String
    val noticeAuthLinkCopiedBrowser: String
    val noticeSwitchAlreadyRunning: String
    fun noticeSwitchResult(summary: String): String
    fun noticeSwitchFailed(error: String): String
    fun noticeAccountNotFound(idOrEmail: String): String
    val noticeQuotaAutoRefreshEnabled: String
    val noticeQuotaAutoRefreshDisabled: String
    val noticeAccountRemoved: String
    val noticeTokenRefreshed: String
    fun noticeTokenRefreshFailed(error: String): String
    val noticeRemarkUpdated: String
    fun noticeCleanAccountsSuccess(count: Int): String
    fun noticeCleanAccountsFailed(error: String): String
    fun noticeBatchImportSuccess(count: Int): String
    fun noticeBatchImportPartial(successCount: Int, failedCount: Int): String
    fun noticeBatchImportFailedAll(failedCount: Int): String
    val noticeQuotasUpdatedAll: String
    fun noticeQuotasUpdateFailedAll(error: String): String
    val noticeQuotaRefreshedSingle: String
    val noticeQuotaNeedsVerification: String
    fun noticeQuotaRefreshFailedSingle(error: String): String
    fun switchStatusNotAvailable(target: String): String
    fun switchStatusConfigured(target: String): String
    fun switchStatusConfirmed(target: String): String
    fun switchStatusPendingRestart(target: String): String
    fun switchStatusFailed(target: String): String

    // Add Account Dialog & Import
    val accountsAddTabOAuth: String
    val accountsAddTabTokenImport: String
    val accountsAddSelectJsonFileTitle: String
    val accountsAddInvalidAuthCode: String
    val accountsAddReopenBrowser: String
    val accountsAddOpenBrowser: String
    val accountsAddCopyAuthUrl: String
    val accountsAddCancelAuth: String
    val accountsAddFallbackManualHint: String
    val accountsAddFallbackManualPlaceholder: String
    val accountsAddSubmit: String
    val accountsAddTokenBatchDesc: String
    val accountsAddImportJsonFile: String
    val accountsAddPasteClipboard: String
    val accountsAddTokenPlaceholder: String
    fun accountsAddRecognizedCount(count: Int, preview: String): String
    val accountsAddUnrecognizedTokens: String
    val accountsAddImporting: String
    fun accountsAddConfirmImport(count: Int): String

    // Other UI Components & Relative Times
    val settingsAccountAndAppCardTitle: String
    val timeNeverRefreshed: String
    val timeJustNow: String
    fun timeMinutesAgo(min: Long): String
    fun timeHoursAgo(hours: Long): String
    fun timeDaysAgo(days: Long): String
}

object AdvancedStringsZh : AdvancedStrings {
    override val accountsSwitchDialogTitle = "切换账号"
    override val accountsSwitchSelectTargetTitle = "选择目标应用"
    override val accountsSwitchStatusIdeNotInstalled = "未安装 · 本机未检测到 IDE"
    override val accountsSwitchStatusIdeRunning = "运行中 · 选中后将安全退出并重启"
    override val accountsSwitchStatusIdeStopped = "未运行 · 仅写入凭据，待手动启动生效"
    override val accountsSwitchSharedTitleCli = "Antigravity CLI (共享凭据)"
    override val accountsSwitchSharedTitleSystem = "系统共享凭据 (CLI / 本地)"
    override val accountsSwitchStatusAppRunning = "App 运行中 · 选中后将安全退出并重启"
    override val accountsSwitchStatusAppStopped = "App 未运行 · 仅写入凭据，待手动启动生效"
    override val accountsSwitchStatusCliOnly = "未安装 App · 将同步 ~/.gemini/ 凭据供 CLI 使用"
    override val accountsSwitchStatusNone = "未检测到客户端 · 仅更新 Studio 活跃账号与共享凭据"
    override val accountsSwitchRememberChoice = "记住本次选择"
    override val accountsSwitching = "正在切换..."
    override val accountsSwitchConfirmRestart = "确定并重启"
    override val accountsSwitchConfirm = "确定切换"
    override val accountsSwitchTargetIde = "Antigravity IDE"
    override val accountsSwitchTargetAppCli = "Antigravity App & CLI"
    override val accountsSwitchTargetAllShared = "Antigravity App、CLI 与 VS Code 扩展"
    override val accountsSwitchSharedTitleCliExtension = "Antigravity CLI 与 VS Code 扩展"
    override val accountsSwitchSharedTitleExtension = "VS Code 扩展 (共享凭据)"
    override val accountsSwitchStatusExtensionRunning = "扩展运行中 · 选中后将刷新后台服务生效新账号"
    override val accountsSwitchStatusAppAndExtensionRunning = "App 与扩展运行中 · 选中后将重启生效新账号"
    override val accountsSwitchAutoRestartTitle = "自动重启运行中的宿主"
    override val accountsSwitchAutoRestartSubtitle = "检测到目标应用正在运行，切号后自动重启生效；取消则仅写入凭据"

    override val hotSwitchTaskAlreadyRunning = "已有账号切换任务正在执行，请稍后再试"

    // Quota Auto-Refresh Dialog
    override val quotaRefreshTitle = "配额自动刷新频率"
    override val quotaRefreshSubtitle = "后台自动同步各账号剩余额度与重置时间"
    override val quotaRefreshActiveIntervalTitle = "当前活跃账号刷新间隔"
    override val quotaRefreshBackgroundIntervalTitle = "其他账号刷新间隔"
    override val quotaRefreshCustomOption = "自定义…"
    override val quotaRefreshPlaceholderActive = "例如 45"
    override val quotaRefreshPlaceholderBackground = "例如 15"
    override val quotaRefreshActiveHint = "用于 IDE 和代理正在使用的账号。间隔越短，额度耗尽切号与恢复切回越灵敏。"
    override val quotaRefreshBackgroundHint = "用于备用账号池。保持额度数据最新以备随时接力，建议设较长间隔，避免触发官方限流。"
    override val quotaRefreshDefaultSummary = "默认配置：活跃账号 1 分钟，其他账号 10 分钟"
    override val quotaRefreshResetDefault = "恢复默认"
    override val quotaRefreshUnitSecond = "秒"
    override val quotaRefreshUnitMinute = "分钟"
    override val quotaRefreshUnitHour = "小时"
    override fun quotaRefreshPresetRecommended(label: String) = "$label (推荐)"
    override val quotaRefreshOptionNever = "不刷新"
    override val quotaRefreshInputInvalid = "请输入有效的时间数值"
    override fun quotaRefreshMinActiveSeconds(sec: Int) = "活跃账号最短为 $sec 秒"
    override fun quotaRefreshMinBackgroundMinutes(min: Int) = "其他账号最短为 $min 分钟"
    override fun quotaRefreshMaxHours(hr: Int) = "最长不可超过 $hr 小时"

    // Account Cards & Screen
    override fun accountsLastSyncTime(time: String) = "配额最后同步时间: $time"
    override val accountsSyncToOtherHost = "同步登录至其他客户端"
    override val accountsSetAsActiveTooltip = "登录至此账号"
    override val accountsRefreshThisTooltip = "刷新此账号实时配额"
    override val accountsRefreshingTooltip = "正在刷新配额..."
    override val accountsDeleteThisTooltip = "删除此账号"
    override val accountsMoreActionsTooltip = "更多操作"
    override fun accountsModelFamily(label: String) = "$label 模型"
    override val accountsModelServing = "服务中"
    override val accountsQuotaFiveHour = "5 小时配额"
    override val accountsQuotaWeekly = "周配额"
    override val accountsFetchingQuota = "正在获取配额数据..."
    override val accountsNoQuotaData = "暂无数据"
    override val accountsQuotaResetSoon = "即将重置"
    override val accountsQuotaFull = "● 满额可用"
    override val accountsQuotaResetInSuffix = "后重置"

    // Time & Countdown formatting
    override fun formatCountdownDaysHours(days: Long, hours: Long) = "${days}天${hours}小时"
    override fun formatCountdownDays(days: Long) = "${days}天"
    override fun formatCountdownHoursMinutes(hours: Long, minutes: Long) = "${hours}小时${minutes}分"
    override fun formatCountdownHours(hours: Long) = "${hours}小时"
    override fun formatCountdownMinutes(minutes: Long) = "${minutes}分钟"
    override val formatCountdownLessThanMinute = "< 1分钟"

    // Quota natural language descriptions
    override val quotaDescFiveHourFull = "5 小时额度满格，随时可用"
    override val quotaDescWeeklyFull = "周额度满格，随时可用"
    override val quotaDescGeneralFull = "额度满格，随时可用"
    override fun quotaDescFiveHourResetting(timeStr: String) = "5 小时额度已用部分，预计 $timeStr 后回满"
    override fun quotaDescWeeklyResetting(timeStr: String) = "周额度已用部分，预计 $timeStr 后回满"
    override fun quotaDescGeneralResetting(timeStr: String) = "额度预计 $timeStr 后回满"

    // Quota Window
    override val quotaWindowFiveHour = "5 小时额度"
    override val quotaWindowWeekly = "周度额度"
    override val quotaWindowDaily = "每日额度"
    override val quotaWindowGeneral = "周期额度"
    override val accountsSearchPlaceholder = "搜索邮箱、备注或名称..."
    override val accountsSortByDefault = "Gemini 选号顺位"
    override val accountsDirectionSection = "排序方向"
    override fun accountsGeminiWindowField(weekly: Boolean, isQuota: Boolean) =
        "Gemini ${if (weekly) "周" else "5小时"}${if (isQuota) "余量" else "重置时间"}"
    override val accountsSortSection = "排序依据"
    override val accountsSortSectionSmart = "智能调度"
    override val accountsSortSectionQuota = "配额余量与重置"
    override val accountsSortSectionBasic = "账号属性"
    override val accountsSortRoutingOrder = "选号顺位"
    override val accountsSortFiveHourQuota = "5小时余量"
    override val accountsSortWeeklyQuota = "周余量"
    override val accountsSortFiveHourReset = "5小时重置时间"
    override val accountsSortWeeklyReset = "周重置时间"
    override val accountsDirectionAsc = "升序"
    override val accountsDirectionDesc = "降序"
    override val accountsDisplayOnlyHint = "只调整显示顺序，不影响实际选号。"
    override fun accountsDefaultSortHint(descending: Boolean) =
        if (descending) "排在前面的合格号周额度更早重置，故障转移和重置优先会优先选号。\n5 小时余量只用于判断资格，不参与周重置优先分。"
        else "排在前面的合格号周额度重置更晚，最早重置的排在后面。\n5 小时余量只用于判断资格，不参与周重置优先分。"
    override fun accountsGeminiFieldSortHint(descending: Boolean, isQuota: Boolean) =
        if (isQuota) {
            if (descending) "余量最多的排前面。" else "余量最少的排前面。"
        } else {
            if (descending) "重置时间最晚的排前面。" else "最快重置的排前面。"
        }
    override fun accountsClaudeFieldSortHint(descending: Boolean, isQuota: Boolean) =
        if (isQuota) {
            if (descending) "Claude 余量最多的排前面。" else "Claude 余量最少的排前面。"
        } else {
            if (descending) "Claude 重置时间最晚的排前面。" else "Claude 最快重置的排前面。"
        }
    override val accountsGeminiStandbyHint = "仅代表 Gemini 候补顺位，实际请求发往哪个账号由当前调度策略决定。"
    override val accountsSortByClaudePriority = "Claude 选号顺位"
    override fun accountsSortByClaudePriorityTooltip(descending: Boolean) =
        if (descending) "排在前面的合格 Claude 账号周额度更早重置，故障转移和重置优先会优先选号。"
        else "排在前面的合格 Claude 账号周额度重置更晚，最早重置的排在后面。"
    override val accountsSortByClaudeAvailability = "Claude 可用性"
    override fun accountsSortByClaudeAvailabilityTooltip(descending: Boolean) =
        if (descending) "待验证的排前面（待验证 → 未检测 → 偶发限流 → 可用）。"
        else "可用的排前面（可用 → 偶发限流 → 未检测 → 待验证）。"
    override val accountsSortByEmailAsc = "按邮箱排序"
    override val accountsSortFieldEmail = "邮箱字母"
    override val accountsSortByEmailAscTooltip = "按邮箱字母顺序排列"
    override fun accountsClaudeScreeningRunningTooltip(finished: Int, total: Int) =
        "Claude 可用性检测后台运行中 ($finished/$total)，点击查看进度"
    override val accountsAddAccountTooltip = "添加单个 Refresh Token 或批量导入多个凭据"
    override val accountsRefreshAllTooltip = "立即并发刷新所有账号的最新配额数据"
    override fun accountsAutoRefreshTooltip(activeSec: Int, bgMin: Int): String {
        if (activeSec <= 0 && bgMin <= 0) return "配额自动刷新：已停用"
        val activeStr = if (activeSec <= 0) "不刷新" else if (activeSec >= 60 && activeSec % 60 == 0) "${activeSec / 60}m" else "${activeSec}s"
        val bgStr = if (bgMin <= 0) "不刷新" else "${bgMin}m"
        return "配额自动刷新：活跃账号 $activeStr / 其他账号 $bgStr"
    }

    override val accountsPrivacyHideTooltip = "开启隐私脱敏，隐藏邮箱敏感字符"
    override val accountsPrivacyShowTooltip = "关闭脱敏，显示完整邮箱地址"
    override val accountsExportSectionHeader = "账号导出"
    override val accountsExportCopyToClipboard = "复制全部账号 (JSON)"
    override val accountsExportSaveJson = "导出账号为 JSON 文件..."
    override fun accountsExportCountBadge(count: Int) = "$count 个"
    override fun accountsExportCopiedNotice(count: Int) = "已将 $count 个账号凭据复制到剪贴板"
    override fun accountsExportSuccessNotice(count: Int, filename: String) = "已成功导出 $count 个账号凭据至 $filename"
    override fun accountsExportFailedNotice(error: String) = "导出文件失败: $error"
    override val accountsExportDialogTitle = "保存账号凭据"
    override fun accountsSearchNoMatch(query: String) = "未找到与「$query」匹配的账号"
    override val accountsDeleteConfirmTitle = "删除账号"
    override fun accountsDeleteConfirmMsg(email: String) =
        "确定要从 Studio 移除账号「$email」吗？移除后将停止自动刷新与配额监控。"

    override val accountsDeleteConfirmBtn = "确定删除"

    // Overview Screen & Hero Card
    override val overviewTodayRequests = "近期请求采样"
    override fun overviewRequestsUnit(count: Long) = "$count 次"
    override val overviewServiceUptime = "服务正常率"
    override val overviewAvgLatency = "平均响应延迟"
    override val overviewRouteUpstreamStatus = "路由上游状态"
    override val overviewOfficialDirect = "官方默认直连"
    override fun overviewCustomUpstreamSummary(providerCount: Int, modelCount: Int) =
        "$providerCount 个服务商 · $modelCount 个模型"


    // Notices & ViewModel Messages
    override val noticeAuthLinkCopied = "授权链接已复制到剪贴板"
    override val noticeAuthLinkCopiedBrowser = "授权链接已复制到剪贴板，请在浏览器中打开"
    override val noticeSwitchAlreadyRunning = "已有账号切换任务正在执行，请稍后再试"
    override fun noticeSwitchResult(summary: String) = "账号切换结果：$summary"
    override fun noticeSwitchFailed(error: String) = "切换账号失败: $error"
    override fun noticeAccountNotFound(idOrEmail: String) = "未找到账号: $idOrEmail"
    override val noticeQuotaAutoRefreshEnabled = "已更新配额自动刷新配置"
    override val noticeQuotaAutoRefreshDisabled = "已停用配额自动刷新"
    override val noticeAccountRemoved = "已移除账号"
    override val noticeTokenRefreshed = "账号凭据已成功刷新"
    override fun noticeTokenRefreshFailed(error: String) = "凭据刷新失败: $error"
    override val noticeRemarkUpdated = "已更新账号备注"
    override fun noticeCleanAccountsSuccess(count: Int) = "已清理 $count 个异常/过期账号"
    override fun noticeCleanAccountsFailed(error: String) = "清理失败: $error"
    override fun noticeBatchImportSuccess(count: Int) = "成功批量导入 $count 个账号"
    override fun noticeBatchImportPartial(successCount: Int, failedCount: Int) =
        "批量导入完成：成功 $successCount 个，已跳过 $failedCount 个无效 Token"

    override fun noticeBatchImportFailedAll(failedCount: Int) =
        "批量导入失败：所有输入的 $failedCount 个 Token 均已失效或被撤销"

    override val noticeQuotasUpdatedAll = "已更新所有账号配额数据"
    override fun noticeQuotasUpdateFailedAll(error: String) = "配额刷新异常: $error"
    override val noticeQuotaRefreshedSingle = "已刷新账号配额"
    override val noticeQuotaNeedsVerification = "账号需要安全验证，请在卡片中查看指引"
    override fun noticeQuotaRefreshFailedSingle(error: String) = "配额拉取失败: $error"
    override fun switchStatusNotAvailable(target: String) = "$target 当前不可用"
    override fun switchStatusConfigured(target: String) = "$target 已配置"
    override fun switchStatusConfirmed(target: String) = "$target 已生效"
    override fun switchStatusPendingRestart(target: String) = "$target 待确认重启"
    override fun switchStatusFailed(target: String) = "$target 未确认生效"

    // Add Account Dialog & Import
    override val accountsAddTabOAuth = "Google 浏览器登录 (OAuth)"
    override val accountsAddTabTokenImport = "Token / JSON 导入"
    override val accountsAddSelectJsonFileTitle = "选择账号备份 JSON 文件"
    override val accountsAddInvalidAuthCode = "未识别出有效授权码，请确认完整 URL"
    override val accountsAddReopenBrowser = "重新在浏览器打开"
    override val accountsAddOpenBrowser = "在浏览器中打开授权"
    override val accountsAddCopyAuthUrl = "复制授权链接"
    override val accountsAddCancelAuth = "取消授权"
    override val accountsAddFallbackManualHint = "若自动回调受阻，可将浏览器地址栏中的完整网址复制粘贴至下方："
    override val accountsAddFallbackManualPlaceholder = "http://127.0.0.1:41321/... 或授权码"
    override val accountsAddSubmit = "提交"
    override val accountsAddTokenBatchDesc =
        "支持粘贴单个/多行 Refresh Token（每行一个）、Cockpit 导出的 JSON 数组，或直接选择备份文件。"
    override val accountsAddImportJsonFile = "导入 JSON 文件"
    override val accountsAddPasteClipboard = "从剪贴板粘贴"
    override val accountsAddTokenPlaceholder = "粘贴 1//0g... 字符串（支持多行批量粘贴或 JSON 数组/对象）"
    override fun accountsAddRecognizedCount(count: Int, preview: String) = "已识别 $count 个有效账号凭据 $preview"
    override val accountsAddUnrecognizedTokens = "未能识别出有效的 Refresh Token 或 JSON 数据"
    override val accountsAddImporting = "正在验证并导入账号..."
    override fun accountsAddConfirmImport(count: Int) = when {
        count > 1 -> "批量导入账号 ($count 个)"
        count == 1 -> "确认导入账号 (1 个)"
        else -> "确认导入账号"
    }

    // Other UI Components & Relative Times
    override val settingsAccountAndAppCardTitle = "账号与应用设置"
    override val timeNeverRefreshed = "从未刷新"
    override val timeJustNow = "刚刚更新"
    override fun timeMinutesAgo(min: Long) = "上次刷新 $min 分钟前"
    override fun timeHoursAgo(hours: Long) = "上次刷新 $hours 小时前"
    override fun timeDaysAgo(days: Long) = "上次刷新 $days 天前"
}

object AdvancedStringsEn : AdvancedStrings {
    override val accountsSwitchDialogTitle = "Switch Account"
    override val accountsSwitchSelectTargetTitle = "Select Target Applications"
    override val accountsSwitchStatusIdeNotInstalled = "Not installed · Antigravity IDE not detected"
    override val accountsSwitchStatusIdeRunning = "Running · Will safely exit and restart"
    override val accountsSwitchStatusIdeStopped = "Stopped · Updates credentials only, waiting for manual launch"
    override val accountsSwitchSharedTitleCli = "Antigravity CLI (Shared Credentials)"
    override val accountsSwitchSharedTitleSystem = "System Shared Credentials (CLI / Local)"
    override val accountsSwitchStatusAppRunning = "App is running · Will safely exit and restart"
    override val accountsSwitchStatusAppStopped = "App is stopped · Updates credentials only, waiting for manual launch"
    override val accountsSwitchStatusCliOnly = "App not installed · Syncs ~/.gemini/ credentials for CLI"
    override val accountsSwitchStatusNone =
        "No client detected · Only updates Studio active account and shared credentials"
    override val accountsSwitchRememberChoice = "Remember selection"
    override val accountsSwitching = "Switching..."
    override val accountsSwitchConfirmRestart = "Confirm & Restart"
    override val accountsSwitchConfirm = "Confirm Switch"
    override val accountsSwitchTargetIde = "Antigravity IDE"
    override val accountsSwitchTargetAppCli = "Antigravity App & CLI"
    override val accountsSwitchTargetAllShared = "Antigravity App, CLI & VS Code Extension"
    override val accountsSwitchSharedTitleCliExtension = "Antigravity CLI & VS Code Extension"
    override val accountsSwitchSharedTitleExtension = "VS Code Extension (Shared Credentials)"
    override val accountsSwitchStatusExtensionRunning = "Extension running · Will refresh background service for new account"
    override val accountsSwitchStatusAppAndExtensionRunning = "App & Extension running · Will restart to apply new account"
    override val accountsSwitchAutoRestartTitle = "Restart running hosts automatically"
    override val accountsSwitchAutoRestartSubtitle = "Running host(s) detected. Automatically restart after switch; if unchecked, only updates credentials"

    override val hotSwitchTaskAlreadyRunning = "Another account switch task is already running, please try again later"

    // Quota Auto-Refresh Dialog
    override val quotaRefreshTitle = "Quota Auto-Refresh Frequency"
    override val quotaRefreshSubtitle = "Automatically sync remaining quotas and reset times in the background"
    override val quotaRefreshActiveIntervalTitle = "Active Account Refresh Interval"
    override val quotaRefreshBackgroundIntervalTitle = "Other Accounts Refresh Interval"
    override val quotaRefreshCustomOption = "Custom…"
    override val quotaRefreshPlaceholderActive = "e.g. 45"
    override val quotaRefreshPlaceholderBackground = "e.g. 15"
    override val quotaRefreshActiveHint =
        "For the account currently in use by IDE or proxy. Shorter intervals detect quota exhaustion and recovery faster."
    override val quotaRefreshBackgroundHint =
        "For backup accounts pool. Kept updated for seamless relay; longer intervals help prevent rate limits."
    override val quotaRefreshDefaultSummary = "Default: Active account 1 min, other accounts 10 min"
    override val quotaRefreshResetDefault = "Reset to Default"
    override val quotaRefreshUnitSecond = "sec"
    override val quotaRefreshUnitMinute = "min"
    override val quotaRefreshUnitHour = "hr"
    override fun quotaRefreshPresetRecommended(label: String) = "$label (Recommended)"
    override val quotaRefreshOptionNever = "Never"
    override val quotaRefreshInputInvalid = "Please enter a valid interval value"
    override fun quotaRefreshMinActiveSeconds(sec: Int) = "Minimum interval for active accounts is $sec seconds"
    override fun quotaRefreshMinBackgroundMinutes(min: Int) = "Minimum interval for other accounts is $min minutes"
    override fun quotaRefreshMaxHours(hr: Int) = "Maximum interval is $hr hour(s)"

    // Account Cards & Screen
    override fun accountsLastSyncTime(time: String) = "Quota last synced: $time"
    override val accountsSyncToOtherHost = "Sync login to other clients"
    override val accountsSetAsActiveTooltip = "Switch to this account"
    override val accountsRefreshThisTooltip = "Refresh quota for this account"
    override val accountsRefreshingTooltip = "Refreshing quota..."
    override val accountsDeleteThisTooltip = "Delete this account"
    override val accountsMoreActionsTooltip = "More actions"
    override fun accountsModelFamily(label: String) = "$label Models"
    override val accountsModelServing = "Serving"
    override val accountsQuotaFiveHour = "5-Hour Quota"
    override val accountsQuotaWeekly = "Weekly Quota"
    override val accountsFetchingQuota = "Fetching quota data..."
    override val accountsNoQuotaData = "No Data"
    override val accountsQuotaResetSoon = "Resetting soon"
    override val accountsQuotaFull = "● 100% Available"
    override val accountsQuotaResetInSuffix = " left"

    // Time & Countdown formatting
    override fun formatCountdownDaysHours(days: Long, hours: Long) = "${days}d ${hours}h"
    override fun formatCountdownDays(days: Long) = "${days}d"
    override fun formatCountdownHoursMinutes(hours: Long, minutes: Long) = "${hours}h ${minutes}m"
    override fun formatCountdownHours(hours: Long) = "${hours}h"
    override fun formatCountdownMinutes(minutes: Long) = "${minutes}m"
    override val formatCountdownLessThanMinute = "< 1m"

    // Quota natural language descriptions
    override val quotaDescFiveHourFull = "5-hour quota is full and ready to use"
    override val quotaDescWeeklyFull = "Weekly quota is full and ready to use"
    override val quotaDescGeneralFull = "Quota is full and ready to use"
    override fun quotaDescFiveHourResetting(timeStr: String) = "5-hour quota partially used, resets in $timeStr"
    override fun quotaDescWeeklyResetting(timeStr: String) = "Weekly quota partially used, resets in $timeStr"
    override fun quotaDescGeneralResetting(timeStr: String) = "Quota resets in $timeStr"

    // Quota Window
    override val quotaWindowFiveHour = "5-Hour Quota"
    override val quotaWindowWeekly = "Weekly Quota"
    override val quotaWindowDaily = "Daily Quota"
    override val quotaWindowGeneral = "Period Quota"
    override val accountsSearchPlaceholder = "Search email, note, or name..."
    override val accountsSortByDefault = "Gemini Routing Order"
    override val accountsDirectionSection = "Order"
    override fun accountsGeminiWindowField(weekly: Boolean, isQuota: Boolean) =
        "Gemini ${if (weekly) "weekly" else "5-hour"} ${if (isQuota) "remaining" else "reset"}"
    override val accountsSortSection = "Sort by"
    override val accountsSortSectionSmart = "Smart Routing"
    override val accountsSortSectionQuota = "Quota & Reset"
    override val accountsSortSectionBasic = "Account Properties"
    override val accountsSortRoutingOrder = "Routing Order"
    override val accountsSortFiveHourQuota = "5-Hour Quota"
    override val accountsSortWeeklyQuota = "Weekly Quota"
    override val accountsSortFiveHourReset = "5-Hour Reset"
    override val accountsSortWeeklyReset = "Weekly Reset"
    override val accountsDirectionAsc = "Ascending"
    override val accountsDirectionDesc = "Descending"
    override val accountsDisplayOnlyHint = "Display only; does not affect routing."
    override fun accountsDefaultSortHint(descending: Boolean) =
        if (descending) "Eligible accounts with the earliest weekly reset appear first for Failover and Reset First.\nThe 5-hour quota is an admission check and does not affect the weekly reset score."
        else "Eligible accounts with the latest weekly reset appear first; the earliest reset is at the bottom.\nThe 5-hour quota is an admission check and does not affect the weekly reset score."
    override fun accountsGeminiFieldSortHint(descending: Boolean, isQuota: Boolean) =
        if (isQuota) {
            if (descending) "Most remaining quota at the top." else "Least remaining quota at the top."
        } else {
            if (descending) "Latest reset at the top." else "Earliest reset at the top."
        }
    override fun accountsClaudeFieldSortHint(descending: Boolean, isQuota: Boolean) =
        if (isQuota) {
            if (descending) "Claude accounts with highest quota first." else "Claude accounts with lowest quota first."
        } else {
            if (descending) "Claude accounts with latest reset first." else "Claude accounts with earliest reset first."
        }
    override val accountsGeminiStandbyHint = "Recommended Gemini backup candidates, not a promise for the next request"
    override val accountsSortByClaudePriority = "Claude Routing Order"
    override fun accountsSortByClaudePriorityTooltip(descending: Boolean) =
        if (descending) "Eligible Claude accounts with the earliest weekly reset appear first for Failover and Reset First."
        else "Eligible Claude accounts with the latest weekly reset appear first; the earliest reset is at the bottom."
    override val accountsSortByClaudeAvailability = "Claude Availability"
    override fun accountsSortByClaudeAvailabilityTooltip(descending: Boolean) =
        if (descending) "Pending verification at the top (pending verification → untested → rate limited → available)."
        else "Available at the top (available → rate limited → untested → pending verification)."
    override val accountsSortByEmailAsc = "Sort by Email"
    override val accountsSortFieldEmail = "Email"
    override val accountsSortByEmailAscTooltip = "Sort alphabetically by account email"
    override fun accountsClaudeScreeningRunningTooltip(finished: Int, total: Int) =
        "Claude screening running in background ($finished/$total), click to view progress"
    override val accountsAddAccountTooltip = "Add single Refresh Token or import in bulk"
    override val accountsRefreshAllTooltip = "Concurrently refresh quotas for all accounts"
    override fun accountsAutoRefreshTooltip(activeSec: Int, bgMin: Int): String {
        if (activeSec <= 0 && bgMin <= 0) return "Quota auto-refresh: Disabled"
        val activeStr = if (activeSec <= 0) "Never" else if (activeSec >= 60 && activeSec % 60 == 0) "${activeSec / 60}m" else "${activeSec}s"
        val bgStr = if (bgMin <= 0) "Never" else "${bgMin}m"
        return "Quota auto-refresh: Active $activeStr / Other $bgStr"
    }

    override val accountsPrivacyHideTooltip = "Enable privacy mode to mask email"
    override val accountsPrivacyShowTooltip = "Disable privacy mode to show full email"
    override val accountsExportSectionHeader = "Export Accounts"
    override val accountsExportCopyToClipboard = "Copy All Accounts (JSON)"
    override val accountsExportSaveJson = "Export Accounts to JSON File..."
    override fun accountsExportCountBadge(count: Int) = if (count <= 1) "1 account" else "$count accounts"
    override fun accountsExportCopiedNotice(count: Int) = "Copied $count account credentials to clipboard"
    override fun accountsExportSuccessNotice(count: Int, filename: String) = "Exported $count credentials to $filename"
    override fun accountsExportFailedNotice(error: String) = "Failed to export file: $error"
    override val accountsExportDialogTitle = "Save Account Credentials"
    override fun accountsSearchNoMatch(query: String) = "No accounts found matching '$query'"
    override val accountsDeleteConfirmTitle = "Delete Account"
    override fun accountsDeleteConfirmMsg(email: String) =
        "Are you sure you want to remove '$email'? Auto-refresh and monitoring will stop."

    override val accountsDeleteConfirmBtn = "Delete"

    // Overview Screen & Hero Card
    override val overviewTodayRequests = "Recent Requests"
    override fun overviewRequestsUnit(count: Long) = "$count requests"
    override val overviewServiceUptime = "Service Uptime"
    override val overviewAvgLatency = "Avg Latency"
    override val overviewRouteUpstreamStatus = "Route Upstream"
    override val overviewOfficialDirect = "Official Direct"
    override fun overviewCustomUpstreamSummary(providerCount: Int, modelCount: Int) =
        "$providerCount providers · $modelCount models"


    // Notices & ViewModel Messages
    override val noticeAuthLinkCopied = "Authorization link copied to clipboard"
    override val noticeAuthLinkCopiedBrowser = "Auth link copied, please open in browser"
    override val noticeSwitchAlreadyRunning = "Another account switch task is already running, please try again later"
    override fun noticeSwitchResult(summary: String) = "Switch result: $summary"
    override fun noticeSwitchFailed(error: String) = "Account switch failed: $error"
    override fun noticeAccountNotFound(idOrEmail: String) = "Account not found: $idOrEmail"
    override val noticeQuotaAutoRefreshEnabled = "Quota auto-refresh config updated"
    override val noticeQuotaAutoRefreshDisabled = "Quota auto-refresh disabled"
    override val noticeAccountRemoved = "Account removed"
    override val noticeTokenRefreshed = "Account credentials refreshed successfully"
    override fun noticeTokenRefreshFailed(error: String) = "Failed to refresh credentials: $error"
    override val noticeRemarkUpdated = "Account note updated"
    override fun noticeCleanAccountsSuccess(count: Int) = "Cleaned up $count invalid/expired accounts"
    override fun noticeCleanAccountsFailed(error: String) = "Failed to clean accounts: $error"
    override fun noticeBatchImportSuccess(count: Int) = "Successfully imported $count accounts"
    override fun noticeBatchImportPartial(successCount: Int, failedCount: Int) =
        "Batch import completed: $successCount succeeded, $failedCount skipped"

    override fun noticeBatchImportFailedAll(failedCount: Int) =
        "Batch import failed: all $failedCount tokens are invalid"

    override val noticeQuotasUpdatedAll = "All account quotas updated"
    override fun noticeQuotasUpdateFailedAll(error: String) = "Quota refresh error: $error"
    override val noticeQuotaRefreshedSingle = "Account quota refreshed"
    override val noticeQuotaNeedsVerification = "Account requires security verification; please check instructions on the card"
    override fun noticeQuotaRefreshFailedSingle(error: String) = "Failed to fetch quota: $error"
    override fun switchStatusNotAvailable(target: String) = "$target currently unavailable"
    override fun switchStatusConfigured(target: String) = "$target configured"
    override fun switchStatusConfirmed(target: String) = "$target active"
    override fun switchStatusPendingRestart(target: String) = "$target pending restart"
    override fun switchStatusFailed(target: String) = "$target verification failed"

    // Add Account Dialog & Import
    override val accountsAddTabOAuth = "Google Sign In (OAuth)"
    override val accountsAddTabTokenImport = "Token / JSON Import"
    override val accountsAddSelectJsonFileTitle = "Select Accounts JSON Backup File"
    override val accountsAddInvalidAuthCode = "Invalid auth code, please verify full URL"
    override val accountsAddReopenBrowser = "Reopen in Browser"
    override val accountsAddOpenBrowser = "Open in Browser"
    override val accountsAddCopyAuthUrl = "Copy Auth Link"
    override val accountsAddCancelAuth = "Cancel Auth"
    override val accountsAddFallbackManualHint = "If auto-callback is blocked, paste the full URL from browser below:"
    override val accountsAddFallbackManualPlaceholder = "http://127.0.0.1:41321/... or Auth Code"
    override val accountsAddSubmit = "Submit"
    override val accountsAddTokenBatchDesc =
        "Supports pasting single/multi-line Refresh Tokens, Cockpit exported JSON arrays, or backup files."
    override val accountsAddImportJsonFile = "Import JSON File"
    override val accountsAddPasteClipboard = "Paste from Clipboard"
    override val accountsAddTokenPlaceholder = "Paste 1//0g... tokens (Supports multi-line batch or JSON)"
    override fun accountsAddRecognizedCount(count: Int, preview: String) =
        "Recognized $count valid account credentials $preview"

    override val accountsAddUnrecognizedTokens = "Unable to recognize valid Refresh Token or JSON data"
    override val accountsAddImporting = "Validating and importing accounts..."
    override fun accountsAddConfirmImport(count: Int) = when {
        count > 1 -> "Import $count Accounts"
        count == 1 -> "Import 1 Account"
        else -> "Confirm Import"
    }

    // Other UI Components & Relative Times
    override val settingsAccountAndAppCardTitle = "Accounts & Applications"
    override val timeNeverRefreshed = "Never synced"
    override val timeJustNow = "Just now"
    override fun timeMinutesAgo(min: Long) = "Synced $min min ago"
    override fun timeHoursAgo(hours: Long) = "Synced $hours hr ago"
    override fun timeDaysAgo(days: Long) = "Synced $days d ago"
}
