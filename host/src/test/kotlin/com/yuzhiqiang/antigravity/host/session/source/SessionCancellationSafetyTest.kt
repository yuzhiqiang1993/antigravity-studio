package com.yuzhiqiang.antigravity.host.session.source

import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SessionCancellationSafetyTest {

    @Test
    fun testParentSessionResolverCacheAndRegistration() {
        ParentSessionResolver.clearCache()
        assertNull(ParentSessionResolver.resolveCached("child-123"))

        // 注册父子关系
        ParentSessionResolver.registerParent("child-123", "parent-456")
        assertEquals("parent-456", ParentSessionResolver.resolveCached("child-123"))

        // 标记无父会话（负样本缓存）
        ParentSessionResolver.markNoParent("standalone-789")
        assertNull(ParentSessionResolver.resolveCached("standalone-789"))

        ParentSessionResolver.clearCache()
        assertNull(ParentSessionResolver.resolveCached("child-123"))
    }

    /**
     * 负缓存过期后，主解析路径必须回落到真实数据源重新查库。
     *
     * 宿主写入 conversation_summaries.db 可能晚于子代理首个请求，若负样本永久生效，
     * 该子代理会被一直误判为主会话，概览中枢也就永远不显示子代理标记。
     */
    @Test
    fun testExpiredNegativeCacheIsRefreshedFromSource() {
        ParentSessionResolver.clearCache()

        val tempHome = kotlin.io.path.createTempDirectory("test_parent_resolver_").toFile()
        try {
            // 先标记为无父会话，模拟「子会话尚未写库」时的判定结果
            ParentSessionResolver.markNoParent("late-child")
            assertNull(ParentSessionResolver.resolveCached("late-child"))

            // 宿主随后把父子关系写入索引库
            val dbDir = File(tempHome, ".gemini/antigravity").apply { mkdirs() }
            val dbFile = File(dbDir, "conversation_summaries.db")
            java.sql.DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.execute("CREATE TABLE conversation_summaries (conversation_id TEXT, parent_conversation_id TEXT)")
                    stmt.execute("INSERT INTO conversation_summaries VALUES ('late-child', 'real-parent')")
                }
            }

            // 未过期时仍走负缓存，不查库
            assertNull(ParentSessionResolver.resolveParentSessionId("late-child", tempHome))

            // 过期后必须重新查库并解析出真实父会话
            forceNegativeCacheExpiry("late-child")
            assertEquals("real-parent", ParentSessionResolver.resolveParentSessionId("late-child", tempHome))
            assertEquals("real-parent", ParentSessionResolver.resolveCached("late-child"))
        } finally {
            ParentSessionResolver.clearCache()
            tempHome.deleteRecursively()
        }
    }

    /** 正样本写入后，同一会话的负缓存时间戳必须失效，避免后续误判。 */
    @Test
    fun testRegisterParentClearsNegativeCache() {
        ParentSessionResolver.clearCache()

        ParentSessionResolver.markNoParent("flip-child")
        assertNull(ParentSessionResolver.resolveCached("flip-child"))

        ParentSessionResolver.registerParent("flip-child", "parent-x")
        assertEquals("parent-x", ParentSessionResolver.resolveCached("flip-child"))

        ParentSessionResolver.clearCache()
    }

    /** markNoParent 不得覆盖已存在的正样本。 */
    @Test
    fun testMarkNoParentDoesNotOverridePositiveEntry() {
        ParentSessionResolver.clearCache()

        ParentSessionResolver.registerParent("keep-child", "parent-y")
        ParentSessionResolver.markNoParent("keep-child")
        assertEquals("parent-y", ParentSessionResolver.resolveCached("keep-child"))

        ParentSessionResolver.clearCache()
    }

    /**
     * 快速通道：子代理首条消息落盘后，即使数据库父记录尚未写入，也必须能解析出父会话。
     *
     * 实测数据库父记录比子代理首个请求晚 8–33 秒落库，若只依赖数据库，子代理首请求
     * 会被误判为主会话，概览中枢的徽标也就永远不显示。
     */
    @Test
    fun testMessagesFastPathResolvesParentBeforeDatabaseHasRecord() {
        ParentSessionResolver.clearCache()

        val tempHome = kotlin.io.path.createTempDirectory("test_messages_fastpath_").toFile()
        try {
            val subSessionId = "fast-sub-agent"
            val parentSessionId = "fast-parent-agent"

            // 只准备子代理首条消息文件，刻意不写 conversation_summaries.db
            val messagesDir = File(
                tempHome,
                ".gemini/antigravity/brain/$subSessionId/.system_generated/messages"
            ).apply { mkdirs() }
            File(messagesDir, "first-message.json").writeText(
                """
                {
                  "sender": "$parentSessionId",
                  "recipient": "$subSessionId",
                  "renderDetails": { "messageTitle": "Message from Parent Agent" },
                  "content": "task"
                }
                """.trimIndent()
            )

            assertEquals(
                parentSessionId,
                ParentSessionResolver.resolveParentSessionId(subSessionId, tempHome)
            )
            assertEquals(parentSessionId, ParentSessionResolver.resolveCached(subSessionId))
        } finally {
            ParentSessionResolver.clearCache()
            tempHome.deleteRecursively()
        }
    }

    /**
     * 快速通道：宿主启动子代理时在父会话 subagents 目录下写入子代理描述文件，
     * 此时即使子代理 messages 目录和数据库均未生成，也必须秒级解析出父会话。
     */
    @Test
    fun testSubagentsMetadataFastPathResolvesParentBeforeMessages() {
        ParentSessionResolver.clearCache()

        val tempHome = kotlin.io.path.createTempDirectory("test_subagents_fastpath_").toFile()
        try {
            val subSessionId = "meta-sub-agent"
            val parentSessionId = "meta-parent-agent"

            // 在父会话目录下写入子代理描述文件，子代理目录本身甚至尚未创建
            val subagentsDir = File(
                tempHome,
                ".gemini/antigravity/brain/$parentSessionId/.system_generated/subagents"
            ).apply { mkdirs() }
            File(subagentsDir, "$subSessionId.json").writeText(
                """
                {
                  "conversationId": "$subSessionId",
                  "role": "DeepCoder",
                  "typeName": "DeepCoder"
                }
                """.trimIndent()
            )

            assertEquals(
                parentSessionId,
                ParentSessionResolver.resolveParentSessionId(subSessionId, tempHome)
            )
            assertEquals(parentSessionId, ParentSessionResolver.resolveCached(subSessionId))
        } finally {
            ParentSessionResolver.clearCache()
            tempHome.deleteRecursively()
        }
    }

    /** 快速通道不得把普通主会话误判为子代理。 */
    @Test
    fun testMessagesFastPathIgnoresRegularSession() {
        ParentSessionResolver.clearCache()

        val tempHome = kotlin.io.path.createTempDirectory("test_messages_main_").toFile()
        try {
            val mainSessionId = "regular-main-session"
            val messagesDir = File(
                tempHome,
                ".gemini/antigravity/brain/$mainSessionId/.system_generated/messages"
            ).apply { mkdirs() }
            // 主会话的消息来自 user / system，不带父代理标记
            File(messagesDir, "user-message.json").writeText(
                """{"sender":"user","recipient":"$mainSessionId","content":"hello"}"""
            )
            File(messagesDir, "system-message.json").writeText(
                """{"sender":"system","recipient":"$mainSessionId","content":"info"}"""
            )

            assertNull(ParentSessionResolver.resolveParentSessionId(mainSessionId, tempHome))
        } finally {
            ParentSessionResolver.clearCache()
            tempHome.deleteRecursively()
        }
    }

    /** 借助 internal 测试钩子把负缓存时间戳回拨到过期时刻，避免真实等待。 */
    private fun forceNegativeCacheExpiry(sessionId: String) {
        ParentSessionResolver.expireNegativeCacheForTest(sessionId)
    }

    @Test
    fun testSessionTitleGeneratorExtraction() {
        val tempDir = kotlin.io.path.createTempDirectory("test_md_").toFile()
        try {
            val markdownFile = File(tempDir, "test.md").apply {
                writeText("# Real Title\nSome content")
            }
            val normalTitle = SessionTitleGenerator.extractTitleFromMarkdown(markdownFile)
            assertEquals("Real Title", normalTitle)
        } finally {
            tempDir.deleteRecursively()
        }
    }

    @Test
    fun testAgyHubSummariesDecoderEmptyFile() {
        val res = AgyHubSummariesDecoder.decodeFile(File("non_existent_file_12345.pb"))
        assertTrue(res.isEmpty())
    }

    @Test
    fun testCliHistoryReaderEmptyFile() {
        val res = CliHistoryReader.readHistory(File("non_existent_history_12345.jsonl"))
        assertTrue(res.isEmpty())
    }

    @Test
    fun testTrajectorySummariesDecoderEmpty() {
        val res = TrajectorySummariesDecoder.decode("")
        assertTrue(res.isEmpty())
    }
}
