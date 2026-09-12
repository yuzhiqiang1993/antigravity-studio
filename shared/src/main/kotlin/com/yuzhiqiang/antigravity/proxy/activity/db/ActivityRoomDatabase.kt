package com.yuzhiqiang.antigravity.proxy.activity.db

import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import kotlinx.coroutines.Dispatchers
import java.io.File

@Database(
    entities = [ActivityLogEntity::class, ActivityPayloadEntity::class],
    version = 2,
    exportSchema = false
)
abstract class ActivityRoomDatabase : RoomDatabase() {
    abstract fun activityLogDao(): ActivityLogDao
}

fun createActivityRoomDatabase(dbFile: File): ActivityRoomDatabase {
    return Room.databaseBuilder<ActivityRoomDatabase>(
        name = dbFile.absolutePath
    )
        .setDriver(BundledSQLiteDriver())
        .setQueryCoroutineContext(Dispatchers.IO)
        .fallbackToDestructiveMigration(dropAllTables = true)
        .build()
}
