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
