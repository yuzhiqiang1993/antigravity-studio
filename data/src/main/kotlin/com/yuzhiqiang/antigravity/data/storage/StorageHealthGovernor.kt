package com.yuzhiqiang.antigravity.data.storage

import androidx.sqlite.SQLiteConnection
import androidx.sqlite.execSQL
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.io.File

/**
 * SQLite WAL 检查点模式
 */
enum class WalCheckpointMode(val pragmaValue: String) {
    PASSIVE("PASSIVE"),
    FULL("FULL"),
    RESTART("RESTART"),
    TRUNCATE("TRUNCATE")
}

/**
 * 存储健康指标与报告
 */
data class StorageHealthMetrics(
    val dbFile: File,
    val dbSizeBytes: Long,
    val walSizeBytes: Long,
    val shmSizeBytes: Long,
    val isWalMode: Boolean,
    val isHealthy: Boolean,
    val lastCheckpointDurationMs: Long = 0L,
    val lastErrorMessage: String? = null
)

/**
 * 工业级 SQLite 存储健康治理器：
 * 1. 提供针对 Room / 原始 SQLite 数据库的 PASSIVE / RESTART / TRUNCATE 检查点治理；
 * 2. 具备指数退避 + 随机抖动（Jitter）的 SQLITE_BUSY 冲突避让机制；
 * 3. 支持长效运行下的 WAL 膨胀自动收敛与空间 VACUUM 维护；
 * 4. 实时探测 DB / WAL / SHM 物理文件大小并输出结构化度量指标。
 */
object StorageHealthGovernor {

    private const val TAG = "Storage/HealthGovernor"
    private const val MAX_RETRY_COUNT = 3
    private const val INITIAL_BACKOFF_MS = 50L

    /**
     * 测量并产出数据库健康状态报告
     */
    fun inspectHealth(dbFile: File): StorageHealthMetrics {
        if (!dbFile.exists()) {
            return StorageHealthMetrics(
                dbFile = dbFile,
                dbSizeBytes = 0L,
                walSizeBytes = 0L,
                shmSizeBytes = 0L,
                isWalMode = false,
                isHealthy = true
            )
        }

        val walFile = File(dbFile.parentFile, "${dbFile.name}-wal")
        val shmFile = File(dbFile.parentFile, "${dbFile.name}-shm")

        val dbSize = dbFile.length()
        val walSize = if (walFile.exists()) walFile.length() else 0L
        val shmSize = if (shmFile.exists()) shmFile.length() else 0L

        // WAL 文件超过 20MB 时判定为需要积极治理
        val isHealthy = walSize < 20 * 1024 * 1024L

        return StorageHealthMetrics(
            dbFile = dbFile,
            dbSizeBytes = dbSize,
            walSizeBytes = walSize,
            shmSizeBytes = shmSize,
            isWalMode = walFile.exists() || shmFile.exists(),
            isHealthy = isHealthy
        )
    }

    /**
     * 对活跃的 SQLiteConnection 执行受控的 WAL Checkpoint，带重试退避保护
     */
    suspend fun executeCheckpoint(
        connection: SQLiteConnection,
        mode: WalCheckpointMode = WalCheckpointMode.PASSIVE
    ): Boolean = withContext(Dispatchers.IO) {
        var success = false
        var lastError: Throwable? = null
        val start = System.currentTimeMillis()

        for (attempt in 1..MAX_RETRY_COUNT) {
            try {
                connection.execSQL("PRAGMA wal_checkpoint(${mode.pragmaValue});")
                success = true
                break
            } catch (t: Throwable) {
                lastError = t
                AppLog.w(TAG, t) { "WAL Checkpoint attempt $attempt failed for mode $mode: ${t.message}" }
                if (attempt < MAX_RETRY_COUNT) {
                    val jitter = (Math.random() * 20).toLong()
                    delay((INITIAL_BACKOFF_MS * (1L shl (attempt - 1)) + jitter).milliseconds)
                }
            }
        }

        val duration = System.currentTimeMillis() - start
        if (success) {
            AppLog.d(TAG) { "WAL Checkpoint [${mode.name}] succeeded in ${duration}ms" }
        } else {
            AppLog.e(TAG, lastError) { "WAL Checkpoint [${mode.name}] failed after $MAX_RETRY_COUNT attempts" }
        }

        success
    }

    /**
     * 执行 VACUUM 紧凑整理与碎片回收
     */
    suspend fun executeVacuum(connection: SQLiteConnection): Boolean = withContext(Dispatchers.IO) {
        val start = System.currentTimeMillis()
        try {
            connection.execSQL("VACUUM;")
            AppLog.d(TAG) { "VACUUM completed successfully in ${System.currentTimeMillis() - start}ms" }
            true
        } catch (t: Throwable) {
            AppLog.e(TAG, t) { "VACUUM failed" }
            false
        }
    }
}
