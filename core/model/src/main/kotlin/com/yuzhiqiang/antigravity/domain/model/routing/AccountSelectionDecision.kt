package com.yuzhiqiang.antigravity.domain.model.routing

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * 账号调度决策归因分类。
 * 用于解释网关在多账号选举中为什么选中特定账号。
 */
@Serializable
enum class DecisionCategory {
    @SerialName("sole_active") SOLE_ACTIVE,
    @SerialName("host_primary") HOST_PRIMARY,
    @SerialName("preemptive_relay") PREEMPTIVE_RELAY,
    @SerialName("failover_exhausted") FAILOVER_EXHAUSTED,
    @SerialName("failover_rate_limit") FAILOVER_RATE_LIMIT,
    @SerialName("sticky_session") STICKY_SESSION,
    @SerialName("round_robin") ROUND_ROBIN,
    @SerialName("last_gasp_fallback") LAST_GASP_FALLBACK
}

/**
 * 结构化账号选号决策结果。
 * 记录单次请求在网关层路由决策时的完整归因，供透明化展示与日志审计消费。
 */
@Serializable
data class AccountSelectionDecision(
    @SerialName("account_id") val accountId: String,
    @SerialName("account_email") val accountEmail: String,
    @SerialName("category") val category: DecisionCategory,
    @SerialName("reason_summary") val reasonSummary: String,
    @SerialName("detail_explanation") val detailExplanation: String,
    @SerialName("candidate_count") val candidateCount: Int = 1,
    @SerialName("winner_score") val winnerScore: Double? = null,
    @SerialName("winner_reset_countdown_sec") val winnerResetCountdownSec: Long? = null,
    @SerialName("is_relayed") val isRelayed: Boolean = false,
    @SerialName("triggered_by_failure") val triggeredByFailure: Boolean = false
)

/**
 * 完整结构化路由归因画像（供拓扑底部翻转快报条与决策明细弹窗统一消费）
 */
@Serializable
data class RouteAttributionSummary(
    @SerialName("id") val id: String,
    @SerialName("timestamp") val timestamp: Long,
    @SerialName("single_line_headline") val singleLineHeadline: String,
    @SerialName("request_mapping_text") val requestMappingText: String,
    @SerialName("selection_reason_text") val selectionReasonText: String,
    @SerialName("performance_metrics_text") val performanceMetricsText: String,
    @SerialName("model_audit_alert_text") val modelAuditAlertText: String? = null,
    @SerialName("category") val category: DecisionCategory = DecisionCategory.SOLE_ACTIVE,
    @SerialName("client_source_name") val clientSourceName: String = "Unknown Client",
    @SerialName("account_email_or_provider") val accountEmailOrProvider: String = "",
    @SerialName("model_display_name") val modelDisplayName: String = "",
    @SerialName("status_code") val statusCode: Int = 200,
    @SerialName("is_relayed") val isRelayed: Boolean = false,
    @SerialName("strategy_display_name") val strategyDisplayName: String = "故障转移",
    @SerialName("action_detail_text") val actionDetailText: String = "",
    @SerialName("telemetry_metric_text") val telemetryMetricText: String = "",
    @SerialName("requested_model_name") val requestedModelName: String = "",
    @SerialName("response_model_name") val responseModelName: String? = null,
    /**
     * 上游网关回执中返回的实际模型标识（如存在且非空）。
     * 用于向用户如实展示服务端回执的模型 ID（运行模型展示名与上游实际 ID 各具排查与辨识价值）。
     */
    @SerialName("upstream_model_name") val upstreamModelName: String? = null,
    /** 本次请求是否已拿到上游模型回执；false 表示尚未确定，展示层不应据此清空历史结论。 */
    @SerialName("is_upstream_model_reported") val isUpstreamModelReported: Boolean = false,
    @SerialName("compact_reason_text") val compactReasonText: String = "",
    @SerialName("is_pending") val isPending: Boolean = false,
    @SerialName("session_id") val sessionId: String? = null,
    @SerialName("is_notable_dispatch") val isNotableDispatch: Boolean = false,
    @SerialName("is_official_request") val isOfficialRequest: Boolean = true,
    @SerialName("provider_name") val providerName: String? = null,
    @SerialName("is_subagent") val isSubagent: Boolean = false
)

/**
 * 格式化友好紧凑的人类可读倒计时（如 "2 天 23 小时"、"11 小时"、"即将"）。
 * 纯函数，可被任何模块直接复用，杜绝重复实现。
 */
fun formatFriendlyCountdown(totalSeconds: Long?, isEnglish: Boolean = false): String {
    if (totalSeconds == null || totalSeconds <= 0L) return if (isEnglish) "Soon" else "即将"
    val totalMinutes = maxOf(0L, totalSeconds / 60L)
    val totalHours = totalMinutes / 60L
    val minutes = totalMinutes % 60L
    val days = totalHours / 24L
    val hours = totalHours % 24L

    if (days > 0L) {
        return if (isEnglish) {
            if (hours > 0L) "${days}d ${hours}h" else "${days}d"
        } else {
            if (hours > 0L) "$days 天 $hours 小时" else "$days 天"
        }
    }

    if (totalHours > 0L) {
        return if (isEnglish) {
            if (minutes > 0L) "${totalHours}h ${minutes}m" else "${totalHours}h"
        } else {
            if (minutes > 0L) "$totalHours 小时 $minutes 分钟" else "$totalHours 小时"
        }
    }

    val displayMinutes = maxOf(1L, minutes)
    return if (isEnglish) "${displayMinutes}m" else "$displayMinutes 分钟"
}

