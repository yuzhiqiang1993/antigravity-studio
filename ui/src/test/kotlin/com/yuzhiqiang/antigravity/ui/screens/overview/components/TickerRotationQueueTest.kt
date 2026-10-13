package com.yuzhiqiang.antigravity.ui.screens.overview.components

import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class TickerRotationQueueTest {

    private fun makeSummary(
        id: String,
        timestamp: Long = 1000L,
        sessionId: String? = id,
        isPending: Boolean = false,
        upstreamModelName: String? = null
    ): RouteAttributionSummary = RouteAttributionSummary(
        id = id,
        timestamp = timestamp,
        singleLineHeadline = "Headline-$id",
        requestMappingText = "Mapping-$id",
        selectionReasonText = "Reason-$id",
        performanceMetricsText = "120ms",
        sessionId = sessionId,
        isPending = isPending,
        upstreamModelName = upstreamModelName
    )

    private fun makeActiveSession(id: String) = ActiveSessionNodeState(
        sessionId = id,
        sourceHost = HostType.IDE,
        isOfficial = true,
        accountEmailOrProvider = "test@example.com",
        quotaBadgeText = "5h 90%",
        modelName = "claude-3-7-sonnet",
        inferenceTier = "",
        isStreaming = true,
        isCompleted = false,
        elapsedSeconds = 0.5f
    )

    @Test
    fun idleStartupDoesNotPlayHistoricalLogs() {
        val queue = TickerRotationQueue()
        val historicalItems = listOf(
            makeSummary("hist-1", timestamp = 500L),
            makeSummary("hist-2", timestamp = 600L)
        )
        val state = RouteTopologyState(
            activeSessions = emptyList(),
            activeAttributions = emptyList(),
            recentAttributions = historicalItems
        )

        val displayed = queue.update(state, now = 1000L)

        assertNull(displayed)
        assertTrue(queue.isIdle)
    }

    @Test
    fun singleRequestDisplaysImmediatelyAndGuaranteesOneSecond() {
        val queue = TickerRotationQueue()
        val reqA = makeSummary("req-a", timestamp = 1000L, isPending = true)
        val activeState = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(reqA)
        )

        // 1. 请求到来，立即展示
        val first = queue.update(activeState, now = 1000L)
        assertNotNull(first)
        assertEquals("req-a", first.id)

        // 2. 请求很快在 200ms 结束，且活跃会话退出
        val reqACompleted = reqA.copy(isPending = false)
        val idleState = RouteTopologyState(
            activeSessions = emptyList(),
            activeAttributions = emptyList(),
            latestAttribution = reqACompleted,
            recentAttributions = listOf(reqACompleted)
        )

        // 在保底 1 秒内（例如 800ms 处），即便会话已空，仍保持展示保底展示 req-a
        val duringGuarantee = queue.update(idleState, now = 1800L)
        assertNotNull(duringGuarantee)
        assertEquals("req-a", duringGuarantee.id)

        // 满 1 秒后且无新会话，退场回退至占位（null）
        val afterGuarantee = queue.update(idleState, now = 2000L)
        assertNull(afterGuarantee)
        assertTrue(queue.isIdle)
    }

    @Test
    fun multipleConcurrentRequestsQueueInFifoOrder() {
        val queue = TickerRotationQueue()
        val req1 = makeSummary("req-1", timestamp = 1000L, isPending = true)
        val req2 = makeSummary("req-2", timestamp = 1200L, isPending = true)
        val req3 = makeSummary("req-3", timestamp = 1400L, isPending = true)

        val state = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(req3, req1, req2) // 乱序/倒序传入
        )

        // t=1500: 第一个应该为时间最早的 req-1 (FIFO)
        val item1 = queue.update(state, now = 1500L)
        assertNotNull(item1)
        assertEquals("req-1", item1.id)

        // t=2000 (展示 500ms，未满 1 秒)：继续展示 req-1
        val stillItem1 = queue.update(state, now = 2000L)
        assertNotNull(stillItem1)
        assertEquals("req-1", stillItem1.id)

        // t=2500 (满 1000ms)：轮转到下一个 req-2
        val item2 = queue.update(state, now = 2500L)
        assertNotNull(item2)
        assertEquals("req-2", item2.id)

        // t=3500 (req-2 满 1000ms)：轮转到 req-3
        val item3 = queue.update(state, now = 3500L)
        assertNotNull(item3)
        assertEquals("req-3", item3.id)

        // t=4500 (req-3 满 1000ms，队列已空，会话仍活跃)：驻留展示最后一个活跃调度 req-3
        val stillItem3 = queue.update(state, now = 4500L)
        assertNotNull(stillItem3)
        assertEquals("req-3", stillItem3.id)
    }

    @Test
    fun inPlaceContentUpdatesWhileDisplaying() {
        val queue = TickerRotationQueue()
        val req = makeSummary("req-stream", timestamp = 1000L, isPending = true)
        val stateInitial = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(req)
        )

        queue.update(stateInitial, now = 1000L)

        // 流式过程中拿到上游模型
        val reqWithUpstream = req.copy(
            upstreamModelName = "claude-3-7-sonnet-20250219",
            isUpstreamModelReported = true
        )
        val stateUpdated = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(reqWithUpstream)
        )

        val displayed = queue.update(stateUpdated, now = 1300L)
        assertNotNull(displayed)
        assertEquals("req-stream", displayed.id)
        assertEquals("claude-3-7-sonnet-20250219", displayed.upstreamModelName)
    }

    @Test
    fun pendingDebouncePreservesPendingStateBriefly() {
        val queue = TickerRotationQueue(pendingDebounceDurationMs = 600L)
        val req = makeSummary("req-debounce", timestamp = 1000L, isPending = true)
        val statePending = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(req)
        )

        queue.update(statePending, now = 1000L)

        // 请求在 200ms 时完成
        val reqCompleted = req.copy(isPending = false)
        val stateCompleted = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = emptyList(),
            latestAttribution = reqCompleted,
            recentAttributions = listOf(reqCompleted)
        )

        // 在 400ms（未满 600ms 去抖），展示态仍保持 pending 避免文字闪烁
        val itemAt400 = queue.update(stateCompleted, now = 1400L)
        assertNotNull(itemAt400)
        assertTrue(itemAt400.isPending)

        // 在 700ms（满 600ms 去抖），平稳切换为 completed 终态
        val itemAt700 = queue.update(stateCompleted, now = 1700L)
        assertNotNull(itemAt700)
        assertEquals(false, itemAt700.isPending)
    }

    @Test
    fun queueAdvancesImmediatelyWhenPreviousItemAlreadyExceededOneSecond() {
        val queue = TickerRotationQueue()
        val req1 = makeSummary("req-1", timestamp = 1000L, isPending = true)
        val state1 = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(req1)
        )

        // req-1 从 t=1000 开始展示
        queue.update(state1, now = 1000L)

        // req-1 持续展示到 t=3000 (已展示 2 秒，远远超过保底 1 秒)
        val state1Idle = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            latestAttribution = req1
        )
        queue.update(state1Idle, now = 3000L)

        // 此时新请求 req-2 到达
        val req2 = makeSummary("req-2", timestamp = 3000L, isPending = true)
        val state2 = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(req2)
        )

        // 因为 req-1 已经展示超过 1 秒，req-2 应该立即切入展示
        val itemNow = queue.update(state2, now = 3000L)
        assertNotNull(itemNow)
        assertEquals("req-2", itemNow.id)
    }

    @Test
    fun nextTransitionDelayCalculatesExactIntervalsAndSuspendsWhenIdle() {
        val queue = TickerRotationQueue(minDisplayDurationMs = 1000L, pendingDebounceDurationMs = 600L)

        // 1. 系统完全空闲时：无展示项且队列为空，应当返回 null（协程无限期挂起）
        val idleState = RouteTopologyState()
        queue.update(idleState, now = 1000L)
        assertNull(queue.nextTransitionDelayMs(now = 1000L, hasActiveSession = false))

        // 2. 单个请求到来并正在展示，无排队且会话持续：原位展示，无需定时轮换（返回 null）
        val req1 = makeSummary("req-1", timestamp = 1000L, isPending = true)
        val activeState = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            activeAttributions = listOf(req1)
        )
        queue.update(activeState, now = 1000L)
        assertNull(queue.nextTransitionDelayMs(now = 1400L, hasActiveSession = true))

        // 3. 该请求完成且活跃会话退出：在 400ms 处，保底退场剩余展示时间为 1000 - 400 = 600ms
        val req1Completed = req1.copy(isPending = false)
        val idleStateWithCompleted = RouteTopologyState(
            latestAttribution = req1Completed
        )
        queue.update(idleStateWithCompleted, now = 1400L)
        assertEquals(600L, queue.nextTransitionDelayMs(now = 1400L, hasActiveSession = false))

        // 4. 队列中有并发排队项 req-2：在 900ms 处应返回剩余 100ms
        val req2 = makeSummary("req-2", timestamp = 1100L, isPending = true)
        val dualState = activeState.copy(activeAttributions = listOf(req1, req2))
        queue.update(dualState, now = 1200L)
        assertEquals(100L, queue.nextTransitionDelayMs(now = 1900L, hasActiveSession = true))

        // 5. 当满 1000ms 时，由于队列有等待项，应返回 0L 提示立即轮换
        assertEquals(0L, queue.nextTransitionDelayMs(now = 2000L, hasActiveSession = true))

        // 5. 轮换到 req-2 后，队列排空但依然有活跃会话：展示满 1000ms 后应返回 null（稳态驻留，不空耗 CPU）
        queue.update(dualState, now = 2000L) // 轮换至 req-2 (开始时间 2000L)
        // 消耗完排队项后，持续活跃会话在展示满 1000ms 后稳定驻留
        val singleReq2State = RouteTopologyState(
            activeSessions = listOf(makeActiveSession("s1")),
            latestAttribution = req2
        )
        queue.update(singleReq2State, now = 3000L)
        assertNull(queue.nextTransitionDelayMs(now = 3100L, hasActiveSession = true))
    }
}
