package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/**
 * 活动调用日志与指标分析 ViewModel。
 * 消费应用契约与共享委托，不构造业务实现。
 */
class ActivityViewModel(
    val activityService: ActivityService,
    scope: CoroutineScope? = null,
    delegate: ActivityDelegate? = null
) : ViewModel() {

    private val effectiveDelegate = delegate ?: ActivityDelegate(
        scope = scope ?: viewModelScope,
        service = activityService
    )

    val currentPage get() = effectiveDelegate.currentPage
    val pageSize get() = effectiveDelegate.pageSize
    val totalCount get() = effectiveDelegate.totalCount
    val activityLogs get() = effectiveDelegate.activityLogs
    val proxySummaryMetrics get() = effectiveDelegate.proxySummaryMetrics
    val isPrivacyMode get() = effectiveDelegate.isPrivacyMode

    val activeServingAccountIds get() = activityService.activeServingAccountIds
    val activeSessionIds get() = activityService.activeSessionIds
    val accountLastActiveTime get() = activityService.accountLastActiveTime
    val activeAccountStartTimes get() = activityService.activeAccountStartTimes

    val config: StateFlow<AppConfig> get() = activityService.config
    val officialModels: StateFlow<List<OfficialCatalogModel>> get() = activityService.officialModels

    fun setActivityAutoScroll(enabled: Boolean) = effectiveDelegate.setAutoScroll(enabled)
    fun setAutoScroll(enabled: Boolean) = effectiveDelegate.setAutoScroll(enabled)
    fun clearActivityLogs() = effectiveDelegate.clearLogs()
    fun clearLogs() = effectiveDelegate.clearLogs()
    fun setActivityPage(page: Int) = effectiveDelegate.setPage(page)
    fun setPage(page: Int) = effectiveDelegate.setPage(page)
    fun setActivityPageSize(size: Int) = effectiveDelegate.setPageSize(size)
    fun setPageSize(size: Int) = effectiveDelegate.setPageSize(size)
    fun jumpToLatestActivityPage() = effectiveDelegate.jumpToLatestPage()
    fun jumpToLatestPage() = effectiveDelegate.jumpToLatestPage()
    fun togglePrivacyMode() = effectiveDelegate.togglePrivacyMode()
}
