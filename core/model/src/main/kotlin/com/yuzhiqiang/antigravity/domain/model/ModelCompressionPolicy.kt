package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.*

/**
 * 与 agy-byok 保持一致的 Checkpointer 策略。
 *
 * 宿主会把这组字段作为模型目录中的实验配置读取。
 */
@Serializable
data class ModelCompressionPolicy(
    @SerialName("enabled")
    val enabled: Boolean = true,
    @SerialName("checkpoint_model")
    val checkpointModel: String = DEFAULT_CHECKPOINT_MODEL,
    @SerialName("strategy")
    val strategy: String = DEFAULT_STRATEGY,
    @SerialName("max_overhead_ratio")
    val maxOverheadRatio: String = "0.30",
    @SerialName("moving_window_size")
    val movingWindowSize: String = "1",
    @SerialName("use_last_planner_model")
    val useLastPlannerModel: Boolean = false,
    @SerialName("is_sync")
    val isSync: Boolean = false,
    @SerialName("max_user_requests")
    val maxUserRequests: Int = 10,
    @SerialName("include_last_user_message")
    val includeLastUserMessage: Boolean = false,
    @SerialName("include_conversation_log")
    val includeConversationLog: Boolean = true,
    @SerialName("include_running_task_snapshots")
    val includeRunningTaskSnapshots: Boolean = true,
    @SerialName("include_subagent_snapshots")
    val includeSubagentSnapshots: Boolean = true,
    @SerialName("include_artifact_snapshots")
    val includeArtifactSnapshots: Boolean = true,
    @SerialName("retry_config")
    val retryConfig: CustomModelCheckpointRetryConfig = CustomModelCheckpointRetryConfig(),
    @SerialName("token_threshold")
    val tokenThreshold: Long = 50_000L,
    @SerialName("max_token_limit")
    val maxTokenLimit: Long = 128_000L,
    @SerialName("max_output_tokens")
    val maxOutputTokens: Long = 16_384L
) {

    fun resolveEffective(
        capacity: Long? = null,
        outputTokenLimit: Long? = null
    ): ModelCompressionPolicy? {
        val effectiveCapacity = capacity ?: maxTokenLimit
        val effectiveOutput = outputTokenLimit ?: maxOutputTokens
        if (effectiveCapacity < 2L || effectiveOutput <= 0L) return null

        val maxAllowedLimit = (effectiveCapacity - effectiveOutput).coerceAtLeast(1L)
        val resolvedLimit = maxTokenLimit.coerceAtMost(maxAllowedLimit).coerceAtMost(effectiveCapacity)
        if (resolvedLimit < 2L) return null
        val resolvedOutput = maxOutputTokens
            .coerceAtMost(effectiveOutput)
            .coerceAtMost(resolvedLimit - 1L)
        if (resolvedOutput <= 0L) return null
        val resolvedThreshold = tokenThreshold
            .coerceAtMost(resolvedLimit - resolvedOutput)
        if (resolvedThreshold <= 0L) return null

        return copy(
            tokenThreshold = resolvedThreshold,
            maxTokenLimit = resolvedLimit,
            maxOutputTokens = resolvedOutput
        )
    }

    /** 与 byok 的领域校验保持同一组关键边界。 */
    fun validate(scope: String = "compression_policy") {
        require(checkpointModel.matches(Regex("MODEL_PLACEHOLDER_M\\d+"))) {
            "$scope checkpoint_model 必须匹配 MODEL_PLACEHOLDER_M<number>"
        }
        require(strategy.isNotBlank()) { "$scope strategy 不能为空" }
        require(maxOverheadRatio.toDoubleOrNull()?.isFinite() == true && maxOverheadRatio.toDouble() >= 0.0) {
            "$scope max_overhead_ratio 必须是非负有限数字"
        }
        require(movingWindowSize.toDoubleOrNull()?.isFinite() == true && movingWindowSize.toDouble() >= 0.0) {
            "$scope moving_window_size 必须是非负有限数字"
        }
        require(tokenThreshold > 0L && maxTokenLimit > 0L && maxOutputTokens > 0L) {
            "$scope Token 上限必须大于 0"
        }
        require(
            tokenThreshold <= 4_294_967_295L &&
                    maxTokenLimit <= 4_294_967_295L &&
                    maxOutputTokens <= 4_294_967_295L
        ) { "$scope Token 上限超出 byok 支持范围" }
        require(tokenThreshold < maxTokenLimit) {
            "$scope token_threshold 必须小于 max_token_limit"
        }
        require(maxOutputTokens < maxTokenLimit) {
            "$scope max_output_tokens 必须小于 max_token_limit"
        }
        require(tokenThreshold <= maxTokenLimit - maxOutputTokens) {
            "$scope token_threshold 与 max_output_tokens 之和不能超过 max_token_limit"
        }
        require(maxUserRequests >= 0) { "$scope max_user_requests 不能为负数" }
        require(retryConfig.maxRetries >= 0) { "$scope retry_config.max_retries 不能为负数" }
        require(retryConfig.initialSleepDurationMs >= 0) {
            "$scope retry_config.initial_sleep_duration_ms 不能为负数"
        }
        require(retryConfig.exponentialMultiplier >= 1) {
            "$scope retry_config.exponential_multiplier 必须大于等于 1"
        }
    }

    companion object {
        const val DEFAULT_CHECKPOINT_MODEL = "MODEL_PLACEHOLDER_M50"
        const val DEFAULT_STRATEGY = "CHECKPOINT_STRATEGY_UNSPECIFIED"

        fun defaultForCustomModel(
            contextWindow: Long? = null,
            outputTokenLimit: Long? = null
        ): ModelCompressionPolicy {
            val rawLimit = if (contextWindow != null && contextWindow > 0L) {
                (contextWindow * 50L) / 100L
            } else {
                256_000L
            }
            val limit = rawLimit.coerceAtLeast(4L)
            val safeOutput = minOf(outputTokenLimit ?: 16_384L, 16_384L)
                .coerceAtMost((limit / 2L).coerceAtLeast(1L))
                .coerceAtLeast(1L)
            val threshold = ((limit * 54L) / 100L)
                .coerceAtMost(limit - safeOutput)
                .coerceAtLeast(1L)
            val base = ModelCompressionPolicy(
                strategy = "CHECKPOINT_STRATEGY_SAME_MODEL",
                useLastPlannerModel = true,
                tokenThreshold = threshold,
                maxTokenLimit = limit,
                maxOutputTokens = safeOutput
            )
            return if (contextWindow != null) {
                base.resolveEffective(contextWindow, safeOutput) ?: base
            } else {
                base
            }
        }

        private val json = kotlinx.serialization.json.Json {
            ignoreUnknownKeys = true
            isLenient = true
        }

        fun parseFromCatalogJson(model: kotlinx.serialization.json.JsonObject): ModelCompressionPolicy? {
            val raw = (model["modelExperiments"] as? kotlinx.serialization.json.JsonObject)
                ?.get("experiments")?.let { it as? kotlinx.serialization.json.JsonObject }
                ?.get("CASCADE_USE_EXPERIMENT_CHECKPOINTER")?.let { it as? kotlinx.serialization.json.JsonObject }
                ?.get("stringValue")?.let { (it as? kotlinx.serialization.json.JsonPrimitive)?.contentOrNull }
                ?: return null
            val payload = runCatching { json.parseToJsonElement(raw) as? kotlinx.serialization.json.JsonObject }.getOrNull() ?: return null
            if (listOf("enabled", "token_threshold", "max_token_limit", "max_output_tokens")
                    .any { key -> payload[key] == null }
            ) return null
            fun bool(key: String, fallback: Boolean) = (payload[key] as? kotlinx.serialization.json.JsonPrimitive)?.booleanOrNull ?: fallback
            fun long(key: String, fallback: Long) = (payload[key] as? kotlinx.serialization.json.JsonPrimitive)?.longOrNull
                ?: (payload[key] as? kotlinx.serialization.json.JsonPrimitive)?.contentOrNull?.toLongOrNull()
                ?: fallback
            fun string(key: String, fallback: String) = (payload[key] as? kotlinx.serialization.json.JsonPrimitive)?.contentOrNull ?: fallback
            val retry = payload["retry_config"] as? kotlinx.serialization.json.JsonObject
            val policy = ModelCompressionPolicy(
                enabled = bool("enabled", true),
                checkpointModel = string("checkpoint_model", DEFAULT_CHECKPOINT_MODEL),
                strategy = string("strategy", DEFAULT_STRATEGY),
                maxOverheadRatio = string("max_overhead_ratio", "0.30"),
                movingWindowSize = string("moving_window_size", "1"),
                useLastPlannerModel = bool("use_last_planner_model", false),
                isSync = bool("is_sync", false),
                maxUserRequests = long("max_user_requests", 10L).coerceAtMost(Int.MAX_VALUE.toLong()).toInt(),
                includeLastUserMessage = bool("include_last_user_message", false),
                includeConversationLog = bool("include_conversation_log", true),
                includeRunningTaskSnapshots = bool("include_running_task_snapshots", true),
                includeSubagentSnapshots = bool("include_subagent_snapshots", true),
                includeArtifactSnapshots = bool("include_artifact_snapshots", true),
                retryConfig = CustomModelCheckpointRetryConfig(
                    maxRetries = retry?.let { (it["max_retries"] as? kotlinx.serialization.json.JsonPrimitive)?.contentOrNull?.toIntOrNull() } ?: 0,
                    initialSleepDurationMs = retry?.let { (it["initial_sleep_duration_ms"] as? kotlinx.serialization.json.JsonPrimitive)?.contentOrNull?.toIntOrNull() } ?: 1_000,
                    exponentialMultiplier = retry?.let { (it["exponential_multiplier"] as? kotlinx.serialization.json.JsonPrimitive)?.contentOrNull?.toIntOrNull() } ?: 2,
                    includeErrorFeedback = retry?.let { (it["include_error_feedback"] as? kotlinx.serialization.json.JsonPrimitive)?.booleanOrNull } ?: false
                ),
                tokenThreshold = long("token_threshold", 50_000L),
                maxTokenLimit = long("max_token_limit", 128_000L),
                maxOutputTokens = long("max_output_tokens", 16_384L)
            )
            return runCatching { policy.validate("catalog checkpointer"); policy }.getOrNull()
        }
    }
}

@Serializable
data class CustomModelCheckpointRetryConfig(
    @SerialName("max_retries") val maxRetries: Int = 0,
    @SerialName("initial_sleep_duration_ms") val initialSleepDurationMs: Int = 1_000,
    @SerialName("exponential_multiplier") val exponentialMultiplier: Int = 2,
    @SerialName("include_error_feedback") val includeErrorFeedback: Boolean = false
)
