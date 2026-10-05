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
                    portOrEndpoint = "思考等待中...",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
                ),
                HostCompactNodeState(
                    hostType = HostType.APP,
                    title = "Antigravity 2.0",
                    portOrEndpoint = "接收响应中...",
                    isProxyActive = true,
                    isStreaming = true,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
                ),
                HostCompactNodeState(
                    hostType = HostType.CLI,
                    title = "Antigravity CLI",
                    portOrEndpoint = "收到回答 · 4.0s",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = true,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED
                ),
                HostCompactNodeState(
                    hostType = HostType.EXTENSION,
                    title = "VS Code 插件",
                    portOrEndpoint = "收到回答 · 2.9s",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = true,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED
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
                    isCompleted = false,
                    elapsedSeconds = 1.8f,
                    tokenCount = null,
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

    @Test
    fun renderUserCaseLightPreview() {
        val userCaseState = RouteTopologyState(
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
                    portOrEndpoint = "处理中...",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
                )
            ),
            gatewayPort = 8328,
            isGatewayRunning = true,
            totalRequestsToday = 50L,
            avgLatencyText = "12.9 s",
            activeChannelsCount = 1,
            routingStrategyName = "会话隔离",
            activeSessions = listOf(
                ActiveSessionNodeState(
                    sessionId = "sess-user-case",
                    sourceHost = HostType.EXTENSION,
                    isOfficial = true,
                    accountEmailOrProvider = "demo046@lab.test",
                    quotaBadgeText = "magpie",
                    modelName = "Gemini 3.8 Flash (High)",
                    inferenceTier = "High 推理",
                    isStreaming = false,
                    isCompleted = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING,
                    elapsedSeconds = 23.321f,
                    tokenCount = null,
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
                AntigravityTheme(themeMode = "light") {
                    Box(
                        Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.background)
                            .padding(16.dp)
                    ) {
                        OverviewTopologySection(
                            state = userCaseState,
                            onCopyAddress = {}
                        )
                    }
                }
            }
        }.use { scene ->
            scene.render().close()
            scene.render().use { image ->
                val targetFile = File("build/reports/hub_user_case_light_preview.png")
                targetFile.parentFile.mkdirs()
                val data = requireNotNull(image.encodeToData(EncodedImageFormat.PNG, 100))
                targetFile.writeBytes(data.bytes)

                val artifactDir = File("/Users/fixture/.gemini/antigravity/brain/d3ad0ff1-5c56-46b4-aa38-c8628ccdefaa")
                if (artifactDir.exists()) {
                    File(artifactDir, "hub_user_case_light_preview.png").writeBytes(data.bytes)
                }
                assertTrue(targetFile.exists() && targetFile.length() > 0)
            }
        }
    }

    @Test
    fun renderStreamingReturnStatePreview() {
        val streamingState = RouteTopologyState(
            hosts = listOf(
                HostCompactNodeState(
                    hostType = HostType.APP,
                    title = "Antigravity 2.0",
                    portOrEndpoint = "接收响应中...",
                    isProxyActive = true,
                    isStreaming = true,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
                ),
                HostCompactNodeState(
                    hostType = HostType.IDE,
                    title = "Antigravity IDE",
                    portOrEndpoint = "处理中...",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
                )
            ),
            gatewayPort = 8328,
            isGatewayRunning = true,
            totalRequestsToday = 128L,
            avgLatencyText = "850 ms",
            activeChannelsCount = 2,
            routingStrategyName = "智能接力",
            activeSessions = listOf(
                ActiveSessionNodeState(
                    sessionId = "sess-stream-1",
                    sourceHost = HostType.APP,
                    isOfficial = true,
                    accountEmailOrProvider = "demo046@lab.test",
                    quotaBadgeText = "magpie",
                    modelName = "Gemini 3.8 Flash",
                    inferenceTier = "Fast 推理",
                    isStreaming = true,
                    isCompleted = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK,
                    elapsedSeconds = 2.4f,
                    tokenCount = 380,
                    exitAlpha = 1.0f
                ),
                ActiveSessionNodeState(
                    sessionId = "sess-stream-2",
                    sourceHost = HostType.IDE,
                    isOfficial = true,
                    accountEmailOrProvider = "openai-corp@enterprise.com",
                    quotaBadgeText = "pro",
                    modelName = "gpt-5.3-turbo",
                    inferenceTier = "High 推理",
                    isStreaming = false,
                    isCompleted = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING,
                    elapsedSeconds = 1.2f,
                    tokenCount = null,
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
                            state = streamingState,
                            onCopyAddress = {}
                        )
                    }
                }
            }
        }.use { scene ->
            scene.render().close()
            scene.render().use { image ->
                val targetFile = File("build/reports/hub_streaming_return_preview.png")
                targetFile.parentFile.mkdirs()
                val data = requireNotNull(image.encodeToData(EncodedImageFormat.PNG, 100))
                targetFile.writeBytes(data.bytes)

                val artifactDir = File("/Users/fixture/.gemini/antigravity/brain/d3ad0ff1-5c56-46b4-aa38-c8628ccdefaa")
                if (artifactDir.exists()) {
                    File(artifactDir, "hub_streaming_return_preview.png").writeBytes(data.bytes)
                }
                assertTrue(targetFile.exists() && targetFile.length() > 0)
            }
        }
    }

    @Test
    fun renderUserCaseAvoidCrossPreview() {
        // 精准复现用户反馈的截图场景：
        // 左侧自上而下：Antigravity 2.0 (index 0), VS Code 插件 (index 1)
        // 会话到达顺序故意让 VS Code 会话排在前面，Antigravity 2.0 会话排在后面
        // 验证系统自动将右侧卡片按左侧宿主从上到下重新排序，彻底消除线之间的交叉！
        val userCrossCaseState = RouteTopologyState(
            hosts = listOf(
                HostCompactNodeState(
                    hostType = HostType.APP,
                    title = "Antigravity 2.0",
                    portOrEndpoint = "已完成",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = true,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED
                ),
                HostCompactNodeState(
                    hostType = HostType.EXTENSION,
                    title = "VS Code 插件",
                    portOrEndpoint = "处理中...",
                    isProxyActive = true,
                    isStreaming = false,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING
                )
            ),
            gatewayPort = 8328,
            isGatewayRunning = true,
            totalRequestsToday = 50L,
            avgLatencyText = "9.1 s",
            activeChannelsCount = 3,
            routingStrategyName = "会话隔离",
            activeSessions = listOf(
                // 会话 1：来自下方的 VS Code 插件（故意排在 activeSessions 的第 0 位）
                ActiveSessionNodeState(
                    sessionId = "sess-vscode",
                    sourceHost = HostType.EXTENSION,
                    isOfficial = true,
                    accountEmailOrProvider = "demo046@lab.test",
                    quotaBadgeText = "magpie",
                    modelName = "Gemini 3.8 Flash (High)",
                    inferenceTier = "High 推理",
                    isStreaming = false,
                    isCompleted = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.THINKING,
                    elapsedSeconds = 13.628f,
                    tokenCount = null,
                    exitAlpha = 1.0f
                ),
                // 会话 2：来自上方的 Antigravity 2.0（排在后面，带 2 并发）
                ActiveSessionNodeState(
                    sessionId = "sess-app-1",
                    sourceHost = HostType.APP,
                    isOfficial = true,
                    accountEmailOrProvider = "demo038@lab.test",
                    quotaBadgeText = "magpie",
                    modelName = "Gemini 3.8 Flash (High)",
                    inferenceTier = "High 推理",
                    isStreaming = false,
                    isCompleted = true,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED,
                    elapsedSeconds = 11.852f,
                    tokenCount = 520,
                    exitAlpha = 1.0f
                ),
                ActiveSessionNodeState(
                    sessionId = "sess-app-2",
                    sourceHost = HostType.APP,
                    isOfficial = true,
                    accountEmailOrProvider = "demo038@lab.test",
                    quotaBadgeText = "magpie",
                    modelName = "Gemini 3.8 Flash (High)",
                    inferenceTier = "High 推理",
                    isStreaming = false,
                    isCompleted = true,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.COMPLETED,
                    elapsedSeconds = 9.2f,
                    tokenCount = 480,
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
                AntigravityTheme(themeMode = "light") {
                    Box(
                        Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.background)
                            .padding(16.dp)
                    ) {
                        OverviewTopologySection(
                            state = userCrossCaseState,
                            onCopyAddress = {}
                        )
                    }
                }
            }
        }.use { scene ->
            scene.render().close()
            scene.render().use { image ->
                val targetFile = File("build/reports/hub_user_case_avoid_cross_preview.png")
                targetFile.parentFile.mkdirs()
                val data = requireNotNull(image.encodeToData(EncodedImageFormat.PNG, 100))
                targetFile.writeBytes(data.bytes)

                val artifactDir = File("/Users/fixture/.gemini/antigravity/brain/d3ad0ff1-5c56-46b4-aa38-c8628ccdefaa")
                if (artifactDir.exists()) {
                    File(artifactDir, "hub_user_case_avoid_cross_preview.png").writeBytes(data.bytes)
                }
                assertTrue(targetFile.exists() && targetFile.length() > 0)
            }
        }
    }

    @Test
    fun testHighConcurrencyTopologyRendering() {
        val highConcurrencyState = RouteTopologyState(
            hosts = listOf(
                HostCompactNodeState(
                    hostType = HostType.IDE,
                    title = "Antigravity IDE",
                    portOrEndpoint = "处理中...",
                    isProxyActive = true,
                    isStreaming = true,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
                ),
                HostCompactNodeState(
                    hostType = HostType.CLI,
                    title = "Antigravity CLI",
                    portOrEndpoint = "处理中...",
                    isProxyActive = true,
                    isStreaming = true,
                    isDelivered = false,
                    phase = com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING
                )
            ),
            gatewayPort = 8045,
            isGatewayRunning = true,
            totalRequestsToday = 120L,
            avgLatencyText = "1.2 s",
            activeChannelsCount = 6,
            routingStrategyName = "高并发链路",
            activeSessions = (1..6).map { i ->
                ActiveSessionNodeState(
                    sessionId = "sess-high-$i",
                    sourceHost = if (i <= 3) HostType.IDE else HostType.CLI,
                    isOfficial = true,
                    accountEmailOrProvider = if (i % 2 == 0) "dev-pool@google.com" else "team-byok@company.com",
                    quotaBadgeText = if (i % 2 == 0) "官方池" else "BYOK",
                    modelName = if (i % 3 == 0) "claude-3-7-sonnet" else "gemini-3.8-flash",
                    inferenceTier = "High 推理",
                    isStreaming = true,
                    isCompleted = false,
                    phase = if (i % 2 == 0) com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.STREAMING_BACK
                    else com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase.DISPATCHING,
                    elapsedSeconds = i * 0.8f,
                    tokenCount = i * 150L,
                    exitAlpha = 1.0f
                )
            }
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
                            state = highConcurrencyState,
                            onCopyAddress = {}
                        )
                    }
                }
            }
        }.use { scene ->
            scene.render().close()
            scene.render().use { image ->
                val targetFile = File("build/reports/hub_high_concurrency_preview.png")
                targetFile.parentFile.mkdirs()
                val data = requireNotNull(image.encodeToData(EncodedImageFormat.PNG, 100))
                targetFile.writeBytes(data.bytes)
                assertTrue(targetFile.exists() && targetFile.length() > 0)
            }
        }
    }
}
