package com.yuzhiqiang.antigravity.i18n.sections

object UsageStringsZh : UsageStrings {
    override val navUsage: String = "用量"
    override val usageTokensCount: (tokens: String) -> String = { tokens -> "$tokens Tokens" }
    override val usageCostValue: (cost: String) -> String = { cost -> "$$cost" }
    override val usageCostLowerBound: (cost: String) -> String = { cost -> "$$cost" }
    override val usageCostUnavailable: String = "未定价"

    override val usageTimeRangeCustom: String = "日期选择"

    override val usageSourceAll: String = "全部来源"
    override val usageSourceApp: String = "Antigravity 2.0"
    override val usageSourceIde: String = "Antigravity IDE"
    override val usageSourceCli: String = "Antigravity CLI"
    override val usageSourceVsCode: String = "VS Code"
    override val usageModelAll: String = "全部模型"
    override val usageFilterModelTooltip: String = "按调用的 AI 模型筛选用量"
    override val usageFilterSourceTooltip: String = "按客户端来源筛选用量（Antigravity 2.0 / Antigravity IDE / Antigravity CLI / VS Code）"
    override val usageAutoRefreshTooltip: String = "设置用量大盘自动刷新频率"
    override val usageDateRangeTooltip: String = "自定义用量统计起止日期区间"

    override val usageAutoRefreshOff: String = "关闭"
    override val usageAutoRefreshSeconds: (seconds: Int) -> String = { seconds -> "${seconds}s" }

    override val usageSupportDateAndTime: String = "支持日期与时间"
    override val usageStartTimeLabel: String = "开始时间"
    override val usageEndTimeLabel: String = "结束时间"
    override val usageFollowNowLabel: String = "结束时间跟随当前时刻"
    override val usagePresetToday: String = "今天"
    override val usagePreset1Day: String = "1 天"
    override val usagePreset7Days: String = "7 天"
    override val usagePreset14Days: String = "14 天"
    override val usagePreset30Days: String = "30 天"
    override fun usageCalendarYearMonth(year: Int, month: Int): String = "${year}年${month}月"
    override val usageCalendarWeekdays: List<String> = listOf("日", "一", "二", "三", "四", "五", "六")

    override val usageKpiCostTitle: String = "预估总花费"
    override val usageKpiTotalTokensTitle: String = "总 Token 消耗"
    override val usageTotalInputTitle: String = "输入"
    override val usageTotalOutputTitle: String = "输出"
    override val usageCacheCardTitle: String = "缓存"
    override val usageSavedAmountLabel: String = "已省成本"
    override val usageUncachedInputLabel: String = "普通输入"
    override val usageCacheHitLabel: String = "缓存读取"
    override val usageGenerationLabel: String = "内容生成"
    override val usageKpiCallsTitle: String = "API 调用次数"


    override val usageTrendChartTitle: String = "每日消耗走势"
    override val usageHourlyTrendChartTitle: String = "每小时消耗走势"
    override val usageTrendChartEmpty: String = "当前时间范围暂无 Token 消耗数据"
    override val usageTokenPromptInput: String = "Prompt 输入"
    override val usageTokenCacheRead: String = "缓存读取"
    override val usageTokenModelOutput: String = "模型输出"
    override val usageTokenThinking: String = "思考推理"
    override val usageTokenUnattributed: String = "未归因"



    override val usageTopModelsTitle: String = "热门模型使用排行"
    override val usageTopModelsEmpty: String = "暂无模型使用记录"
    override val usageModelCount: (count: Int) -> String = { count -> "$count 个模型" }


    override val usageRefreshSuccessNotice: (convoCount: Long) -> String = { convoCount ->
        "用量数据已更新，共统计 $convoCount 个会话"
    }
    override val usageRefreshFailedNotice: String = "刷新用量失败"

    override val settingsCustomPricingTitle: String = "自定义费率来源"
    override val settingsCustomPricingDesc: String =
        "指定本地 LiteLLM 费率 JSON 文件或自定义覆盖路径，用于用量大盘费用折算"
    override val settingsCustomPricingSelectFile: String = "选择 JSON"
}
