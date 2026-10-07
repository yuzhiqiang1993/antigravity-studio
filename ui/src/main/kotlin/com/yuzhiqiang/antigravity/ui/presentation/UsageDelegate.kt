package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import com.yuzhiqiang.antigravity.i18n.currentStrings
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/**
 * 用量统计表现层委托
 */
class UsageDelegate(
    private val scope: CoroutineScope,
    private val usageService: UsageService
) {
    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    val usageStats: StateFlow<DeepUsageStats> = usageService.usageStats
    val isRefreshing: StateFlow<Boolean> = usageService.isRefreshing
    val isInitialLoading: StateFlow<Boolean> = usageService.isInitialLoading
    val selectedTimeRange: StateFlow<UsageTimeRange> = usageService.selectedTimeRange
    val customDateRange: StateFlow<CustomDateRange?> = usageService.customDateRange
    val selectedSources: StateFlow<Set<String>> = usageService.selectedSources
    val selectedModel: StateFlow<String?> = usageService.selectedModel

    val autoRefreshInterval = usageService.autoRefreshInterval

    fun setAutoRefreshInterval(seconds: Int) = usageService.setAutoRefreshInterval(seconds)

    private val settingCommands = SettingCommandRunner(scope) { error ->
        showNotice(error.message ?: currentStrings().commonUnknown, NoticeKind.ERROR)
    }

    fun updateCustomPricingPath(path: String?) = settingCommands.submit {
        usageService.updateCustomPricingPath(path)
    }

    /**
     * 手动触发刷新用量统计
     */
    fun refresh(force: Boolean = true) {
        com.yuzhiqiang.antigravity.logging.AppLog.i("Usage/Delegate") { "用户手动触发刷新用量统计 (force=$force)" }
        scope.launch {
            val result = usageService.refresh(force = force)
            val s = currentStrings()
            result.onSuccess { stats ->
                com.yuzhiqiang.antigravity.logging.AppLog.i("Usage/Delegate") { "用量统计刷新成功: 会话总数=${stats.totalConversations}, 总Token=${stats.totalTokens}" }
                showNotice(s.usageRefreshSuccessNotice(stats.totalConversations), NoticeKind.SUCCESS)
            }.onFailure { error ->
                com.yuzhiqiang.antigravity.logging.AppLog.e("Usage/Delegate", error) { "用量统计刷新失败: ${error.message}" }
                showNotice(error.message ?: s.usageRefreshFailedNotice, NoticeKind.ERROR)
            }
        }
    }

    private var filterJob: kotlinx.coroutines.Job? = null

    /**
     * 切换时间筛选范围
     */
    fun setTimeRange(timeRange: UsageTimeRange, customRange: CustomDateRange? = null) {
        filterJob?.cancel()
        filterJob = scope.launch {
            usageService.setTimeRange(timeRange, customRange)
        }
    }

    /**
     * 切换模型筛选
     */
    fun setSelectedModel(model: String?) {
        filterJob?.cancel()
        filterJob = scope.launch {
            usageService.setSelectedModel(model)
        }
    }

    /**
     * 切换来源筛选
     */
    fun toggleSource(source: String) {
        filterJob?.cancel()
        filterJob = scope.launch {
            val current = selectedSources.value
            val next = if (source == "all") {
                setOf("all")
            } else {
                val withoutAll = current.filter { it != "all" }.toMutableSet()
                if (withoutAll.contains(source)) {
                    withoutAll.remove(source)
                } else {
                    withoutAll.add(source)
                }
                if (withoutAll.isEmpty()) setOf("all") else withoutAll
            }
            usageService.setSelectedSources(next)
        }
    }

}
