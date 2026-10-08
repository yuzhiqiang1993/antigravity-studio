package com.yuzhiqiang.antigravity.ui.utils

private val BYTE_SIZE_UNITS = arrayOf("B", "KB", "MB", "GB", "TB")

internal fun formatByteSize(bytes: Long, maxUnitIndex: Int): String {
    if (bytes <= 0L) return "0 B"

    var value = bytes.toDouble()
    var unitIndex = 0
    while (value >= 1024.0 && unitIndex < maxUnitIndex) {
        value /= 1024.0
        unitIndex++
    }
    return if (unitIndex == 0) "$bytes B" else "${(value * 10).toLong() / 10.0} ${BYTE_SIZE_UNITS[unitIndex]}"
}
