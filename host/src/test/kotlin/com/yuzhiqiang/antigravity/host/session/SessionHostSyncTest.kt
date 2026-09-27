package com.yuzhiqiang.antigravity.host.session

import com.yuzhiqiang.antigravity.core.protobuf.ProtobufLite
import com.yuzhiqiang.antigravity.host.session.source.AgyHubSummariesDecoder
import com.yuzhiqiang.antigravity.host.session.source.TrajectorySummariesDecoder
import com.yuzhiqiang.antigravity.host.session.sync.SessionHostSyncService
import java.io.File
import java.sql.DriverManager
import java.util.Base64
import kotlin.test.*

class SessionHostSyncTest {

    private lateinit var tempHome: File

    @BeforeTest
    fun setup() {
        tempHome = File(System.getProperty("java.io.tmpdir"), "studio_host_sync_test_${System.currentTimeMillis()}")
        tempHome.mkdirs()
    }

    @AfterTest
    fun tearDown() {
        tempHome.deleteRecursively()
    }

    @Test
    fun testSyncAppPbTitle() {
        val appDir = File(tempHome, ".gemini/antigravity").apply { mkdirs() }
        val pbFile = File(appDir, "agyhub_summaries_proto.pb")

        // 构造一个合法的 agyhub_summaries_proto.pb 文件
        // 条目 1: id = "session-app-1", summary { title = "原App标题" }
        val summary1 = ProtobufLite.encodeString(1, "原App标题")
        val entry1 = ProtobufLite.encodeString(1, "session-app-1") + ProtobufLite.encodeLengthDelimited(2, summary1)
        val top1 = ProtobufLite.encodeLengthDelimited(1, entry1)

        // 条目 2: id = "session-app-2", summary { title = "保持不变标题" }
        val summary2 = ProtobufLite.encodeString(1, "保持不变标题")
        val entry2 = ProtobufLite.encodeString(1, "session-app-2") + ProtobufLite.encodeLengthDelimited(2, summary2)
        val top2 = ProtobufLite.encodeLengthDelimited(1, entry2)

        pbFile.writeBytes(top1 + top2)

        // 验证初始状态
        val initialDecoded = AgyHubSummariesDecoder.decodeFile(pbFile)
        assertEquals("原App标题", initialDecoded["session-app-1"]?.title)
        assertEquals("保持不变标题", initialDecoded["session-app-2"]?.title)

        // 执行物理同步重命名
        val syncResult = SessionHostSyncService.syncAppPbTitle("session-app-1", "深度重构网络引擎", tempHome)
        assertTrue(syncResult, "同步 App pb 标题必须成功")

        // 重新解码验证
        val afterDecoded = AgyHubSummariesDecoder.decodeFile(pbFile)
        assertEquals("深度重构网络引擎", afterDecoded["session-app-1"]?.title, "App 会话标题必须被物理更新为新标题")
        assertEquals("保持不变标题", afterDecoded["session-app-2"]?.title, "其他会话标题必须保持无损")
    }

    @Test
    fun testSyncIdeStateDbTitle() {
        val ideUserDir = File(tempHome, "Library/Application Support/Antigravity IDE/User/globalStorage").apply { mkdirs() }
        val stateDbFile = File(ideUserDir, "state.vscdb")

        // 创建 SQLite state.vscdb
        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${stateDbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
            }

            // 构造合法的 TrajectorySummaries Base64
            // innerBlob: field 1 = title "原IDE标题", field 2 = stepCount 10
            val innerBlob = ProtobufLite.encodeString(1, "原IDE标题") + ProtobufLite.encodeVarintField(2, 10L)
            val innerB64 = Base64.getEncoder().encodeToString(innerBlob)
            val rowBlob = ProtobufLite.encodeString(1, innerB64)
            val entry1 = ProtobufLite.encodeString(1, "session-ide-1") + ProtobufLite.encodeLengthDelimited(2, rowBlob)
            val topBytes = ProtobufLite.encodeLengthDelimited(1, entry1)
            val base64Value = Base64.getEncoder().encodeToString(topBytes)

            conn.prepareStatement("INSERT INTO ItemTable (key, value) VALUES (?, ?)").use { stmt ->
                stmt.setString(1, "antigravity.trajectorySummaries")
                stmt.setString(2, base64Value)
                stmt.executeUpdate()
            }
        }

