package com.yuzhiqiang.antigravity.ui.screens.routing.components

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp

/** 槽位独立于并发数映射到实测卡片边缘；退场和槽位复用不会移动其他会话的端点。 */
internal object TopologyAnchorGeometry {

    fun calculateTargetAnchorOffset(slot: Int, cardSize: Size, density: Density): Offset {
        val inset = cornerInset(cardSize, density)
        if (slot < 4) {
            return Offset(0f, edgeOffset(slot, cardSize.height, inset))
        }
        val overflow = slot - 4
        val x = inset + (cardSize.width - 2f * inset) * edgeFraction(overflow / 2)
        val y = if (overflow % 2 == 0) -cardSize.height / 2f else cardSize.height / 2f
        return Offset(x, y)
    }

    fun calculateHostAnchorOffset(slot: Int, cardSize: Size, density: Density): Offset =
        Offset(0f, edgeOffset(slot, cardSize.height, cornerInset(cardSize, density)))

    private fun cornerInset(cardSize: Size, density: Density): Float =
        minOf(with(density) { 12.dp.toPx() }, cardSize.width / 4f, cardSize.height / 4f)

    private fun edgeOffset(slot: Int, length: Float, inset: Float): Float =
        (edgeFraction(slot) - 0.5f) * (length - 2f * inset)

    // 依次细分空隙：1/2、1/4、3/4、1/8……，无需按当前并发数取模或重新分配。
    private fun edgeFraction(slot: Int): Float {
        require(slot >= 0)
        val index = slot.toLong() + 1L
        val level = java.lang.Long.highestOneBit(index)
        return (2L * (index - level) + 1L).toFloat() / (2L * level).toFloat()
    }
}
