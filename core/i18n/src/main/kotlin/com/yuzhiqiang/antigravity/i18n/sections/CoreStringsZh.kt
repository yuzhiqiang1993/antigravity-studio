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

    override val routingTitle = "路由状态全景"
    override val routingSubtitle = "全链路实时请求调度、模型分流与决策追踪"
    override val routingIdleTitle = "等待会话接入"
    override val routingIdleDesc = "客户端发送请求时，实时动态展示目标模型与路由策略"

    override val accountsStorageWarning = "账号文件读取异常。写入前会保全原文件；请查看下方诊断和备份位置。"
    override val accountsSubtitle = "管理多个账号的额度与重置时间，按需一键切换"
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
    override val accountsBadgeSuspended = "待命中"
    override val accountsBadgeSuspendedPreemptiveLabel = "待命中"
    override val accountsBadgeSuspendedQuotaLowLabel = "额度告急"
    override val accountsBadgeSuspendedRateLimitedLabel = "官方限流"
    override val accountsBadgeSuspendedPreemptive = "重置优先调度让位待命中"
    override val accountsBadgeSuspendedQuotaLow = "配额跌破安全线，已触发故障转移"
    override val accountsBadgeSuspendedRateLimited = "遭遇 429 限流冷却，已触发故障转移"

    override fun accountsBadgeSuspendedPreemptiveTooltip(servingEmail: String?) =
        if (servingEmail.isNullOrBlank()) "重置优先让位待命中：周配额即将清零，正由临期账号优先抢跑消耗，主号暂时待命"
        else "重置优先让位待命中：当前由临期账号 ($servingEmail) 优先抢跑消耗即将清零的周配额，主号暂时待命"

    override fun accountsBadgeSuspendedQuotaLowTooltip(threshold: Int, servingEmail: String?) =
        if (servingEmail.isNullOrBlank()) "配额跌破安全线，已触发故障转移"
        else "配额跌破安全线，已触发故障转移：当前 5 小时额度小于等于 $threshold% 安全线或周额度已耗尽，由备用号 ($servingEmail) 接管服务；主号额度重置后自动切回"

    override fun accountsBadgeSuspendedRateLimitedTooltip(servingEmail: String?) =
        if (servingEmail.isNullOrBlank()) "遭遇 429 限流冷却，已触发故障转移"
        else "遭遇 429 限流冷却，已触发故障转移：主号遭遇官方限流正在冷却，由备用号 ($servingEmail) 临时接管；冷却结束后自动切回"

    override val accountsHostTooltipAppCli = "当前账号已登录至 Antigravity 与 CLI"
    override val accountsHostTooltipIde = "当前账号已登录至 Antigravity IDE"
    override val accountsHostTooltipAll = "当前账号已同时登录至 Antigravity IDE、Antigravity 与 CLI"
    override val accountsBadgeRelayServing = "接管中"
    override val accountsBadgeRelayServingTooltip = "故障转移接管中：主号发生故障，正由本账号接管服务"
    override val accountsBadgeExpiringServing = "使用中"
    override val accountsBadgeExpiringServingTooltip = "重置优先服务中：周配额即将清零，正优先使用消耗"
    override val accountsSessionStateUnknown = "会话状态待确认"
    override val accountsSessionStateUnknownTooltip = "暂时无法确认会话是否仍在执行，恢复有效观测后会自动更新。"
    override val accountsBadgeRoundRobinPool = "均衡池"
    override val accountsBadgeRoundRobinPoolTooltip = "负载均衡成员，参与请求轮流分发"
    override fun accountsBadgeSessionBound(count: Int) = "$count 个会话"
    override fun accountsBadgeSessionBoundTooltip(count: Int) = "当前已分配 $count 个会话"
    override val accountsBadgeRestricted = "待验证"
    override val accountsBadgeExpired = "失效"
    override fun accountsHeaderExpiredBadge(count: Int) = "$count 失效"
    override fun accountsHeaderExpiredTooltip(count: Int) = "$count 个账号登录凭据已失效，点击定位查看"
    override val accountsBadgeError = "异常"
    override val accountsTierProPaid = "Pro"
    override val accountsTierProPaidTooltip = "Google AI Pro"
    override val accountsTierProExpiring = "Pro"
    override val accountsTierProExpiringTooltip = "Google AI Pro"
    override val accountsTierProGeminiOnly = "Pro"
    override val accountsTierProGeminiOnlyTooltip = "Pro (仅限 Gemini)"
    override val accountsClaudeRestrictedTitle = "Claude 模型族"
    override val accountsClaudeRestrictedDescription = "渠道未授权 Claude，仅支持 Gemini 系列模型"
    override val accountsClaudeRestrictedTooltip = "根据 Google 官方政策，第三方模型（Claude 等）仅向商业付费 Pro / Ultra 用户开放。当前计划未包含 Claude 访问权限。"
    override fun accountsModelTabGemini(count: Int): String = "Gemini ($count)"
    override fun accountsModelTabClaude(count: Int): String = "Claude ($count)"
    override val accountsClaudeSearchNoMatch: String = "未找到支持 Claude 模型的匹配账号"
    override val accountsAnomalyRestrictedTitle = "账号待验证 (403 Forbidden)"
    override val accountsAnomalyExpiredTitle = "凭据失效 (401 Unauthorized)"
    override val accountsAnomalyErrorTitle = "配额拉取异常"
    override val accountsAnomalyRestrictedSuggestion = "请复制验证链接并在已登录该账号的浏览器窗口中打开完成扫码验证（或在 Antigravity 中手动登录该账号完成验证）。验证通过后点击下方「刷新账号」，或将该账号移除后重新添加登录。"
    override val accountsAnomalyExpiredSuggestion = "账号登录凭据已过期或被撤销。请在 Antigravity 中重新登录，或在 Studio 中重新授权导入该账号。"
    override val accountsAnomalyErrorSuggestion = "接口请求异常，请先检查网络或代理连通性；若已在 Antigravity 中登录，可稍后点击卡片右下角 ⟳ 刷新重试。"
    override val accountsAnomalyViewMoreHint = "点击查看更多信息"
    override val accountsAnomalyCopyVerificationUrl = "复制链接"
    override val accountsAnomalyRawErrorLabel = "接口原始报错："
    override val accountsAnomalySuggestionLabel = "后续操作建议："
    override val accountsAnomalyCopyError = "复制错误信息"
    override val accountsAnomalyRefreshAccount = "刷新账号"
    override val accountsAnomalyAcknowledge = "我知道了"
    override val accountsQuotaRestricted = "待验证"
    override val accountsQuotaFetchFailed = "获取失败"
    override val accountsClickToViewSession = "点击跳转查看会话"
    override val accountsRelaySwitchToHost = "切回主账号"
    override val accountsRelayConfigSaved = "调度配置已保存"
    override val accountsRelayAutomaticRestored = "已切回主账号，后续额度不足时仍会自动切换备用账号"
    override fun accountsRelayNotice(from: String, to: String, reason: String) = "$from $reason，已自动切换至 $to 接力服务。"
    override val accountsRelayReasonRateLimit = "遇到限流（429）"
    override val accountsRelayReasonAuth = "凭据刷新失败"
    override val accountsRelayReasonForbidden = "权限受限（403）"
    override val accountsRelayTokenRefreshed = "凭据已刷新，正在重试请求"
    override fun accountsAllExhaustedError(modelOrFamily: String) = "账号池中没有符合 $modelOrFamily 调度条件的账号，已停止重试。"
    override fun accountsQuotaExhaustedError(modelOrFamily: String) = "账号池中针对 $modelOrFamily 的账号额度已耗尽，已停止重试。"
    override fun accountRateLimitedError(accountEmail: String, modelOrFamily: String) = "账号 $accountEmail 遭遇官方 429 限流，已停止重试。"
    override fun accountsAllRateLimitedError(modelOrFamily: String) = "账号池中针对 $modelOrFamily 的账号当前均处于 429 限流中，已停止重试。"
    override fun accountsAllBelowThresholdError(modelOrFamily: String, thresholdPercent: Int) = "账号池中针对 $modelOrFamily 的账号额度均低于设定门槛（当前 $thresholdPercent%），已停止重试。"
    override fun accountsNoneAvailableError(modelOrFamily: String) = "账号池中没有可用于 $modelOrFamily 的有效账号，已停止重试。"
    override fun accountsClaudeRestrictedError() = "账号池中针对 Claude 的账号均处于受限状态，已停止重试。"
    override fun accountForbiddenError(accountEmail: String, modelOrFamily: String) = "账号 $accountEmail 遭遇 403 权限拒绝且无可用备用账号，已停止重试。"
    override val commonFetchFailed = "拉取失败"
    override fun claudeModelFetchFailed(error: String) = "拉取官方 Claude 模型失败: $error"
    override fun claudeModelSyncSuccess(count: Int) = "已同步 $count 个官方 Claude 族模型"
    override val claudeModelSyncEmpty = "官方账号未返回任何 Claude 族模型"
    override fun claudeScreeningCompleteSuccess(count: Int) = "Claude 检测完成：$count 个账号可用"
    override val claudeScreeningCompleteNone = "Claude 检测完成：未发现可用账号"
    override val claudeScreeningStopped = "已停止 Claude 检测"
    override val accountsWakeTitle = "一键唤醒"
    override val accountsWakeDesc = "激活 5 小时配额窗口，快速恢复额度可用。"
    override val accountsWakeMenuLabel = "一键唤醒..."
    override val accountsWakeTargetGemini = "🌟 Gemini"
    override val accountsWakeTargetClaude = "⚡ Claude"
    override val accountsWakeConcurrencyLabel = "并发数"
    override fun accountsWakeConcurrencyHint(recommended: Int, min: Int, max: Int) =
        "建议 $recommended · 范围 $min~$max"
    override val accountsWakeSelectAll = "全选"
    override val accountsWakeDeselectAll = "全不选"
    override val accountsWakeSelectOnlyInactive = "仅未激活 5H"
    override val accountsWakeStartBtn = "执行"
    override val accountsWakeStopBtn = "停止"
    override fun accountsWakeSelectedSummary(selectedCount: Int, concurrency: Int) =
        "已选 $selectedCount 个账号 · 并发 $concurrency"
    override fun accountsWakeSelectedGroupSummary(groupSelected: Int, groupTotal: Int) =
        " (当前组 $groupSelected/$groupTotal)"
    override fun accountsWakeStatusRunning(current: Int, total: Int) = "处理中 ($current/$total)"
    override val accountsWakeStatusSuccess = "可用"
    override val accountsWakeStatusPartial = "部分可用"
    override val accountsWakeStatusRateLimited = "限流 (429)"
    override val accountsWakeStatusFailed = "不可用"
    override val accountsWakePromptLabel = "提示词"
    override val accountsWakePromptReset = "恢复默认"
    override val accountsWakeDefaultPrompt = "hi，你是什么模型"
    override val accountsWakePromptPlaceholder = "输入发送给模型的提示词，例如：hi，你是什么模型"
    override val accountsWakeDetailsRequest = "提示词"
    override val accountsWakeDetailsModel = "模型"
    override val accountsWakeDetailsNoResponse = "暂无回复"
    override val accountsWakeDetailsPendingCall = "等待调用"
    override val accountsWakeDetailsCalling = "正在发送请求..."
    override val accountsWakeFilterEmpty = "当前筛选条件下无账号"
    override val accountsWakeResetFilter = "重置筛选"
    override val accountsWakeStep1Title = "1. 选账号"
    override val accountsWakeStep2Title = "2. 模型与参数"
    override val accountsWakeStep3Title = "3. 执行与结果"
    override val accountsWakeNextStep = "下一步：配置参数"
    override val accountsWakePrevStep = "上一步"
    override val accountsWakeRunInBackground = "后台运行"
    override val accountsWakeReconfigure = "重新配置"
    override val accountsWakeCompleteBtn = "完成"
    override val accountsWakeStep3RunningHint = "正在执行，可随时切到后台"
    override fun accountsWakeStep3FinishedSummary(success: Int, failed: Int, total: Int) =
        "执行完毕：成功 $success，失败 $failed (共 $total 个)"
    override val accountsWakeWindowInactive = "未激活"
    override fun accountsWakeSuccessNotice(count: Int) = "已完成 $count 个账号的唤醒"
    override val accountsProxyConfigTitle = "专属网络代理"
    override val accountsProxyConfigDesc = "为该账号配置独立的出网代理"
    override val accountsProxyInheritGlobal = "跟随全局网络代理 (默认)"
    override val accountsProxyInheritGlobalDesc = "该账号出网请求将跟随全局设置中的网络代理配置，无需独立维护"
    override val accountsProxyCustomDedicated = "配置独立专属代理"
    override val accountsDedicatedProxyUpdated = "专属代理配置已更新"
    override val accountsProxyHost = "代理主机 / IP"
    override val accountsProxyPort = "代理端口"
    override val accountsProxyUsername = "用户名 (选填)"
    override val accountsProxyPassword = "密码 (选填)"
    override val accountsProxyTestBtn = "测试代理连通性"
    override val accountsProxyTesting = "正在测试代理..."
    override val accountsProxyTestSuccess = "代理连接正常"
    override fun accountsProxyTestFailed(reason: String) = "代理连接失败: $reason"
    override val relayDialogTitle = "账号池调度设置"
    override val relayDialogSubtitle = "仅对本地代理生效。故障转移优先使用主号，主号不合格时按周重置时间选择备用号；重置优先从全池合格账号中优先使用周额度更早重置者。"

    // Account Pool Relay Config Dialog Refactoring (G1 - G7)
    override val relayDialogStatusRelaying = "接力服务中"
    override val relayDialogStrategyLabel = "调度策略"
    override val relayDialogStrategyResetFirst = "重置优先"
    override val relayDialogStrategyFailover = "故障转移"
    override val relayDialogStrategySticky = "粘性会话"
    override val relayDialogStrategyRoundRobin = "负载均衡"
    override val relayDialogStrategyResetFirstTooltip = "主号与备用号共同竞选，资格合格且周额度最早重置的账号先服务"
    override val relayDialogStrategyFailoverTooltip = "主号合格时始终使用主号；周额度小于等于 0、5 小时余量小于等于阈值或遭遇 429 时切号"
    override val relayDialogStrategyStickyTooltip = "每个对话/窗口独立绑定专属账号，上下文稳定不串号"
    override val relayDialogStrategyRoundRobinTooltip = "每个请求在可用账号间轮流分发，均摊配额流速"
    override val relayDialogStrategyResetFirstDesc = "配额防浪费首选。\n主号与备用号共同参加选号；只从周额度大于 0、5 小时余量高于阈值且未处于 429 冷却的账号中，优先选择周额度最早重置者。周额度小于等于 0 或 5 小时余量小于等于阈值时立即切号；没有合格账号时不放宽门槛。"
    override val relayDialogStrategyFailoverDesc = "单号主力日常开发首选。\n主号符合选号资格时始终使用主号。主号周额度小于等于 0、5 小时余量小于等于阈值或遭遇 429 时，才从合格备用号中按周重置时间选号；主号恢复合格后自动切回。"
    override val relayDialogStrategyStickyDesc = "多项目并行首选。\n为每一个新打开的对话或项目窗口分配一个独立账号，并在该会话周期内保持固定绑定。多项目并行互不争抢配额，且能保持模型上下文缓存稳定。"
    override val relayDialogStrategyRoundRobinDesc = "超高频并发代码补全首选。\n采用请求级轮询分发，将每次补全或调用均匀摊到池内各个可用账号上，最大化利用并发，有效平摊单号限流风险。"
    override val relayDialogSelectionHelpTitle = "选号机制"
    override val relayDialogSelectionHelpTooltip = "选号规则：\n• 故障转移在主号合格时始终使用主号；主号周额度小于等于 0、5 小时余量小于等于阈值或遭遇 429 时立即切号；\n• 重置优先让主号与备用号共同竞选；\n• 两种策略均要求周额度大于 0、5 小时余量高于阈值、周重置时间有效且不在 429 冷却；\n• 合格账号按周额度重置时间从早到晚排序；没有合格账号时不放宽门槛。"

    override fun strategySelectionLogicTitle(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): String =
        when (strategy) {
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> "故障转移·选号机制"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> "重置优先·选号机制"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> "粘性会话·选号机制"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> "负载均衡·选号机制"
        }

    override fun strategySelectionLogicSummary(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): String =
        when (strategy) {
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY ->
                "主号合格时始终使用主号；只有周额度小于等于 0、5 小时余量小于等于阈值或遭遇 429 时才切到备用号。"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST ->
                "主号与备用号共享同一合格账号池，按周重置时间从早到晚排序，5 小时余量只用于资格判断。"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION ->
                "每个新对话或项目窗口独立绑定专属账号，会话周期内保持稳定，保障上下文缓存与隔离。"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN ->
                "请求级轮询分发，在全池健康账号间均匀摊薄高频调用与并发，有效平摊单号限流风险。"
        }

    override fun strategySelectionLogicRules(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): List<Pair<String, String>> =
        when (strategy) {
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> listOf(
                "主号优先服务" to "主号周额度大于 0、5 小时余量高于阈值、周重置时间有效且未处于 429 冷却时，始终由主号提供服务。",
                "触发故障转移" to "主号周额度小于等于 0、5 小时余量小于等于阈值或遭遇 429 冷却时，系统立即切入备用号选举。",
                "备用号选举接管" to "备用号必须周额度大于 0、5 小时余量高于阈值、周重置时间有效且未处于 429 冷却；多个合格账号按周重置时间从早到晚排序。",
                "无合格账号" to "没有合格备用号时不放宽门槛，不选择周额度为零或仍在冷却的账号，并报告无可用账号。"
            )
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> listOf(
                "配额防浪费优先" to "官方免费额度到期会自动清零刷新，未用完直接作废；本策略以榨干即将过期的配额为首要目标。",
                "统一候选资格" to "账号必须有当前模型族大于 0 的周额度和有效未来重置时间，5 小时余量高于阈值且未处于 429 冷却；周额度小于等于 0 或 5 小时余量小于等于阈值时立即切号。",
                "周额度倒计时选举" to "主号与备用号在同一个合格池中竞选，周额度重置时间最早者优先；重置时间相同则周余量较高者优先。",
                "无合格账号" to "没有合格账号时不放宽门槛，不选择周额度为零或仍在冷却的账号，并报告无可用账号。"
            )
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> listOf(
                "会话专属固定绑定" to "每个新打开的对话或项目窗口首次调用时分配一个健康账号，并在该会话完整生命周期内持续固定绑定不变。",
                "保障上下文缓存" to "同一会话持续使用同一账号，保障模型 Prompt Cache 高命中率，且多项目多任务并行互不争抢配额。",
                "异常避让与动态迁移" to "仅当绑定的账号遭遇官方限流或额度彻底枯竭时，系统自动解除当前绑定并迁移至新健康账号继续服务。"
            )
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> listOf(
                "请求级轮询分发" to "每次 API 请求在全池健康可用账号之间按轮次均匀分发，实现轻量级请求分流与均摊。",
                "均摊高频调用与并发" to "高频调用与代码补全消耗均匀摊薄至池内多号，有效消除单号并发过载与 429 限流。",
                "健康动态维护" to "处于 429 冷却或额度低于警戒线的账号自动跳过，额度恢复或冷却结束后自动重新入列参与轮询。"
            )
        }
    override val relayDialogStrategyRulesHelp = "规则说明"
    override val relayDialogCandidateThresholdLabel = "5 小时额度准入门槛"
    override val relayDialogCandidateThresholdTooltip = "5 小时额度资格规则：\n• 当前服务账号 5 小时余量小于等于此阈值或周额度小于等于 0 时立即切号；\n• 两种策略的候选账号 5 小时余量都必须高于此阈值，且周额度大于 0；\n• 周额度为零、周重置时间无效或账号处于 429 冷却时不参与；\n• 没有合格账号时不放宽门槛，并报告无可用账号。"
    override val accountsPoolThresholdPrefix = "5 小时额度低于"
    override val accountsPoolThresholdSuffix = "换号"
    override fun accountsPoolThresholdBadge(percent: Int): String = "5 小时额度低于 $percent% 换号"
    override fun accountsPoolThresholdTooltip(percent: Int): String = "当前服务账号 5 小时剩余额度小于等于 $percent%（低于 $percent% 时，判定为额度告急并触发故障转移）或周额度小于等于 0 时立即切号。故障转移与重置优先只选 5 小时余量高于阈值、周额度大于 0 且未处于 429 冷却的账号；没有合格账号时不放宽门槛。"
    override val accountsPoolThresholdDefaultSuffix = "默认"
    override val relayDialogCandidateSectionTitle = "账号池"
    override fun relayDialogCandidateCount(selected: Int, total: Int) = "已选 $selected / $total 个账号"
    override val relayDialogSelectAll = "全选"
    override val relayDialogDeselectAll = "全不选"
    override val relayDialogFilterClaudeAvailable = "Claude 稳定可用"
    override val relayDialogFilterClaudeAvailableTooltip = "仅筛选通过检测、Claude 稳定可用的账号"
    override val relayDialogSearchPlaceholder = "搜索邮箱、备注或标签..."
    override val relayDialogCandidateEmptySearch = "未找到匹配的账号"
    override val relayDialogCandidateEmptyList = "暂无可调度的备用账号（宿主账号已在独立运行）"
    override val relayDialogEmptyClaudeAvailable = "未找到 Claude 稳定可用的账号"
    override val relayDialogEmptyTagCandidate = "未找到包含所选标签的候选账号"
    override val relayDialogEmptyCandidateWarning = "未选择任何账号，调度策略将无法生效"
    override val relayDialogStandbyPrimary = "待命备用"
    override val relayDialogStandbySecondary = "待命次选"
    override val relayDialogStandbyNormal = "待命"
    override val relayDialogPoolMember = "均衡成员"
    override val relayDialogSessionCandidate = "会话候选"
    override val relayDialogStandbyLowQuota = "额度耗尽"
    override val relayDialogStandbyInvalidToken = "凭据失效"
    override val relayDialogStandbyExcluded = "未启用"

    // Tray Dynamic Status
    override fun trayTooltipRelaying(servingEmail: String, hostEmail: String) = "Antigravity Studio - ⚡️ 正在接力: 由 $servingEmail 服务 (主号: $hostEmail)"
    override fun trayTooltipExpiring(servingEmail: String, hostEmail: String) =
        if (servingEmail == hostEmail || hostEmail == "--") "Antigravity Studio - ⏳ 临期优先: 当前响应 $servingEmail"
        else "Antigravity Studio - ⏳ 临期优先: 由 $servingEmail 服务 (入口: $hostEmail)"
    override fun trayTooltipRoundRobin(servingEmail: String, totalAccounts: Int) = "Antigravity Studio - 🔄 负载均衡: 当前出口 $servingEmail (全池共 $totalAccounts 个账号)"
    override fun trayTooltipSticky(servingEmail: String, hostEmail: String) =
        if (servingEmail == hostEmail || hostEmail == "--") "Antigravity Studio - 🔗 粘性会话: 当前响应 $servingEmail"
        else "Antigravity Studio - 🔗 粘性会话: 当前响应 $servingEmail (主号: $hostEmail)"
    override fun trayTooltipNormal(hostEmail: String) = "Antigravity Studio - 代理正常: $hostEmail"

    // Aggregate Capacity Pool & Relay Runway
    override val accountsAggregatePoolTitle = "Gemini 调度池"
    override val accountsAggregatePoolShortTitle = "Gemini 调度"
    override val accountsAggregatePoolClaudeTitle = "Claude 调度池"
    override val accountsAggregatePoolClaudeShortTitle = "Claude 调度"
    override val accountsRelayEnabledNotice = "已开启账号池调度"
    override val accountsRelayDisabledNotice = "已停用账号池调度"
    override val accountsRelayConfigureBtn = "调度配置"

    // Multi-Strategy Dispatch Runway & Badges
    override val accountsPoolStrategyResetFirst = "重置优先"
    override val accountsPoolStrategyRelay = "故障转移"
    override val accountsPoolStrategyRoundRobin = "负载均衡"
    override val accountsPoolStrategySticky = "粘性会话"
    override val accountsPoolStatusRelayStandby = "正在待命"
    override val accountsPoolStatusRelaying = "正在接力"
    override val accountsPoolStatusResetStandby = "待命竞跑中"
    override val accountsPoolStatusResetRelaying = "重置服务中"
    override val accountsPoolNoStandby = "暂无 Gemini 备用账号"
    override val accountsPoolStatusRoundRobin = "负载均衡已开启"
    override val accountsPoolDisabledStatus = "调度已关闭"
    override fun accountsPoolBindingCount(count: Int) = "已分配 $count 个会话"
    override val accountsPoolBindingDetails = "会话分配详情"
    override fun accountsPoolBindingAccountCount(count: Int) = "$count 个会话"
    override val accountsPoolNoAssignedSessions = "暂无分配中的会话"
    override val accountsPoolNoAssignedSessionsHint = "发起新对话后，系统将自动分配独立账号"
    override val accountsPoolAssignedSessionIdCopied = "已复制会话 ID"
    override fun accountsPoolAssignedToAccount(email: String) = "分配给 $email"

    // Relay dispatch details popover
    override val accountsPoolRelayDetails = "接力调度详情"
    override val accountsPoolRelayServingSection = "当前接力账号"
    override val accountsPoolRelayServingRelayDesc = "主账号额度告急，已自动切换为此账号接力服务"
    override fun accountsPoolRelayRuleTip(threshold: Int) = "主号周额度小于等于 0、5 小时余量小于等于 $threshold% 或遇到 429 时，转移至合格备用号"
    override val accountsPoolRelayingBadge = "正在接力"
    override val accountsPoolRelayTagGemini = "Gemini 接力"
    override val accountsPoolRelayTagClaude = "Claude 接力"
    override val accountsPoolRelayStandbyIdleTitle = "故障转移待命中"
    override val accountsPoolRelayStandbyIdleDesc = "当前主账号配额健康，暂未触发换号"
    override fun accountsPoolStatusRelayingMulti(count: Int) = "正在接力 · $count 个账号"

    // Round Robin details popover
    override val accountsPoolRoundRobinDetails = "负载均衡池详情"
    override val accountsPoolRoundRobinMembersSection = "参与分发调度的成员"
    override fun accountsPoolRoundRobinMemberCount(count: Int) = "$count 个健康账号"
    override val accountsPoolRoundRobinRuleTip = "每个请求在健康账号间轮流分发，均摊配额消耗，单号限流时自动冷却避让"
    override val accountsPoolRoundRobinNoMembers = "当前池内暂无可用健康账号"
    override val accountsPoolStatusReady = "就绪"
    override fun accountsPoolQuotaRemaining(percent: Int) = "剩余 $percent%"

    // Pool Total Quota Runway
    override val accountsPoolQuotaFiveHourLabel = "5h"
    override val accountsPoolQuotaWeeklyLabel = "周"
    override val accountsPoolQuotaFiveHourFullLabel = "5小时"
    override val accountsPoolQuotaWeeklyFullLabel = "周额度"
    override val accountsPoolQuotaOverview = "账号池总配额"
    override val accountsPoolQuotaTooltip = "当前可调度的 5 小时有效额度。周额度用完的账号已剔除，不计入容量。"
    override val accountsPoolQuotaKnownOnly = "按已同步账号的剩余配额实时累计"
    override val accountsPoolQuotaNoData = "暂无数据"
    override fun accountsPoolQuotaSampleCount(count: Int) = "$count 个账号"
    override fun accountsPoolQuotaWeeklyExhaustedCount(count: Int) = "$count 个周耗尽"
    override val accountsQuotaWeeklyExhaustedBadge = "待周重置"
    override fun accountsQuotaWaitWeeklyReset(countdown: String) =
        if (countdown.isBlank()) "随周配额恢复" else "待周重置 ($countdown)"

    // Account Tags & Groups
    override val accountsTagFilter = "标签"
    override val accountsTagSection = "分组与标签"
    override val accountsTagAll = "全部"
    override val accountsTagUntagged = "无标签"
    override val accountsTagAdd = "新建标签"
    override val accountsTagManage = "管理标签"
    override val accountsTagRename = "重命名标签"
    override val accountsTagDelete = "删除标签"
    override fun accountsTagDeleteConfirm(tag: String) = "确定删除标签“$tag”？该标签将从所有账号中解绑，账号本身不会被删除。"
    override val accountsManageTagsDialogTitle = "管理账号标签与备注"
    override val accountsCurrentTagsLabel = "已打标签"
    override val accountsQuickAddTagPlaceholder = "输入新标签并回车"
    override val accountsAvailableTagsLabel = "从已有标签中选择"
    override val accountsCustomNoteLabel = "账号个性备注 (可选)"
    override val accountsCustomNotePlaceholder = "输入备注说明，便于快速识别用途"
    override val accountsTagSaveSuccess = "标签与备注已更新"

    override val overviewProxyCardTitle = "本地代理服务"
    override val overviewProxyRunning = "运行中"
    override val overviewProxyStopped = "已停止"
    override val overviewCopyAddress = "复制地址"
    override val overviewCopiedProxyAddress = "已复制代理地址"
    override fun overviewGatewayRunningTooltip(port: Int) = "本地代理核心运行中 (端口: $port) · 点击复制地址"
    override val overviewGatewayStoppedTooltip = "本地代理核心未运行"

    // Overview Topology, Ticker & Gateway
    override val topologyTickerLatestDispatch = "调度信息："
    override val topologyTickerLatestCall = "调用信息："
    override val topologyTickerThirdPartyService = "第三方服务"
    override fun topologyTickerProviderInProgress(provider: String) = "正在通过 $provider 调用"
    override fun topologyTickerProviderSucceeded(provider: String) = "通过 $provider 调用成功"
    override fun topologyTickerProviderFailed(provider: String, statusCode: Int) = when (statusCode) {
        401, 403 -> "$provider 返回 $statusCode，请检查密钥或模型权限"
        404 -> "$provider 返回 404，请检查模型名称或接口地址"
        429 -> "$provider 请求过于频繁，请稍后重试或检查额度"
        in 500..599 -> "$provider 服务暂时不可用，请稍后重试"
        else -> "$provider 调用失败（$statusCode）"
    }
    override fun topologyTickerSessionContext(client: String, model: String) = "来自 $client 的会话 · 使用 $model 模型"
    override fun topologyTickerSubagentContext(client: String, model: String) = "来自 $client 的子代理 · 使用 $model 模型"
    override val topologySubagentBadge = "子代理"
    override fun topologyTickerUpstreamModel(model: String) = "上游 $model"
    override val topologyTickerUpstreamModelTooltip = "上游厂商实际响应的模型版本"
    override fun topologyTickerConcurrentRequests(count: Int) = "$count 个请求处理中"
    override fun topologyTickerRequestIdentity(sessionId: String?, requestId: String): String {
        val req = requestId.takeLast(6)
        return if (sessionId.isNullOrBlank()) "请求 #$req" else "会话 #${sessionId.takeLast(6)} · 请求 #$req"
    }
    override fun topologyTickerStatusFailed(statusCode: Int) = "请求失败 ($statusCode)"
    override val topologyTickerStatusInProgress = "处理中"
    override val topologyTickerStreamingTelemetry = "实时流式处理中..."
    override val topologyTickerStatusCompleted = "请求成功"
    override val topologyTickerCollapse = "折叠调度信息"
    override val topologyTickerExpand = "展开调度信息"
    override val topologyTickerGatewayReady = "服务已就绪，在编辑器里发条消息试试"
    override val topologyTickerGatewayStopped = "代理服务未启动，点击上方按钮开启"
    override val topologyGatewayActiveSessions = "活跃会话"
    override val topologyGatewayActiveUnit = "个"
    override val topologyGatewayPoolStrategy = "账号池策略"
    override val topologyGatewayRecentRequests = "近期采样"
    override val topologyGatewayRecentSampleTooltip = "统计内存缓冲中最近保留的最多 50 条请求及其平均耗时"
    override val topologyGatewayRecentUnit = "条"
    override val topologyGatewayAvgLatency = "平均耗时"
    override val topologyGatewayHubContentDesc = "Studio 调度中枢"
    override val topologyHostUnintegratedTitle = "未接入代理宿主"
    override val topologyHostUnintegratedDesc = "在下方卡片接入后展示"
    override val topologyHostUnintegratedContentDesc = "未接入代理"
    override fun topologyPortLabel(port: Int) = "端口: $port"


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
    override val hostDisable = "断开代理 (恢复官方直连)"
    override val hostLaunch = "打开"
    override val hostRestart = "重启"
    override val hostKill = "杀掉进程"
    override val hostUpdateAction = "更新配置"
    override val hostConfigurePath = "配置路径"
    override val hostForceReset = "重置为官方模式"
    override val hostProxyMode = "代理模式"
    override val hostQuitTooltip = "关闭"

    // Host Adaptive & Discovery
    override val hostDiscoverMoreTitle = "接入更多客户端"
    override val hostDiscoverMoreSubtitle = "支持 VS Code 扩展、桌面客户端与命令行"
    override val hostDiscoverMoreAction = "查看接入生态"
    override val hostOnboardingTitle = "欢迎使用 Antigravity Studio"
    override val hostOnboardingDesc = "Antigravity Studio 需配合 Antigravity IDE 或桌面端使用。未检测到本地安装，建议前往官网下载："
    override val hostDownloadOfficial = "前往官方下载 ↗"
    override val hostDownloadAction = "官方下载 ↗"
    override val hostDiscoveryDialogTitle = "支持连接的 Antigravity 客户端"
    override val hostDiscoveryDialogSubtitle = "统一代理服务，自由接入熟悉的 IDE 与开发工具"
    override val hostDiscoveryDialogOfficialHint = "Antigravity Studio 需搭配 Antigravity 客户端使用。若尚未安装，请前往官网下载："
    override val hostDiscoveryDialogVisitOfficial = "访问官方网站 ↗"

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
    override val hostExtensionEnableConfirmTitle = "接入 Antigravity for VS Code 代理"
    override val hostExtensionEnableConfirmMessageRunning =
        "接入后，VS Code 请求将走 Studio 本地代理；当前运行中的实例需重启 VS Code 或重载窗口生效，是否继续？"
    override val hostExtensionEnableConfirmMessageStopped =
        "接入后，从 Studio 点击「打开」启动 Visual Studio Code 即可走代理。是否继续？"
    override val hostExtensionDisableConfirmTitle = "恢复 Antigravity for VS Code 官方直连"
    override val hostExtensionDisableConfirmMessageRunning =
        "恢复官方直连后，当前运行中的实例需重启 VS Code 或重载窗口生效，是否继续？"
    override val hostExtensionDisableConfirmMessageStopped =
        "恢复官方直连后，启动 Visual Studio Code 将直连官方服务。是否继续？"
    override val hostExtensionEnabledPendingStart = "Antigravity for VS Code 代理已就绪，点击「打开」启动即可"
    override val hostExtensionEnabledRunning = "已接入代理，请重启 Visual Studio Code 或重载窗口生效"
    override val hostExtensionRestored = "已恢复官方直连"
    override val hostExtensionRestoredRunning = "已配置为官方直连，请重启 Visual Studio Code 或重载窗口生效"
    override val hostExtensionEnableFailed = "Antigravity for VS Code 代理配置失败"
    override val hostExtensionDisableFailed = "恢复官方直连失败"
    override val hostExtensionNotInstalled = "未检测到 Antigravity for VS Code 安装"

    override fun hostStartProxyFirstNotice(hostName: String) = "请先启动本地代理服务，再接入 $hostName"
    override fun hostForceResetConfirmTitle(hostName: String) = "强制重置 $hostName 为官方直连"
    override fun hostForceResetConfirmMessage(hostName: String) =
        "将强制清除 $hostName 的代理配置并切回官方直连。是否继续？"

    override fun hostForceResetSuccess(hostName: String) = "$hostName 已恢复官方直连"
    override fun hostForceResetFailed(hostName: String) = "$hostName 重置未完成，请检查宿主状态"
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
    override fun hostVersionUpdateAvailable(version: String) = hostVersionUpdateAvailable(version, null)
    override fun hostVersionUpdateAvailable(version: String, rolloutPercent: Int?): String =
        if (rolloutPercent != null && rolloutPercent < 100) "可更新至 $version (灰度 $rolloutPercent%)" else "可更新至 $version"
    override fun hostVersionStagedRolloutTooltip(rolloutPercent: Int) =
        "该版本当前处于官方 $rolloutPercent% 灰度发布阶段，官网可能暂未同步提供安装包。若客户端尚未自动更新，请耐心等待官方全量推送。"
    override val hostOpenOfficialPageTooltip = "在浏览器中打开官方页面"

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

    override val tourStep1Title = "全局功能入口"
    override val tourStep1Desc = "这里是 Studio 的主导航：概览、账号、模型、会话、用量与日志都从这里进入。点击右上贴边手柄可随时收起或展开。接下来我们看看各项功能怎么用。"

    override val tourStep2Title = "本地代理服务"
    override val tourStep2Desc = "Studio 默认在本地端口运行代理服务。顶部调度拓扑大盘实时呈现请求管线动效、各客户端连接状态、调度中枢与真实上游模型，下方快报栏可随时折叠。"

    override val tourStep3Title = "开发工具一键接入"
    override val tourStep3Desc = "这里能直接识别电脑里装好的 Antigravity IDE、2.0 桌面端、VS Code 与 CLI。点对应卡片的「接入代理」就会自动配好转发，也可以直接启动或重启客户端。"

    override val tourStep4Title = "账号添加与额度监控"
    override val tourStep4Desc = "点顶部「添加账号」可通过浏览器或 Token 快速接入。卡片直观展示 Gemini 与 Claude 环形配额矩阵及会员级别；右下角支持一键切号或刷新，更多操作收纳于菜单中。"

    override val tourStep5Title = "开启调度防额度中断"
    override val tourStep5Desc = "开启调度后支持 4 种智能策略：重置优先（榨干临期额度）、故障转移（主号告急自动切号）、粘性会话（固定绑定保缓存）与负载均衡（轮询分摊），还可自定义余量阈值防中断。"

    override val tourStep6Title = "接入自备大模型"
    override val tourStep6Desc = "如果有 OpenAI、Claude、DeepSeek 密钥，或本地运行的 Ollama 与 Magpie 网关，点「添加服务商」配置好地址和 Key，就能在编辑器中直接调用，还能按需压缩上下文。"

    override val tourStep7Title = "调用明细与耗时排查"
    override val tourStep7Desc = "代码补全与对话请求在此实时打出日志。支持按客户端和状态多维筛选，点开记录可展开检查器查验分段耗时、Token 消耗、上游实际模型与报错堆栈。"

    override val tourStep8Title = "偏好设置与重看指引"
    override val tourStep8Desc = "设置涵盖常规、网络代理、子代理独立模型配置与数据管理。如果需要重温各模块功能，随时可在「关于」选项卡中点击「新手指引」再次查看。"

    override val commonSave = "保存配置"
    override val commonCancel = "取消"
    override val commonConfirm = "确认"
    override val commonDelete = "删除"
    override val commonClose = "关闭"
    override val commonError = "操作失败"
    override val commonCopied = "已复制到剪贴板"
    override val commonGotIt = "知道了"
    override val commonRefresh = "刷新"
    override val commonSearch = "搜索..."
    override val commonClear = "清除"
    override val commonNotSet = "未设置"
    override val commonUnknown = "未知"
    override val commonAndMore = "等"
    override val trayShowMainWindow = "显示主窗口"
    override val trayQuitApplication = "退出应用"
}
