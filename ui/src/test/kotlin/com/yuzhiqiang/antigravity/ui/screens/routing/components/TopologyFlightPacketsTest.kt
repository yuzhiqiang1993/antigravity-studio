package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.ui.geometry.Offset
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import kotlin.test.assertTrue

class TopologyFlightPacketsTest {
    private val host = Offset(100f, 100f)
    private val target = Offset(500f, 120f)

    @Test
    fun newRequestOnSameSessionCableKeepsHalfwayReplyUntilItArrives() {
        val packets = TopologyFlightPackets()
        update(packets, request("first", 0L, SessionFlowPhase.DISPATCHING), 0L)
        update(packets, request("first", 0L, SessionFlowPhase.STREAMING_BACK), 1100L)
        val halfway = update(packets, request("second", 1700L, SessionFlowPhase.DISPATCHING), 1700L)

        assertEquals(2, halfway.size)
        val reply = halfway.single { !it.isForward }
        val forward = halfway.single { it.isForward }
        assertEquals("first", reply.requestId)
        assertEquals(0.5f, reply.progress(1700L))
        assertEquals("second", forward.requestId)
        assertEquals(host to target, reply.from to reply.to)
        assertEquals(reply.from to reply.to, forward.from to forward.to)

        val later = update(packets, request("second", 1700L, SessionFlowPhase.THINKING), 2000L)
        assertEquals(0.75f, later.single { !it.isForward }.progress(2000L))
        assertEquals(300f / 1100f, later.single { it.isForward }.progress(2000L))
        val arrived = update(packets, request("second", 1700L, SessionFlowPhase.THINKING), 2300L)
        assertEquals(listOf("second"), arrived.map { it.requestId })
        assertTrue(arrived.single().isForward)
        assertTrue(update(packets, request("second", 1700L, SessionFlowPhase.THINKING), 2800L).isEmpty())
    }

    @Test
    fun cableWaitsForLastParticleDespiteSessionFadeAndRetirement() {
        val packets = TopologyFlightPackets()
        val streaming = request("request", 1000L, SessionFlowPhase.STREAMING_BACK)
        val flights = update(packets, streaming, 1000L)
        val completed = streaming.copy(phase = SessionFlowPhase.COMPLETED, exitAlpha = 0f)
        val fading = topologyCableTracks(listOf(completed), listOf(host), listOf(target), flights)
        assertEquals(1, fading.size)
        assertEquals(1f, fading.single().exitAlpha)

        val retiredFlights = packets.update(emptyList(), emptyList(), emptyList(), 2100L, animate = true)
        assertEquals(1, retiredFlights.size)
        assertFalse(retiredFlights.single().isForward)
        val retained = topologyCableTracks(emptyList(), emptyList(), emptyList(), retiredFlights)
        assertEquals(host to target, retained.single().from to retained.single().to)
        assertEquals(1f, retained.single().exitAlpha)

        val arrived = packets.update(emptyList(), emptyList(), emptyList(), 2200L, animate = true)
        assertTrue(topologyCableTracks(emptyList(), emptyList(), emptyList(), arrived).isEmpty())
    }

    @Test
    fun replacedRequestKeepsOriginalCableUntilItsReplyArrives() {
        val packets = TopologyFlightPackets()
        update(packets, request("first", 0L, SessionFlowPhase.STREAMING_BACK), 1100L)
        val replacement = request("second", 1700L, SessionFlowPhase.DISPATCHING)
        val newTarget = Offset(500f, 220f)
        val flights = packets.update(listOf(replacement), listOf(host), listOf(newTarget), 1700L, animate = true)
        val tracks = topologyCableTracks(listOf(replacement), listOf(host), listOf(newTarget), flights)
        assertEquals(2, tracks.size)
        assertEquals(host to target, tracks.single { it.requestId == "first" }.let { it.from to it.to })
        assertEquals(host to newTarget, tracks.single { it.requestId == "second" }.let { it.from to it.to })
    }

    @Test
    fun quickResponseDoesNotCancelForwardPacket() {
        val packets = TopologyFlightPackets()
        update(packets, request("request", 500L, SessionFlowPhase.DISPATCHING), 500L)
        val overlapping = update(packets, request("request", 500L, SessionFlowPhase.STREAMING_BACK), 750L)
        assertEquals(2, overlapping.size)
        assertEquals(250f / 1100f, overlapping.single { it.isForward }.progress(750L))
        assertEquals(0f, overlapping.single { !it.isForward }.progress(750L))
        assertEquals(2, update(packets, request("request", 500L, SessionFlowPhase.STREAMING_BACK), 750L).size)
    }

