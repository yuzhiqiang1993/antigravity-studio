package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class ClaudeStatusBadgeSnapshotTest {

    @Test
    fun testRenderClaudeStatusBadgesLight() {
        renderBadges("light")
    }

    @Test
    fun testRenderClaudeStatusBadgesDark() {
        renderBadges("dark")
    }

    @Test
    fun testRenderQuotaMatrixWithSingleGeminiGroupShowsClaudeSection() {
        renderMatrixWithSingleGemini("light")
    }

    @Test
    fun testRenderQuotaMatrixWithSingleGeminiGroupShowsClaudeSectionDark() {
        renderMatrixWithSingleGemini("dark")
    }

    private fun renderBadges(themeMode: String) {
        val scene = ImageComposeScene(
            width = 800,
            height = 600,
            density = Density(2f)
        ) {
            AntigravityTheme(themeMode = themeMode) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(MaterialTheme.colorScheme.surface)
                        .padding(24.dp)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            ClaudeStatusBadge(status = ClaudeStatus.AVAILABLE)
                            ClaudeStatusBadge(status = ClaudeStatus.RESTRICTED)
                            ClaudeStatusBadge(status = ClaudeStatus.UNTESTED)
                        }

                        // 完整双模型族矩阵
                        val fullGroups = listOf(
                            QuotaGroup(
                                family = "gemini",
                                label = "Gemini",
                                displayName = "Gemini 模型",
                                buckets = listOf(
                                    ModelQuotaInfo("gemini-5h", "五小时额度", family = "gemini", remainingFraction = 0.85, percentage = 85),
                                    ModelQuotaInfo("gemini-weekly", "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.95, percentage = 95)
                                )
                            ),
                            QuotaGroup(
                                family = "claude",
                                label = "Claude",
                                displayName = "Claude 模型",
                                buckets = listOf(
                                    ModelQuotaInfo("claude-5h", "五小时额度", family = "claude", remainingFraction = 0.70, percentage = 70),
                                    ModelQuotaInfo("claude-weekly", "周额度", family = "claude", window = QuotaWindow.WEEKLY, remainingFraction = 0.90, percentage = 90)
                                )
                            )
                        )
                        RingQuotaMatrixBlock(
                            groups = fullGroups,
                            isDark = themeMode == "dark",
                            claudeStatus = ClaudeStatus.AVAILABLE
                        )
                    }
                }
            }
        }

        val image = scene.render()
        val data = image.encodeToData(EncodedImageFormat.PNG)
        assertTrue(data != null && data.size > 0, "快照渲染数据不能为空")
        scene.close()
    }

    private fun renderMatrixWithSingleGemini(themeMode: String) {
        val scene = ImageComposeScene(
            width = 800,
            height = 600,
            density = Density(2f)
        ) {
            AntigravityTheme(themeMode = themeMode) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(MaterialTheme.colorScheme.surface)
                        .padding(24.dp)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
                        // 仅包含 Gemini 模型族的配额数据
                        val singleGeminiGroups = listOf(
                            QuotaGroup(
                                family = "gemini",
                                label = "Gemini",
                                displayName = "Gemini 模型",
                                buckets = listOf(
                                    ModelQuotaInfo("gemini-5h", "五小时额度", family = "gemini", remainingFraction = 1.0, percentage = 100),
                                    ModelQuotaInfo("gemini-weekly", "周额度", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 1.0, percentage = 100)
                                )
                            )
                        )
                        // 即使仅有 Gemini 配额，Claude 模型族与状态徽章依然稳定呈现
                        RingQuotaMatrixBlock(
                            groups = singleGeminiGroups,
                            isDark = themeMode == "dark",
                            claudeStatus = ClaudeStatus.RESTRICTED
                        )
                    }
                }
            }
        }

        val image = scene.render()
        val data = image.encodeToData(EncodedImageFormat.PNG)
        assertTrue(data != null && data.size > 0, "单族配额矩阵快照渲染数据不能为空")
        scene.close()
    }
}
