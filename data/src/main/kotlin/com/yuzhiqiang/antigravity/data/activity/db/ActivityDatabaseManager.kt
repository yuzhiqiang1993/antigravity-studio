package com.yuzhiqiang.antigravity.data.activity.db

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ActivityToolCall
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.File

@Serializable
private data class ActivityExtraMetadata(
    @SerialName("tool_calls") val toolCalls: List<ActivityToolCall> = emptyList(),
    @SerialName("first_text_ms") val firstTextMs: Long? = null,
    @SerialName("selection_decision") val selectionDecision: com.yuzhiqiang.antigravity.domain.model.routing.AccountSelectionDecision? = null
)

/**
 * 活动调用日志 Room 数据库管理器：
 * 1. 负责 Room 数据库的生命周期、初始化与 WAL 模式维护；
 * 2. 基于无锁 Channel 的异步批量入库流水线（非阻塞，保证代理请求转发零延迟）；
 * 3. 严格遵循 1~30 天（默认 7 天）的保留期自动滚动修剪机制；
 * 4. 提供与协程和 Flow 绑定的响应式查询与报文懒加载。
 */
object ActivityDatabaseManager {

    private const val TAG = "Activity/Database"
    private const val DB_FILE_NAME = "activity_logs.db"
    private const val BATCH_SIZE = 50
    private const val BATCH_FLUSH_INTERVAL_MS = 500L
    private const val WRITE_QUEUE_CAPACITY = 2000

    internal sealed interface WriteCommand {
        data class Log(val log: ActivityLog) : WriteCommand
        data class Flush(val completion: CompletableDeferred<Unit>) : WriteCommand
    }

    @Volatile
    private var database: ActivityRoomDatabase? = null
    @Volatile private var databaseFile: File? = null
    private val isInitializedState = MutableStateFlow(false)
    private var scope: CoroutineScope? = null
    private var workerJob: Job? = null

    internal fun createWriteChannel() = Channel<WriteCommand>(
        capacity = WRITE_QUEUE_CAPACITY,
        onUndeliveredElement = { command ->
            if (command is WriteCommand.Flush) {
                command.completion.completeExceptionally(IllegalStateException("日志写入队列已停止"))
            }
        }
    )

    private var writeChannel = createWriteChannel()
    private val _droppedLogCount = java.util.concurrent.atomic.AtomicLong()
    val droppedLogCount: Long get() = _droppedLogCount.get()

    private val json = Json { ignoreUnknownKeys = true }

    /**
     * 初始化数据库管理器，启动后台批量写入与启动期清理任务
     */
    @Synchronized
    fun initialize(
        dataDir: File = getDefaultDataDir(),
        retentionDays: Int = 7
    ) {
        if (database != null) return

        try {
            dataDir.mkdirs()
            val dbFile = File(dataDir, DB_FILE_NAME)
            val db = createActivityRoomDatabase(dbFile)
            writeChannel = createWriteChannel()
            _droppedLogCount.set(0)

            val coroutineScope = CoroutineScope(Dispatchers.IO + SupervisorJob() + CoroutineName("ActivityDbWorker"))
            scope = coroutineScope
            databaseFile = dbFile
            database = db

            workerJob = startBatchWriter(coroutineScope, db.activityLogDao(), retentionDays)
            isInitializedState.value = true

            AppLog.i(TAG) { "ActivityRoomDatabase 初始化完成: 路径=${dbFile.absolutePath}, 默认保留=${retentionDays}天" }
        } catch (e: Throwable) {
            AppLog.e(TAG, e) { "ActivityRoomDatabase 初始化失败" }
            throw e
        }
    }

    /**
     * 将已完成的日志投递到异步写入队列（纯非阻塞操作）
     */
    fun enqueue(log: ActivityLog) {
        if (database == null) return
        if (writeChannel.trySend(WriteCommand.Log(log)).isFailure) {
            _droppedLogCount.incrementAndGet()
        }
    }

