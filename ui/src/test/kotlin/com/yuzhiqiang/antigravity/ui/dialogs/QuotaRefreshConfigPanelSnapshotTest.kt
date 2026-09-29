package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class QuotaRefreshConfigPanelSnapshotTest {

    @Test
    fun testRenderQuotaRefreshConfigPanelLight() {
        renderPanel("light", AppConfig(quotaActiveIntervalSeconds = 60, quotaBackgroundIntervalSeconds = 600))
    }

    @Test
    fun testRenderQuotaRefreshConfigPanelDark() {
        renderPanel("dark", AppConfig(quotaActiveIntervalSeconds = 60, quotaBackgroundIntervalSeconds = 600))
    }

    @Test
    fun testRenderQuotaRefreshConfigPanelNeverRefresh() {
        renderPanel("never_dark", AppConfig(quotaAutoRefreshEnabled = false, quotaActiveIntervalSeconds = 0, quotaBackgroundIntervalSeconds = 0))
    }

    @Test
    fun testRenderQuotaRefreshConfigPanelCustom24h() {
        renderPanel("custom_24h", AppConfig(quotaActiveIntervalSeconds = 30, quotaBackgroundIntervalSeconds = 24 * 3600))
    }

    private fun renderPanel(name: String, config: AppConfig) {
        val scene = ImageComposeScene(
            width = 1100,
            height = 1300,
            density = Density(2f)
        ) {
            val isDark = name.contains("dark")
            CompositionLocalProvider(LocalStrings provides StringsZh) {
                AntigravityTheme(themeMode = if (isDark) "dark" else "light") {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.surfaceVariant)
                            .padding(24.dp)
                    ) {
                        QuotaRefreshConfigPanel(
                            config = config,
                            onSave = { _, _, _ -> },
                            onDismiss = {}
                        )
                    }
                }
            }
        }
        try {
            val bytes = requireNotNull(scene.render().encodeToData(EncodedImageFormat.PNG)).bytes
            val target = File("build/quota_refresh_panel_" + name + ".png")
            target.parentFile.mkdirs()
            target.writeBytes(bytes)
            assertTrue(bytes.size > 5000, "快照必须正常输出")
        } finally {
            scene.close()
        }
    }
}
