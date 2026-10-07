package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision
import com.yuzhiqiang.antigravity.domain.model.routing.DecisionCategory
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import java.util.Locale

/**
 * 路由决策与执行指标人性化叙事生成引擎。
 * 纯函数式设计，将底层的调用日志与选号决策转换为自然、有人情味、高度精炼的结构化结论。
 */
object RouteAttributionFormatter {

    fun format(log: ActivityLog, privacyMode: Boolean = false): RouteAttributionSummary {
        val clientName = resolveClientDisplayName(log.clientSource)
        val requestedModel = log.modelIdentity?.requestedModelId
            ?: log.modelIdentity?.displayName
            ?: log.modelIdentity?.primaryModelId
            ?: "未知模型"
        val runtimeModel = log.modelIdentity?.primaryModelId ?: requestedModel
        val responseModel = log.modelIdentity?.responseModelId

        val rawAccount = log.routedAccountEmail
            ?: log.hostAccountEmail
            ?: log.providerName
            ?: "官方账号"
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
                    reasonSummary = "遇限流冷却避让",
                    detailExplanation = "遭遇限流或异常，立即切换至备用号保障服务连贯性。"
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
        } ?: fallbackDecision(log, accountEmail)

        // 1. 请求来源与映射行
        val requestMapping = if (requestedModel.equals(runtimeModel, ignoreCase = true)) {
            "来自 $clientName 的请求，直接调用 $runtimeModel"
        } else {
            "来自 $clientName 的请求，客户端指定了 $requestedModel，网关转换为厂商的 $runtimeModel"
        }

        // 2. 选号决策归因行
        val selectionReason = decision.detailExplanation

        // 3. 性能画像行
        val perfSummary = buildPerformanceMetrics(log, accountEmail, runtimeModel)

        // 4. 模型一致性审计行（仅当检测到明显不一致且非相同别名时产生）
        val modelAuditAlert = buildModelAuditAlert(requestedModel, responseModel)

        // 单行快讯（供 Ticker 翻转条展示）
        val headline = buildSingleLineHeadline(clientName, decision, log)

