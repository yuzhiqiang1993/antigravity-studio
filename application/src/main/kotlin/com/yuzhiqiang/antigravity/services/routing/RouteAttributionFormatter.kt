package com.yuzhiqiang.antigravity.services.routing

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.routing.RouteAttributionSummary
import com.yuzhiqiang.antigravity.i18n.routing.RouteAttributionFormatter as SharedRouteAttributionFormatter

/** Keeps the application API stable while sharing attribution formatting with UI. */
object RouteAttributionFormatter {
    fun format(
        log: ActivityLog,
        privacyMode: Boolean = false,
        strings: com.yuzhiqiang.antigravity.i18n.Strings = com.yuzhiqiang.antigravity.i18n.currentStrings()
    ): RouteAttributionSummary =
        SharedRouteAttributionFormatter.format(log, privacyMode, strings)

}