    @Test
    fun completionStopsNewRepliesButDoesNotFadeOrResetInFlightReply() {
        val packets = TopologyFlightPackets()
        update(packets, request("request", 0L, SessionFlowPhase.STREAMING_BACK), 1100L)
        val completed = request("request", 0L, SessionFlowPhase.COMPLETED).copy(exitAlpha = 0f, completedAtMs = 1250L)
        val afterCompletion = update(packets, completed, 1700L)
        assertEquals(1, afterCompletion.size)
        assertEquals(1100L, afterCompletion.single().startedAtMs)
        assertEquals(0.5f, afterCompletion.single().progress(1700L))
        assertTrue(update(packets, completed, 2300L).isEmpty())
        assertTrue(update(packets, completed, 5000L).isEmpty())
    }

    @Test
    fun phaseChangesAndRetirementKeepBothDirectionsUntilCompletion() {
        val packets = TopologyFlightPackets()
        update(packets, request("request", 500L, SessionFlowPhase.DISPATCHING), 500L)
        update(packets, request("request", 500L, SessionFlowPhase.STREAMING_BACK), 750L)
        assertEquals(2, update(packets, request("request", 500L, SessionFlowPhase.DISPATCHING), 1000L).size)
        assertEquals(2, update(packets, request("request", 500L, SessionFlowPhase.FAILED), 1250L).size)
        val retired = packets.update(emptyList(), emptyList(), emptyList(), 1500L, animate = true)
        assertEquals(2, retired.size)
        assertEquals(host to target, retired.single { !it.isForward }.from to retired.single { !it.isForward }.to)
        val onlyReply = packets.update(emptyList(), emptyList(), emptyList(), 1600L, animate = true)
        assertEquals(1, onlyReply.size)
        assertFalse(onlyReply.single().isForward)
        assertTrue(packets.update(emptyList(), emptyList(), emptyList(), 1950L, animate = true).isEmpty())
    }

    @Test
    fun streamingEmitsIndependentCyclesAndCompletionDoesNotLaunchExtraCycle() {
        val packets = TopologyFlightPackets()
        val streaming = request("request", 0L, SessionFlowPhase.STREAMING_BACK)
        update(packets, streaming, 1100L)
        assertEquals(0.5f, update(packets, streaming, 1700L).single().progress(1700L))
        assertEquals(2300L, update(packets, streaming, 2300L).single().startedAtMs)
        assertTrue(update(packets, streaming.copy(phase = SessionFlowPhase.COMPLETED), 3500L).isEmpty())
    }

    @Test
    fun reducedMotionClearsParticlesAndDoesNotReplayMissedCycles() {
        val packets = TopologyFlightPackets()
        val streaming = request("request", 0L, SessionFlowPhase.STREAMING_BACK)
        update(packets, streaming, 1100L)
        assertTrue(update(packets, streaming, 1250L, animate = false).isEmpty())
        assertTrue(update(packets, streaming, 10000L, animate = false).isEmpty())
        assertTrue(update(packets, streaming, 10050L).isEmpty())
        val resumed = update(packets, streaming, 10700L)
        assertEquals(1, resumed.size)
        assertEquals(10700L, resumed.single().startedAtMs)
    }

    @Test
    fun packetsFollowMeasuredCableButKeepLastTrajectoryWhenRequestIsReplaced() {
        val packets = TopologyFlightPackets()
        val first = request("first", 0L, SessionFlowPhase.STREAMING_BACK)
        update(packets, first, 1100L)
        val movedHost = Offset(120f, 110f)
        val movedTarget = Offset(520f, 130f)
        val moved = packets.update(listOf(first), listOf(movedHost), listOf(movedTarget), 1250L, animate = true)
        assertEquals(movedHost to movedTarget, moved.single().from to moved.single().to)
        val replaced = update(packets, request("second", 1500L, SessionFlowPhase.DISPATCHING), 1500L)
        assertEquals(movedHost to movedTarget, replaced.single { !it.isForward }.from to replaced.single { !it.isForward }.to)
    }

    @Test
    fun retiredRequestStateIsReleasedAfterLastPacketArrives() {
        val packets = TopologyFlightPackets()
        val completed = request("request", 0L, SessionFlowPhase.COMPLETED)
        update(packets, completed, 1100L)
        assertTrue(packets.update(emptyList(), emptyList(), emptyList(), 2300L, animate = true).isEmpty())
        // 同一请求再次挂载时应得到新发球状态，不能残留旧的完结标记。
        assertEquals(1, update(packets, completed, 2500L).size)
    }

    @Test
    fun missingMeasurementDelaysLaunchWithoutDuplicatingPackets() {
        val packets = TopologyFlightPackets()
        val streaming = request("request", 0L, SessionFlowPhase.STREAMING_BACK)
        assertTrue(packets.update(listOf(streaming), listOf(Offset.Zero), listOf(target), 1100L, animate = true).isEmpty())
        assertEquals(1250L, update(packets, streaming, 1250L).single().startedAtMs)
        assertEquals(1, update(packets, streaming, 1300L).size)
    }

