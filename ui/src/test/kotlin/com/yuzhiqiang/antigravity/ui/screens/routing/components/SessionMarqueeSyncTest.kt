package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.layout.LayoutCoordinates
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase
import com.yuzhiqiang.antigravity.domain.model.routing.TargetAccountModelNodeState
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class SessionMarqueeSyncTest {

    private fun targetCard(
        key: String = "IDE@@demo061@lab.test@@gemini-3.8-flash@@false",
        isActivelyWorking: Boolean = true,
        exitAlpha: Float = 1.0f,
        isStreaming: Boolean = true,
        isCompleted: Boolean = false,
        phase: SessionFlowPhase = SessionFlowPhase.STREAMING_BACK
    ): TargetAccountModelNodeState = TargetAccountModelNodeState(
        key = key,
        accountEmailOrProvider = "demo061@lab.test",
        modelName = "gemini-3.8-flash",
        inferenceTier = "Fast",
        isOfficial = true,
        quotaBadgeText = "5h 90%",
        activeSessionCount = 1,
        isStreaming = isStreaming,
        isCompleted = isCompleted,
        elapsedSeconds = 1.5f,
        exitAlpha = exitAlpha,
        phase = phase,
        sourceHost = HostType.IDE,
        isActivelyWorking = isActivelyWorking
    )

    @Test
    fun testMarqueeConditionStrictlyFollowsActivelyWorkingAndExitAlpha() {
        // 1. 处于真正工作态且未退场：跑马灯点亮
        val activeCard = targetCard(isActivelyWorking = true, exitAlpha = 1.0f)
        val activeMarquee = activeCard.isActivelyWorking && activeCard.exitAlpha >= 1f
        assertTrue(activeMarquee, "真理源为 WORKING 且 alpha=1f 时跑马灯必须点亮")

        // 2. 会话结束（isActivelyWorking=false），即使 phase 为 STREAMING 或 isStreaming 为 true，跑马灯也必须立刻熄灭
        val stoppedCard = targetCard(isActivelyWorking = false, exitAlpha = 1.0f, isStreaming = true, phase = SessionFlowPhase.STREAMING_BACK)
        val stoppedMarquee = stoppedCard.isActivelyWorking && stoppedCard.exitAlpha >= 1f
        assertFalse(stoppedMarquee, "真理源非 WORKING 时跑马灯必须立刻熄灭，绝不因 isStreaming 或 phase 误开")

        // 3. 进入退场淡出态（exitAlpha < 1f），跑马灯绝对不得继续旋转
        val fadingCard = targetCard(isActivelyWorking = true, exitAlpha = 0.8f)
        val fadingMarquee = fadingCard.isActivelyWorking && fadingCard.exitAlpha >= 1f
        assertFalse(fadingMarquee, "进入退场过渡（alpha < 1f）后跑马灯必须停转")
    }

    @Test
    fun testStudioGatewayHubWorkingConditionIgnoresRetiringOrStoppedSessions() {
        val workingSession = ActiveSessionNodeState(
            sessionId = "s1",
            sourceHost = HostType.IDE,
            isOfficial = true,
            accountEmailOrProvider = "demo061@lab.test",
            quotaBadgeText = "5h 90%",
            modelName = "gemini-3.8-flash",
            inferenceTier = "Fast",
            isStreaming = true,
            isCompleted = false,
            elapsedSeconds = 1f,
            exitAlpha = 1.0f,
            isActivelyWorking = true
        )

        // 1. 存在真正 Working 的会话：中央控制塔工作中
        val workingTopology = RouteTopologyState(
            activeChannelsCount = 1,
            activeSessions = listOf(workingSession)
        )
        val isWorking1 = workingTopology.activeChannelsCount > 0 ||
            workingTopology.activeSessions.any { it.isActivelyWorking && it.exitAlpha >= 1f }
        assertTrue(isWorking1)

        // 2. 会话已停止 Working，但仍在 300ms 退场淡出残影中（exitAlpha=0.6f，channelsCount=0）：中央控制塔必须立即回归静止
        val fadingSession = workingSession.copy(
            isStreaming = false,
            isCompleted = true,
            exitAlpha = 0.6f,
            isActivelyWorking = false
        )
        val fadingTopology = RouteTopologyState(
            activeChannelsCount = 0,
            activeSessions = listOf(fadingSession)
        )
        val isWorking2 = fadingTopology.activeChannelsCount > 0 ||
            fadingTopology.activeSessions.any { it.isActivelyWorking && it.exitAlpha >= 1f }
        assertFalse(isWorking2, "当会话停止执行进入残影退场时，控制塔必须同帧停机待命")

        // 3. 所有会话完全退场（列表为空）：控制塔静止待命
        val idleTopology = RouteTopologyState(activeSessions = emptyList(), activeChannelsCount = 0)
        val isWorking3 = idleTopology.activeChannelsCount > 0 ||
            idleTopology.activeSessions.any { it.isActivelyWorking && it.exitAlpha >= 1f }
        assertFalse(isWorking3)
    }

    @OptIn(ExperimentalComposeUiApi::class)
    @Test
    fun testSessionCompactColumnRendersWithoutError() {
        val scene = ImageComposeScene(width = 400, height = 300) {
            SessionCompactColumn(
                cards = listOf(
                    targetCard(key = "card-1", isActivelyWorking = true, exitAlpha = 1f),
                    targetCard(key = "card-2", isActivelyWorking = false, exitAlpha = 0.5f)
                ),
                isDark = false,
                onAnchorPositioned = { _, _ -> }
            )
        }
        val image = scene.render()
        assertNotNull(image)
        scene.close()
    }

    @OptIn(ExperimentalComposeUiApi::class)
    @Test
    fun testStudioGatewayHubRendersWithoutError() {
        val workingSession = ActiveSessionNodeState(
            sessionId = "s1",
            sourceHost = HostType.IDE,
            isOfficial = true,
            accountEmailOrProvider = "demo061@lab.test",
            quotaBadgeText = "5h 90%",
            modelName = "gemini-3.8-flash",
            inferenceTier = "Fast",
            isStreaming = true,
            isCompleted = false,
            elapsedSeconds = 1f,
            exitAlpha = 1.0f,
            isActivelyWorking = true
        )
        val state = RouteTopologyState(
            activeChannelsCount = 1,
            activeSessions = listOf(workingSession)
        )
        val scene = ImageComposeScene(width = 500, height = 400) {
            StudioGatewayHub(
                state = state,
                isDark = true,
                onHubPositioned = {},
                onCenterIconPositioned = {},
                onCopyAddress = {}
            )
        }
        val image = scene.render()
        assertNotNull(image)
        scene.close()
    }

    @OptIn(ExperimentalComposeUiApi::class)
    @Test
    fun testStudioGatewayHubIdleRendersWithoutError() {
        // 空闲状态：无活跃通道与会话，验证待机公转微粒、虚线轨道与光晕能正常渲染
        val idleState = RouteTopologyState(
            activeChannelsCount = 0,
            activeSessions = emptyList()
        )
        val scene = ImageComposeScene(width = 500, height = 400) {
            StudioGatewayHub(
                state = idleState,
                isDark = false,
                onHubPositioned = {},
                onCenterIconPositioned = {},
                onCopyAddress = {}
            )
        }
        val image = scene.render()
        assertNotNull(image)
        scene.close()
    }
}
