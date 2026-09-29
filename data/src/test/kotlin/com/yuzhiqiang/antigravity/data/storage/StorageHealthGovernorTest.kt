package com.yuzhiqiang.antigravity.data.storage

import androidx.sqlite.SQLiteConnection
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import androidx.sqlite.execSQL
import kotlinx.coroutines.runBlocking
import java.io.File
import java.nio.file.Files
import kotlin.test.*

class StorageHealthGovernorTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setUp() {
        tempDir = Files.createTempDirectory("storage_health_test").toFile()
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testInspectNonExistentFileReportsZeroAndHealthy() {
        val nonExistent = File(tempDir, "non_existent.db")
        val metrics = StorageHealthGovernor.inspectHealth(nonExistent)
        assertEquals(0L, metrics.dbSizeBytes)
        assertEquals(0L, metrics.walSizeBytes)
        assertTrue(metrics.isHealthy)
        assertFalse(metrics.isWalMode)
    }

    @Test
    fun testInspectRealSQLiteDBFileWithWalDetection() {
        val dbFile = File(tempDir, "test.db")
        val walFile = File(tempDir, "test.db-wal")
        val shmFile = File(tempDir, "test.db-shm")

        dbFile.writeBytes(ByteArray(1024))
        walFile.writeBytes(ByteArray(2048))
        shmFile.writeBytes(ByteArray(512))

        val metrics = StorageHealthGovernor.inspectHealth(dbFile)
        assertEquals(1024L, metrics.dbSizeBytes)
        assertEquals(2048L, metrics.walSizeBytes)
        assertEquals(512L, metrics.shmSizeBytes)
        assertTrue(metrics.isWalMode)
        assertTrue(metrics.isHealthy)
    }

    @Test
    fun testExecuteWalCheckpointOnRealBundledSQLiteDriverConnection() = runBlocking {
        val dbFile = File(tempDir, "checkpoint_test.db")
        val driver = BundledSQLiteDriver()
        val connection: SQLiteConnection = driver.open(dbFile.absolutePath)

        try {
            connection.execSQL("PRAGMA journal_mode = WAL;")
            connection.execSQL("CREATE TABLE sample (id INTEGER PRIMARY KEY, content TEXT);")
            connection.execSQL("INSERT INTO sample (content) VALUES ('hello antigravity');")

            val successPassive = StorageHealthGovernor.executeCheckpoint(connection, WalCheckpointMode.PASSIVE)
            assertTrue(successPassive)

            val successRestart = StorageHealthGovernor.executeCheckpoint(connection, WalCheckpointMode.RESTART)
            assertTrue(successRestart)

            val successVacuum = StorageHealthGovernor.executeVacuum(connection)
            assertTrue(successVacuum)
        } finally {
            connection.close()
        }
    }
}
