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

val MIGRATION_4_5 = object : Migration(4, 5) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN compression_state TEXT")
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN checkpoint_index INTEGER")
        connection.execSQL("CREATE INDEX IF NOT EXISTS index_activity_logs_compression_state ON activity_logs (compression_state)")
    }
}

@Database(
    entities = [ActivityLogEntity::class, ActivityPayloadEntity::class],
    version = 5,
    exportSchema = false
)
abstract class ActivityRoomDatabase : RoomDatabase() {
    abstract fun activityLogDao(): ActivityLogDao
}

fun createActivityRoomDatabase(dbFile: File): ActivityRoomDatabase {
    return Room.databaseBuilder<ActivityRoomDatabase>(
        name = dbFile.absolutePath
    )
        .addMigrations(MIGRATION_3_4, MIGRATION_4_5)
        .setDriver(BundledSQLiteDriver())
        .setQueryCoroutineContext(Dispatchers.IO)
        .fallbackToDestructiveMigration(dropAllTables = true)
        .build()
}
