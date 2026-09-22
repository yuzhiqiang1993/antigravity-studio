package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel

class ActivityViewModel(runtime: AppRuntime) : ViewModel() {
    private val delegate = runtime.activityDelegate

    val currentPage get() = delegate.currentPage
    val pageSize get() = delegate.pageSize
    val totalCount get() = delegate.totalCount
    val activityLogs get() = delegate.activityLogs
    val proxySummaryMetrics get() = delegate.proxySummaryMetrics
    val isPrivacyMode get() = delegate.isPrivacyMode

    fun setActivityAutoScroll(enabled: Boolean) = delegate.setAutoScroll(enabled)
    fun clearActivityLogs() = delegate.clearLogs()
    fun setActivityPage(page: Int) = delegate.setPage(page)
    fun setActivityPageSize(size: Int) = delegate.setPageSize(size)
    fun jumpToLatestActivityPage() = delegate.jumpToLatestPage()
    fun togglePrivacyMode() = delegate.togglePrivacyMode()
}
