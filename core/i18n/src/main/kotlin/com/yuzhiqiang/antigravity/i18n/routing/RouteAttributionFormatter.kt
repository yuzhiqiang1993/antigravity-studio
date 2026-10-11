package com.yuzhiqiang.antigravity.i18n.routing

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import com.yuzhiqiang.antigravity.domain.model.routing.formatFriendlyCountdown
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.currentStrings
import kotlin.math.floor

/**
 * 路由决策与执行指标人性化叙事生成引擎。
 * 纯函数式设计，将底层的调用日志与选号决策转换为自然、有人情味、高度精炼的结构化结论。
 * 支持多语言自然切换（根据传入的 Strings 判定中英文）。
 */
object RouteAttributionFormatter {

    fun format(
        log: ActivityLog,
        privacyMode: Boolean = false,
        strings: Strings = currentStrings()
    ): RouteAttributionSummary {
        val isEnglish = strings === StringsEn
        val clientName = resolveClientDisplayName(log.clientSource, isEnglish)
        val identity = log.modelIdentity
        val requestedModelId = identity?.requestedModelId
        val runtimeModelId = identity?.primaryModelId
        // 展示名对齐拓扑卡片与活动日志：优先用户配置的友好名（含推理档位后缀），兜底才用内部 id
        val runtimeModel = identity?.detailedDisplayName
            ?: identity?.displayName?.takeIf { it.isNotBlank() }
            ?: runtimeModelId
            ?: requestedModelId
            ?: if (isEnglish) "Unknown Model" else "未知模型"
        // 仅当客户端指定的模型与网关实际运行的模型确实不同时，才展示“请求 → 运行”的映射
        val isModelConverted = !requestedModelId.isNullOrBlank() && !runtimeModelId.isNullOrBlank() &&
            !requestedModelId.equals(runtimeModelId, ignoreCase = true)
        val requestedModel = if (isModelConverted) requestedModelId ?: runtimeModel else runtimeModel
        val responseModel = identity?.responseModelId?.trim()?.takeIf { it.isNotEmpty() }
        // 上游回执与运行模型（或转换前的请求模型）同源时对用户没有额外信息量，不需要单独展示
        val upstreamModelName = responseModel?.takeIf { resp ->
            !resp.equals(runtimeModelId?.trim(), ignoreCase = true) &&
                !resp.equals(requestedModelId?.trim(), ignoreCase = true)
        }

        val rawAccount = log.routedAccountEmail
            ?: log.hostAccountEmail
            ?: log.providerName
            ?: if (isEnglish) "Official Account" else "官方账号"
        val accountEmail = if (privacyMode && rawAccount.contains("@")) maskEmail(rawAccount) else rawAccount

        val decision = log.selectionDecision?.let { d ->
            val originalDecisionEmail = d.accountEmail
            val accountMatched = if (rawAccount.isNotBlank() && d.accountEmail != rawAccount && d.accountEmail.isNotBlank()) {
                d.copy(accountEmail = rawAccount)
            } else d
            val reconciled = if (log.isRelayed && (!accountMatched.isRelayed || accountMatched.category == DecisionCategory.HOST_PRIMARY)) {
                accountMatched.copy(
                    isRelayed = true,
                    category = DecisionCategory.FAILOVER_RATE_LIMIT,
                    reasonSummary = if (isEnglish) "Cooling down from rate limit" else "遇限流冷却避让",
                    detailExplanation = if (isEnglish) "Encountered rate limit or exception, immediately switched to standby to maintain service continuity." else "遭遇限流或异常，立即切换至备用号保障服务连贯性。"
                )
            } else accountMatched
            if (privacyMode) {
                var maskedExplanation = reconciled.detailExplanation
                if (originalDecisionEmail.contains("@")) {
                    maskedExplanation = maskedExplanation.replace(originalDecisionEmail, maskEmail(originalDecisionEmail))
                }
                if (rawAccount.contains("@")) {
                    maskedExplanation = maskedExplanation.replace(rawAccount, maskEmail(rawAccount))
                }
                val maskedEmail = if (reconciled.accountEmail.contains("@")) maskEmail(reconciled.accountEmail) else reconciled.accountEmail
                reconciled.copy(
                    accountEmail = maskedEmail,
                    detailExplanation = maskedExplanation
                )
            } else reconciled
        } ?: fallbackDecision(log, accountEmail, isEnglish)

        // 1. 请求来源与映射行
        val requestMapping = if (isEnglish) {
            if (requestedModel.equals(runtimeModel, ignoreCase = true)) {
                "Request from $clientName, directly invoking $runtimeModel"
            } else {
                "Request from $clientName specified $requestedModel, gateway converted to vendor $runtimeModel"
            }
        } else {
            if (requestedModel.equals(runtimeModel, ignoreCase = true)) {
                "来自 $clientName 的请求，直接调用 $runtimeModel"
            } else {
                "来自 $clientName 的请求，客户端指定了 $requestedModel，网关转换为厂商的 $runtimeModel"
            }
        }

        // 2. 选号决策归因行
        val selectionReason = decision.detailExplanation

        // 3. 性能画像行
        val perfSummary = buildPerformanceMetrics(log, accountEmail, runtimeModel, isEnglish)

        // 单行快讯（供 Ticker 翻转条展示）与三段式微胶囊结构化要素
        val headlineResult = buildSingleLineHeadline(
            clientName = clientName,
            runtimeModel = runtimeModel,
            accountEmail = accountEmail,
            decision = decision,
            log = log,
            isEnglish = isEnglish
        )

        return RouteAttributionSummary(
            id = log.id,
            timestamp = log.timestamp,
            singleLineHeadline = headlineResult.fullHeadline,
            requestMappingText = requestMapping,
            selectionReasonText = selectionReason,
            performanceMetricsText = perfSummary,
            modelAuditAlertText = null,
            category = decision.category,
            clientSourceName = clientName,
            accountEmailOrProvider = accountEmail,
            modelDisplayName = runtimeModel,
            statusCode = log.statusCode,
            isRelayed = log.isRelayed,
            strategyDisplayName = headlineResult.strategyName,
            actionDetailText = headlineResult.actionDetail,
            telemetryMetricText = headlineResult.perfTelemetry,
            requestedModelName = requestedModel,
            responseModelName = responseModel,
            upstreamModelName = upstreamModelName,
            isUpstreamModelReported = responseModel != null,
            compactReasonText = headlineResult.compactReason,
            isPending = log.isPending,
            sessionId = log.sessionId,
            isNotableDispatch = headlineResult.isNotable,
            isOfficialRequest = log.isOfficialPassthrough || log.providerName.isNullOrBlank(),
            providerName = log.providerName?.takeIf { it.isNotBlank() },
            isSubagent = log.isSubagent
        )
    }

