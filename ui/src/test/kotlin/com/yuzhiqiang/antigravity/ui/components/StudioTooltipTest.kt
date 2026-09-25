package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class StudioTooltipTest {

    @Test
    fun testStudioTooltipDefaults() {
        assertEquals(380.dp, StudioTooltipDefaults.DefaultMaxWidth)
        assertEquals(480.dp, StudioTooltipDefaults.WideMaxWidth)
        assertEquals(240.dp, StudioTooltipDefaults.CompactMaxWidth)
        assertEquals(32.dp, StudioTooltipDefaults.MinWidth)
        assertEquals(4.dp, StudioTooltipDefaults.ShadowElevation)
        assertTrue(StudioTooltipDefaults.DefaultMaxWidth > 200.dp, "DefaultMaxWidth must exceed M3 PlainTooltip 200dp constraint")
    }

    @Test
    fun testStudioTooltipRendersWithAdaptiveWidth() {
        val scene = ImageComposeScene(
            width = 600,
            height = 200,
            density = Density(1f)
        )

        scene.setContent {
            AntigravityTheme(themeMode = "dark") {
                // 测试用户图中的典型会话隔离提示长文本
                StudioTooltip(
                    text = "🔗 会话隔离 · 客户端绑定独立账号 (主号: demo028@lab.test)"
                ) {
                    Box(modifier = Modifier.size(100.dp, 30.dp)) {
                        Text("Session Bound Account")
                    }
                }
            }
        }

        val image = scene.render()
        assertTrue(image.width == 600 && image.height == 200)
    }

    @Test
    fun testStudioTooltipWideMaxWidthRenders() {
        val scene = ImageComposeScene(
            width = 800,
            height = 200,
            density = Density(1f)
        )

        scene.setContent {
            AntigravityTheme(themeMode = "light") {
                // 测试超长路径
                StudioTooltip(
                    text = "工程绝对路径: /Users/fixture/workspace/personal/antigravity-studio-core\n点击复制路径",
                    maxWidth = StudioTooltipDefaults.WideMaxWidth
                ) {
                    Box(modifier = Modifier.size(120.dp, 30.dp)) {
                        Text("Workspace Path")
                    }
                }
            }
        }

        val image = scene.render()
        assertTrue(image.width == 800 && image.height == 200)
    }

    @Test
    fun testStudioTooltipCustomContentRenders() {
        val scene = ImageComposeScene(
            width = 500,
            height = 150,
            density = Density(1f)
        )

        scene.setContent {
            AntigravityTheme(themeMode = "dark") {
                StudioTooltip(
                    tooltip = {
                        Text("自定义富文本提示：包含额外说明")
                    }
                ) {
                    Text("Hover Me")
                }
            }
        }

        val image = scene.render()
        assertTrue(image.width == 500 && image.height == 150)
    }

    @Test
    fun testStudioTooltipDisabledOrNull() {
        val scene = ImageComposeScene(
            width = 300,
            height = 100,
            density = Density(1f)
        )

        scene.setContent {
            AntigravityTheme {
                StudioTooltip(
                    text = null,
                    enabled = false
                ) {
                    Text("Disabled Tooltip")
                }
            }
        }

        val image = scene.render()
        assertTrue(image.width == 300 && image.height == 100)
    }
}
