package com.yuzhiqiang.antigravity.proxy.activity.db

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
        Index("model_id")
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

    @ColumnInfo(name = "first_token_ms")
    val firstTokenMs: Long? = null,

    @ColumnInfo(name = "tokens_per_second")
    val tokensPerSecond: Double? = null,

    @ColumnInfo(name = "input_tokens")
    val inputTokens: Long? = null,

    @ColumnInfo(name = "output_tokens")
    val outputTokens: Long? = null,

    @ColumnInfo(name = "cache_read_tokens")
    val cacheReadTokens: Long? = null,

    @ColumnInfo(name = "cache_write_tokens")
    val cacheWriteTokens: Long? = null,

    @ColumnInfo(name = "total_tokens")
    val totalTokens: Long? = null,

    @ColumnInfo(name = "model_id")
    val modelId: String? = null,

    @ColumnInfo(name = "provider_name")
    val providerName: String? = null,

    @ColumnInfo(name = "client_source")
    val clientSource: String? = null,

    @ColumnInfo(name = "is_official_passthrough")
    val isOfficialPassthrough: Boolean = false,

    @ColumnInfo(name = "retry_count")
    val retryCount: Int = 0,

    @ColumnInfo(name = "session_id")
    val sessionId: String? = null,

    @ColumnInfo(name = "routed_account_email")
    val routedAccountEmail: String? = null,

    @ColumnInfo(name = "is_relayed")
    val isRelayed: Boolean = false,

    @ColumnInfo(name = "error_message")
    val errorMessage: String? = null,

    @ColumnInfo(name = "error_source")
    val errorSource: String? = null,

    @ColumnInfo(name = "has_payload")
    val hasPayload: Boolean = false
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