    internal data class HeadlineComponents(
        val strategyName: String,
        val actionDetail: String,
        val compactReason: String,
        val perfTelemetry: String,
        val fullHeadline: String,
        val isNotable: Boolean
    )

    private fun buildSingleLineHeadline(
        clientName: String,
        runtimeModel: String,
        accountEmail: String,
        decision: AccountSelectionDecision,
        log: ActivityLog,
        isEnglish: Boolean
    ): HeadlineComponents {
        val headlinePerfParts = mutableListOf<String>()
        val tickerPerfParts = mutableListOf<String>()
        if (isEnglish) {
            val latencyPart = "latency ${formatSeconds(maxOf(0L, log.durationMs))}"
            headlinePerfParts.add(latencyPart)
            if (!log.isPending) tickerPerfParts.add(latencyPart)
            val outputTokens = log.outputTokens
            if (outputTokens != null && outputTokens > 0L) {
                headlinePerfParts.add("${formatTokens(outputTokens)} tokens")
                if (!log.isPending) tickerPerfParts.add("${formatTokens(outputTokens)} output tokens")
            }
            val totalTokens = log.totalTokens ?: 0L
            val cacheTokens = log.cacheReadTokens ?: 0L
            if (totalTokens > 0L && cacheTokens > 0L) {
                val cachePercent = ((cacheTokens.toDouble() / totalTokens.toDouble()) * 100).toInt().coerceIn(1, 99)
                val cachePart = "$cachePercent% cache hit"
                headlinePerfParts.add(cachePart)
                if (!log.isPending) tickerPerfParts.add(cachePart)
            }
        } else {
            val latencyPart = "耗时 ${formatSeconds(maxOf(0L, log.durationMs))}"
            headlinePerfParts.add(latencyPart)
            if (!log.isPending) tickerPerfParts.add(latencyPart)
            val outputTokens = log.outputTokens
            if (outputTokens != null && outputTokens > 0L) {
                headlinePerfParts.add("${formatTokens(outputTokens)} token")
                if (!log.isPending) tickerPerfParts.add("输出 ${formatTokens(outputTokens)} Token")
            }
            val totalTokens = log.totalTokens ?: 0L
            val cacheTokens = log.cacheReadTokens ?: 0L
            if (totalTokens > 0L && cacheTokens > 0L) {
                val cachePercent = ((cacheTokens.toDouble() / totalTokens.toDouble()) * 100).toInt().coerceIn(1, 99)
                val cachePart = "命中 $cachePercent% 缓存"
                headlinePerfParts.add(cachePart)
                if (!log.isPending) tickerPerfParts.add(cachePart)
            }
        }

        val perfStr = " · " + headlinePerfParts.joinToString(" · ")

        val effectiveStrategy = log.routingStrategy ?: when (decision.category) {
            DecisionCategory.PREEMPTIVE_RELAY -> AccountPoolRelayStrategy.RESET_FIRST
            DecisionCategory.STICKY_SESSION -> AccountPoolRelayStrategy.STICKY_SESSION
            DecisionCategory.ROUND_ROBIN -> AccountPoolRelayStrategy.ROUND_ROBIN
            else -> AccountPoolRelayStrategy.FAILOVER_RELAY
        }

        val targetEmail = accountEmail.ifBlank { decision.accountEmail }
        val hostEmail = log.hostAccountEmail?.let { if (it.contains("@")) it else null }

        val (strategyName, actionDetail) = when {
            decision.category == DecisionCategory.SOLE_ACTIVE -> {
                val sName = if (isEnglish) "Failover Relay" else "故障转移"
                val detail = if (isEnglish) "Only one available account in the pool, routed directly to: $targetEmail" else "池内仅有一个可用账号，直接分配至：$targetEmail"
                sName to detail
            }
            decision.category == DecisionCategory.LAST_GASP_FALLBACK -> {
                val sName = if (isEnglish) "Failover Relay" else "故障转移"
                val detail = if (isEnglish) "Pool accounts depleted, routed to account with highest remaining quota: $targetEmail" else "池内账号额度均已见底，分配至余量最多的账号尽量保底：$targetEmail"
                sName to detail
            }
            decision.category == DecisionCategory.FAILOVER_RATE_LIMIT || decision.triggeredByFailure -> {
                val sName = if (isEnglish) "Failover Relay" else "故障转移"
                val rateLimitedAccount = hostEmail ?: (if (isEnglish) "previous account" else "前序账号")
                val detail = if (isEnglish) "Account $rateLimitedAccount hit 429 rate limit and cooling down, failed over to: $targetEmail" else "账号 $rateLimitedAccount 遭遇 429 限流正在冷却，已切换至 $targetEmail 接管"
                sName to detail
            }
            decision.category == DecisionCategory.STICKY_SESSION || effectiveStrategy == AccountPoolRelayStrategy.STICKY_SESSION -> {
                val sName = if (isEnglish) "Sticky Session" else "粘性会话"
                val detail = if (isEnglish) "Current window bound to dedicated account, routed to: $targetEmail for stable context" else "当前窗口已绑定专属账号，分配至：$targetEmail 保持上下文稳定"
                sName to detail
            }
            decision.category == DecisionCategory.ROUND_ROBIN || effectiveStrategy == AccountPoolRelayStrategy.ROUND_ROBIN -> {
                val sName = if (isEnglish) "Round Robin" else "负载均衡"
                val detail = if (isEnglish) "Requests distributed evenly, routed to round-robin account: $targetEmail" else "请求轮流均摊，分配至当前轮次账号：$targetEmail"
                sName to detail
            }
            effectiveStrategy == AccountPoolRelayStrategy.RESET_FIRST || decision.category == DecisionCategory.PREEMPTIVE_RELAY -> {
                val sName = if (isEnglish) "Reset First" else "重置优先"
                val isRelayed = decision.isRelayed || log.isRelayed
                val detail = if (isRelayed) {
                    val countdownDesc = formatFriendlyResetCountdown(decision, isEnglish)
                    if (isEnglish) {
                        "Routed to $targetEmail with healthy 5h quota; weekly quota resets in ~$countdownDesc, prioritized to prevent waste"
                    } else {
                        "分配至 $targetEmail，该账号 5 小时额度健康，周额度约 ${countdownDesc}后清零，优先使用以免浪费"
                    }
                } else {
                    if (isEnglish) {
                        "Primary weekly quota resets earliest, routed to primary: $targetEmail to prevent waste"
                    } else {
                        "主号自身周额度最快重置，分配至主号：$targetEmail 优先使用以免浪费"
                    }
                }
                sName to detail
            }
            decision.category == DecisionCategory.FAILOVER_EXHAUSTED || decision.isRelayed || log.isRelayed -> {
                val sName = if (isEnglish) "Failover Relay" else "故障转移"
                val exhaustedAccount = hostEmail ?: (if (isEnglish) "previous account" else "前序账号")
                val detail = if (isEnglish) "Account $exhaustedAccount quota critical, failed over to: $targetEmail" else "账号 $exhaustedAccount 额度告急，已切换至 $targetEmail 接管"
                sName to detail
            }
            else -> {
                val sName = if (isEnglish) "Failover Relay" else "故障转移"
                val detail = if (isEnglish) "Primary quota healthy, routed to primary: $targetEmail" else "主号额度健康，分配至主号：$targetEmail"
                sName to detail
            }
        }

        val (compactReason, isNotable) = when {
            log.statusCode >= 400 -> {
                val msg = log.errorMessage?.trim()?.takeIf { it.isNotEmpty() }?.take(48)
                val text = if (isEnglish) {
                    msg ?: "Request failed (HTTP ${log.statusCode}) on $targetEmail"
                } else {
                    msg ?: "请求失败（HTTP ${log.statusCode}）· 账号 $targetEmail"
                }
                text to true
            }
            decision.category == DecisionCategory.FAILOVER_RATE_LIMIT || decision.triggeredByFailure -> {
                val rateLimitedAccount = hostEmail ?: (if (isEnglish) "previous account" else "前序账号")
                (if (isEnglish) "Account $rateLimitedAccount hit 429 rate limit, switched to $targetEmail" else "账号 $rateLimitedAccount 触发 429 限流，已切换至 $targetEmail") to true
            }
            decision.category == DecisionCategory.FAILOVER_EXHAUSTED -> {
                val exhaustedAccount = hostEmail ?: (if (isEnglish) "previous account" else "前序账号")
                (if (isEnglish) "Account $exhaustedAccount quota critical, switched to $targetEmail" else "账号 $exhaustedAccount 额度告急，已切换至 $targetEmail") to true
            }
            decision.category == DecisionCategory.LAST_GASP_FALLBACK -> {
                (if (isEnglish) "Pool quota low, fallback to $targetEmail" else "池内额度见底，保底分配至 $targetEmail") to true
            }
            effectiveStrategy == AccountPoolRelayStrategy.RESET_FIRST || decision.category == DecisionCategory.PREEMPTIVE_RELAY -> {
                val countdownDesc = formatFriendlyResetCountdown(decision, isEnglish)
                (if (isEnglish) "Routed to $targetEmail · weekly quota resets in ~$countdownDesc" else "分配至 $targetEmail · 周额度约 $countdownDesc 后重置") to false
            }
            decision.category == DecisionCategory.STICKY_SESSION || effectiveStrategy == AccountPoolRelayStrategy.STICKY_SESSION -> {
                (if (isEnglish) "Bound to $targetEmail · sticky session" else "分配至 $targetEmail · 保持粘性会话") to false
            }
            decision.category == DecisionCategory.ROUND_ROBIN || effectiveStrategy == AccountPoolRelayStrategy.ROUND_ROBIN -> {
                (if (isEnglish) "Routed to $targetEmail · round-robin turn" else "分配至 $targetEmail · 当前轮询顺位") to false
            }
            decision.category == DecisionCategory.SOLE_ACTIVE -> {
                (if (isEnglish) "Routed to $targetEmail · sole active account" else "分配至 $targetEmail · 池内唯一可用账号") to false
            }
            else -> {
                (if (isEnglish) "Routed to $targetEmail · primary quota healthy" else "分配至 $targetEmail · 主号额度健康") to false
            }
        }

        val fullHeadline = if (isEnglish) {
            "Session from $clientName using $runtimeModel, strategy: $strategyName. $actionDetail$perfStr"
        } else {
            "来自 $clientName 的会话，使用 $runtimeModel 模型，当前策略是：$strategyName，$actionDetail$perfStr"
        }

        return HeadlineComponents(
            strategyName = strategyName,
            actionDetail = actionDetail,
            compactReason = compactReason,
            perfTelemetry = tickerPerfParts.joinToString(" · "),
            fullHeadline = fullHeadline,
            isNotable = isNotable
        )
    }