    /**
     * 立即同步将缓冲区内积压的所有日志刷盘入库（例如在应用退出或切换前调用）
     */
    suspend fun flush() {
        if (database == null) return
        val completion = CompletableDeferred<Unit>()
        try {
            writeChannel.send(WriteCommand.Flush(completion))
            withTimeout(3_000.milliseconds) {
                completion.await()
            }
        } catch (cancelled: CancellationException) {
            currentCoroutineContext().ensureActive()
            // 写入器失败关闭队列不是调用方取消，必须向设置页报告存储故障。
            throw IllegalStateException("日志写入队列已停止", cancelled)
        }
    }

    /**
     * 停止写入队列并安全关闭数据库
     */
    suspend fun close() = withContext(Dispatchers.IO) {
        val db = database ?: return@withContext
        try {
            flush()
        } finally {
            withContext(NonCancellable) {
                writeChannel.close()
                workerJob?.join()
                workerJob = null
                scope?.cancel()
                scope = null
                try {
                    db.close()
                } finally {
                    database = null
                    databaseFile = null
                    isInitializedState.value = false
                }
            }
        }
    }

    /**
     * 按设定的保留天数（1~30天）执行过期修剪
     * @return 删除的过期记录数
     */
    suspend fun pruneExpiredLogs(retentionDays: Int): Int = withContext(Dispatchers.IO) {
        pruneExpiredLogsInternal(retentionDays)
    }

    private suspend fun pruneExpiredLogsInternal(retentionDays: Int): Int {
        val dao = database?.activityLogDao() ?: return 0
        val clampedDays = retentionDays.coerceIn(1, 30)
        val cutoffTimestamp = System.currentTimeMillis() - clampedDays * 24L * 60L * 60L * 1000L
        return try {
            val deletedCount = dao.pruneExpiredLogs(cutoffTimestamp)
            val deletedOrphans = dao.pruneOrphanPayloads()
            if (deletedCount > 0 || deletedOrphans > 0) {
                AppLog.i(TAG) { "自动修剪完成: 已清理 $deletedCount 条过期日志, $deletedOrphans 条孤儿报文 (保留最近 $clampedDays 天)" }
            }
            deletedCount
        } catch (e: Throwable) {
            if (e is CancellationException) throw e
            AppLog.w(TAG, e) { "修剪过期日志失败" }
            throw e
        }
    }

    /**
     * 清空所有历史日志与大报文数据
     */
    suspend fun clearAll() = withContext(Dispatchers.IO) {
        val dao = database?.activityLogDao() ?: return@withContext
        try {
            dao.clearAll()
            AppLog.i(TAG) { "已清空所有本地持久化调用日志" }
        } catch (e: Throwable) {
            if (e is CancellationException) throw e
            AppLog.e(TAG, e) { "清空调用日志数据库失败" }
            throw e
        }
    }

    /**
     * 获取指定日志的大报文详情（懒加载）
     */
    suspend fun getPayload(logId: String): ActivityPayloadEntity? = withContext(Dispatchers.IO) {
        database?.activityLogDao()?.getPayloadByLogId(logId)
    }

    /**
     * 响应式观察最近的日志列表（具备未初始化安全兜底）
     */
    @OptIn(ExperimentalCoroutinesApi::class)
    fun observeRecentLogs(limit: Int = 100, offset: Int = 0): Flow<List<ActivityLog>> = isInitializedState
        .flatMapLatest { initialized ->
            val db = database
            if (initialized && db != null) {
                db.activityLogDao().observeRecentLogs(limit, offset).map { entities ->
                    entities.map { it.toDomainModel() }
                }
            } else {
                flowOf(emptyList())
            }
        }

    /**
     * 按页码和每页大小查询已持久化的历史日志（支持冷历史审阅与分页显示）
     */
    suspend fun getLogsPage(page: Int, pageSize: Int): List<ActivityLog> = withContext(Dispatchers.IO) {
        val dao = database?.activityLogDao() ?: return@withContext emptyList()
        val clampedPage = page.coerceAtLeast(1)
        val clampedPageSize = pageSize.coerceIn(1, 200)
        val offset = (clampedPage - 1) * clampedPageSize
        try {
            dao.getRecentLogs(limit = clampedPageSize, offset = offset).map { it.toDomainModel() }
        } catch (e: Throwable) {
            if (e is CancellationException) throw e
            AppLog.w(TAG, e) { "按页查询历史调用日志失败: page=$page, pageSize=$pageSize" }
            emptyList()
        }
    }

