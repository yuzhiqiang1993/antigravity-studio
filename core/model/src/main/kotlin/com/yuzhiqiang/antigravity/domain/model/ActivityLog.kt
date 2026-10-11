package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class ActivityLog(
    @SerialName("id") val id: String,
    @SerialName("timestamp") val timestamp: Long = 0L,
    @SerialName("method") val method: String,
    @SerialName("path") val path: String,
    @SerialName("model_identity") val modelIdentity: ActivityModelIdentity? = null,
    @SerialName("client_source") val clientSource: String? = null,
    @SerialName("provider_name") val providerName: String? = null,
    @SerialName("status_code") val statusCode: Int = 200,
    @SerialName("duration_ms") val durationMs: Long = 0L,
    @SerialName("is_official_passthrough") val isOfficialPassthrough: Boolean = false,
    @SerialName("is_pending") val isPending: Boolean = false,
    @SerialName("error_message") val errorMessage: String? = null,
    @SerialName("error_source") val errorSource: String? = null,
    @SerialName("input_tokens") val inputTokens: Long? = null,
    @SerialName("output_tokens") val outputTokens: Long? = null,
    @SerialName("cache_read_tokens") val cacheReadTokens: Long? = null,
    @SerialName("cache_write_tokens") val cacheWriteTokens: Long? = null,
    @SerialName("reasoning_tokens") val reasoningTokens: Long? = null,
    @SerialName("unattributed_tokens") val unattributedTokens: Long? = null,
    @SerialName("total_tokens") val totalTokens: Long? = null,
    @SerialName("first_token_ms") val firstTokenMs: Long? = null,
    @SerialName("first_text_ms") val firstTextMs: Long? = null,
    @SerialName("last_token_ms") val lastTokenMs: Long? = null,
    @SerialName("generation_duration_ms") val generationDurationMs: Long? = null,
    @SerialName("tokens_per_second") val tokensPerSecond: Double? = null,
    @SerialName("time_per_output_token_ms") val timePerOutputTokenMs: Double? = null,
    @SerialName("performance_output_tokens") val performanceOutputTokens: Long? = null,
    @SerialName("first_chunk_performance_tokens") val firstChunkPerformanceTokens: Long? = null,
    @SerialName("speed_metrics_version") val speedMetricsVersion: Int? = null,
    @SerialName("speed_unmeasurable_reason") val speedUnmeasurableReason: String? = null,
    @SerialName("max_chunk_gap_ms") val maxChunkGapMs: Long? = null,
    @SerialName("stall_count") val stallCount: Int = 0,
    @SerialName("stall_duration_ms") val stallDurationMs: Long? = null,
    @SerialName("retry_count") val retryCount: Int = 0,
    @SerialName("session_id") val sessionId: String? = null,
    @SerialName("host_account_email") val hostAccountEmail: String? = null,
    @SerialName("routed_account_id") val routedAccountId: String? = null,
    @SerialName("routed_account_email") val routedAccountEmail: String? = null,
    @SerialName("routing_strategy") val routingStrategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy? = null,
    @SerialName("is_relayed") val isRelayed: Boolean = false,
    @SerialName("selection_decision") val selectionDecision: com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision? = null,
    @SerialName("compression_state") val compressionState: ContextCompressionState = ContextCompressionState.NONE,
    @SerialName("checkpoint_index") val checkpointIndex: Int? = null,
    @SerialName("tool_call_name") val toolCallName: String? = null,
    @SerialName("tool_calls") val toolCalls: List<ActivityToolCall> = emptyList(),
    @kotlinx.serialization.Transient val requestPhase: ActivityRequestPhase? = null,
    @SerialName("request_headers") val requestHeaders: Map<String, String>? = null,
    @SerialName("request_body") val requestBody: String? = null,
    @SerialName("response_headers") val responseHeaders: Map<String, String>? = null,
    @SerialName("response_body") val responseBody: String? = null,
    @SerialName("diagnostics") val diagnostics: List<com.yuzhiqiang.antigravity.domain.model.proxy.ConversionDiagnostic> = emptyList(),
    @SerialName("is_subagent") val isSubagent: Boolean = false
)

@Serializable
enum class ContextCompressionState {
    @SerialName("none") NONE,
    @SerialName("compressed") COMPRESSED,
    @SerialName("compression_task") COMPRESSION_TASK,
    @SerialName("title_generation") TITLE_GENERATION,
    @SerialName("terminal_classifier") TERMINAL_CLASSIFIER,
    @SerialName("web_search") WEB_SEARCH;

    companion object {
        private val LOOKUP = entries.associateBy { it.name.lowercase() }

        fun fromString(value: String?): ContextCompressionState {
            if (value.isNullOrBlank()) return NONE
            return LOOKUP[value.trim().lowercase()] ?: NONE
        }
    }
}

val ActivityLog.primaryToolTarget: String?
    get() = toolCalls.firstOrNull { !it.target.isNullOrBlank() }?.target

val ActivityLog.primaryToolSummary: String?
    get() = toolCalls.firstOrNull { !it.summary.isNullOrBlank() }?.summary