    private fun formatFriendlyResetCountdown(decision: AccountSelectionDecision, isEnglish: Boolean): String {
        val countdown = decision.winnerResetCountdownSec
        if (countdown != null && countdown >= 0L) {
            if (countdown <= 0L) return if (isEnglish) "1h" else "1 小时"
            return formatFriendlyCountdown(countdown, isEnglish)
        }

        // 兼容从历史文字中提取天数与小时
        val daysRegex = Regex("""约\s*(\d+)\s*天(?:\s*(\d+)\s*小时)?""")
        val daysMatch = daysRegex.find(decision.detailExplanation)
        if (daysMatch != null) {
            val d = daysMatch.groupValues[1]
            val h = daysMatch.groupValues.getOrNull(2)?.takeIf { it.isNotBlank() }
            return if (isEnglish) {
                if (h != null) "$d d $h h" else "$d d"
            } else {
                if (h != null) "$d 天 $h 小时" else "$d 天"
            }
        }

        val hoursMinsRegex = Regex("""约\s*(\d+)\s*小时(?:\s*(\d+)\s*分钟)?""")
        val hoursMinsMatch = hoursMinsRegex.find(decision.detailExplanation)
        if (hoursMinsMatch != null) {
            val totalHours = hoursMinsMatch.groupValues[1].toLongOrNull() ?: 12L
            val mins = hoursMinsMatch.groupValues.getOrNull(2)?.takeIf { it.isNotBlank() }?.toLongOrNull()
            if (totalHours >= 24L) {
                val d = totalHours / 24L
                val h = totalHours % 24L
                return if (isEnglish) {
                    if (h > 0L) "$d d $h h" else "$d d"
                } else {
                    if (h > 0L) "$d 天 $h 小时" else "$d 天"
                }
            }
            return if (isEnglish) {
                if (mins != null && mins > 0L) "${totalHours}h ${mins}m" else "${totalHours}h"
            } else {
                if (mins != null && mins > 0L) "$totalHours 小时 $mins 分钟" else "$totalHours 小时"
            }
        }

        val minRegex = Regex("""约\s*(\d+)\s*分钟""")
        if (minRegex.containsMatchIn(decision.detailExplanation)) {
            return if (isEnglish) "1h" else "1 小时"
        }
        return if (isEnglish) "12h" else "12 小时"
    }