    /**
     * 获取数据库中已存储的调用日志总记录数（仅用于测试与校验断言）。
     */
    @org.jetbrains.annotations.VisibleForTesting
    suspend fun getTotalLogCount(): Int = withContext(Dispatchers.IO) {
        database?.activityLogDao()?.getLogCount() ?: 0
    }

    /**
     * 响应式观察数据库当前存储的总记录条数（具备未初始化安全兜底）
     */
    @OptIn(ExperimentalCoroutinesApi::class)
    fun observeTotalCount(): Flow<Int> = isInitializedState
        .flatMapLatest { initialized ->
            val db = database
            if (initialized && db != null) {
                db.activityLogDao().observeLogCount()
            } else {
                flowOf(0)
            }
        }

    /**
     * 获取数据库文件当前占用的字节大小
     */
    fun getDatabaseFileSizeBytes(dataDir: File = getDefaultDataDir()): Long {
        val file = databaseFile ?: File(dataDir, DB_FILE_NAME)
        return if (file.exists()) file.length() else 0L
    }

    /**
     * 获取格式化的数据库文件大小（例如 "5.4 MB"）
     */
    fun getDatabaseFileSizeFormatted(dataDir: File = getDefaultDataDir()): String {
        val bytes = getDatabaseFileSizeBytes(dataDir)
        return when {
            bytes <= 0L -> "0 B"
            bytes < 1024L -> "$bytes B"
            bytes < 1024L * 1024L -> "${bytes / 1024L} KB"
            else -> {
                val mb = bytes.toDouble() / (1024.0 * 1024.0)
                val rounded = (mb * 10).toLong() / 10.0
                "$rounded MB"
            }
        }
    }

    private fun startBatchWriter(coroutineScope: CoroutineScope, dao: ActivityLogDao, retentionDays: Int): Job {
        return coroutineScope.launch {
            val logBatch = ArrayList<ActivityLogEntity>(BATCH_SIZE)
            val payloadBatch = ArrayList<ActivityPayloadEntity>(BATCH_SIZE)
            var lastFlushTime = System.currentTimeMillis()

            suspend fun doFlush(): Result<Unit> {
                if (logBatch.isEmpty()) return Result.success(Unit)
                return try {
                    dao.insertLogBatch(logBatch, payloadBatch)
                    Result.success(Unit)
                } catch (cancellation: CancellationException) {
                    throw cancellation
                } catch (e: Throwable) {
                    AppLog.e(TAG, e) { "批量插入活动日志失败: 批大小=${logBatch.size}" }
                    _droppedLogCount.addAndGet(logBatch.size.toLong())
                    Result.failure(e)
                } finally {
                    logBatch.clear()
                    payloadBatch.clear()
                    lastFlushTime = System.currentTimeMillis()
                }
            }

            try {
                // 启动清理必须先于新日志消费，不能与首次写入/手动清理并发竞态。
                try {
                    pruneExpiredLogsInternal(retentionDays)
                } catch (cancelled: CancellationException) {
                    throw cancelled
                } catch (error: Exception) {
                    AppLog.w(TAG, error) { "启动时清理日志失败" }
                }
                while (isActive) {
                    val result = withTimeoutOrNull(BATCH_FLUSH_INTERVAL_MS.milliseconds) {
                        writeChannel.receiveCatching()
                    }

                    if (result == null) {
                        // 超时无新数据或被取消，检查是否超时需要刷盘
                        val now = System.currentTimeMillis()
                        if (logBatch.isNotEmpty() && now - lastFlushTime >= BATCH_FLUSH_INTERVAL_MS) {
                            doFlush()
                        }
                        if (!isActive) break
                        continue
                    }

                    if (result.isClosed) {
                        // 队列已关闭且所有缓冲元素已消费完毕，退出循环
                        break
                    }

                    when (val cmd = result.getOrNull()) {
                        is WriteCommand.Log -> {
                            val (entity, payload) = cmd.log.toEntities(json)
                            logBatch.add(entity)
                            if (payload != null) {
                                payloadBatch.add(payload)
                            }
                            if (logBatch.size >= BATCH_SIZE) {
                                doFlush()
                            }
                        }
                        is WriteCommand.Flush -> {
                            val flushResult = doFlush()
                            if (flushResult.isSuccess) {
                                cmd.completion.complete(Unit)
                            } else {
                                cmd.completion.completeExceptionally(
                                    flushResult.exceptionOrNull() ?: IllegalStateException("日志刷盘写入失败")
                                )
                            }
                        }
                        null -> Unit
                    }
                }
                doFlush()
            } catch (error: Throwable) {
                if (error is CancellationException) {
                    writeChannel.cancel(error)
                    throw error
                }
                AppLog.e(TAG, error) { "日志写入任务异常退出" }
            }
        }
    }

