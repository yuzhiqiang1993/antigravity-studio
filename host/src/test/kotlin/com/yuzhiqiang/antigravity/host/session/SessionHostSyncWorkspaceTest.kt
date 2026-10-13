package com.yuzhiqiang.antigravity.host.session

import com.yuzhiqiang.antigravity.core.protobuf.ProtobufLite
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.host.session.source.AgyHubSummariesDecoder
import com.yuzhiqiang.antigravity.host.session.source.IdeSessionStorageHelper
import com.yuzhiqiang.antigravity.host.session.source.TrajectorySummariesDecoder
import com.yuzhiqiang.antigravity.host.session.sync.SessionHostSyncService
import java.io.File
import java.sql.DriverManager
import java.util.Base64
import kotlin.test.*

class SessionHostSyncWorkspaceTest {

    private lateinit var tempHome: File

    @BeforeTest
    fun setup() {
        tempHome = File(System.getProperty("java.io.tmpdir"), "studio_workspace_sync_test_${System.currentTimeMillis()}")
        tempHome.mkdirs()
    }

    @AfterTest
    fun tearDown() {
        tempHome.deleteRecursively()
    }

    @Test
    fun testSyncAppPbWorkspace() {
        val appDir = File(tempHome, ".gemini/antigravity").apply { mkdirs() }
        val pbFile = File(appDir, "agyhub_summaries_proto.pb")

        // 构造条目 1: 原工作区为 /old/app/workspace
        val oldWsBytes = SessionHostSyncService.buildWorkspaceInfoBytes("file:///old/app/workspace", null)
        val oldF17Bytes = SessionHostSyncService.updateTrajectoryMetadataBlob(byteArrayOf(), "file:///old/app/workspace", null)
        val summary1 = ProtobufLite.encodeString(1, "App会话1") +
                ProtobufLite.encodeLengthDelimited(9, oldWsBytes) +
                ProtobufLite.encodeLengthDelimited(17, oldF17Bytes)
        val entry1 = ProtobufLite.encodeString(1, "session-app-ws-1") + ProtobufLite.encodeLengthDelimited(2, summary1)
        val top1 = ProtobufLite.encodeLengthDelimited(1, entry1)

        // 构造条目 2: 另一会话保留不变
        val summary2 = ProtobufLite.encodeString(1, "App会话2") +
                ProtobufLite.encodeLengthDelimited(9, SessionHostSyncService.buildWorkspaceInfoBytes("file:///keep/app/ws", null))
        val entry2 = ProtobufLite.encodeString(1, "session-app-ws-2") + ProtobufLite.encodeLengthDelimited(2, summary2)
        val top2 = ProtobufLite.encodeLengthDelimited(1, entry2)

        pbFile.writeBytes(top1 + top2)

        // 验证初始解码状态
        val initialDecoded = AgyHubSummariesDecoder.decodeFile(pbFile)
        assertEquals("/old/app/workspace", initialDecoded["session-app-ws-1"]?.workspacePath)
        assertEquals("/keep/app/ws", initialDecoded["session-app-ws-2"]?.workspacePath)

        // 执行物理工作区同步迁移
        val newTargetDir = File(tempHome, "new_migrated_project").apply { mkdirs() }
        // 工作区路径统一按正斜杠归一化（Windows 下为 C:/...），URI 为 file:///C:/...
        val expectedPath = WorkspacePathUtils.sanitizeWorkspacePath(newTargetDir.absolutePath)
        val syncResult = SessionHostSyncService.syncAppPbWorkspace("session-app-ws-1", newTargetDir.absolutePath, tempHome)
        assertTrue(syncResult, "同步 App pb 工作区必须成功")

        // 重新解码验证
        val afterDecoded = AgyHubSummariesDecoder.decodeFile(pbFile)
        val item1 = afterDecoded["session-app-ws-1"]
        assertNotNull(item1)
        assertEquals(expectedPath, item1.workspacePath, "App 会话工作区路径必须物理写入 pb")
        assertEquals(listOf(expectedPath), item1.workspacePaths, "工作区集合必须仅保留新目标工程，无残留脏数据")

        // 验证其他条目未受损
        val item2 = afterDecoded["session-app-ws-2"]
        assertNotNull(item2)
        assertEquals("/keep/app/ws", item2.workspacePath)
    }