    @Test
    fun newRequestIdentityLaunchesWhenAggregatedPhaseAndTimestampStayUnchanged() {
        for (phase in listOf(SessionFlowPhase.DISPATCHING, SessionFlowPhase.STREAMING_BACK)) {
            val packets = TopologyFlightPackets()
            update(packets, request("first", 0L, phase), 0L)
            val next = update(packets, request("second", 0L, phase), 600L)
            assertEquals(2, next.count { it.isForward })
            assertEquals(600f / 1100f, next.single { it.requestId == "first" && it.isForward }.progress(600L))
            assertEquals(0f, next.single { it.requestId == "second" && it.isForward }.progress(600L))
            if (phase == SessionFlowPhase.STREAMING_BACK) {
                assertEquals(2, next.count { !it.isForward })
                assertEquals(0.5f, next.single { it.requestId == "first" && !it.isForward }.progress(600L))
            }
            assertEquals(next.size, update(packets, request("second", 0L, phase), 650L).size)
        }
    }

    @Test
    fun metadataChangesForSameRequestDoNotRestartOrDuplicatePackets() {
        val packets = TopologyFlightPackets()
        update(packets, request("request", 0L, SessionFlowPhase.STREAMING_BACK), 0L)
        val updated = request("request", 500L, SessionFlowPhase.STREAMING_BACK).copy(
            accountEmailOrProvider = "updated-account", tokenCount = 21L, exitAlpha = 0.2f
        )
        val flights = update(packets, updated, 600L)
        assertEquals(2, flights.size)
        assertEquals(0L, flights.single { it.isForward }.startedAtMs)
        assertEquals(0L, flights.single { !it.isForward }.startedAtMs)
        assertEquals(0.5f, flights.single { !it.isForward }.progress(600L))
    }

    @Test
    fun replacementDuringReducedMotionDoesNotReplayRequestWhenMotionReturns() {
        val packets = TopologyFlightPackets()
        update(packets, request("first", 0L, SessionFlowPhase.STREAMING_BACK), 0L)
        val next = request("second", 0L, SessionFlowPhase.STREAMING_BACK)
        assertTrue(update(packets, next, 600L, animate = false).isEmpty())
        assertTrue(update(packets, next, 650L).isEmpty())
    }

    @Test
    fun overlappingPacketsKeepDistinctDirectionColorsAcrossPhaseAndHostMetadataChanges() {
        for (isDark in listOf(true, false)) {
            for (sourceHost in HostType.entries + listOf(null)) {
                val packets = TopologyFlightPackets()
                val first = request("first", 0L, SessionFlowPhase.STREAMING_BACK).copy(sourceHost = sourceHost)
                update(packets, first, 1100L)
                val next = request("second", 1700L, SessionFlowPhase.DISPATCHING).copy(sourceHost = sourceHost)
                val overlapping = update(packets, next, 1700L)
                val colors = StudioThemeColors.hostTopologyColors(sourceHost, isDark)
                val forwardColor = overlapping.single { it.isForward }.ballColor(isDark)
                val replyColor = overlapping.single { !it.isForward }.ballColor(isDark)
                assertEquals(colors.forwardBall, forwardColor)
                assertEquals(StudioThemeColors.hostTopologyColors(HostType.CLI, isDark).returnBall, replyColor)
                assertTrue(replyColor.green > replyColor.red && replyColor.green > replyColor.blue)
                assertNotEquals(forwardColor, replyColor)
                val rgbDifference = kotlin.math.abs(forwardColor.red - replyColor.red) +
                    kotlin.math.abs(forwardColor.green - replyColor.green) +
                    kotlin.math.abs(forwardColor.blue - replyColor.blue)
                assertTrue(rgbDifference >= 0.1f, "Direction tokens must differ in RGB, not only alpha")

                val changed = update(packets, next.copy(phase = SessionFlowPhase.COMPLETED, sourceHost = HostType.APP), 2000L)
                assertEquals(forwardColor, changed.single { it.isForward }.ballColor(isDark))
                assertEquals(replyColor, changed.single { it.requestId == "first" }.ballColor(isDark))
            }
        }
    }

    private fun update(
        packets: TopologyFlightPackets,
        session: ActiveSessionNodeState,
        nowMs: Long,
        animate: Boolean = true
    ): List<TopologyFlightPacket> = packets.update(listOf(session), listOf(host), listOf(target), nowMs, animate)

    private fun request(id: String, startedAtMs: Long, phase: SessionFlowPhase) = ActiveSessionNodeState(
        sessionId = "same-session", sourceHost = HostType.CLI, isOfficial = true,
        accountEmailOrProvider = "account", quotaBadgeText = "", modelName = "model", inferenceTier = "",
        isStreaming = phase.isInFlight, isCompleted = phase == SessionFlowPhase.COMPLETED,
        elapsedSeconds = 0f, requestId = id, startedAtMs = startedAtMs, phase = phase
    )
}
