package com.yuzhiqiang.antigravity.domain.model.quota

/**
 * 提取账号额度快照中五小时窗口或主窗口的额度比例百分比。
 */
fun AccountQuotaSnapshot?.effectiveFiveHourRatio(): Int? =
    this?.primaryQuotas()?.firstOrNull()?.percentage ?: this?.models?.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }?.percentage