    @Test
    fun testSyncIdeStateDbWorkspace() {
        val ideUserDir = File(tempHome, "Library/Application Support/Antigravity IDE/User/globalStorage").apply { mkdirs() }
        val stateDbFile = File(ideUserDir, "state.vscdb")

        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${stateDbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
            }

            // 构造包含原工作区的 TrajectorySummaries Base64
            val oldWsInfo = SessionHostSyncService.buildWorkspaceInfoBytes("file:///old/ide/workspace", null)
            val oldF17 = SessionHostSyncService.updateTrajectoryMetadataBlob(byteArrayOf(), "file:///old/ide/workspace", null)
            val innerBlob = ProtobufLite.encodeString(1, "IDE会话1") +
                    ProtobufLite.encodeLengthDelimited(9, oldWsInfo) +
                    ProtobufLite.encodeLengthDelimited(17, oldF17)

            val innerB64 = Base64.getEncoder().encodeToString(innerBlob)
            val rowBlob = ProtobufLite.encodeString(1, innerB64)
            val entry1 = ProtobufLite.encodeString(1, "session-ide-ws-1") + ProtobufLite.encodeLengthDelimited(2, rowBlob)
            val topBytes = ProtobufLite.encodeLengthDelimited(1, entry1)
            val base64Value = Base64.getEncoder().encodeToString(topBytes)

            conn.prepareStatement("INSERT INTO ItemTable (key, value) VALUES (?, ?)").use { stmt ->
                stmt.setString(1, "antigravity.trajectorySummaries")
                stmt.setString(2, base64Value)
                stmt.executeUpdate()
            }
        }

        // 验证初始状态
        val initB64 = readStateDbKey(stateDbFile, "antigravity.trajectorySummaries")!!
        val initDecoded = TrajectorySummariesDecoder.decode(initB64)
        assertEquals("/old/ide/workspace", initDecoded["session-ide-ws-1"]?.workspacePath)

        // 执行物理更新
        val newTargetDir = File(tempHome, "new_ide_workspace").apply { mkdirs() }
        // 工作区路径统一按正斜杠归一化（Windows 下为 C:/...），URI 为 file:///C:/...
        val expectedPath = WorkspacePathUtils.sanitizeWorkspacePath(newTargetDir.absolutePath)
        val syncResult = SessionHostSyncService.syncIdeStateDbWorkspace("session-ide-ws-1", newTargetDir.absolutePath, stateDbFile)
        assertTrue(syncResult, "同步 IDE state.vscdb 工作区必须成功")

