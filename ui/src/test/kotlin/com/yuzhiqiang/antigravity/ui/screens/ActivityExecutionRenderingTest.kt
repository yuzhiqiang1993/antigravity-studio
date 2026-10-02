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
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals

@OptIn(ExperimentalComposeUiApi::class)
class ActivityExecutionRenderingTest {
    private fun texts(node: SemanticsNode): List<String> =
        node.config.getOrNull(SemanticsProperties.Text).orEmpty().map { it.text } + node.children.flatMap(::texts)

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
}
