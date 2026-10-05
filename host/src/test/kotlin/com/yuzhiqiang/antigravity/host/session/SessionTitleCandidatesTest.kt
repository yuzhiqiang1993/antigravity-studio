package com.yuzhiqiang.antigravity.host.session

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import java.io.File
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class SessionTitleCandidatesTest {
    private val summary = SessionSummary(
        id = "session-title-test", title = "用户不认可的原始会话标题需要完整传给模型而不是截断",
        sourceType = SessionSourceType.STANDALONE_APP, workspacePath = "", workspaceName = "Studio",
        stepCount = 1, updatedAtEpochMillis = 1, createdAtEpochMillis = 1
    )

    @Test
    fun suggestionsCarryRejectedTitlesWithoutPersisting() = runBlocking {
        val home = Files.createTempDirectory("title-repository-").toFile()
        try {
            File(home, ".gemini/antigravity").mkdirs()
            var receivedRejections = emptyList<String>()
            val candidates = listOf("改善会话标题质量", "为会话生成多个候选标题")
            val repository = SessionRepositoryImpl(
                DefaultAppDispatchers(), home, scanSource = { listOf(summary) },
                aiTitleSuggester = { _, current, _, _, _, _, _, _, _, language, rejected ->
                    assertEquals(summary.title, current)
                    assertEquals("zh-CN", language)
                    receivedRejections = rejected
                    candidates
                }
            )
            repository.syncSessions(true).getOrThrow()
            val rejected = (1..30).map { "此前候选$it" }
            assertEquals(candidates, repository.suggestAiTitle(summary.id, "zh-CN", rejected).getOrThrow())
            assertEquals(listOf(summary.title) + rejected.takeLast(20), receivedRejections)
            assertEquals(summary, repository.sessionsFlow.first().single())
            assertTrue(!File(home, ".gemini/antigravity/brain/${summary.id}/custom-meta.json").exists())
        } finally {
            home.deleteRecursively()
        }
    }

    @Test
    fun unavailableGeneratorFailsInsteadOfReturningOriginal() = runBlocking {
        val home = Files.createTempDirectory("title-unavailable-").toFile()
        try {
            File(home, ".gemini/antigravity").mkdirs()
            val repository = SessionRepositoryImpl(DefaultAppDispatchers(), home, scanSource = { listOf(summary) })
            repository.syncSessions(true).getOrThrow()
            assertTrue(repository.suggestAiTitle(summary.id, "zh-CN").isFailure)
        } finally {
            home.deleteRecursively()
        }
    }

    @Test
    fun cancellationPropagatesInsteadOfBecomingFailureOrOriginalTitle(): Unit = runBlocking {
        val home = Files.createTempDirectory("title-cancel-").toFile()
        try {
            File(home, ".gemini/antigravity").mkdirs()
            val repository = SessionRepositoryImpl(
                DefaultAppDispatchers(), home, scanSource = { listOf(summary) },
                aiTitleSuggester = { _, _, _, _, _, _, _, _, _, _, _ -> throw CancellationException() }
            )
            repository.syncSessions(true).getOrThrow()
            assertFailsWith<CancellationException> { repository.suggestAiTitle(summary.id, "zh-CN") }
        } finally {
            home.deleteRecursively()
        }
    }
}
