package com.yuzhiqiang.antigravity.proxy.activity.db

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Transaction
import kotlinx.coroutines.flow.Flow

@Dao
interface ActivityLogDao {

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertLogs(logs: List<ActivityLogEntity>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertPayloads(payloads: List<ActivityPayloadEntity>)

    @Transaction
    suspend fun insertLogBatch(logs: List<ActivityLogEntity>, payloads: List<ActivityPayloadEntity>) {
        if (logs.isNotEmpty()) {
            insertLogs(logs)
        }
        if (payloads.isNotEmpty()) {
            insertPayloads(payloads)
        }
    }

    @Query("SELECT * FROM activity_logs ORDER BY timestamp DESC LIMIT :limit OFFSET :offset")
    fun observeRecentLogs(limit: Int = 100, offset: Int = 0): Flow<List<ActivityLogEntity>>

    @Query("SELECT * FROM activity_logs ORDER BY timestamp DESC LIMIT :limit OFFSET :offset")
    suspend fun getRecentLogs(limit: Int = 100, offset: Int = 0): List<ActivityLogEntity>

    @Query("SELECT * FROM activity_logs WHERE timestamp >= :startTime AND timestamp <= :endTime ORDER BY timestamp DESC LIMIT :limit OFFSET :offset")
    suspend fun queryLogsByTimeRange(
        startTime: Long,
        endTime: Long,
        limit: Int = 100,
        offset: Int = 0
    ): List<ActivityLogEntity>

    @Query("SELECT * FROM activity_payloads WHERE log_id = :logId")
    suspend fun getPayloadByLogId(logId: String): ActivityPayloadEntity?

    @Query("DELETE FROM activity_logs WHERE timestamp < :cutoffTimestamp")
    suspend fun pruneExpiredLogs(cutoffTimestamp: Long): Int

    @Query("DELETE FROM activity_payloads WHERE log_id NOT IN (SELECT id FROM activity_logs)")
    suspend fun pruneOrphanPayloads(): Int

    @Query("DELETE FROM activity_logs")
    suspend fun clearAllLogs()

    @Query("DELETE FROM activity_payloads")
    suspend fun clearAllPayloads()

    @Transaction
    suspend fun clearAll() {
        clearAllPayloads()
        clearAllLogs()
    }

    @Query("SELECT COUNT(*) FROM activity_logs")
    fun observeLogCount(): Flow<Int>

    @Query("SELECT COUNT(*) FROM activity_logs")
    suspend fun getLogCount(): Int
}
