package com.yuzhiqiang.antigravity.proxy.activity.db

import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.SQLiteConnection
import androidx.sqlite.execSQL
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import kotlinx.coroutines.Dispatchers
import java.io.File

val MIGRATION_3_4 = object : Migration(3, 4) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN performance_output_tokens INTEGER")
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN first_chunk_performance_tokens INTEGER")
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN speed_metrics_version INTEGER")
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN speed_unmeasurable_reason TEXT")
    }
}

@Database(
    entities = [ActivityLogEntity::class, ActivityPayloadEntity::class],
    version = 4,
    exportSchema = false
)
abstract class ActivityRoomDatabase : RoomDatabase() {
    abstract fun activityLogDao(): ActivityLogDao
}

fun createActivityRoomDatabase(dbFile: File): ActivityRoomDatabase {
    return Room.databaseBuilder<ActivityRoomDatabase>(
        name = dbFile.absolutePath
    )
        .addMigrations(MIGRATION_3_4)
        .setDriver(BundledSQLiteDriver())
        .setQueryCoroutineContext(Dispatchers.IO)
        .fallbackToDestructiveMigration(dropAllTables = true)
        .build()
}
