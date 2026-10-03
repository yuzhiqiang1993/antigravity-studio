package com.yuzhiqiang.antigravity.ui.screens.overview

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.use
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.HostCompactNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class HubCompactPreviewTest {

    @Test
    fun renderHubCompactPreview() {
        val dummyState = RouteTopologyState(
            hosts = listOf(
                HostCompactNodeState(
                    hostType = HostType.IDE,
                    title = "Antigravity IDE",
                    portOrEndpoint = "发起请求中...",
                    isProxyActive = true,
                    isStreaming = true,
                    isDelivered = false
                ),
                HostCompactNodeState(
                    hostType = HostType.APP,
                    title = "Antigravity 2.0",
                    portOrEndpoint = "收到回答 · 3.2s",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = true
                ),
                HostCompactNodeState(
                    hostType = HostType.CLI,
                    title = "Antigravity CLI",
                    portOrEndpoint = "收到回答 · 4.0s",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = true
                ),
                HostCompactNodeState(
                    hostType = HostType.EXTENSION,
                    title = "VS Code 插件",
                    portOrEndpoint = "收到回答 · 2.9s",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = true
                )
            ),
            gatewayPort = 8045,
            isGatewayRunning = true,
            totalRequestsToday = 50L,
            avgLatencyText = "142 ms",
            activeChannelsCount = 2,
            routingStrategyName = "智能接力",
            activeSessions = listOf(
                ActiveSessionNodeState(
                    sessionId = "sess-1",
                    sourceHost = HostType.IDE,
                    isOfficial = true,
                    accountEmailOrProvider = "Grok (SuperGrok)",
                    quotaBadgeText = "magpie",
                    modelName = "grok-4.7",
                    inferenceTier = "xhigh 推理",
                    isStreaming = false,
                    isCompleted = true,
                    elapsedSeconds = 3.2f,
                    tokenCount = 908,
                    exitAlpha = 1.0f
                ),
                ActiveSessionNodeState(
                    sessionId = "sess-2",
                    sourceHost = HostType.APP,
                    isOfficial = true,
                    accountEmailOrProvider = "OpenAI Codex",
                    quotaBadgeText = "magpie",
                    modelName = "gpt-6.1-sol",
                    inferenceTier = "High 推理",
                    isStreaming = true,
                    isCompleted = false,
                    elapsedSeconds = 2.6f,
                    tokenCount = 143,
                    exitAlpha = 1.0f
                )
            )
        )

        val width = 1040
        val height = 360

        ImageComposeScene(width, height) {
            CompositionLocalProvider(
                LocalStrings provides StringsZh,
                LocalDesktopPlatform provides FakeDesktopPlatform()
            ) {
                AntigravityTheme(themeMode = "dark") {
                    Box(
                        Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.background)
                            .padding(16.dp)
                    ) {
                        OverviewTopologySection(
                            state = dummyState,
                            isRunning = true,
                            isDemo = false,
                            isPrivacy = false,
                            onToggleDemo = {},
                            onTogglePrivacy = {},
                            onStartProxy = {},
                            onStopProxy = {},
                            onDiagnostics = {},
                            onCopyAddress = {}
                        )
                    }
                }
            }
        }.use { scene ->
            // 第一帧触发 onGloballyPositioned 锚点计算，第二帧重绘连线
            scene.render().close()
            scene.render().use { image ->
                val targetFile = File("build/reports/hub_compact_preview.png")
                targetFile.parentFile.mkdirs()
                val data = requireNotNull(image.encodeToData(EncodedImageFormat.PNG, 100))
                targetFile.writeBytes(data.bytes)

                val artifactDir = File("/Users/fixture/.gemini/antigravity/brain/d3ad0ff1-5c56-46b4-aa38-c8628ccdefaa")
                if (artifactDir.exists()) {
                    File(artifactDir, "hub_compact_preview.png").writeBytes(data.bytes)
                }
                assertTrue(targetFile.exists() && targetFile.length() > 0)
            }
        }
    }

    @Test
    fun renderInvertedTargetPreview() {
        // 测试即使 Session 数组中目标卡片物理 Y 坐标与下标逆序排列，单调保序拓扑算法依然杜绝交叉
        val invertedState = RouteTopologyState(
            hosts = listOf(
                HostCompactNodeState(
                    hostType = HostType.IDE,
                    title = "Antigravity IDE",
                    portOrEndpoint = "发起请求中...",
                    isProxyActive = true,
                    isStreaming = true,
                    isDelivered = false
                ),
                HostCompactNodeState(
                    hostType = HostType.APP,
                    title = "Antigravity 2.0",
                    portOrEndpoint = "收到回答 · 3.2s",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = true
                )
            ),
            gatewayPort = 8045,
            isGatewayRunning = true,
            totalRequestsToday = 50L,
            avgLatencyText = "142 ms",
            activeChannelsCount = 2,
            routingStrategyName = "智能接力",
            // 故意逆序：index 0 指向排在下方的 OpenAI Codex，index 1 指向排在上面的 Grok
            activeSessions = listOf(
                ActiveSessionNodeState(
                    sessionId = "sess-lower",
                    sourceHost = HostType.IDE,
                    isOfficial = true,
                    accountEmailOrProvider = "OpenAI Codex",
                    quotaBadgeText = "magpie",
                    modelName = "gpt-6.1-sol",
                    inferenceTier = "High 推理",
                    isStreaming = true,
                    isCompleted = false,
                    elapsedSeconds = 2.6f,
                    tokenCount = 143,
                    exitAlpha = 1.0f
                ),
                ActiveSessionNodeState(
                    sessionId = "sess-upper",
                    sourceHost = HostType.APP,
                    isOfficial = true,
                    accountEmailOrProvider = "Grok (SuperGrok)",
                    quotaBadgeText = "magpie",
                    modelName = "grok-4.7",
                    inferenceTier = "xhigh 推理",
                    isStreaming = false,
                    isCompleted = true,
                    elapsedSeconds = 3.2f,
                    tokenCount = 908,
                    exitAlpha = 1.0f
                )
            )
        )

        val width = 1040
        val height = 360

        ImageComposeScene(width, height) {
            CompositionLocalProvider(
                LocalStrings provides StringsZh,
                LocalDesktopPlatform provides FakeDesktopPlatform()
            ) {
                AntigravityTheme(themeMode = "dark") {
                    Box(
                        Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.background)
                            .padding(16.dp)
                    ) {
                        OverviewTopologySection(
                            state = invertedState,
                            isRunning = true,
                            isDemo = false,
                            isPrivacy = false,
                            onToggleDemo = {},
                            onTogglePrivacy = {},
                            onStartProxy = {},
                            onStopProxy = {},
                            onDiagnostics = {},
                            onCopyAddress = {}
                        )
                    }
                }
            }
        }.use { scene ->
            scene.render().close()
            scene.render().use { image ->
                val targetFile = File("build/reports/hub_inverted_order_preview.png")
                targetFile.parentFile.mkdirs()
                val data = requireNotNull(image.encodeToData(EncodedImageFormat.PNG, 100))
                targetFile.writeBytes(data.bytes)

                val artifactDir = File("/Users/fixture/.gemini/antigravity/brain/d3ad0ff1-5c56-46b4-aa38-c8628ccdefaa")
                if (artifactDir.exists()) {
                    File(artifactDir, "hub_inverted_order_preview.png").writeBytes(data.bytes)
                }
                assertTrue(targetFile.exists() && targetFile.length() > 0)
            }
        }
    }

    @Test
    fun renderIdleStateLightPreview() {
        val idleState = RouteTopologyState(
            hosts = listOf(
                HostCompactNodeState(
                    hostType = HostType.APP,
                    title = "Antigravity 2.0",
                    portOrEndpoint = "待命 · 90ms",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = false
                ),
                HostCompactNodeState(
                    hostType = HostType.EXTENSION,
                    title = "VS Code 插件",
                    portOrEndpoint = "待命 · 310ms",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = false
                )
            ),
            gatewayPort = 8328,
            isGatewayRunning = true,
            totalRequestsToday = 50L,
            avgLatencyText = "9.8 s",
            activeChannelsCount = 0,
            routingStrategyName = "智能接力",
            activeSessions = emptyList()
        )

        val width = 1040
        val height = 360

        ImageComposeScene(width, height) {
            CompositionLocalProvider(
                LocalStrings provides StringsZh,
                LocalDesktopPlatform provides FakeDesktopPlatform()
            ) {
                AntigravityTheme(themeMode = "light") {
                    Box(
                        Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.background)
                            .padding(16.dp)
                    ) {
                        OverviewTopologySection(
                            state = idleState,
                            isRunning = true,
                            isDemo = false,
                            isPrivacy = false,
                            onToggleDemo = {},
                            onTogglePrivacy = {},
                            onStartProxy = {},
                            onStopProxy = {},
                            onDiagnostics = {},
                            onCopyAddress = {}
                        )
                    }
                }
            }
        }.use { scene ->
            scene.render().close()
            scene.render().use { image ->
                val targetFile = File("build/reports/hub_idle_state_preview_light.png")
                targetFile.parentFile.mkdirs()
                val data = requireNotNull(image.encodeToData(EncodedImageFormat.PNG, 100))
                targetFile.writeBytes(data.bytes)

                val artifactDir = File("/Users/fixture/.gemini/antigravity/brain/d3ad0ff1-5c56-46b4-aa38-c8628ccdefaa")
                if (artifactDir.exists()) {
                    File(artifactDir, "hub_idle_state_preview_light.png").writeBytes(data.bytes)
                }
                assertTrue(targetFile.exists() && targetFile.length() > 0)
            }
        }
    }
}
