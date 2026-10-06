package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.ui.graphics.Color
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class HostTopologyColorsTest {

    @Test
    fun testHostBrandColorsDistinctAcrossAllHosts() {
        val darkColors = HostType.entries.map { host ->
            host to StudioThemeColors.hostBrandColor(host, isDark = true)
        }.toMap()

        val lightColors = HostType.entries.map { host ->
            host to StudioThemeColors.hostBrandColor(host, isDark = false)
        }.toMap()

        // 1. 深色模式下四大宿主色彩全两两互斥
        val darkUniqueColors = darkColors.values.toSet()
        assertEquals(HostType.entries.size, darkUniqueColors.size, "深色模式下各宿主品牌色必须严格两两不同")

        // 2. 浅色模式下四大宿主色彩全两两互斥
        val lightUniqueColors = lightColors.values.toSet()
        assertEquals(HostType.entries.size, lightUniqueColors.size, "浅色模式下各宿主品牌色必须严格两两不同")

        // 3. 校验四大宿主在明暗模式下的具体色相语义
        // APP -> 经典科技蓝 (Blue)
        assertEquals(Color(0xFF60A5FA), darkColors[HostType.APP])
        assertEquals(Color(0xFF2563EB), lightColors[HostType.APP])

        // EXTENSION -> 炫彩亮紫 (Purple/Violet)
        assertEquals(Color(0xFFA855F7), darkColors[HostType.EXTENSION])
        assertEquals(Color(0xFF7C3AED), lightColors[HostType.EXTENSION])

        // CLI -> 极客终端绿 (Emerald)
        assertEquals(Color(0xFF34D399), darkColors[HostType.CLI])
        assertEquals(Color(0xFF059669), lightColors[HostType.CLI])

        // IDE -> 活力暖橙 (Orange)
        assertEquals(Color(0xFFFB923C), darkColors[HostType.IDE])
        assertEquals(Color(0xFFEA580C), lightColors[HostType.IDE])

        // 4. 深色与浅色模式必须具备针对背景明暗的对比度区分
        HostType.entries.forEach { host ->
            assertNotEquals(darkColors[host], lightColors[host], "宿主 $host 的深浅色模式色号必须针对明暗背景专门调优")
        }
    }

    @Test
    fun testHostTopologyColorsAllHostsDistinctPipesAndComets() {
        listOf(true, false).forEach { isDark ->
            val hostConfigs = HostType.entries.associateWith { host ->
                StudioThemeColors.hostTopologyColors(host, isDark)
            }

            // 发流穿透期光缆两两互斥
            val forwardPipes = hostConfigs.values.map { it.forwardPipe }.toSet()
            assertEquals(HostType.entries.size, forwardPipes.size, "发流光缆颜色必须区分不同宿主 (isDark=$isDark)")

            // 响应回传期光缆两两互斥
            val returnPipes = hostConfigs.values.map { it.returnPipe }.toSet()
            assertEquals(HostType.entries.size, returnPipes.size, "回传光缆颜色必须区分不同宿主 (isDark=$isDark)")

            // 发流流光球粒子颜色两两互斥
            val forwardBalls = hostConfigs.values.map { it.forwardBall }.toSet()
            assertEquals(HostType.entries.size, forwardBalls.size, "发流流光球颜色必须区分不同宿主 (isDark=$isDark)")

            // 响应回传流光球粒子两两互斥
            val returnBalls = hostConfigs.values.map { it.returnBall }.toSet()
            assertEquals(HostType.entries.size, returnBalls.size, "回传流光球颜色必须区分不同宿主 (isDark=$isDark)")

            // 待机虚线颜色两两互斥
            val passiveDashes = hostConfigs.values.map { it.passiveDash }.toSet()
            assertEquals(HostType.entries.size, passiveDashes.size, "待机虚线颜色必须区分不同宿主 (isDark=$isDark)")

            // 各宿主内部：发流期与回传响应期具备明确的因果状态演变区分
            hostConfigs.forEach { (host, config) ->
                assertNotEquals(
                    config.forwardPipe,
                    config.returnPipe,
                    "宿主 $host 的发流光缆与回传光缆需有辨识度极佳的科技光泽演变 (isDark=$isDark)"
                )
                assertTrue(config.forwardPipe.alpha > 0f)
                assertTrue(config.returnPipe.alpha > 0f)
                assertTrue(config.passiveDash.alpha > 0f)
            }
        }
    }

    @Test
    fun testHostTopologyColorsNullFallbackSafety() {
        // null 宿主降级安全保障，不抛异常并回退到合法配色
        val darkFallback = StudioThemeColors.hostTopologyColors(null, isDark = true)
        val lightFallback = StudioThemeColors.hostTopologyColors(null, isDark = false)

        assertNotNull(darkFallback)
        assertNotNull(lightFallback)
        assertTrue(darkFallback.forwardPipe.alpha > 0f)
        assertTrue(lightFallback.forwardPipe.alpha > 0f)
    }

    @Test
    fun testHostReturnColorsPreserveHostIdentityAndNotDefaultToGreen() {
        listOf(true, false).forEach { isDark ->
            val appColors = StudioThemeColors.hostTopologyColors(HostType.APP, isDark)
            val extColors = StudioThemeColors.hostTopologyColors(HostType.EXTENSION, isDark)
            val cliColors = StudioThemeColors.hostTopologyColors(HostType.CLI, isDark)
            val ideColors = StudioThemeColors.hostTopologyColors(HostType.IDE, isDark)

            // 唯独 CLI 的回传色属于 Emerald/Green 系 (G > R 且 G > B)
            assertTrue(cliColors.returnPipe.green > cliColors.returnPipe.red, "CLI 回传色应属于绿色系")
            assertTrue(cliColors.returnPipe.green > cliColors.returnPipe.blue, "CLI 回传色应属于绿色系")

            // 非 CLI 宿主严禁被通用绿色劫持：
            // APP (Blue): 科技蓝系 (B > G 且 B > R)
            assertTrue(appColors.returnPipe.blue > appColors.returnPipe.green, "APP 回传色应保持科技蓝系，不可为绿色")

            // EXTENSION (Purple): 紫色系 (R > G 且 B > G)
            assertTrue(extColors.returnPipe.red > extColors.returnPipe.green, "EXTENSION 回传色红通道高于绿通道")
            assertTrue(extColors.returnPipe.blue > extColors.returnPipe.green, "EXTENSION 回传色蓝通道高于绿通道")

            // IDE (Orange): 活力暖橙系 (R > G 且 G > B)
            assertTrue(ideColors.returnPipe.red > ideColors.returnPipe.green, "IDE 回传色红通道高于绿通道")
            assertTrue(ideColors.returnPipe.green > ideColors.returnPipe.blue, "IDE 回传色绿通道高于蓝通道")

            // 各宿主的回传球粒子必须严格继承该宿主专属色
            assertEquals(appColors.returnPipe, appColors.returnBall)
            assertEquals(extColors.returnPipe, extColors.returnBall)
            assertEquals(cliColors.returnPipe, cliColors.returnBall)
            assertEquals(ideColors.returnPipe, ideColors.returnBall)
        }
    }

    @Test
    fun testLightModeHighContrastAgainstWhiteCanvas() {
        // 浅色模式下光缆与粒子必须在纯白画布 (RGB 1, 1, 1) 下具有足够色深与对比，严禁泛白看不清
        HostType.entries.forEach { host ->
            val colors = StudioThemeColors.hostTopologyColors(host, isDark = false)
            // 校验主管道颜色：在白色底色下，RGB 平均亮度不可高于 0.65，确保线条深邃可辨
            val avgLuminance = (colors.forwardPipe.red + colors.forwardPipe.green + colors.forwardPipe.blue) / 3f
            assertTrue(avgLuminance < 0.65f, "宿主 $host 浅色模式发流主管道颜色需保证充足对比度")

            val avgReturnLuminance = (colors.returnPipe.red + colors.returnPipe.green + colors.returnPipe.blue) / 3f
            assertTrue(avgReturnLuminance < 0.65f, "宿主 $host 浅色模式回传主管道颜色需保证充足对比度")
        }
    }
}
