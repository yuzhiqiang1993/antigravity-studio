package com.yuzhiqiang.antigravity.data.activity

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import java.io.File

/** Engine-owned persistence lifecycle; pages receive only ActivityRepository. */
interface ManagedActivityRepository : ActivityRepository {
    fun initialize(retentionDays: Int = 7, dataDir: File? = null)
    fun recordLog(log: ActivityLog)
    suspend fun close()
}