    private fun buildPerformanceMetrics(
        log: ActivityLog,
        accountEmail: String,
        modelName: String,
        isEnglish: Boolean
    ): String = buildString {
        append("$accountEmail ($modelName)")

        val durationSec = formatSeconds(log.durationMs)
        val firstText = log.firstTextMs
        val firstToken = log.firstTokenMs
        if (firstText != null && firstText > 1000L) {
            if (isEnglish) {
                append(" · Thinking ${formatSeconds(firstText)}, total $durationSec")
            } else {
                append(" · 思考 ${formatSeconds(firstText)}，总耗时 $durationSec")
            }
        } else if (log.durationMs > 0L) {
            if (isEnglish) {
                append(" · Latency $durationSec")
            } else {
                append(" · 耗时 $durationSec")
            }
        }

        val outputTokens = log.outputTokens
        if (outputTokens != null && outputTokens > 0L) {
            if (isEnglish) {
                append(" · ${formatTokens(outputTokens)} tokens")
            } else {
                append(" · ${formatTokens(outputTokens)} token")
            }
        }

        if (firstToken != null && firstToken > 0L) {
            if (isEnglish) {
                append(" · ${formatSeconds(firstToken)} first token")
            } else {
                append(" · ${formatSeconds(firstToken)} 首字")
            }
        }
        if (firstText != null && firstText > 0L && firstText != firstToken) {
            if (isEnglish) {
                append(" · ${formatSeconds(firstText)} first text")
            } else {
                append(" · ${formatSeconds(firstText)} 出正文")
            }
        }

        val tps = log.tokensPerSecond
        if (tps != null && tps > 0.0) {
            val formattedTps = formatRounded(tps)
            if (isEnglish) {
                append(" · $formattedTps tokens/s")
            } else {
                append(" · $formattedTps token/秒")
            }
        }

        val totalTokens = log.totalTokens ?: 0L
        val cacheTokens = log.cacheReadTokens ?: 0L
        if (totalTokens > 0L && cacheTokens > 0L) {
            val cachePercent = ((cacheTokens.toDouble() / totalTokens.toDouble()) * 100).toInt().coerceIn(1, 99)
            if (isEnglish) {
                append(" · $cachePercent% cache hit")
            } else {
                append(" · 命中 $cachePercent% 缓存")
            }
        }
    }


