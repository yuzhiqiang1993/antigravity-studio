package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.layout.padding
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.unit.dp
import androidx.compose.ui.use
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import java.awt.image.BufferedImage
import java.io.ByteArrayInputStream
import java.io.File
import javax.imageio.ImageIO
import kotlin.math.abs
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class AccountMarqueeHoverRenderingTest {
    @Test
    fun hoverCannotStartOrStopMarquee() {
        val account = AccountInfo("hover", AccountProfile("hover@example.invalid"), OAuthTokens("", "", System.currentTimeMillis() / 1000 + 3600))
        for (active in listOf(false, true)) {
            for (theme in listOf("light", "dark")) {
                var bounds = Rect.Zero
                ImageComposeScene(440, 460) {
                    CompositionLocalProvider(LocalDesktopPlatform provides remember { FakeDesktopPlatform() }, LocalStrings provides StringsEn) {
                        AntigravityTheme(themeMode = theme) {
                            StudioAccountCard(account, null, AccountCardState(isActivelyServing = active), AccountCardActions({}, {}, {}, {}),
                                Modifier.padding(16.dp).onGloballyPositioned { bounds = it.boundsInRoot() })
                        }
                    }
                }.use { scene ->
                    var timeMs = 0L
                    fun capture(targetMs: Long, name: String): BufferedImage {
                        while (timeMs < targetMs) {
                            scene.render(timeMs * 1_000_000).close()
                            timeMs += 16
                        }
                        val bytes = scene.render(timeMs * 1_000_000).use { requireNotNull(it.encodeToData()).bytes }
                        File("build/reports/marquee-hover/$theme-$active-$name.png").apply { parentFile.mkdirs(); writeBytes(bytes) }
                        return ImageIO.read(ByteArrayInputStream(bytes))
                    }
                    val before = capture(800, "before")
                    val beforeNext = capture(1200, "before-next")
                    scene.sendPointerEvent(PointerEventType.Move, Offset(80f, 60f))
                    val hovered = capture(1800, "hovered")
                    val hoveredNext = capture(2200, "hovered-next")
                    scene.sendPointerEvent(PointerEventType.Move, Offset(435f, 455f))
                    val after = capture(2800, "after")
                    val afterNext = capture(3200, "after-next")
                    for ((stage, images) in listOf("before" to (before to beforeNext), "hovered" to (hovered to hoveredNext), "after" to (after to afterNext))) {
                        val changed = borderChanges(images.first, images.second, bounds)
                        println("$theme active=$active $stage changed=$changed")
                        assertTrue(if (active) changed > 20 else changed == 0, "$theme active=$active $stage: moving border pixels=$changed")
                    }
                }
            }
        }
    }

    @Test
    fun reducedMotionAndHiddenWindowStopRepeatingPixelsAndResume() {
        var policy by androidx.compose.runtime.mutableStateOf(com.yuzhiqiang.antigravity.ui.animation.StudioMotionPolicy())
        val account = AccountInfo("motion", AccountProfile("motion@example.invalid"), OAuthTokens("", "", 9999999999L))
        ImageComposeScene(440, 460) {
            CompositionLocalProvider(
                LocalDesktopPlatform provides remember { FakeDesktopPlatform() },
                LocalStrings provides StringsEn,
                com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion provides policy
            ) {
                AntigravityTheme(themeMode = "dark") {
                    StudioAccountCard(account, null, AccountCardState(isActivelyServing = true),
                        AccountCardActions({}, {}, {}, {}), Modifier.padding(16.dp))
                }
            }
        }.use { scene ->
            var time = 0L
            fun frame(name: String): ByteArray {
                repeat(40) {
                    androidx.compose.runtime.snapshots.Snapshot.sendApplyNotifications()
                    scene.render(time * 1_000_000).close()
                    time += 16
                }
                val bytes = scene.render(time * 1_000_000).use { requireNotNull(it.encodeToData()).bytes }
                File("build/reports/studio-motion/card-$name.png").apply { parentFile.mkdirs(); writeBytes(bytes) }
                return bytes
            }
            kotlin.test.assertFalse(frame("active-1").contentEquals(frame("active-2")))
            policy = policy.copy(reduceMotion = true)
            kotlin.test.assertTrue(frame("reduced-1").contentEquals(frame("reduced-2")))
            policy = policy.copy(reduceMotion = false, windowVisible = false)
            kotlin.test.assertTrue(frame("hidden-1").contentEquals(frame("hidden-2")))
            policy = policy.copy(windowVisible = true)
            kotlin.test.assertFalse(frame("resumed-1").contentEquals(frame("resumed-2")))
        }
    }

    private fun borderChanges(first: BufferedImage, second: BufferedImage, bounds: Rect): Int {
        var changed = 0
        val left = bounds.left.toInt()
        val right = bounds.right.toInt() - 1
        val top = bounds.top.toInt()
        val bottom = bounds.bottom.toInt() - 1
        for (y in (top - 3).coerceAtLeast(0)..(bottom + 3).coerceAtMost(first.height - 1)) {
            for (x in (left - 3).coerceAtLeast(0)..(right + 3).coerceAtMost(first.width - 1)) {
                if (x > left + 4 && x < right - 4 && y > top + 4 && y < bottom - 4) continue
                val a = first.getRGB(x, y)
                val b = second.getRGB(x, y)
                if ((0..2).sumOf { channel -> abs((a shr (channel * 8) and 255) - (b shr (channel * 8) and 255)) } > 90) changed++
            }
        }
        return changed
    }
}
