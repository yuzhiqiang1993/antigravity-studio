package com.yuzhiqiang.antigravity.ui.animation

import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.runtime.snapshots.Snapshot
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.PointerButtons
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.dp
import androidx.compose.ui.use
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import java.io.ByteArrayInputStream
import java.io.File
import javax.imageio.ImageIO
import kotlin.test.*

@OptIn(ExperimentalComposeUiApi::class)
class StudioMotionInteractionTest {
    @Test
    fun buttonsShareHoverAndPressEventsAndKeepLoadingWidth() {
        for (variant in 0..5) {
            var loading by mutableStateOf(false)
            var enabled by mutableStateOf(true)
            var width = 0
            var clicks = 0
            ImageComposeScene(260, 90) {
                AntigravityTheme(themeMode = "light") {
                    Box(Modifier.padding(16.dp)) {
                        val modifier = Modifier.onSizeChanged { width = it.width }
                        val icon = if (variant >= 3) androidx.compose.material.icons.Icons.Outlined.Refresh else null
                        when (variant % 3) {
                            0 -> StudioButton("Refresh quota", { clicks++ }, modifier, icon = icon, isLoading = loading, enabled = enabled)
                            1 -> StudioTonalButton("Refresh quota", { clicks++ }, modifier, icon = icon, isLoading = loading, enabled = enabled)
                            else -> StudioOutlinedButton("Refresh quota", { clicks++ }, modifier, icon = icon, isLoading = loading, enabled = enabled)
                        }
                    }
                }
            }.use { scene ->
                var time = 0L
                fun capture(name: String): IntArray {
                    repeat(20) { scene.render(time * 1_000_000).close(); time += 16 }
                    val bytes = scene.render(time * 1_000_000).use { requireNotNull(it.encodeToData()).bytes }
                    File("build/reports/studio-motion/button-$variant-$name.png").apply { parentFile.mkdirs(); writeBytes(bytes) }
                    val image = ImageIO.read(ByteArrayInputStream(bytes))
                    return image.getRGB(20, 20, 80, 22, null, 0, 80)
                }
                val resting = capture("resting")
                val restingWidth = width
                scene.sendPointerEvent(PointerEventType.Move, Offset(65f, 30f))
                val hovered = capture("hovered")
                assertFalse(resting.contentEquals(hovered), "Variant $variant must respond to hover")
                scene.sendPointerEvent(PointerEventType.Press, Offset(65f, 30f), buttons = PointerButtons(isPrimaryPressed = true))
                val pressed = capture("pressed")
                assertFalse(hovered.contentEquals(pressed), "Variant $variant must respond to press")
                scene.sendPointerEvent(PointerEventType.Release, Offset(65f, 30f))
                capture("released")
                assertEquals(1, clicks)
                loading = true
                Snapshot.sendApplyNotifications()
                capture("loading")
                assertEquals(restingWidth, width)
                scene.sendPointerEvent(PointerEventType.Press, Offset(65f, 30f), buttons = PointerButtons(isPrimaryPressed = true))
                scene.sendPointerEvent(PointerEventType.Release, Offset(65f, 30f))
                capture("loading-click")
                assertEquals(1, clicks, "Loading must not submit again")
                loading = false
                enabled = false
                Snapshot.sendApplyNotifications()
                capture("disabled")
                scene.sendPointerEvent(PointerEventType.Press, Offset(65f, 30f), buttons = PointerButtons(isPrimaryPressed = true))
                scene.sendPointerEvent(PointerEventType.Release, Offset(65f, 30f))
                capture("disabled-click")
                assertEquals(1, clicks)
            }
        }
    }

    @Test
    fun closingDialogRetainsContentUntilExitAndCanReopen() {
        for (reduced in listOf(false, true)) {
            var value by mutableStateOf<String?>("first")
            var mounted = false
            var displayed = ""
            var clicks = 0
            ImageComposeScene(260, 90) {
                CompositionLocalProvider(LocalStudioMotion provides StudioMotionPolicy(reduceMotion = reduced)) {
                    StudioDialogHost(value) { payload ->
                        StudioDialogContent {
                            DisposableEffect(Unit) { mounted = true; onDispose { mounted = false } }
                            displayed = payload
                            StudioButton(payload, { clicks++ })
                        }
                    }
                }
            }.use { scene ->
                var time = 0L
                fun frames(count: Int) = repeat(count) { Snapshot.sendApplyNotifications(); scene.render(time * 1_000_000).close(); time += 16 }
                frames(30)
                assertTrue(mounted)
                value = null
                frames(2)
                if (!reduced) assertTrue(mounted, "Exit keeps the last payload mounted")
                scene.sendPointerEvent(PointerEventType.Press, Offset(20f, 15f), buttons = PointerButtons(isPrimaryPressed = true))
                scene.sendPointerEvent(PointerEventType.Release, Offset(20f, 15f))
                frames(2)
                assertEquals(0, clicks, "Closing content must not handle input")
                value = "second"
                frames(30)
                assertTrue(mounted)
                assertEquals("second", displayed)
                value = null
                frames(30)
                assertFalse(mounted)
            }
        }
    }

    @Test
    fun rapidPageChangesDisposeOldPagesAndSameKeyUpdatesKeepState() {
        var target by mutableStateOf(0 to "first")
        val mounted = mutableSetOf<Int>()
        var mounts = 0
        ImageComposeScene(260, 90) {
            StudioPageTransition(target, contentKey = { it.first }, order = { it.first }) { page ->
                DisposableEffect(page.first) {
                    mounts++
                    mounted.add(page.first)
                    onDispose { mounted.remove(page.first) }
                }
                Text(page.second)
            }
        }.use { scene ->
            var time = 0L
            fun frames(count: Int) = repeat(count) { Snapshot.sendApplyNotifications(); scene.render(time * 1_000_000).close(); time += 16 }
            frames(30)
            target = 0 to "live update"
            frames(30)
            assertEquals(1, mounts, "Same-key data must not remount content")
            for (page in 1..5) { target = page to "page $page"; frames(3) }
            frames(90)
            assertEquals(setOf(5), mounted)
        }
    }

    @Test
    fun reducedMotionSnapsDataAndDisablingItResumesFromCurrentValue() {
        var target by mutableStateOf(20)
        var reduced by mutableStateOf(true)
        var value = 0f
        ImageComposeScene(100, 100) {
            CompositionLocalProvider(LocalStudioMotion provides StudioMotionPolicy(reduceMotion = reduced)) {
                value = rememberAnimatedQuotaProgress(target).value
            }
        }.use { scene ->
            var time = 0L
            fun frames(count: Int) = repeat(count) { Snapshot.sendApplyNotifications(); scene.render(time * 1_000_000).close(); time += 16 }
            frames(3)
            target = 90
            frames(3)
            assertEquals(0.9f, value, 0.001f)
            reduced = false
            frames(3)
            assertEquals(0.9f, value, 0.001f)
            target = 10
            frames(4)
            assertTrue(value in 0.1f..0.9f)
            reduced = true
            frames(3)
            assertEquals(0.1f, value, 0.001f)
        }
    }
}