    private fun fallbackDecision(log: ActivityLog, email: String, isEnglish: Boolean): AccountSelectionDecision {
        val category = when {
            log.routingStrategy == AccountPoolRelayStrategy.STICKY_SESSION ->
                DecisionCategory.STICKY_SESSION
            log.routingStrategy == AccountPoolRelayStrategy.ROUND_ROBIN ->
                DecisionCategory.ROUND_ROBIN
            log.routingStrategy == AccountPoolRelayStrategy.RESET_FIRST ->
                if (log.isRelayed) DecisionCategory.PREEMPTIVE_RELAY else DecisionCategory.HOST_PRIMARY
            log.isRelayed -> DecisionCategory.FAILOVER_EXHAUSTED
            else -> DecisionCategory.HOST_PRIMARY
        }
        val (summary, explanation) = when (category) {
            DecisionCategory.STICKY_SESSION -> {
                if (isEnglish) {
                    "Sticky Session Dispatch" to "Current window bound to dedicated account, routed to: $email for stable context"
                } else {
                    "粘性会话专属分发" to "当前窗口已绑定专属账号，分配至：$email 保持上下文稳定"
                }
            }
            DecisionCategory.ROUND_ROBIN -> {
                if (isEnglish) {
                    "Round Robin Dispatch" to "Requests distributed evenly, routed to round-robin account: $email"
                } else {
                    "负载均衡轮流分发" to "请求轮流均摊，分配至当前轮次账号：$email"
                }
            }
            DecisionCategory.PREEMPTIVE_RELAY -> {
                if (isEnglish) {
                    "Reset First Dispatch" to "Routed to $email with healthy 5h quota; weekly quota resets in ~12h, prioritized to prevent waste"
                } else {
                    "重置优先调度" to "分配至 $email，该账号 5 小时额度健康，周额度约 12 小时后清零，优先使用以免浪费"
                }
            }
            DecisionCategory.FAILOVER_EXHAUSTED -> {
                val hostEmail = log.hostAccountEmail?.takeIf { it.contains("@") }
                if (isEnglish) {
                    val exhausted = hostEmail ?: "previous account"
                    "Account Quota Critical Handover" to "Account $exhausted quota critical, failed over to: $email"
                } else {
                    val exhausted = hostEmail ?: "前序账号"
                    "额度告急接替" to "账号 $exhausted 额度告急，已切换至 $email 接管"
                }
            }
            else -> {
                if (log.routingStrategy == AccountPoolRelayStrategy.RESET_FIRST) {
                    if (isEnglish) {
                        "Reset First Service" to "Primary weekly quota resets earliest, routed to primary: $email to prevent waste"
                    } else {
                        "重置优先服务" to "主号自身周额度最快重置，分配至主号：$email 优先使用以免浪费"
                    }
                } else {
                    if (isEnglish) {
                        "Primary Stable Service" to "Primary quota healthy, routed to primary: $email"
                    } else {
                        "主号稳定服务" to "主号额度健康，分配至主号：$email"
                    }
                }
            }
        }
        return AccountSelectionDecision(
            accountId = log.routedAccountId ?: email,
            accountEmail = email,
            category = category,
            reasonSummary = summary,
            detailExplanation = explanation,
            candidateCount = 1,
            isRelayed = log.isRelayed
        )
    }