        return RouteAttributionSummary(
            id = log.id,
            timestamp = log.timestamp,
            singleLineHeadline = headline,
            requestMappingText = requestMapping,
            selectionReasonText = selectionReason,
            performanceMetricsText = perfSummary,
            modelAuditAlertText = modelAuditAlert,
            category = decision.category,
            clientSourceName = clientName,
            accountEmailOrProvider = accountEmail,
            modelDisplayName = runtimeModel,
            statusCode = log.statusCode,
            isRelayed = log.isRelayed
        )
    }

    private fun buildSingleLineHeadline(
        clientName: String,
        decision: AccountSelectionDecision,
        log: ActivityLog
    ): String {
        val perfParts = mutableListOf<String>()
        if (log.durationMs > 0L) {
            perfParts.add("耗时 ${formatSeconds(log.durationMs)}")
        }
        val outputTokens = log.outputTokens
        if (outputTokens != null && outputTokens > 0L) {
            perfParts.add("${formatTokens(outputTokens)} token")
        }
        val totalTokens = log.totalTokens ?: 0L
        val cacheTokens = log.cacheReadTokens ?: 0L
        if (totalTokens > 0L && cacheTokens > 0L) {
            val cachePercent = ((cacheTokens.toDouble() / totalTokens.toDouble()) * 100).toInt().coerceIn(1, 99)
            perfParts.add("命中 $cachePercent% 缓存")
        }

        val perfStr = if (perfParts.isNotEmpty()) " · " + perfParts.joinToString(" · ") else ""

        val detailText = decision.detailExplanation.trim().trimEnd('。', '.', ' ')
        val cleanExplanation = if (detailText.isNotBlank()) {
            detailText
        } else {
            when (decision.category) {
                DecisionCategory.SOLE_ACTIVE -> "唯一可用号直接响应"
                DecisionCategory.HOST_PRIMARY -> "主号稳定服务"
                DecisionCategory.PREEMPTIVE_RELAY -> "重置优先调度消耗"
                DecisionCategory.FAILOVER_EXHAUSTED -> "主号额度告急接替"
                DecisionCategory.FAILOVER_RATE_LIMIT -> "遇限流冷却避让"
                DecisionCategory.STICKY_SESSION -> "粘性会话专属分发"
                DecisionCategory.ROUND_ROBIN -> "负载均衡轮流分发"
                DecisionCategory.LAST_GASP_FALLBACK -> "全池见底·低额保底"
            }
        }

        return if (decision.accountEmail.isNotBlank()) {
            "$clientName 调度至 ${decision.accountEmail}：$cleanExplanation$perfStr"
        } else {
            "$clientName 调度响应：$cleanExplanation$perfStr"
        }
    }

    private fun buildPerformanceMetrics(
        log: ActivityLog,
        accountEmail: String,
        modelName: String
    ): String = buildString {
        append("$accountEmail ($modelName)")
        
        val durationSec = formatSeconds(log.durationMs)
        val firstText = log.firstTextMs
        val firstToken = log.firstTokenMs
        if (firstText != null && firstText > 1000L) {
            append(" · 思考 ${formatSeconds(firstText)}，总耗时 $durationSec")
        } else if (log.durationMs > 0L) {
            append(" · 耗时 $durationSec")
        }

        val outputTokens = log.outputTokens
        if (outputTokens != null && outputTokens > 0L) {
            append(" · ${formatTokens(outputTokens)} token")
        }

        if (firstToken != null && firstToken > 0L) {
            append(" · ${formatSeconds(firstToken)} 首字")
        }
        if (firstText != null && firstText > 0L && firstText != firstToken) {
            append(" · ${formatSeconds(firstText)} 出正文")
        }

        val tps = log.tokensPerSecond
        if (tps != null && tps > 0.0) {
            append(" · ${String.format(Locale.US, "%.0f", tps)} token/秒")
        }

        val totalTokens = log.totalTokens ?: 0L
        val cacheTokens = log.cacheReadTokens ?: 0L
        if (totalTokens > 0L && cacheTokens > 0L) {
            val cachePercent = ((cacheTokens.toDouble() / totalTokens.toDouble()) * 100).toInt().coerceIn(1, 99)
            append(" · 命中 $cachePercent% 缓存")
        }
    }

    private fun buildModelAuditAlert(requestedModel: String, responseModel: String?): String? {
        if (responseModel.isNullOrBlank()) return null
        val reqClean = requestedModel.trim().lowercase()
        val respClean = responseModel.trim().lowercase()
        if (reqClean == respClean) return null

        // 排除常见相同模型的日期后缀或官方细化前缀差异
        val isSimilar = reqClean.contains(respClean) || respClean.contains(reqClean) ||
                (reqClean.contains("gemini") && respClean.contains("gemini") && reqClean.take(10) == respClean.take(10)) ||
                (reqClean.contains("claude") && respClean.contains("claude") && reqClean.take(10) == respClean.take(10))

        if (isSimilar && !respClean.endsWith("-n") && !respClean.contains("fallback")) {
            return null
        }

        return "🟠 要的是 $requestedModel，但厂商返回的是 $responseModel，背后可能被换了模型。"
    }

    private fun fallbackDecision(log: ActivityLog, email: String): AccountSelectionDecision {
        val category = when {
            log.routingStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION ->
                DecisionCategory.STICKY_SESSION
            log.routingStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN ->
                DecisionCategory.ROUND_ROBIN
            log.routingStrategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST ->
                DecisionCategory.PREEMPTIVE_RELAY
            log.isRelayed -> DecisionCategory.FAILOVER_EXHAUSTED
            else -> DecisionCategory.HOST_PRIMARY
        }
        val (summary, explanation) = when (category) {
            DecisionCategory.STICKY_SESSION ->
                "粘性会话专属分发" to "当前处于粘性会话专属分发模式，保持会话独立绑定与上下文稳定。"
            DecisionCategory.ROUND_ROBIN ->
                "负载均衡轮流分发" to "当前处于负载均衡模式，请求在健康账号间均衡分发。"
            DecisionCategory.PREEMPTIVE_RELAY ->
                "重置优先调度" to "当前处于重置优先模式，优先消耗周额度即将清零的账号。"
            DecisionCategory.FAILOVER_EXHAUSTED ->
                "主号额度告急接替" to "主号额度跌破安全线，已自动切到备用号接力。"
            else ->
                "主号稳定服务" to "主号额度健康，稳定提供主力服务。"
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

    private fun resolveClientDisplayName(clientSource: String?): String {
        if (clientSource.isNullOrBlank()) return "客户端"
        val lower = clientSource.lowercase()
        return when {
            lower.contains("ide") -> "Antigravity IDE"
            lower.contains("code") || lower.contains("extension") -> "VS Code 插件"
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
            String.format(Locale.US, "%.1fs", sec)
        }
    }

    private fun formatTokens(tokens: Long): String {
        return if (tokens >= 1000L) {
            String.format(Locale.US, "%.1fk", tokens / 1000.0)
        } else {
            tokens.toString()
        }
    }

    private fun maskEmail(email: String): String {
        val atIndex = email.indexOf('@')
        if (atIndex <= 1) return "***@***"
        val user = email.substring(0, atIndex)
        val domain = email.substring(atIndex)
        val maskedUser = if (user.length > 3) user.substring(0, 3) + "***" else user.first() + "***"
        return "$maskedUser$domain"
    }
}
