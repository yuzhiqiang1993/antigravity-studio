package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.ActiveSessionNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase

internal const val FORWARD_DURATION_MS = 1100L
internal const val RETURN_DURATION_MS = 1200L

internal data class TopologyFlightPacket(
    val requestId: String,
    val startedAtMs: Long,
    val isForward: Boolean,
    val host: HostType?,
    val from: Offset,
    val to: Offset
) {
    val durationMs: Long get() = if (isForward) FORWARD_DURATION_MS else RETURN_DURATION_MS

    fun ballColor(isDark: Boolean): Color {
        return if (isForward) StudioThemeColors.hostTopologyColors(host, isDark).forwardBall
        else StudioThemeColors.hostTopologyColors(HostType.CLI, isDark).returnBall
    }

    fun progress(nowMs: Long): Float =
        ((nowMs - startedAtMs).coerceAtLeast(0L).toFloat() / durationMs).coerceIn(0f, 1f)
}

internal data class TopologyCableTrack(
    val requestId: String,
    val sourceHost: HostType?,
    val phase: SessionFlowPhase,
    val exitAlpha: Float,
    val from: Offset,
    val to: Offset
)

internal fun topologyCableTracks(
    sessions: List<ActiveSessionNodeState>,
    hostAnchors: List<Offset>,
    targetAnchors: List<Offset>,
    packets: List<TopologyFlightPacket>
): List<TopologyCableTrack> {
    val tracks = sessions.mapIndexedNotNull { index, session ->
        val from = hostAnchors.getOrNull(index) ?: return@mapIndexedNotNull null
        val to = targetAnchors.getOrNull(index) ?: return@mapIndexedNotNull null
        if (from == Offset.Zero || to == Offset.Zero || from.x >= to.x) return@mapIndexedNotNull null
        TopologyCableTrack(session.requestId, session.sourceHost, session.phase, session.exitAlpha, from, to)
    }.toMutableList()
    for (packet in packets) {
        val index = tracks.indexOfFirst {
            it.requestId == packet.requestId && it.from == packet.from && it.to == packet.to
        }
        if (index >= 0) {
            tracks[index] = tracks[index].copy(exitAlpha = 1f)
        } else {
            tracks.add(TopologyCableTrack(packet.requestId, packet.host,
                if (packet.isForward) SessionFlowPhase.DISPATCHING else SessionFlowPhase.COMPLETED,
                1f, packet.from, packet.to))
        }
    }
    return tracks
}

/** 每个光球独立持有起点和飞行时钟；阶段切换只控制发球，不销毁已在途光球。 */
internal class TopologyFlightPackets {
    private data class RequestKey(val requestId: String)
    private data class LaunchState(
        val forwardStartedAtMs: Long,
        var forwardLaunched: Boolean = false,
        var nextReplyAtMs: Long? = null
    )
    private data class Flight(val request: RequestKey, val packet: TopologyFlightPacket)

    private val requests = mutableMapOf<RequestKey, LaunchState>()
    private val flights = mutableListOf<Flight>()
    private val lastRequestBySession = mutableMapOf<String, String>()

    fun update(
        sessions: List<ActiveSessionNodeState>,
        hostAnchors: List<Offset>,
        targetAnchors: List<Offset>,
        nowMs: Long,
        animate: Boolean
    ): List<TopologyFlightPacket> {
        flights.removeAll { nowMs - it.packet.startedAtMs >= it.packet.durationMs }
        if (!animate) flights.clear()
        val currentRequests = sessions.map { RequestKey(it.requestId) }.toSet()
        for ((index, session) in sessions.withIndex()) {
            val key = RequestKey(session.requestId)
            val previousRequest = lastRequestBySession.put(session.topologySlotKey, session.requestId)
            val replacedRequest = previousRequest != null && previousRequest != session.requestId
            val launch = requests.getOrPut(key) {
                // 聚合会话可能沿用旧的 startedAtMs；替换请求从本次观察开始独立发球。
                LaunchState(forwardStartedAtMs = if (replacedRequest) nowMs else session.startedAtMs)
            }
            val from = hostAnchors.getOrNull(index) ?: Offset.Zero
            val to = targetAnchors.getOrNull(index) ?: Offset.Zero
            val validTrack = from != Offset.Zero && to != Offset.Zero && from.x < to.x
            if (!validTrack) continue

            // 卡片移动时跟随同一个请求；请求替换或退场后保留最后一条完整轨迹直到抵达。
            flights.replaceAll { flight ->
                if (flight.request == key) flight.copy(packet = flight.packet.copy(from = from, to = to)) else flight
            }
            fun launchPacket(isForward: Boolean, startMs: Long) {
                flights.add(Flight(key, TopologyFlightPacket(session.requestId, startMs, isForward, session.sourceHost, from, to)))
            }

            if (!launch.forwardLaunched) {
                launch.forwardLaunched = true
                if (animate && (session.phase.isInFlight || session.phase.hasDeliveredReply) &&
                    nowMs - launch.forwardStartedAtMs in 0 until FORWARD_DURATION_MS
                ) {
                    launchPacket(isForward = true, startMs = launch.forwardStartedAtMs)
                }
            }

            if (session.phase.hasDeliveredReply && launch.nextReplyAtMs == null) {
                if (animate) launchPacket(isForward = false, startMs = nowMs)
                launch.nextReplyAtMs = nowMs + RETURN_DURATION_MS
            } else if (session.phase == SessionFlowPhase.STREAMING_BACK) {
                val next = launch.nextReplyAtMs
                if (next != null && nowMs >= next) {
                    // 跳过窗口不可见期间的过期周期，避免恢复时堆积光球。
                    val start = next + ((nowMs - next) / RETURN_DURATION_MS) * RETURN_DURATION_MS
                    if (animate) launchPacket(isForward = false, startMs = start)
                    launch.nextReplyAtMs = start + RETURN_DURATION_MS
                }
            }
        }
        val inFlightRequests = flights.map { it.request }.toSet()
        requests.keys.retainAll(currentRequests + inFlightRequests)
        lastRequestBySession.keys.retainAll(sessions.map { it.topologySlotKey }.toSet())
        return flights.map { it.packet }
    }
}
