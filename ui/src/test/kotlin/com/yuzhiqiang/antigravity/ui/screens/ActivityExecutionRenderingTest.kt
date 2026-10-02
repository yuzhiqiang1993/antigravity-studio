package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.use
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityRequestPhase
import com.yuzhiqiang.antigravity.domain.model.ActivityToolCall
import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.HostToolStatus
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.dialogs.activity.ActivityToolProgress
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import com.yuzhiqiang.antigravity.ui.utils.formatDuration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue
import kotlin.test.assertFalse

@OptIn(ExperimentalComposeUiApi::class)
class ActivityExecutionRenderingTest {
    private fun texts(node: SemanticsNode): List<String> =
        node.config.getOrNull(SemanticsProperties.Text).orEmpty().map { it.text } + node.children.flatMap(::texts)

    @Test
    fun requestStagesDoNotLabelModelWaitAsCommandExecution() {
        for (phase in ActivityRequestPhase.entries) {
            val log = ActivityLog("request", method = "POST", path = "/generate", isPending = true,
                toolCallName = "run_command", requestPhase = phase)
            ImageComposeScene(850, 100) {
                CompositionLocalProvider(LocalStrings provides StringsZh) {
                    AntigravityTheme(themeMode = "light") { ActivityEndpointBadge(log, StringsZh) }
                }
            }.use { scene ->
                scene.render().close()
                val visible = scene.semanticsOwners.flatMap { texts(it.rootSemanticsNode) }
                assertTrue(StringsZh.activityRequestPhase(phase) in visible)
                assertFalse(StringsZh.activityEndpointCommandExec in visible)
            }
        }
    }

    @Test
    fun toolDetailsUseHostExecutionTimeAndKeepUndeliveredCallsSeparate() = runBlocking {
        for ((language, strings) in listOf("zh" to StringsZh, "en" to StringsEn)) {
            var queries = 0
            val log = ActivityLog("request", method = "POST", path = "/generate", durationMs = 1_800_000L,
                toolCalls = listOf(ActivityToolCall(0, 0, "first", "run_command", 1_000L),
                    ActivityToolCall(0, 1, "second", "run_command")))
            ImageComposeScene(750, 430) {
                CompositionLocalProvider(LocalStrings provides strings) {
                    AntigravityTheme(themeMode = "light") {
                        ActivityToolProgress(log) {
                            queries++
                            listOf(HostToolExecution("first", HostToolStatus.COMPLETED, 2_000L, 3_000L))
                        }
                    }
                }
            }.use { scene ->
                withTimeout(2.seconds) {
                    do {
                        scene.render().close()
                        delay(10.milliseconds)
                    } while (strings.activityHostToolStatus(HostToolStatus.COMPLETED) !in
                        scene.semanticsOwners.flatMap { texts(it.rootSemanticsNode) })
                }
                val visible = scene.semanticsOwners.flatMap { texts(it.rootSemanticsNode) }
                assertTrue(formatDuration(1_000L) in visible)
                assertTrue(strings.activityToolNotDelivered in visible)
                assertFalse(formatDuration(1_800_000L) in visible)
                assertEquals(1, queries)
                scene.render().use { image ->
                    File("build/reports/activity-execution/$language-tool-progress.png").apply {
                        parentFile.mkdirs()
                        writeBytes(requireNotNull(image.encodeToData()).bytes)
                    }
                }
            }
        }
    }

    @Test
    fun closingDetailsCancelsPendingHostQuery() = runBlocking {
        val started = CompletableDeferred<Unit>()
        val cancelled = CompletableDeferred<Unit>()
        val log = ActivityLog("request", method = "POST", path = "/generate",
            toolCalls = listOf(ActivityToolCall(0, 0, "first", "run_command", 1_000L)))
        ImageComposeScene(750, 430) {
            CompositionLocalProvider(LocalStrings provides StringsZh) {
                AntigravityTheme(themeMode = "light") {
                    ActivityToolProgress(log) {
                        started.complete(Unit)
                        try { awaitCancellation() } finally { cancelled.complete(Unit) }
                    }
                }
            }
        }.use { scene ->
            scene.render().close()
            withTimeout(2.seconds) { started.await() }
        }
        withTimeout(2.seconds) { cancelled.await() }
    }

    @Test
    fun completedHttpStillShowsWorkingOrUnknownWhileHistoricalRowsStayCompleted() {
        for ((language, strings) in listOf("zh" to StringsZh, "en" to StringsEn)) {
            for ((name, execution) in listOf(
                "request" to ActivityExecutionState("a", SessionTurnStatus.WORKING, requestPending = true),
                "tool" to ActivityExecutionState("a", SessionTurnStatus.WORKING),
                "unknown" to ActivityExecutionState("a", SessionTurnStatus.UNKNOWN),
                "completed" to null
            )) {
                val pending = execution?.requestPending == true
                val log = ActivityLog("request", method = "POST", path = "/generate", routedAccountId = "a",
                    isPending = pending, statusCode = if (pending) 0 else 200, toolCallName = if (pending) null else "run_command")
                ImageComposeScene(850, 240) {
                    CompositionLocalProvider(LocalStrings provides strings) {
                        AntigravityTheme(themeMode = "light") {
                            ActivityLogRow(log, strings, "", {}, execution = execution)
                        }
                    }
                }.use { scene ->
                    scene.render().use { image ->
                        File("build/reports/activity-execution/$language-$name.png").apply {
                            parentFile.mkdirs()
                            writeBytes(requireNotNull(image.encodeToData()).bytes)
                        }
                    }
                    val visible = scene.semanticsOwners.flatMap { texts(it.rootSemanticsNode) }
                    assertEquals(pending, strings.activityPending in visible)
                    assertEquals(!pending, "200" in visible)
                    assertEquals(name == "tool", strings.activityExecutionWorking in visible)
                    assertEquals(name == "unknown", strings.accountsSessionStateUnknown in visible)
                }
            }
        }
    }

    @Test
    fun failedOrCancelledRequestDoesNotShowSessionUnknownOrWorkingBadge() {
        for ((_, strings) in listOf("zh" to StringsZh, "en" to StringsEn)) {
            val execution = ActivityExecutionState("a", SessionTurnStatus.UNKNOWN)
            val log = ActivityLog(
                "request_499",
                method = "POST",
                path = "/v1internal:streamGenerateContent",
                routedAccountId = "a",
                isPending = false,
                statusCode = 499,
                errorMessage = "下游连接已关闭，响应交付中断"
            )
            ImageComposeScene(850, 240) {
                CompositionLocalProvider(LocalStrings provides strings) {
                    AntigravityTheme(themeMode = "light") {
                        ActivityLogRow(log, strings, "", {}, execution = execution)
                    }
                }
            }.use { scene ->
                scene.render().close()
                val visible = scene.semanticsOwners.flatMap { texts(it.rootSemanticsNode) }
                assertTrue("499" in visible)
                assertFalse(strings.accountsSessionStateUnknown in visible, "499 失败请求绝不应渲染会话状态待确认徽章")
                assertFalse(strings.activityExecutionWorking in visible, "499 失败请求绝不应渲染执行中徽章")
            }
        }
    }
}