    private fun resolveClientDisplayName(clientSource: String?, isEnglish: Boolean): String {
        if (clientSource.isNullOrBlank()) return if (isEnglish) "Client" else "客户端"
        val lower = clientSource.lowercase()
        return when {
            lower.contains("ide") -> "Antigravity IDE"
            lower.contains("code") || lower.contains("extension") -> if (isEnglish) "VS Code Extension" else "VS Code 插件"
            lower.contains("app") -> "Antigravity 2.0"
            lower.contains("cli") -> "Antigravity CLI"
            else -> clientSource
        }
    }

    private fun formatSeconds(ms: Long): String {
        return if (ms < 1000L) {
            "${ms}ms"
        } else {
            val sec = ms / 1000.0
            "${formatFixed(sec, 1)}s"
        }
    }

    private fun formatTokens(tokens: Long): String {
        return if (tokens >= 1000L) {
            "${formatFixed(tokens / 1000.0, 1)}k"
        } else {
            tokens.toString()
        }
    }

    /**
     * 固定使用点号小数分隔，替代 `String.format(Locale.US, "%.Nf", value)`。
     * 采用 HALF_UP 舍入与 Java Formatter 对齐；调用方均为正数。
     */
    private fun formatFixed(value: Double, decimals: Int): String {
        if (decimals <= 0) return formatRounded(value)
        var factor = 1.0
        repeat(decimals) { factor *= 10.0 }
        val scaled = floor(value * factor + 0.5).toLong().coerceAtLeast(0L)
        val whole = scaled / factor.toLong()
        val frac = scaled % factor.toLong()
        return "$whole.${frac.toString().padStart(decimals, '0')}"
    }

    private fun formatRounded(value: Double): String =
        floor(value + 0.5).toLong().coerceAtLeast(0L).toString()

    private fun maskEmail(email: String): String {
        val atIndex = email.indexOf('@')
        if (atIndex <= 1) return "***@***"
        val user = email.substring(0, atIndex)
        val domain = email.substring(atIndex)
        val maskedUser = if (user.length > 3) user.substring(0, 3) + "***" else user.first() + "***"
        return "$maskedUser$domain"
    }
}
