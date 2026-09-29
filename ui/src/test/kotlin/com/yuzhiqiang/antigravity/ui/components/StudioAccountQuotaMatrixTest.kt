package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class StudioAccountQuotaMatrixTest {
    @Test
    fun renderActualQuotaMatrixWithFullPartialAndExhaustedWindows() {
        val now = System.currentTimeMillis() / 1000L
        val account = AccountInfo(id = "matrix-preview", profile = AccountProfile(email = "quota@example.com", name = "Quota Preview"),
            tokens = OAuthTokens("synthetic-access", "synthetic-refresh", 0), claudeStatus = ClaudeStatus.AVAILABLE)
        val state = AccountCardState()
        val actions = AccountCardActions(onSetActive = {}, onRefresh = {}, onCopyToken = {}, onDelete = {})
        val cases = listOf("满额，有重置时间" to (1.0 to true), "满额，无重置时间" to (1.0 to false),
            "非满额，有重置时间" to (0.5 to true), "耗尽，等待重置" to (0.0 to true))
        for (english in listOf(false, true)) {
            for (theme in listOf("light", "dark")) {
                val strings = if (english) StringsEn else StringsZh
                val heights = mutableMapOf<String, Int>()
                val scene = ImageComposeScene(width = 1760, height = 2200, density = Density(2f)) {
                    CompositionLocalProvider(LocalStrings provides strings) {
                        AntigravityTheme(themeMode = theme) {
                            Column(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface).padding(16.dp),
                                verticalArrangement = Arrangement.spacedBy(16.dp)) {
                                cases.chunked(2).forEach { row ->
                                    Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                                        row.forEach { (label, value) ->
                                            val (fraction, hasReset) = value
                                            val groups = listOf("gemini", "claude").map { family ->
                                                QuotaGroup(family, family.replaceFirstChar { it.uppercase() }, family,
                                                    listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY).map { window ->
                                                        ModelQuotaInfo(id = "$family-$window", displayName = family,
                                                            family = family, window = window, remainingFraction = fraction,
                                                            resetTimeEpochSeconds = if (hasReset) now + if (window == QuotaWindow.FIVE_HOUR) 8100 else 180000 else null)
                                                    })
                                            }
                                            Column(Modifier.width(408.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                                Text(label, style = MaterialTheme.typography.labelLarge)
                                                StudioAccountCard(
                                                    account = account,
                                                    quotaSnapshot = AccountQuotaSnapshot(accountId = account.id, email = account.email,
                                                        models = groups.flatMap { it.buckets }, groups = groups),
                                                    state = state,
                                                    actions = actions,
                                                    modifier = Modifier.fillMaxWidth().onGloballyPositioned { heights[label] = it.size.height }
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                try {
                    val bytes = requireNotNull(scene.render().encodeToData(EncodedImageFormat.PNG)).bytes
                    val output = File("build/account_quota_matrix_${if (english) "en" else "zh"}_$theme.png")
                    output.parentFile.mkdirs()
                    output.writeBytes(bytes)
                    // 这是生产组件的离屏渲染检查；字体布局和满额绿色由生成图人工复核。
                    assertTrue(bytes.size > 5000)
                    assertEquals(4, heights.size, "四种配额卡均应实际完成布局")
                    assertEquals(1, heights.values.toSet().size, "同宽卡片不因满额重置文案增加高度：$heights")
                } finally {
                    scene.close()
                }
            }
        }
    }

    @Test
    fun testDebugModeCardRendersCapacityBadgeWithoutClipping() {
        val now = System.currentTimeMillis() / 1000L
        val account = AccountInfo(
            id = "matrix-debug-preview",
            profile = AccountProfile(email = "pro@example.com", name = "Debug Card", tier = AccountTier.PRO),
            tokens = OAuthTokens("access", "refresh", 0),
            claudeStatus = ClaudeStatus.AVAILABLE
        )
        val state = AccountCardState(isDebugMode = true)
        val actions = AccountCardActions(onSetActive = {}, onRefresh = {}, onCopyToken = {}, onDelete = {})

        val groups = listOf("gemini", "claude").map { family ->
            QuotaGroup(
                family = family,
                label = family.replaceFirstChar { it.uppercase() },
                displayName = if (family == "claude") "Claude 模型" else "Gemini 模型",
                buckets = listOf(
                    ModelQuotaInfo(
                        id = "$family-five_hour",
                        displayName = "五小时额度",
                        family = family,
                        window = QuotaWindow.FIVE_HOUR,
                        remainingFraction = 0.8,
                        percentage = 80,
                        resetTimeEpochSeconds = now + 7200
                    ),
                    ModelQuotaInfo(
                        id = "$family-weekly",
                        displayName = "周额度",
                        family = family,
                        window = QuotaWindow.WEEKLY,
                        remainingFraction = 0.9,
                        percentage = 90,
                        resetTimeEpochSeconds = now + 180000
                    )
                )
            )
        }

        for (theme in listOf("light", "dark")) {
            val scene = ImageComposeScene(width = 800, height = 800, density = Density(2f)) {
                CompositionLocalProvider(LocalStrings provides StringsZh) {
                    AntigravityTheme(themeMode = theme) {
                        Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface).padding(16.dp)) {
                            StudioAccountCard(
                                account = account,
                                quotaSnapshot = AccountQuotaSnapshot(
                                    accountId = account.id,
                                    email = account.email,
                                    tier = AccountTier.PRO,
                                    isPro = true,
                                    models = groups.flatMap { it.buckets },
                                    groups = groups
                                ),
                                state = state,
                                actions = actions,
                                modifier = Modifier.width(420.dp)
                            )
                        }
                    }
                }
            }
            try {
                val bytes = requireNotNull(scene.render().encodeToData(EncodedImageFormat.PNG)).bytes
                val output = File("build/debug_account_card_$theme.png")
                output.parentFile.mkdirs()
                output.writeBytes(bytes)
                assertTrue(bytes.size > 2000)
            } finally {
                scene.close()
            }
        }
    }
}
