package com.yuzhiqiang.antigravity.ui.dialogs.activity

import java.text.SimpleDateFormat
import java.util.Date

/**
 * 格式化完整时间戳
 */
fun formatFullTime(timestamp: Long): String {
    return try {
        val sdf = SimpleDateFormat("yyyy-MM-dd HH:mm:ss.SSS")
        sdf.format(Date(timestamp))
    } catch (_: Exception) {
        "--"
    }
}
