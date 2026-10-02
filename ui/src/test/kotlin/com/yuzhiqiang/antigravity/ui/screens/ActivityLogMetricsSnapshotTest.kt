package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.unit.dp
import androidx.compose.ui.use
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import java.io.File
import kotlin.test.*

@OptIn(ExperimentalComposeUiApi::class)
class ActivityLogMetricsSnapshotTest {
    private fun nodes(node: SemanticsNode): List<SemanticsNode> = listOf(node) + node.children.flatMap(::nodes)

    @Test
    fun summaryKeepsTimingUsageAndPriceVisibleInNarrowAndWideLayouts() {
        for ((language, strings) in listOf("zh" to StringsZh, "en" to StringsEn)) {
            for (width in listOf(400, 1000)) {
                for (theme in listOf("light", "dark")) {
                    val log = ActivityLog("request", method = "POST", path = "/generate",
                        modelIdentity = ActivityModelIdentity(displayName = "Claude Sonnet Long Model Name"),
                        routedAccountEmail = "example@studio.test", sessionId = "session-example-1234",
                        inputTokens = 1000, outputTokens = 200, reasoningTokens = 300,
                        cacheReadTokens = 400, cacheWriteTokens = 100, totalTokens = 2000,
                        durationMs = 20000, firstTokenMs = 1000, firstTextMs = 15000)
                    ImageComposeScene(width, 800) {
                        CompositionLocalProvider(LocalStrings provides strings, LocalDesktopPlatform provides FakeDesktopPlatform()) {
                            AntigravityTheme(themeMode = theme) {
                                Column(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background).padding(16.dp),
                                    verticalArrangement = Arrangement.spacedBy(12.dp)) {
                                    ActivityLogRow(log, strings, "", {}, cost = ActivityCostEstimate(0.115))
                                    ActivityLogRow(log.copy(id = "tool", firstTextMs = null, toolCallName = "run_command"), strings, "", {},
                                        cost = ActivityCostEstimate(0.015, lowerBound = true))
                                    ActivityLogRow(log.copy(id = "unknown", firstTextMs = null, firstTokenMs = null), strings, "", {},
                                        cost = ActivityCostEstimate(null))
                                    ActivityLogRow(log.copy(id = "pending", isPending = true, firstTextMs = null), strings, "", {})
                                }
                            }
                        }
                    }.use { scene ->
                        scene.render().use { image ->
                            File("build/reports/activity-metrics/$language-$width-$theme.png").apply {
                                parentFile.mkdirs()
                                writeBytes(requireNotNull(image.encodeToData()).bytes)
                            }
                        }
                        val visible = scene.semanticsOwners.flatMap { nodes(it.rootSemanticsNode) }
                        val texts = visible.flatMap { it.config.getOrNull(SemanticsProperties.Text).orEmpty().map { text -> text.text } }
                        assertTrue(texts.any { it.startsWith(strings.activityFirstTextLabel) })
                        assertTrue(texts.any { it.startsWith(strings.activityFirstTokenLabel) })
                        assertTrue("≈$0.115" in texts)
                        assertTrue("≥$0.015" in texts)
                        assertFalse(strings.activityCostUnpriced in texts)
                        assertFalse(texts.any { it.startsWith(strings.activityTokenInput + " ") })
                        for (node in visible.filter { n -> n.config.getOrNull(SemanticsProperties.Text).orEmpty().any { it.text == "2k" || it.text.contains("$0.") || it.text == "·" } }) {
                            assertTrue(node.boundsInRoot.left >= 0 && node.boundsInRoot.right <= width, "Metric clipped: ${node.boundsInRoot}")
                        }
                    }
                }
            }
        }
    }
}
