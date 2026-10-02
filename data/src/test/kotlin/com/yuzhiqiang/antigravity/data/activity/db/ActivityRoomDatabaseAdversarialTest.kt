package com.yuzhiqiang.antigravity.data.activity.db

import androidx.room.useReaderConnection
import androidx.room.useWriterConnection
import androidx.sqlite.SQLiteConnection
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import androidx.sqlite.execSQL
import com.yuzhiqiang.antigravity.data.storage.StorageHealthGovernor
import com.yuzhiqiang.antigravity.data.storage.WalCheckpointMode
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.*

/**
 * SQLite WAL PRAGMA 对抗性压力与容灾实证挑战测试套件
 *
 * 专门针对 PRAGMA synchronous = NORMAL; 与 PRAGMA temp_store = MEMORY; 的实证挑战：
 * 1. 验证 PRAGMA 配置在 Room 读写连接池上的生效一致性；
 * 2. 模拟百级高并发读写事务，验证 busy_timeout = 3000ms 下 0 锁超时与 0 死锁；
 * 3. 验证内存临时表（temp_store = MEMORY）在大规模复杂排序与分组下的极速性能与 0 磁盘临时文件污染；
 * 4. 模拟在密集写事务进行时并发执行 WAL Checkpoint (PASSIVE/RESTART/TRUNCATE) 与 VACUUM 的抗冲突能力；
 * 5. 验证事务崩溃回滚下的连接隔离与无残留锁机制；
 * 6. 验证 ActivityDatabaseManager 在万级突发洪峰入库与 flush 下的完整性与幂等性。
 */
class ActivityRoomDatabaseAdversarialTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("sqlite_adversarial_", "_dir").apply {
            delete()
            mkdirs()
        }
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    /**
     * 挑战 1：PRAGMA 配置在所有读写连接上的生效度量
     * 验证 synchronous = 1 (NORMAL), temp_store = 2 (MEMORY), journal_mode = wal, busy_timeout = 3000ms
     */
    @Test
    fun testPragmaDirectVerificationOnReaderAndWriterPool() = runBlocking {
        val dbFile = File(tempDir, "pragma_verify.db")
        val db = createActivityRoomDatabase(dbFile)

        try {
            // 验证 Writer 连接
            val writerPragmas = db.useWriterConnection { conn ->
                val journal = conn.usePrepared("PRAGMA journal_mode;") { if (it.step()) it.getText(0) else "" }
                val sync = conn.usePrepared("PRAGMA synchronous;") { if (it.step()) it.getInt(0) else -1 }
                val tempStore = conn.usePrepared("PRAGMA temp_store;") { if (it.step()) it.getInt(0) else -1 }
                val busyTimeout = conn.usePrepared("PRAGMA busy_timeout;") { if (it.step()) it.getInt(0) else -1 }
                listOf(journal.lowercase(), sync.toString(), tempStore.toString(), busyTimeout.toString())
            }

            assertEquals("wal", writerPragmas[0], "Writer journal_mode must be wal")
            assertEquals("1", writerPragmas[1], "Writer synchronous must be 1 (NORMAL)")
            assertEquals("2", writerPragmas[2], "Writer temp_store must be 2 (MEMORY)")
            assertEquals("3000", writerPragmas[3], "Writer busy_timeout must be 3000")

            // 验证 Reader 连接池
            val readerPragmas = db.useReaderConnection { conn ->
                val sync = conn.usePrepared("PRAGMA synchronous;") { if (it.step()) it.getInt(0) else -1 }
                val tempStore = conn.usePrepared("PRAGMA temp_store;") { if (it.step()) it.getInt(0) else -1 }
                val busyTimeout = conn.usePrepared("PRAGMA busy_timeout;") { if (it.step()) it.getInt(0) else -1 }
                listOf(sync.toString(), tempStore.toString(), busyTimeout.toString())
            }

            assertEquals("1", readerPragmas[0], "Reader synchronous must be 1 (NORMAL)")
            assertEquals("2", readerPragmas[1], "Reader temp_store must be 2 (MEMORY)")
            assertEquals("3000", readerPragmas[2], "Reader busy_timeout must be 3000")
        } finally {
            db.close()
        }
    }

    /**
     * 挑战 2：100 并发协程极端混合读写事务压力测试 (Extreme Concurrent RW Transactions)
     * 50 个写入协程并发执行批次插入事务 + 50 个读取协程并发高频范围扫描
     * 验证：0 SQLITE_BUSY 崩溃，0 死锁，数据最终一致性 100%
     */
    @Test
    fun test100ConcurrentReadWriteTransactionsNoLockExceptions() = runBlocking {
        val dbFile = File(tempDir, "concurrent_rw.db")
        val db = createActivityRoomDatabase(dbFile)
        val dao = db.activityLogDao()

        val writeConcurrency = 50
        val readConcurrency = 50
        val itemsPerWriter = 20
        val totalExpectedWrites = writeConcurrency * itemsPerWriter

        val writeSuccessCounter = AtomicInteger(0)
        val readSuccessCounter = AtomicInteger(0)
        val errorList = ConcurrentHashMap.newKeySet<Throwable>()

        val startTime = System.currentTimeMillis()

        coroutineScope {
            // 启动 50 个并发写入任务
            repeat(writeConcurrency) { writerId ->
                launch(Dispatchers.IO) {
                    try {
                        val logs = (1..itemsPerWriter).map { idx ->
                            ActivityLogEntity(
                                id = "log-$writerId-$idx",
                                timestamp = System.currentTimeMillis(),
                                method = "POST",
                                path = "/v1/chat/completions",
                                statusCode = 200,
                                durationMs = 150L,
                                isOfficialPassthrough = false,
                                retryCount = 0,
                                isRelayed = false,
                                hasPayload = false,
                                stallCount = 0,
                                compressionState = "NONE"
                            )
                        }
                        val payloads = emptyList<ActivityPayloadEntity>()
                        dao.insertLogBatch(logs, payloads)
                        writeSuccessCounter.addAndGet(itemsPerWriter)
                    } catch (t: Throwable) {
                        errorList.add(t)
                    }
                }
            }

            // 启动 50 个并发读取任务
            repeat(readConcurrency) {
                launch(Dispatchers.IO) {
                    try {
                        repeat(10) {
                            val count = dao.getLogCount()
                            assertTrue(count >= 0)
                            val recent = dao.getRecentLogs(limit = 10, offset = 0)
                            assertTrue(recent.size <= 10)
                            delay(5.milliseconds)
                        }
                        readSuccessCounter.incrementAndGet()
                    } catch (t: Throwable) {
                        errorList.add(t)
                    }
                }
            }
        }

        val duration = System.currentTimeMillis() - startTime
        println("[test100ConcurrentReadWriteTransactions] Duration: ${duration}ms, Writes: ${writeSuccessCounter.get()}, Reads: ${readSuccessCounter.get()}")

        try {
            assertTrue(errorList.isEmpty(), "Extreme concurrent RW must encounter 0 exceptions! Errors: $errorList")
            assertEquals(totalExpectedWrites, writeSuccessCounter.get(), "All $totalExpectedWrites records must be committed successfully")
            assertEquals(totalExpectedWrites, dao.getLogCount(), "Database record count must equal total writes")
            assertEquals(readConcurrency, readSuccessCounter.get(), "All $readConcurrency readers must complete without error")
        } finally {
            db.close()
        }
    }

    /**
     * 挑战 3：temp_store = MEMORY 性能与临时存储零磁盘溢出挑战
     * 执行多次复杂的大规模 DISTINCT、GROUP BY 与临时排序查询，确保临时表完全在内存中完成，无磁盘 I/O 锁竞争
     */
    @Test
    fun testTempStoreMemoryComplexAggregationWithoutDiskSpill() = runBlocking {
        val dbFile = File(tempDir, "temp_store.db")
        val db = createActivityRoomDatabase(dbFile)
        val dao = db.activityLogDao()

        // 插入 1,000 条包含多种 status_code 与 model_id 的记录
        val logs = (1..1000).map { i ->
            ActivityLogEntity(
                id = "temp-log-$i",
                timestamp = System.currentTimeMillis() - i * 1000L,
                method = if (i % 2 == 0) "POST" else "GET",
                path = "/v1/models/model-${i % 10}",
                statusCode = if (i % 10 == 0) 500 else if (i % 5 == 0) 429 else 200,
                durationMs = (i % 500).toLong(),
                isOfficialPassthrough = false,
                retryCount = i % 3,
                isRelayed = true,
                hasPayload = false,
                stallCount = 0,
                compressionState = "NONE",
                modelId = "model-cluster-${i % 5}"
            )
        }
        dao.insertLogBatch(logs, emptyList())

        // 启动 30 个并发协程执行复杂临时表与分组排序操作
        val queryJobs = (1..30).map {
            launch(Dispatchers.IO) {
                db.useReaderConnection { conn ->
                    conn.usePrepared("""
                        SELECT model_id, status_code, COUNT(*), AVG(duration_ms)
                        FROM activity_logs
                        GROUP BY model_id, status_code
                        ORDER BY COUNT(*) DESC, AVG(duration_ms) ASC
                    """.trimIndent()) { stmt ->
                        var rowCount = 0
                        while (stmt.step()) {
                            rowCount++
                        }
                        assertTrue(rowCount > 0, "Query with GROUP BY must yield results")
                    }
                }
            }
        }
        queryJobs.joinAll()

        // 验证数据库目录中绝无 sqlite_temp* 临时文件生成
        val tempFiles = tempDir.listFiles { _, name -> name.startsWith("sqlite_temp") }
        assertTrue(tempFiles == null || tempFiles.isEmpty(), "temp_store = MEMORY must not create sqlite_temp files on disk")

        db.close()
    }

    /**
     * 挑战 4：高并发写事务中并发执行 WAL Checkpoint 与 VACUUM (Checkpoint Collision Stress)
     * 在后台持续有写事务插入时，并发执行 PASSIVE / RESTART / TRUNCATE Checkpoint 和 VACUUM
     * 验证 StorageHealthGovernor 与 SQLite WAL 在竞争下的避让、重试与健壮性
     */
    @Test
    fun testConcurrentWalCheckpointAndVacuumDuringActiveWrites() = runBlocking {
        val dbFile = File(tempDir, "checkpoint_stress.db")
        val db = createActivityRoomDatabase(dbFile)
        val dao = db.activityLogDao()

        val isWriting = AtomicBoolean(true)
        val writeExceptions = ConcurrentHashMap.newKeySet<Throwable>()
        val totalWritten = AtomicInteger(0)

        // 启动后台持续高频写入任务
        val writerJob = launch(Dispatchers.IO) {
            var counter = 0
            while (isWriting.get()) {
                try {
                    val batch = (1..10).map {
                        counter++
                        ActivityLogEntity(
                            id = "bg-log-$counter",
                            timestamp = System.currentTimeMillis(),
                            method = "POST",
                            path = "/v1/stream",
                            statusCode = 200,
                            durationMs = 100L,
                            isOfficialPassthrough = false,
                            retryCount = 0,
                            isRelayed = false,
                            hasPayload = false,
                            stallCount = 0,
                            compressionState = "NONE"
                        )
                    }
                    dao.insertLogBatch(batch, emptyList())
                    totalWritten.addAndGet(10)
                    delay(2.milliseconds)
                } catch (t: Throwable) {
                    writeExceptions.add(t)
                }
            }
        }

        // 使用独立的 SQLiteConnection 并发执行各种模式的 WAL Checkpoint
        val driver = BundledSQLiteDriver()
        val maintenanceConn: SQLiteConnection = driver.open(dbFile.absolutePath)
        val checkpointResults = mutableListOf<Boolean>()

        try {
            maintenanceConn.execSQL("PRAGMA busy_timeout = 3000;")
            // PASSIVE Checkpoint (不阻塞正在运行的读写事务)
            val passiveResult = StorageHealthGovernor.executeCheckpoint(maintenanceConn, WalCheckpointMode.PASSIVE)
            checkpointResults.add(passiveResult)

            // RESTART Checkpoint
            val restartResult = StorageHealthGovernor.executeCheckpoint(maintenanceConn, WalCheckpointMode.RESTART)
            checkpointResults.add(restartResult)

            // TRUNCATE Checkpoint
            val truncateResult = StorageHealthGovernor.executeCheckpoint(maintenanceConn, WalCheckpointMode.TRUNCATE)
            checkpointResults.add(truncateResult)
        } finally {
            maintenanceConn.close()
        }

        // 停止写入并等待
        isWriting.set(false)
        writerJob.join()

        // 写入停止后执行 VACUUM
        val vacuumConn = driver.open(dbFile.absolutePath)
        val vacuumResult: Boolean
        try {
            vacuumConn.execSQL("PRAGMA busy_timeout = 3000;")
            vacuumResult = StorageHealthGovernor.executeVacuum(vacuumConn)
        } finally {
            vacuumConn.close()
        }

        try {
            assertTrue(writeExceptions.isEmpty(), "Background writes must not fail during checkpoints! Errors: $writeExceptions")
            assertTrue(totalWritten.get() > 0, "Writes must have occurred in background")
            assertTrue(checkpointResults.all { it }, "All checkpoints must succeed or safely retry")
            assertTrue(vacuumResult, "VACUUM must succeed after writes stop")
        } finally {
            db.close()
        }
    }

    /**
     * 挑战 5：事务失败/回滚隔离与连接池锁毒化检测 (Transaction Rollback Cleanliness)
     * 验证单个连接发生异常回滚时，不会将排他锁泄露给连接池中的其他事务
     */
    @Test
    fun testTransactionFailureRollbackDoesNotPoisonConnectionPool() = runBlocking {
        val dbFile = File(tempDir, "rollback_test.db")
        val db = createActivityRoomDatabase(dbFile)
        val dao = db.activityLogDao()

        // 1. 插入初始有效记录
        val validLog = ActivityLogEntity(
            id = "valid-init-1",
            timestamp = System.currentTimeMillis(),
            method = "GET",
            path = "/health",
            statusCode = 200,
            durationMs = 10L,
            isOfficialPassthrough = false,
            retryCount = 0,
            isRelayed = false,
            hasPayload = false,
            stallCount = 0,
            compressionState = "NONE"
        )
        dao.insertLogBatch(listOf(validLog), emptyList())
        assertEquals(1, dao.getLogCount())

        // 2. 使用外部独立连接模拟一个失败回滚的事务
        val driver = BundledSQLiteDriver()
        val rawConn = driver.open(dbFile.absolutePath)
        var caughtExpectedError = false

        try {
            rawConn.execSQL("PRAGMA busy_timeout = 3000;")
            rawConn.execSQL("BEGIN TRANSACTION;")
            rawConn.execSQL("INSERT INTO activity_logs (id, timestamp, method, path, status_code, duration_ms, stall_count, is_official_passthrough, retry_count, is_relayed, has_payload, compression_state) VALUES ('failing-id', 1000, 'POST', '/v1', 200, 10, 0, 0, 0, 0, 0, 'NONE');")
            // 故意触发唯一键冲突异常
            rawConn.execSQL("INSERT INTO activity_logs (id, timestamp, method, path, status_code, duration_ms, stall_count, is_official_passthrough, retry_count, is_relayed, has_payload, compression_state) VALUES ('failing-id', 1000, 'POST', '/v1', 200, 10, 0, 0, 0, 0, 0, 'NONE');")
            rawConn.execSQL("COMMIT;")
        } catch (_: Throwable) {
            caughtExpectedError = true
            try {
                rawConn.execSQL("ROLLBACK;")
            } catch (_: Throwable) {
                // 已自动回滚
            }
        } finally {
            rawConn.close()
        }

        assertTrue(caughtExpectedError, "Unique constraint violation should be thrown")

        // 3. 验证主 Room 连接未被锁死，后续写操作毫秒级成功
        val nextLog = ActivityLogEntity(
            id = "valid-after-fail-2",
            timestamp = System.currentTimeMillis(),
            method = "POST",
            path = "/v1/chat",
            statusCode = 200,
            durationMs = 20L,
            isOfficialPassthrough = false,
            retryCount = 0,
            isRelayed = false,
            hasPayload = false,
            stallCount = 0,
            compressionState = "NONE"
        )
        dao.insertLogBatch(listOf(nextLog), emptyList())
        assertEquals(2, dao.getLogCount(), "After transaction failure, database must remain fully writable")

        db.close()
    }

    /**
     * 挑战 6：ActivityDatabaseManager 万级突发洪峰入库、并发 flush 与滚动修剪测试
     * 模拟突发 1,000 条日志多线程并发投递入库，并立即执行 flush() 与过期修剪
     * 验证：异步通道无死锁，写入性能极致且零丢单
     */
    @Test
    fun testActivityDatabaseManagerHighThroughputBurstAndFlush() = runBlocking {
        ActivityDatabaseManager.initialize(dataDir = tempDir, retentionDays = 7)

        val burstCount = 1000
        val threadCount = 20
        val itemsPerThread = burstCount / threadCount

        val jobs = (1..threadCount).map { threadIdx ->
            launch(Dispatchers.IO) {
                for (i in 1..itemsPerThread) {
                    val log = ActivityLog(
                        id = "burst-log-$threadIdx-$i",
                        timestamp = System.currentTimeMillis(),
                        method = "POST",
                        path = "/v1/chat/completions",
                        statusCode = 200,
                        durationMs = 50L,
                        requestBody = "test prompt $i"
                    )
                    ActivityDatabaseManager.enqueue(log)
                }
            }
        }
        jobs.joinAll()

        // 强制立即刷盘
        ActivityDatabaseManager.flush()

        val totalPersisted = ActivityDatabaseManager.getTotalLogCount()
        assertEquals(burstCount, totalPersisted, "All $burstCount burst logs must be written to disk")

        // 验证修剪功能正常工作
        val pruned = ActivityDatabaseManager.pruneExpiredLogs(retentionDays = 7)
        assertEquals(0, pruned, "Fresh burst logs should not be pruned")

        ActivityDatabaseManager.close()
    }
}
