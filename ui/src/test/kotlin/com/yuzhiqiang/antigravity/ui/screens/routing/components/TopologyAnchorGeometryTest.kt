package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.unit.Density
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class TopologyAnchorGeometryTest {
    private val density = Density(1f)
    private val targetSize = Size(340f, 68f)
    private val hostSize = Size(210f, 52f)

    @Test
    fun retainedSlotsWithGapsRemainDistinct() {
        for (slots in listOf(listOf(0, 2), listOf(1, 3), listOf(0, 4, 8, 16), listOf(7, 31, 63))) {
            val targets = slots.map { target(it) }
            val hosts = slots.map { host(it) }
            assertEquals(slots.size, targets.toSet().size)
            assertEquals(slots.size, hosts.toSet().size)
        }
    }

    @Test
    fun retirementAndNewSessionsDoNotMoveSurvivors() {
        val before = (0..5).associateWith { target(it) to host(it) }
        val retainedSlots = mutableListOf(0, 2, 4, 5)
        val afterRetirement = retainedSlots.associateWith { target(it) to host(it) }
        for (slot in retainedSlots) assertEquals(before[slot], afterRetirement[slot])

        // 复用退场的槽位，再增加新槽位；存活会话坐标始终不变。
        retainedSlots.addAll(listOf(1, 3, 6))
        val afterArrival = retainedSlots.associateWith { target(it) to host(it) }
        for (slot in afterRetirement.keys) assertEquals(afterRetirement[slot], afterArrival[slot])
        assertEquals(retainedSlots.size, afterArrival.values.map { it.first }.toSet().size)
        assertEquals(retainedSlots.size, afterArrival.values.map { it.second }.toSet().size)

        assertEquals(before[5], target(5) to host(5), "最后一个存活槽位也不能重新居中")
    }

    @Test
    fun initialTargetSlotsStayOnLeftStraightEdge() {
        for (slot in 0..3) {
            val offset = target(slot)
            assertEquals(0f, offset.x)
            assertTrue(offset.y in -22f..22f)
        }
        assertEquals(4, (0..3).map { target(it) }.toSet().size)
    }

    @Test
    fun overflowUsesMeasuredTopAndBottomEdges() {
        assertEquals(-34f, target(4).y)
        assertEquals(34f, target(5).y)
        for (slot in 4..255) {
            val offset = target(slot)
            assertTrue(offset.x in 12f..328f)
            assertEquals(34f, kotlin.math.abs(offset.y))
        }
        assertEquals(256, (0..255).map { target(it) }.toSet().size)
    }

    @Test
    fun hostSlotsStayWithin52DpCardStraightEdge() {
        for (slot in 0..255) {
            val offset = host(slot)
            assertEquals(0f, offset.x)
            assertTrue(offset.y in -14f..14f)
        }
        assertEquals(256, (0..255).map { host(it) }.toSet().size)
    }

    @Test
    fun anchorsScaleWithDensityAndMeasuredSize() {
        for (scale in listOf(0.75f, 1.5f, 2f, 3f)) {
            for (slot in 0..31) {
                val scaledTarget = TopologyAnchorGeometry.calculateTargetAnchorOffset(
                    slot, Size(targetSize.width * scale, targetSize.height * scale), Density(scale)
                )
                val scaledHost = TopologyAnchorGeometry.calculateHostAnchorOffset(
                    slot, Size(hostSize.width * scale, hostSize.height * scale), Density(scale)
                )
                assertEquals(target(slot).x * scale, scaledTarget.x, 0.0001f)
                assertEquals(target(slot).y * scale, scaledTarget.y, 0.0001f)
                assertEquals(host(slot).y * scale, scaledHost.y, 0.0001f)
            }
        }
    }

    @Test
    fun smallAndExpandedMeasuredCardsKeepAnchorsWithinBounds() {
        for (size in listOf(Size(10f, 6f), Size(40f, 20f), Size(480f, 120f))) {
            for (scale in listOf(1f, 3f)) {
                for (slot in 0..63) {
                    val target = TopologyAnchorGeometry.calculateTargetAnchorOffset(slot, size, Density(scale))
                    val host = TopologyAnchorGeometry.calculateHostAnchorOffset(slot, size, Density(scale))
                    assertTrue(target.x in 0f..size.width)
                    assertTrue(target.y in -size.height / 2f..size.height / 2f)
                    assertTrue(host.y in -size.height / 2f..size.height / 2f)
                    assertTrue(target.x == 0f || kotlin.math.abs(target.y) == size.height / 2f)
                }
            }
        }
    }

    private fun target(slot: Int): Offset =
        TopologyAnchorGeometry.calculateTargetAnchorOffset(slot, targetSize, density)

    private fun host(slot: Int): Offset =
        TopologyAnchorGeometry.calculateHostAnchorOffset(slot, hostSize, density)
}
