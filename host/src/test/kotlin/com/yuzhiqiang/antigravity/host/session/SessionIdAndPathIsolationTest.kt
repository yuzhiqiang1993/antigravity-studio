package com.yuzhiqiang.antigravity.host.session

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.host.session.source.CliHistoryReader
import com.yuzhiqiang.antigravity.host.session.source.SessionDataSource
import com.yuzhiqiang.antigravity.host.session.source.isValidSessionId
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class SessionIdAndPathIsolationTest {

    private lateinit var tempRoot: File

    @BeforeTest
    fun setUp() {
        tempRoot = File.createTempFile("session_isolation_", "_dir").apply {
            delete()
            mkdirs()
        }
    }

    @AfterTest
    fun tearDown() {
        tempRoot.deleteRecursively()
    }

    @Test
    fun testIsValidSessionIdValidation() {
        // 合法 ID: 1..64 字符，仅含字母、数字、连字符、下划线
        assertTrue(isValidSessionId("a"))
        assertTrue(isValidSessionId("session"))
        assertTrue(isValidSessionId("12345678"))
        assertTrue(isValidSessionId("session-1234_abcd-efgh"))
        assertTrue(isValidSessionId("a".repeat(64)))

        // 非法 ID
        assertFalse(isValidSessionId("")) // 空 ID
        assertFalse(isValidSessionId("a".repeat(65))) // > 64 字符
        assertFalse(isValidSessionId("../../victim")) // 路径穿越
        assertFalse(isValidSessionId("session/123456")) // 包含斜杠
        assertFalse(isValidSessionId("session\\123456")) // 包含反斜杠
        assertFalse(isValidSessionId("session 123456")) // 包含空格
        assertFalse(isValidSessionId("session@123456")) // 包含非法特殊字符
        assertFalse(isValidSessionId("session..12345")) // 包含点号
        assertFalse(isValidSessionId("session中文")) // 包含 Unicode 中文字符
        assertFalse(isValidSessionId("session１２３")) // 包含全角数字
        assertFalse(isValidSessionId("session-äöü")) // 包含带变音符字符
    }

    @Test
    fun testCliHistoryReaderFiltersInvalidSessionIds() {
        val historyFile = File(tempRoot, "history.jsonl")
        historyFile.writeText(
            """
            {"conversationId": "../../victim-path", "display": "Malicious", "timestamp": 1000}
            {"conversationId": "session/with/slash", "display": "With Slash", "timestamp": 1000}
            {"conversationId": "valid-session-12345", "display": "Valid Session", "timestamp": 1000}
            """.trimIndent()
        )

        val history = CliHistoryReader.readHistory(historyFile)
        assertEquals(1, history.size)
        assertTrue(history.containsKey("valid-session-12345"))
        assertFalse(history.containsKey("../../victim-path"))
        assertFalse(history.containsKey("session/with/slash"))
    }

    @Test
    fun testSessionDataSourceRejectsInvalidSessionIds() {
        val source = SessionDataSource(
            sourceType = SessionSourceType.STANDALONE_APP,
            rootDir = tempRoot
        )

        assertFailsWith<IllegalArgumentException> {
            source.deleteSession("../../victim")
        }
        assertFailsWith<IllegalArgumentException> {
            source.renameSession("../evil", "New Title")
        }
        assertFailsWith<IllegalArgumentException> {
            source.moveSessionWorkspace("bad/id/here", "/workspace")
        }
        assertFailsWith<IllegalArgumentException> {
            source.togglePin("bad/short")
        }
    }

    @Test
    fun testSessionRepositoryImplRejectsInvalidSessionIds() = runBlocking {
        val dispatchers = com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers(
            main = Dispatchers.Unconfined,
            default = Dispatchers.Unconfined,
            io = Dispatchers.Unconfined
        )
        val repository = SessionRepositoryImpl(
            dispatchers = dispatchers,
            customUserHome = tempRoot
        )

        val renameResult = repository.renameSession("../../invalid", "New Title")
        assertTrue(renameResult.isFailure)
        assertTrue(renameResult.exceptionOrNull() is IllegalArgumentException)

        val moveResult = repository.moveSessionWorkspace("bad..id", "/workspace")
        assertTrue(moveResult.isFailure)
        assertTrue(moveResult.exceptionOrNull() is IllegalArgumentException)

        val pinResult = repository.togglePin("invalid/slash")
        assertTrue(pinResult.isFailure)
        assertTrue(pinResult.exceptionOrNull() is IllegalArgumentException)

        val deleteResult = repository.deleteSessions(listOf("../../escape", "valid-session-9999"))
        assertTrue(deleteResult.isSuccess)
        // 非法 ID 直接被跳过，不会尝试删除
        assertFalse(deleteResult.getOrThrow().contains("../../escape"))
    }

    @Test
    fun testMarkSessionsAsDeletedFiltersInvalidIds() {
        val source = SessionDataSource(
            sourceType = SessionSourceType.STANDALONE_APP,
            rootDir = tempRoot
        )
        source.markSessionsAsDeleted(listOf("../../malicious", "bad/id", "valid-session-1"))
        val markerFile = File(tempRoot, ".trash/deleted_sessions.txt")
        assertTrue(markerFile.exists())
        val lines = markerFile.readLines().filter { it.isNotBlank() }
        assertEquals(listOf("valid-session-1"), lines)
    }

    @Test
    fun testEnsureWithinRootWithRelativePath() {
        val relativeSubDir = File("temp_rel_test_${System.currentTimeMillis()}")
        try {
            relativeSubDir.mkdirs()
            val source = SessionDataSource(
                sourceType = SessionSourceType.STANDALONE_APP,
                rootDir = relativeSubDir
            )
            val sessionDir = File(source.brainDir, "valid-session-100")
            sessionDir.mkdirs()
            assertTrue(source.deleteSession("valid-session-100"))
        } finally {
            relativeSubDir.deleteRecursively()
        }
    }
}