        // 验证更新后的 Base64 解码
        val updatedBase64 = readStateDbKey(stateDbFile, "antigravity.trajectorySummaries")
        assertNotNull(updatedBase64)
        val afterDecoded = TrajectorySummariesDecoder.decode(updatedBase64)
        assertEquals(expectedPath, afterDecoded["session-ide-ws-1"]?.workspacePath, "IDE 会话工作区必须物理写入 SQLite ItemTable")
    }

    @Test
    fun testSyncCliHistoryWorkspace() {
        val cliDir = File(tempHome, ".gemini/antigravity-cli").apply { mkdirs() }
        val historyFile = File(cliDir, "history.jsonl")

        historyFile.writeText(
            """
                {"conversationId":"session-cli-ws-1","display":"CLI标题","workspace":"/old/cli/path","timestamp":1700000000}
                {"conversationId":"session-cli-ws-2","display":"第二条","workspace":"/keep/cli/path","timestamp":1700000001}
            """.trimIndent() + "\n"
        )

        val syncResult = SessionHostSyncService.syncCliHistoryWorkspace("session-cli-ws-1", "/new/target/cli/path", tempHome)
        assertTrue(syncResult, "同步 CLI history 工作区必须成功")

        val content = historyFile.readText()
        assertTrue(content.contains("/new/target/cli/path"), "CLI history 必须包含新工作区路径")
        assertTrue(content.contains("/keep/cli/path"), "其他会话工作区必须完好保留")
    }

    @Test
    fun testUpdateWorkspaceInDbFullStructure() {
        val dbFile = File(tempHome, "test_session.db")
        Class.forName("org.sqlite.JDBC")
        DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.execute("CREATE TABLE trajectory_metadata_blob (id text PRIMARY KEY, data blob)")
            }

            val oldBlob = SessionHostSyncService.updateTrajectoryMetadataBlob(byteArrayOf(), "file:///old/db/workspace", null)
            conn.prepareStatement("INSERT INTO trajectory_metadata_blob (id, data) VALUES ('main', ?)").use { pstmt ->
                pstmt.setBytes(1, oldBlob)
                pstmt.executeUpdate()
            }
        }

        // 验证初始能够读取
        assertEquals("/old/db/workspace", IdeSessionStorageHelper.readWorkspaceFromDb(dbFile))

        // 更新数据库中的工作区
        val newTargetDir = File(tempHome, "new_db_workspace").apply { mkdirs() }
        // 工作区路径统一按正斜杠归一化（Windows 下为 C:/...），URI 为 file:///C:/...
        val expectedPath = WorkspacePathUtils.sanitizeWorkspacePath(newTargetDir.absolutePath)
        val expectedUri = WorkspacePathUtils.toFileUri(newTargetDir.absolutePath)
        IdeSessionStorageHelper.updateWorkspaceInDb(dbFile, newTargetDir.absolutePath)

        // 验证更新后的工作区
        assertEquals(expectedPath, IdeSessionStorageHelper.readWorkspaceFromDb(dbFile))

        // 深度验证底层 Blob：Field 1 和 Field 7 必须均已更新
        DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
            conn.createStatement().use { stmt ->
                stmt.executeQuery("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").use { rs ->
                    assertTrue(rs.next())
                    val blob = rs.getBytes("data")
                    assertNotNull(blob)
                    val fields = ProtobufLite.readFields(blob)

                    // Field 7 验证
                    val f7 = ProtobufLite.findField(fields, 7, 2)?.asString()
                    assertEquals(expectedUri, f7)

                    // Field 1 结构体验证
                    val f1Bytes = ProtobufLite.findField(fields, 1, 2)?.bytes
                    assertNotNull(f1Bytes)
                    val f1Fields = ProtobufLite.readFields(f1Bytes)
                    val f1Sub1 = ProtobufLite.findField(f1Fields, 1, 2)?.asString()
                    val f1Sub2 = ProtobufLite.findField(f1Fields, 2, 2)?.asString()
                    assertEquals(expectedUri, f1Sub1)
                    assertEquals(expectedUri, f1Sub2)
                }
            }
        }
    }

    @Test
    fun testGitMetadataResolution() {
        val gitDir = File(tempHome, "git_project").apply { mkdirs() }
        val dotGit = File(gitDir, ".git").apply { mkdirs() }

        File(dotGit, "HEAD").writeText("ref: refs/heads/feature/host-sync\n")
        File(dotGit, "config").writeText(
            """
                [core]
                    repositoryformatversion = 0
                [remote "origin"]
                    url = git@github.com:yuzhiqiang1993/antigravity-studio.git
                    fetch = +refs/heads/*:refs/remotes/origin/*
            """.trimIndent()
        )

        val meta = SessionHostSyncService.resolveGitMetadata(gitDir)
        assertNotNull(meta)
        assertEquals("feature/host-sync", meta.branch)
        assertEquals("git@github.com:yuzhiqiang1993/antigravity-studio.git", meta.remoteUrl)
        assertEquals("yuzhiqiang1993/antigravity-studio", meta.repoName)
    }

    @Test
    fun testAgyHubDecoderDoesNotTreatField15SnapshotAsWorkspace() {
        val appDir = File(tempHome, ".gemini/antigravity").apply { mkdirs() }
        val pbFile = File(appDir, "agyhub_summaries_proto.pb")

        val realWsUri = "file:///Users/fixture/workspace/personal/antigravity-studio-core"
        val wsBytes = SessionHostSyncService.buildWorkspaceInfoBytes(realWsUri, null)

        // 构造模拟真实事故的 Field 15: Tag 0x0A (subfield 1, wire 2), 长度 47 (ASCII '/'), 内容为标题
        val titleText = "重构 E2E TPS 与 TPS 性能指标统计方案"
        val fakeSubfield1 = ProtobufLite.encodeString(1, titleText)
        val fakeSubfield7 = ProtobufLite.encodeVarintField(7, 123456L)
        val field15Bytes = fakeSubfield1 + fakeSubfield7

        val summary = ProtobufLite.encodeString(1, titleText) +
                ProtobufLite.encodeLengthDelimited(9, wsBytes) +
                ProtobufLite.encodeLengthDelimited(15, field15Bytes)

        val entry = ProtobufLite.encodeString(1, "session-ghost-workspace-test") +
                ProtobufLite.encodeLengthDelimited(2, summary)
        pbFile.writeBytes(ProtobufLite.encodeLengthDelimited(1, entry))

        val decoded = AgyHubSummariesDecoder.decodeFile(pbFile)
        val item = decoded["session-ghost-workspace-test"]
        assertNotNull(item)
        assertEquals("/Users/fixture/workspace/personal/antigravity-studio-core", item.workspacePath)
        assertEquals(listOf("/Users/fixture/workspace/personal/antigravity-studio-core"), item.workspacePaths)
        assertFalse(item.workspacePaths.any { it.contains(":") || it.contains("方案") }, "绝对不可将 Field 15 标题快照误判为工作区")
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
