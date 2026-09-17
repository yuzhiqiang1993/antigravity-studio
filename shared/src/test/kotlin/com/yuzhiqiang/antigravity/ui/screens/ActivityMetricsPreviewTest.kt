package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.ui.Modifier
import androidx.compose.ui.renderComposeScene
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.dialogs.activity.ActivityTimingBreakdown
import com.yuzhiqiang.antigravity.ui.dialogs.activity.DetailSectionCard
import com.yuzhiqiang.antigravity.ui.dialogs.ActivityDetailDialog
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import org.junit.Assume.assumeNotNull
import java.io.File
import kotlin.test.Test

/** Opt-in offscreen preview: ACTIVITY_PREVIEW_DIR=/absolute/path ./gradlew :shared:test --tests '*ActivityMetricsPreviewTest'. */
class ActivityMetricsPreviewTest {
    @Test
    fun renderMetricStates() {
        val output = System.getenv("ACTIVITY_PREVIEW_DIR")
        assumeNotNull(output)
        val directory = File(requireNotNull(output)).apply { mkdirs() }
        for (theme in listOf("dark", "light")) {
            renderComposeScene(1120, 620) {
                AntigravityTheme(themeMode = theme) {
                    Surface {
                        Column(Modifier.fillMaxSize().padding(24.dp),
                            verticalArrangement = Arrangement.spacedBy(20.dp)) {
                            Text("调用日志 · 指标预览", style = MaterialTheme.typography.headlineSmall)
                            for (e2e in listOf(false, true)) {
                                ActivityMetricsRow(
                                    totalCount = 50, failedCount = 0, averageFirstTokenMs = 1200L,
                                    averageTps = if (e2e) 12.4 else 146.9, isE2eTps = e2e,
                                    averageDuration = 18900L, overallCacheHitRate = 93.6,
                                    filter = ActivityLogFilter(), onFilterChange = {},
                                    onShowModelLatencyStats = {}, s = StringsZh
                                )
                            }
                            Box(Modifier.width(680.dp)) {
                            DetailSectionCard(title = StringsZh.activityTimingTitle) {
                                ActivityTimingBreakdown(ActivityLog(
                                    id = "preview", method = "POST", path = "/generate",
                                    durationMs = 18900L, firstTokenMs = 1200L, lastTokenMs = 18000L
                                ))
                            }
                            }
                            DetailSectionCard(title = "单包交付") {
                                ActivityTimingBreakdown(ActivityLog(
                                    id = "single", method = "POST", path = "/generate",
                                    durationMs = 4200L, firstTokenMs = 4200L, lastTokenMs = 4200L
                                ))
                            }
                        }
                    }
                }
            }.use { image ->
                image.encodeToData(EncodedImageFormat.PNG)!!.use { data ->
                    File(directory, "activity-metrics-$theme.png").writeBytes(data.bytes)
                }
            }
            renderComposeScene(540, 900) {
                AntigravityTheme(themeMode = theme) {
                    ActivityDetailDialog(
                        log = ActivityLog(
                            id = "preview", method = "POST", path = "/generate",
                            durationMs = 18900L, firstTokenMs = 1200L, lastTokenMs = 18000L,
                            outputTokens = 450L, inputTokens = 5452L, totalTokens = 5902L
                        ),
                        onDismiss = {}, onCopyNotice = {}, embedded = true
                    )
                }
            }.use { image ->
                image.encodeToData(EncodedImageFormat.PNG)!!.use { data ->
                    File(directory, "activity-inspector-$theme.png").writeBytes(data.bytes)
                }
            }
        }
    }
}
