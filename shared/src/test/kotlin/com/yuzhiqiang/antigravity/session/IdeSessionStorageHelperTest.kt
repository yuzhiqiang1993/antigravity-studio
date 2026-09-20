package com.yuzhiqiang.antigravity.session

import com.yuzhiqiang.antigravity.data.usage.ProtobufLite
import com.yuzhiqiang.antigravity.session.data.source.IdeSessionStorageHelper
import com.yuzhiqiang.antigravity.session.domain.model.MessageRole
import com.yuzhiqiang.antigravity.session.domain.model.StepType
import java.io.File
import java.sql.DriverManager
import kotlin.test.*

class IdeSessionStorageHelperTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setup() {
        tempDir = File(System.getProperty("java.io.tmpdir"), "ide_session_storage_test_${System.currentTimeMillis()}")
        tempDir.mkdirs()
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testReplaceField7InBlob_emptyData() {
        val emptyData = ByteArray(0)
        val newUri = "file:///Users/developer/project"
        val result = IdeSessionStorageHelper.replaceField7InBlob(emptyData, newUri)
        assertNotNull(result)

        val fields = ProtobufLite.readFields(result)
        val field7 = ProtobufLite.findField(fields, 7, 2)
        assertNotNull(field7)
        assertEquals(newUri, field7.asString())
    }

    @Test
    fun testReplaceField7InBlob_replacesExistingField7PreservingOthers() {
        // Construct blob with:
        // field 1 (varint) = 12345
        // field 2 (string) = "test_conversation"
        // field 7 (string) = "file:///old/path"
        val f1 = ProtobufLite.encodeVarintField(1, 12345L)
        val f2 = ProtobufLite.encodeString(2, "test_conversation")
        val f7Old = ProtobufLite.encodeString(7, "file:///old/path")
        val originalBlob = f1 + f2 + f7Old

        val newUri = "file:///new/migrated/path"
        val updatedBlob = IdeSessionStorageHelper.replaceField7InBlob(originalBlob, newUri)
        assertNotNull(updatedBlob)

        val fields = ProtobufLite.readFields(updatedBlob)
        assertEquals(12345L, ProtobufLite.findField(fields, 1, 0)?.varint, "Field 1 varint must be preserved")
        assertEquals("test_conversation", ProtobufLite.findField(fields, 2, 2)?.asString(), "Field 2 string must be preserved")
        assertEquals(newUri, ProtobufLite.findField(fields, 7, 2)?.asString(), "Field 7 must be updated to newUri")
    }

