package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaCapacityBenchmark
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class QuotaCapacityBadgeSnapshotTest {

    @Test
    fun testRenderQuotaCapacityBadgeLightAndDark() {
        val group = QuotaGroup(
            family = "claude",
            label = "Claude",
            displayName = "Claude 模型",
            buckets = listOf(
                ModelQuotaInfo(
                    id = "claude-five_hour",
                    displayName = "五小时额度",
                    family = "claude",
                    window = QuotaWindow.FIVE_HOUR,
                    remainingFraction = 0.8,
                    percentage = 80
                ),
                ModelQuotaInfo(
                    id = "claude-weekly",
                    displayName = "周额度",
                    family = "claude",
                    window = QuotaWindow.WEEKLY,
                    remainingFraction = 0.9,
                    percentage = 90
                )
            )
        )

        val report = QuotaCapacityBenchmark.estimateCapacity(group, AccountTier.PRO)

        for (theme in listOf("light", "dark")) {
            val scene = ImageComposeScene(width = 400, height = 200, density = Density(2f)) {
                CompositionLocalProvider(LocalStrings provides StringsZh) {
                    AntigravityTheme(themeMode = theme) {
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(MaterialTheme.colorScheme.surface)
                                .padding(16.dp)
                        ) {
                            QuotaCapacityBadge(
                                report = report,
                                isDark = theme == "dark"
                            )
                        }
                    }
                }
            }
            try {
                val bytes = requireNotNull(scene.render().encodeToData(EncodedImageFormat.PNG)).bytes
                val output = File("build/quota_capacity_badge_$theme.png")
                output.parentFile.mkdirs()
                output.writeBytes(bytes)
                assertTrue(bytes.size > 1000)
            } finally {
                scene.close()
            }
        }
    }
}
