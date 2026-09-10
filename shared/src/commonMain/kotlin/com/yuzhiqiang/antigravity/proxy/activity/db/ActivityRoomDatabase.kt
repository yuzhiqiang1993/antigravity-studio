package com.yuzhiqiang.antigravity.proxy.activity.db

import androidx.room.ConstructedBy
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.RoomDatabaseConstructor
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import kotlinx.coroutines.Dispatchers
import java.io.File

@Database(
    entities = [ActivityLogEntity::class, ActivityPayloadEntity::class],
    version = 2,
    exportSchema = false
)
@ConstructedBy(ActivityRoomDatabaseConstructor::class)
abstract class ActivityRoomDatabase : RoomDatabase() {
    abstract fun activityLogDao(): ActivityLogDao
}

@Suppress("NO_ACTUAL_FOR_EXPECT")
expect object ActivityRoomDatabaseConstructor : RoomDatabaseConstructor<ActivityRoomDatabase>

fun createActivityRoomDatabase(dbFile: File): ActivityRoomDatabase {
    return Room.databaseBuilder<ActivityRoomDatabase>(
        name = dbFile.absolutePath
    )
        .setDriver(BundledSQLiteDriver())
        .setQueryCoroutineContext(Dispatchers.IO)
        .fallbackToDestructiveMigration(dropAllTables = true)
        .build()
}
