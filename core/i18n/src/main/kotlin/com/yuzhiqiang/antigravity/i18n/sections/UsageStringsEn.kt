package com.yuzhiqiang.antigravity.i18n.sections

object UsageStringsEn : UsageStrings {
    override val navUsage: String = "Usage"
    override val usageTokensCount: (tokens: String) -> String = { tokens -> "$tokens Tokens" }
    override val usageCostValue: (cost: String) -> String = { cost -> "$$cost" }
    override val usageCostLowerBound: (cost: String) -> String = { cost -> "$$cost" }
    override val usageCostUnavailable: String = "Unpriced"

    override val usageTimeRangeCustom: String = "Date Selection"

    override val usageSourceAll: String = "All Sources"
    override val usageSourceApp: String = "Antigravity 2.0"
    override val usageSourceIde: String = "Antigravity IDE"
    override val usageSourceCli: String = "Antigravity CLI"
    override val usageSourceVsCode: String = "VS Code"
    override val usageModelAll: String = "All Models"
    override val usageFilterModelTooltip: String = "Filter usage by AI model"
    override val usageFilterSourceTooltip: String = "Filter usage by client source (Antigravity 2.0 / Antigravity IDE / Antigravity CLI / VS Code)"
    override val usageAutoRefreshTooltip: String = "Set usage dashboard auto-refresh interval"
    override val usageDateRangeTooltip: String = "Select custom date range for usage stats"

    override val usageAutoRefreshOff: String = "Off"
    override val usageAutoRefreshSeconds: (seconds: Int) -> String = { seconds -> "${seconds}s" }

    override val usageSupportDateAndTime: String = "Date & Time Supported"
    override val usageStartTimeLabel: String = "Start Time"
    override val usageEndTimeLabel: String = "End Time"
    override val usageFollowNowLabel: String = "End time follows current moment"
    override val usagePresetToday: String = "Today"
    override val usagePreset1Day: String = "1 Day"
    override val usagePreset7Days: String = "7 Days"
    override val usagePreset14Days: String = "14 Days"
    override val usagePreset30Days: String = "30 Days"
    private val monthNames = arrayOf("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
    override fun usageCalendarYearMonth(year: Int, month: Int): String = "${monthNames.getOrElse(month - 1) { month.toString() }} $year"
    override val usageCalendarWeekdays: List<String> = listOf("Su", "Mo", "Tu", "We", "Th", "Fr", "Sa")

    override val usageKpiCostTitle: String = "Estimated Cost"
    override val usageKpiTotalTokensTitle: String = "Total Tokens"
    override val usageTotalInputTitle: String = "Input"
    override val usageTotalOutputTitle: String = "Output"
    override val usageCacheCardTitle: String = "Cache"
    override val usageSavedAmountLabel: String = "Cost Saved"
    override val usageUncachedInputLabel: String = "Uncached Input"
    override val usageCacheHitLabel: String = "Cache Read"
    override val usageGenerationLabel: String = "Generation"
    override val usageKpiCallsTitle: String = "API Requests"


    override val usageTrendChartTitle: String = "Daily Consumption Trend"
    override val usageHourlyTrendChartTitle: String = "Hourly Consumption Trend"
    override val usageTrendChartEmpty: String = "No token usage data in the selected time range"
    override val usageTokenPromptInput: String = "Prompt Input"
    override val usageTokenCacheRead: String = "Cache Read"
    override val usageTokenModelOutput: String = "Model Output"
    override val usageTokenThinking: String = "Thinking"
    override val usageTokenUnattributed: String = "Unattributed"



    override val usageTopModelsTitle: String = "Model Distribution"
    override val usageTopModelsEmpty: String = "No model usage recorded"
    override val usageModelCount: (count: Int) -> String = { count -> "$count models" }


    override val usageRefreshSuccessNotice: (convoCount: Long) -> String = { convoCount ->
        "Usage stats refreshed across $convoCount conversations"
    }
    override val usageRefreshFailedNotice: String = "Failed to refresh usage statistics"

    override val settingsCustomPricingTitle: String = "Custom Pricing Source"
    override val settingsCustomPricingDesc: String =
        "Specify a local LiteLLM pricing JSON file path to override model cost estimation"
    override val settingsCustomPricingSelectFile: String = "Select JSON"
}
