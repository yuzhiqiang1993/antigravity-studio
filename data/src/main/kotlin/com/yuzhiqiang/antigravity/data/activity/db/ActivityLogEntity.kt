package com.yuzhiqiang.antigravity.data.activity.db

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.ForeignKey
import androidx.room.Index
import androidx.room.PrimaryKey

/**
 * 活动调用日志主表（轻量元数据，用于列表高频渲染、多维过滤、排序与统计）
 */
@Entity(
    tableName = "activity_logs",
    indices = [
        Index("timestamp"),
        Index("status_code"),
        Index("duration_ms"),
        Index("first_token_ms"),
        Index("model_id"),
        Index("compression_state")
    ]
)
data class ActivityLogEntity(
    @PrimaryKey
    @ColumnInfo(name = "id")
    val id: String,

    @ColumnInfo(name = "timestamp")
    val timestamp: Long,

    @ColumnInfo(name = "method")
    val method: String,

    @ColumnInfo(name = "path")
    val path: String,

    @ColumnInfo(name = "status_code")
    val statusCode: Int,

    @ColumnInfo(name = "duration_ms")
    val durationMs: Long,

    // --- 网络与流式延迟/速率指标 ---
    @ColumnInfo(name = "first_token_ms")
    val firstTokenMs: Long? = null,

    @ColumnInfo(name = "last_token_ms")
    val lastTokenMs: Long? = null,

    @ColumnInfo(name = "generation_duration_ms")
    val generationDurationMs: Long? = null,

    @ColumnInfo(name = "tokens_per_second")
    val tokensPerSecond: Double? = null,

    @ColumnInfo(name = "time_per_output_token_ms")
    val timePerOutputTokenMs: Double? = null,

    @ColumnInfo(name = "performance_output_tokens")
    val performanceOutputTokens: Long? = null,

    @ColumnInfo(name = "first_chunk_performance_tokens")
    val firstChunkPerformanceTokens: Long? = null,

    @ColumnInfo(name = "speed_metrics_version")
    val speedMetricsVersion: Int? = null,

    @ColumnInfo(name = "speed_unmeasurable_reason")
    val speedUnmeasurableReason: String? = null,

    // --- 流式卡顿与抖动观测 ---
    @ColumnInfo(name = "max_chunk_gap_ms")
    val maxChunkGapMs: Long? = null,

    @ColumnInfo(name = "stall_count")
    val stallCount: Int = 0,

    @ColumnInfo(name = "stall_duration_ms")
    val stallDurationMs: Long? = null,

    // --- Token 用量统计（涵盖深度思考与缓存） ---
    @ColumnInfo(name = "input_tokens")
    val inputTokens: Long? = null,

    @ColumnInfo(name = "output_tokens")
    val outputTokens: Long? = null,

    @ColumnInfo(name = "cache_read_tokens")
    val cacheReadTokens: Long? = null,

    @ColumnInfo(name = "cache_write_tokens")
    val cacheWriteTokens: Long? = null,

    @ColumnInfo(name = "reasoning_tokens")
    val reasoningTokens: Long? = null,

    @ColumnInfo(name = "unattributed_tokens")
    val unattributedTokens: Long? = null,

    @ColumnInfo(name = "total_tokens")
    val totalTokens: Long? = null,

    // --- 模型与渠道标识 ---
    @ColumnInfo(name = "model_id")
    val modelId: String? = null,

    @ColumnInfo(name = "provider_name")
    val providerName: String? = null,

    @ColumnInfo(name = "client_source")
    val clientSource: String? = null,

    @ColumnInfo(name = "is_official_passthrough")
    val isOfficialPassthrough: Boolean = false,

    // --- 调度、会话与多账号路由 ---
    @ColumnInfo(name = "retry_count")
    val retryCount: Int = 0,

    @ColumnInfo(name = "session_id")
    val sessionId: String? = null,

    @ColumnInfo(name = "host_account_email")
    val hostAccountEmail: String? = null,

    @ColumnInfo(name = "routed_account_id")
    val routedAccountId: String? = null,

    @ColumnInfo(name = "routed_account_email")
    val routedAccountEmail: String? = null,

    @ColumnInfo(name = "routing_strategy")
    val routingStrategy: String? = null,

    @ColumnInfo(name = "is_relayed")
    val isRelayed: Boolean = false,

    // --- 异常状态与报文关联 ---
    @ColumnInfo(name = "error_message")
    val errorMessage: String? = null,

    @ColumnInfo(name = "error_source")
    val errorSource: String? = null,

    @ColumnInfo(name = "has_payload")
    val hasPayload: Boolean = false,

    // --- 上下文压缩与检查点标识 ---
    @ColumnInfo(name = "compression_state")
    val compressionState: String? = null,

    @ColumnInfo(name = "checkpoint_index")
    val checkpointIndex: Int? = null,

    @ColumnInfo(name = "tool_call_name")
    val toolCallName: String? = null,

    @ColumnInfo(name = "is_subagent")
    val isSubagent: Boolean = false,

    // --- 弹性演进余地槽位 ---
    @ColumnInfo(name = "model_identity_json")
    val modelIdentityJson: String? = null,

    @ColumnInfo(name = "extra_metadata_json")
    val extraMetadataJson: String? = null
)

/**
 * 报文详情扩展表（大报文懒加载，主表记录被修剪时通过外键自动级联删除）
 */
@Entity(
    tableName = "activity_payloads",
    foreignKeys = [
        ForeignKey(
            entity = ActivityLogEntity::class,
            parentColumns = ["id"],
            childColumns = ["log_id"],
            onDelete = ForeignKey.CASCADE
        )
    ]
)
data class ActivityPayloadEntity(
    @PrimaryKey
    @ColumnInfo(name = "log_id")
    val logId: String,

    @ColumnInfo(name = "request_headers_json")
    val requestHeadersJson: String? = null,

    @ColumnInfo(name = "request_body")
    val requestBody: String? = null,

    @ColumnInfo(name = "response_headers_json")
    val responseHeadersJson: String? = null,

    @ColumnInfo(name = "response_body")
    val responseBody: String? = null
)