    @Test
    fun testReadAndUpdateWorkspaceInDb() {
        val dbFile = File(tempDir, "session_123.db")
        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE trajectory_metadata_blob (id TEXT PRIMARY KEY, data BLOB)")
            }
            val initialBlob = ProtobufLite.encodeString(7, "file:///workspace/project-alpha")
            conn.prepareStatement("INSERT INTO trajectory_metadata_blob (id, data) VALUES (?, ?)").use { stmt ->
                stmt.setString(1, "main")
                stmt.setBytes(2, initialBlob)
                stmt.executeUpdate()
            }
        }

        // Test read
        val initialWs = IdeSessionStorageHelper.readWorkspaceFromDb(dbFile)
        assertEquals("/workspace/project-alpha", initialWs)

        // Test update
        IdeSessionStorageHelper.updateWorkspaceInDb(dbFile, "/workspace/project-beta")
        val updatedWs = IdeSessionStorageHelper.readWorkspaceFromDb(dbFile)
        assertEquals("/workspace/project-beta", updatedWs)
    }

    @Test
    fun testReadStepCountAndParseStepsFromDb() {
        val dbFile = File(tempDir, "session_steps.db")
        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER)")
                stmt.execute("INSERT INTO steps VALUES (0, 14, 1)") // USER_INPUT
                stmt.execute("INSERT INTO steps VALUES (1, 1, 1)")  // MODEL_OUTPUT
                stmt.execute("INSERT INTO steps VALUES (2, 14, 1)") // USER_INPUT
                stmt.execute("INSERT INTO steps VALUES (3, 2, 1)")  // TOOL_USE
            }
        }

        // Count of step_type == 14
        val stepCount = IdeSessionStorageHelper.readStepCountFromDb(dbFile)
        assertEquals(2, stepCount)

        // Parse steps with pagination
        val page1 = IdeSessionStorageHelper.parseStepsFromDb(dbFile, offset = 0, limit = 2)
        assertEquals(2, page1.size)
        assertEquals(0, page1[0].stepIndex)
        assertEquals(StepType.USER_INPUT, page1[0].stepType)
        assertEquals(MessageRole.USER, page1[0].role)

        assertEquals(1, page1[1].stepIndex)
        assertEquals(MessageRole.ASSISTANT, page1[1].role)

        val page2 = IdeSessionStorageHelper.parseStepsFromDb(dbFile, offset = 2, limit = 2)
        assertEquals(2, page2.size)
        assertEquals(2, page2[0].stepIndex)
        assertEquals(StepType.USER_INPUT, page2[0].stepType)
        assertEquals(3, page2[1].stepIndex)
    }

    @Test
    fun testLoadVsCodeExtensionSessionIdsFromStateDb() {
        val dbFile = File(tempDir, "state.vscdb")
        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
            }
            val mockJson = """
                {
                    "workbench.panel.antigravity.activeSessionId": "c3b313ef-efab-40fc-a17a-dbe8374d7541",
                    "history": [
                        {"id": "6a96f1d2-0fb3-4f9e-a03e-c67d3e691234"},
                        {"id": "c3b313ef-efab-40fc-a17a-dbe8374d7541"}
                    ]
                }
            """.trimIndent()
            conn.prepareStatement("INSERT INTO ItemTable (key, value) VALUES (?, ?)").use { stmt ->
                stmt.setString(1, "google.google-antigravity")
                stmt.setString(2, mockJson)
                stmt.executeUpdate()
            }
        }

        val sessionIds = IdeSessionStorageHelper.loadVsCodeExtensionSessionIds(dbFile)
        assertEquals(setOf("c3b313ef-efab-40fc-a17a-dbe8374d7541", "6a96f1d2-0fb3-4f9e-a03e-c67d3e691234"), sessionIds)
    }

    @Test
    fun testLoadZedSessionMapFromSqlite() {
        val dbFile = File(tempDir, "db.sqlite")
        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE sidebar_threads (session_id TEXT PRIMARY KEY, agent_id TEXT)")
                stmt.execute("INSERT INTO sidebar_threads VALUES ('zed-session-1', 'antigravity-acp')")
                stmt.execute("INSERT INTO sidebar_threads VALUES ('other-session-2', 'claude-acp')")
            }
        }

        val zedMap = IdeSessionStorageHelper.loadZedSessionMap(customDbFile = dbFile)
        assertEquals(2, zedMap.size)
        assertTrue(zedMap.containsKey("zed-session-1"))
        assertEquals("Zed", zedMap["zed-session-1"])
    }

    @Test
    fun testLoadJetBrainsSessionMapFromDirectory() {
        val jbDir = File(tempDir, "JetBrains/IntelliJIdea2024.1/aia-task-history").apply { mkdirs() }
        val uuid = "12345678-1234-1234-1234-123456789abc"
        val sessionFile = File(jbDir, "task_123.agentsession")
        sessionFile.writeText("conversationId: $uuid\nprovider: antigravity\n")

        val customDirs = listOf(jbDir to "IntelliJ IDEA")
        val jbMap = IdeSessionStorageHelper.loadJetBrainsSessionMap(customDirs = customDirs)
        assertTrue(jbMap.containsKey(uuid))
        assertEquals("IntelliJ IDEA", jbMap[uuid])
    }
}