        // 验证初始状态
        val initialDecoded = TrajectorySummariesDecoder.decode(readStateDbKey(stateDbFile, "antigravity.trajectorySummaries")!!)
        assertEquals("原IDE标题", initialDecoded["session-ide-1"]?.title)

        // 执行物理更新
        val syncResult = SessionHostSyncService.syncIdeStateDbTitle("session-ide-1", "重构IDE会话列表展示", stateDbFile)
        assertTrue(syncResult, "同步 IDE state.vscdb 必须成功")

        // 验证更新后的 Base64 解码
        val updatedBase64 = readStateDbKey(stateDbFile, "antigravity.trajectorySummaries")
        assertNotNull(updatedBase64)
        val afterDecoded = TrajectorySummariesDecoder.decode(updatedBase64)
        assertEquals("重构IDE会话列表展示", afterDecoded["session-ide-1"]?.title, "IDE 会话标题必须物理写入 SQLite ItemTable")
    }

    @Test
    fun testSyncCliHistoryTitle() {
        val cliDir = File(tempHome, ".gemini/antigravity-cli").apply { mkdirs() }
        val historyFile = File(cliDir, "history.jsonl")

        historyFile.writeText(
            """
                {"conversationId":"session-cli-1","display":"原CLI标题","timestamp":1700000000}
                {"conversationId":"session-cli-2","display":"第二条CLI标题","timestamp":1700000001}
            """.trimIndent() + "\n"
        )

        val syncResult = SessionHostSyncService.syncCliHistoryTitle("session-cli-1", "优化终端交互体验", tempHome)
        assertTrue(syncResult, "同步 CLI history 必须成功")

        val content = historyFile.readText()
        assertTrue(content.contains("优化终端交互体验"), "CLI history 必须包含新标题")
        assertTrue(content.contains("第二条CLI标题"), "其他条目必须保持完好")
    }

    @Test
    fun testPurgeAppPbSession() {
        val appDir = File(tempHome, ".gemini/antigravity").apply { mkdirs() }
        val pbFile = File(appDir, "agyhub_summaries_proto.pb")

        // 构造含有两个条目的 pb
        val summary1 = ProtobufLite.encodeString(1, "条目1标题")
        val entry1 = ProtobufLite.encodeString(1, "target-session-app") + ProtobufLite.encodeLengthDelimited(2, summary1)
        val top1 = ProtobufLite.encodeLengthDelimited(1, entry1)

        val summary2 = ProtobufLite.encodeString(1, "留存会话标题")
        val entry2 = ProtobufLite.encodeString(1, "keep-session-app") + ProtobufLite.encodeLengthDelimited(2, summary2)
        val top2 = ProtobufLite.encodeLengthDelimited(1, entry2)

        pbFile.writeBytes(top1 + top2)

        // 验证初始状态均存在
        val initialDecoded = AgyHubSummariesDecoder.decodeFile(pbFile)
        assertTrue(initialDecoded.containsKey("target-session-app"))
        assertTrue(initialDecoded.containsKey("keep-session-app"))

        // 执行深度剔除
        val deleteOk = SessionHostSyncService.deleteAppPbSummary("target-session-app", tempHome)
        assertTrue(deleteOk, "从 App pb 彻底移除条目必须成功")

        // 验证结果：目标条目彻底消失，留存会话不受影响
        val afterDecoded = AgyHubSummariesDecoder.decodeFile(pbFile)
        assertFalse(afterDecoded.containsKey("target-session-app"), "目标会话必须被彻底剥离")
        assertTrue(afterDecoded.containsKey("keep-session-app"), "留存会话必须保留")
        assertEquals("留存会话标题", afterDecoded["keep-session-app"]?.title)
    }

    @Test
    fun testPurgeIdeStateDbSession() {
        val ideUserDir = File(tempHome, "Library/Application Support/Antigravity IDE/User/globalStorage").apply { mkdirs() }
        val stateDbFile = File(ideUserDir, "state.vscdb")

        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${stateDbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
            }

            // 构造两个条目的 Base64
            val innerBlob1 = ProtobufLite.encodeString(1, "被删会话") + ProtobufLite.encodeVarintField(2, 5L)
            val rowBlob1 = ProtobufLite.encodeString(1, Base64.getEncoder().encodeToString(innerBlob1))
            val entry1 = ProtobufLite.encodeString(1, "to-delete-ide") + ProtobufLite.encodeLengthDelimited(2, rowBlob1)
            val top1 = ProtobufLite.encodeLengthDelimited(1, entry1)

            val innerBlob2 = ProtobufLite.encodeString(1, "保留会话") + ProtobufLite.encodeVarintField(2, 8L)
            val rowBlob2 = ProtobufLite.encodeString(1, Base64.getEncoder().encodeToString(innerBlob2))
            val entry2 = ProtobufLite.encodeString(1, "keep-ide") + ProtobufLite.encodeLengthDelimited(2, rowBlob2)
            val top2 = ProtobufLite.encodeLengthDelimited(1, entry2)

            val b64Value = Base64.getEncoder().encodeToString(top1 + top2)

            conn.prepareStatement("INSERT INTO ItemTable (key, value) VALUES (?, ?)").use { stmt ->
                stmt.setString(1, "antigravityIdeUnifiedStateSync.trajectorySummaries")
                stmt.setString(2, b64Value)
                stmt.executeUpdate()
            }
        }

        // 验证初始状态
        val initB64 = readStateDbKey(stateDbFile, "antigravityIdeUnifiedStateSync.trajectorySummaries")!!
        val initDecoded = TrajectorySummariesDecoder.decode(initB64)
        assertTrue(initDecoded.containsKey("to-delete-ide"))
        assertTrue(initDecoded.containsKey("keep-ide"))

        // 执行深度剔除
        val deleteOk = SessionHostSyncService.deleteIdeStateDbSummary("to-delete-ide", stateDbFile)
        assertTrue(deleteOk, "从 IDE state.vscdb 剔除会话必须成功")

        // 验证更新后的 Base64 解码：被删会话彻底消失，保留会话无损
        val afterB64 = readStateDbKey(stateDbFile, "antigravityIdeUnifiedStateSync.trajectorySummaries")!!
        val afterDecoded = TrajectorySummariesDecoder.decode(afterB64)
        assertFalse(afterDecoded.containsKey("to-delete-ide"), "被删会话必须彻底从 SQLite ItemTable 移除")
        assertTrue(afterDecoded.containsKey("keep-ide"), "保留会话必须依然存在")
        assertEquals("保留会话", afterDecoded["keep-ide"]?.title)
    }

    @Test
    fun testPurgeCliHistorySession() {
        val cliDir = File(tempHome, ".gemini/antigravity-cli").apply { mkdirs() }
        val historyFile = File(cliDir, "history.jsonl")

        historyFile.writeText(
            """
                {"conversationId":"cli-del-1","display":"要被删除的CLI会话","timestamp":1700000000}
                {"conversationId":"cli-keep-2","display":"要保留的CLI会话","timestamp":1700000001}
            """.trimIndent() + "\n"
        )

        val deleteOk = SessionHostSyncService.deleteCliHistoryEntry("cli-del-1", tempHome)
        assertTrue(deleteOk, "从 CLI history 移除条目必须成功")

        val content = historyFile.readText()
        assertFalse(content.contains("cli-del-1"), "目标会话 ID 不能出现在 history.jsonl")
        assertFalse(content.contains("要被删除的CLI会话"), "目标会话标题不能出现在 history.jsonl")
        assertTrue(content.contains("cli-keep-2"), "保留会话必须存在")
    }

    private fun readStateDbKey(dbFile: File, key: String): String? {
        DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
            conn.prepareStatement("SELECT value FROM ItemTable WHERE key = ?").use { stmt ->
                stmt.setString(1, key)
                stmt.executeQuery().use { rs ->
                    if (rs.next()) return rs.getString("value")
                }
            }
        }
        return null
    }
}

