package com.yuzhiqiang.antigravity.i18n.sections

interface UsageStrings {
    val navUsage: String
    val usageTokensCount: (tokens: String) -> String
    val usageCostValue: (cost: String) -> String
    val usageCostLowerBound: (cost: String) -> String
    val usageCostUnavailable: String

    val usageTimeRangeCustom: String

    // 数据来源与模型筛选
    val usageSourceAll: String
    val usageSourceIde: String
    val usageSourceApp: String
    val usageSourceCli: String
    val usageSourceVsCode: String
    val usageModelAll: String
    val usageFilterModelTooltip: String
    val usageFilterSourceTooltip: String
    val usageAutoRefreshTooltip: String
    val usageDateRangeTooltip: String

    // 定时自动刷新
    val usageAutoRefreshOff: String
    val usageAutoRefreshSeconds: (seconds: Int) -> String

    // 复合日期时间选择器
    val usageSupportDateAndTime: String
    val usageStartTimeLabel: String
    val usageEndTimeLabel: String
    val usageFollowNowLabel: String
    val usagePresetToday: String
    val usagePreset1Day: String
    val usagePreset7Days: String
    val usagePreset14Days: String
    val usagePreset30Days: String
    fun usageCalendarYearMonth(year: Int, month: Int): String
    val usageCalendarWeekdays: List<String>

    val usageKpiCostTitle: String
    val usageKpiTotalTokensTitle: String
    val usageTotalInputTitle: String
    val usageTotalOutputTitle: String
    val usageCacheCardTitle: String
    val usageSavedAmountLabel: String
    val usageUncachedInputLabel: String
    val usageCacheHitLabel: String
    val usageGenerationLabel: String
    val usageKpiCallsTitle: String


    // 图表与构成
    val usageTrendChartTitle: String
    val usageHourlyTrendChartTitle: String
    val usageTrendChartEmpty: String
    val usageTokenPromptInput: String
    val usageTokenCacheRead: String
    val usageTokenModelOutput: String
    val usageTokenThinking: String
    val usageTokenUnattributed: String



    // 热门模型与来源
    val usageTopModelsTitle: String
    val usageTopModelsEmpty: String
    val usageModelCount: (count: Int) -> String


    val usageRefreshSuccessNotice: (convoCount: Long) -> String
    val usageRefreshFailedNotice: String

    val settingsCustomPricingTitle: String
    val settingsCustomPricingDesc: String
    val settingsCustomPricingSelectFile: String
}
