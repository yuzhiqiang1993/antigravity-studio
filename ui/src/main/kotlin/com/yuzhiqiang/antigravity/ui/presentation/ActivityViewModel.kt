package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/**
 * 活动调用日志与指标分析 ViewModel。
 * 直接依赖 [ConfigStore] 与仓储层，摆脱对上帝类 [AppRuntime] 的中转依赖。
 */
class ActivityViewModel(
    val configStore: ConfigStore,
    scope: CoroutineScope? = null,
    delegate: ActivityDelegate? = null
) : ViewModel() {

    constructor(runtime: AppRuntime) : this(
        configStore = runtime.configStore,
        scope = runtime.scope,
        delegate = runtime.activityDelegate
    )

    private val effectiveDelegate = delegate ?: ActivityDelegate(
        scope = scope ?: viewModelScope,
        configStore = configStore
    )

    val currentPage get() = effectiveDelegate.currentPage
    val pageSize get() = effectiveDelegate.pageSize
    val totalCount get() = effectiveDelegate.totalCount
    val activityLogs get() = effectiveDelegate.activityLogs
    val proxySummaryMetrics get() = effectiveDelegate.proxySummaryMetrics
    val isPrivacyMode get() = effectiveDelegate.isPrivacyMode

    val config: StateFlow<AppConfig> get() = configStore.configState
    val officialModels: StateFlow<List<OfficialCatalogModel>> get() = OfficialCatalogProbe.officialModelsFlow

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
