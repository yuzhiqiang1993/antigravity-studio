package com.yuzhiqiang.antigravity.data.activity.db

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

val MIGRATION_5_6 = object : Migration(5, 6) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN tool_call_name TEXT")
    }
}

val MIGRATION_6_7 = object : Migration(6, 7) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN routing_strategy TEXT")
    }
}

val MIGRATION_7_8 = object : Migration(7, 8) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("ALTER TABLE activity_logs ADD COLUMN is_subagent INTEGER NOT NULL DEFAULT 0")
    }
}

@Database(
    entities = [ActivityLogEntity::class, ActivityPayloadEntity::class],
    version = 8,
    exportSchema = false
)
abstract class ActivityRoomDatabase : RoomDatabase() {
    abstract fun activityLogDao(): ActivityLogDao
}

fun createActivityRoomDatabase(dbFile: File): ActivityRoomDatabase {
    return Room.databaseBuilder<ActivityRoomDatabase>(
        name = dbFile.absolutePath
    )
        .addMigrations(MIGRATION_3_4, MIGRATION_4_5, MIGRATION_5_6, MIGRATION_6_7, MIGRATION_7_8)
        .setDriver(BundledSQLiteDriver())
        .setJournalMode(RoomDatabase.JournalMode.WRITE_AHEAD_LOGGING)
        .addCallback(object : RoomDatabase.Callback() {
            override fun onOpen(connection: SQLiteConnection) {
                super.onOpen(connection)
                connection.execSQL("PRAGMA journal_mode = WAL;")
                connection.execSQL("PRAGMA busy_timeout = 3000;")
                connection.execSQL("PRAGMA synchronous = NORMAL;")
                connection.execSQL("PRAGMA temp_store = MEMORY;")
            }
        })
        .setQueryCoroutineContext(Dispatchers.IO)
        .fallbackToDestructiveMigration(dropAllTables = true)
        .build()
}