    private fun getDefaultDataDir(): File {
        val home = System.getProperty("user.home") ?: ""
        return File(home, ".gemini/antigravity")
    }

    private val modelIdentityDecodeCache = java.util.Collections.synchronizedMap(
        object : java.util.LinkedHashMap<String, ActivityModelIdentity>(64, 0.75f, true) {
            override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, ActivityModelIdentity>?): Boolean {
                return size > 1000
            }
        }
    )

    private val modelIdentityEncodeCache = java.util.Collections.synchronizedMap(
        object : java.util.LinkedHashMap<ActivityModelIdentity, String>(64, 0.75f, true) {
            override fun removeEldestEntry(eldest: MutableMap.MutableEntry<ActivityModelIdentity, String>?): Boolean {
                return size > 1000
            }
        }
    )

    private fun ActivityLog.toEntities(json: Json): Pair<ActivityLogEntity, ActivityPayloadEntity?> {
        val hasPayload = !requestHeaders.isNullOrEmpty() || !requestBody.isNullOrBlank() ||
                !responseHeaders.isNullOrEmpty() || !responseBody.isNullOrBlank()

        val modelIdentityJson = modelIdentity?.let { identity ->
            modelIdentityEncodeCache.computeIfAbsent(identity) {
                try {
                    json.encodeToString(identity)
                } catch (_: Throwable) {
                    ""
                }
            }.takeIf { it.isNotEmpty() }
        }

        val entity = ActivityLogEntity(
            id = id,
            timestamp = timestamp,
            method = method,
            path = path,
            statusCode = statusCode,
            durationMs = durationMs,
            firstTokenMs = firstTokenMs,
            lastTokenMs = lastTokenMs,
            generationDurationMs = generationDurationMs,
            tokensPerSecond = tokensPerSecond,
            timePerOutputTokenMs = timePerOutputTokenMs,
            performanceOutputTokens = performanceOutputTokens,
            firstChunkPerformanceTokens = firstChunkPerformanceTokens,
            speedMetricsVersion = speedMetricsVersion,
            speedUnmeasurableReason = speedUnmeasurableReason,
            maxChunkGapMs = maxChunkGapMs,
            stallCount = stallCount,
            stallDurationMs = stallDurationMs,
            inputTokens = inputTokens,
            outputTokens = outputTokens,
            cacheReadTokens = cacheReadTokens,
            cacheWriteTokens = cacheWriteTokens,
            reasoningTokens = reasoningTokens,
            unattributedTokens = unattributedTokens,
            totalTokens = totalTokens,
            modelId = modelIdentity?.primaryModelId,
            providerName = providerName,
            clientSource = clientSource,
            isOfficialPassthrough = isOfficialPassthrough,
            retryCount = retryCount,
            sessionId = sessionId,
            hostAccountEmail = hostAccountEmail,
            routedAccountId = routedAccountId,
            routedAccountEmail = routedAccountEmail,
            routingStrategy = routingStrategy?.name,
            isRelayed = isRelayed,
            errorMessage = errorMessage,
            errorSource = errorSource,
            hasPayload = hasPayload,
            compressionState = compressionState.name,
            checkpointIndex = checkpointIndex,
            toolCallName = toolCallName,
            isSubagent = isSubagent,
            modelIdentityJson = modelIdentityJson,
            extraMetadataJson = if (toolCalls.isNotEmpty() || firstTextMs != null || selectionDecision != null) {
                json.encodeToString(ActivityExtraMetadata(toolCalls, firstTextMs, selectionDecision))
            } else null
        )

        val payload = if (hasPayload) {
            ActivityPayloadEntity(
                logId = id,
                requestHeadersJson = requestHeaders?.takeIf { it.isNotEmpty() }?.let { json.encodeToString(it) },
                requestBody = requestBody,
                responseHeadersJson = responseHeaders?.takeIf { it.isNotEmpty() }?.let { json.encodeToString(it) },
                responseBody = responseBody
            )
        } else {
            null
        }

        return entity to payload
    }

    private fun ActivityLogEntity.toDomainModel(): ActivityLog {
        val resolvedModelIdentity = if (!modelIdentityJson.isNullOrBlank()) {
            modelIdentityDecodeCache.computeIfAbsent(modelIdentityJson) { jsonStr ->
                try {
                    json.decodeFromString<ActivityModelIdentity>(jsonStr)
                } catch (_: Throwable) {
                    modelId?.let { ActivityModelIdentity(requestedModelId = it, runtimeModelId = it) } ?: ActivityModelIdentity()
                }
            }
        } else {
            modelId?.let { ActivityModelIdentity(requestedModelId = it, runtimeModelId = it) }
        }

        val metadata = extraMetadataJson?.let {
            runCatching { json.decodeFromString<ActivityExtraMetadata>(it) }.getOrNull()
        }
        return ActivityLog(
            id = id,
            timestamp = timestamp,
            method = method,
            path = path,
            modelIdentity = resolvedModelIdentity,
            clientSource = clientSource,
            providerName = providerName,
            statusCode = statusCode,
            durationMs = durationMs,
            isOfficialPassthrough = isOfficialPassthrough,
            isPending = false,
            errorMessage = errorMessage,
            errorSource = errorSource,
            inputTokens = inputTokens,
            outputTokens = outputTokens,
            cacheReadTokens = cacheReadTokens,
            cacheWriteTokens = cacheWriteTokens,
            reasoningTokens = reasoningTokens,
            unattributedTokens = unattributedTokens,
            totalTokens = totalTokens,
            firstTokenMs = firstTokenMs,
            lastTokenMs = lastTokenMs,
            generationDurationMs = generationDurationMs,
            tokensPerSecond = tokensPerSecond,
            timePerOutputTokenMs = timePerOutputTokenMs,
            performanceOutputTokens = performanceOutputTokens,
            firstChunkPerformanceTokens = firstChunkPerformanceTokens,
            speedMetricsVersion = speedMetricsVersion,
            speedUnmeasurableReason = speedUnmeasurableReason,
            maxChunkGapMs = maxChunkGapMs,
            stallCount = stallCount,
            stallDurationMs = stallDurationMs,
            retryCount = retryCount,
            sessionId = sessionId,
            hostAccountEmail = hostAccountEmail,
            routedAccountId = routedAccountId,
            routedAccountEmail = routedAccountEmail,
            routingStrategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.fromString(routingStrategy),
            isRelayed = isRelayed,
            compressionState = ContextCompressionState.fromString(compressionState),
            checkpointIndex = checkpointIndex,
            toolCallName = toolCallName,
            toolCalls = metadata?.toolCalls.orEmpty(),
            firstTextMs = metadata?.firstTextMs,
            selectionDecision = metadata?.selectionDecision,
            isSubagent = isSubagent
        )
    }
}
