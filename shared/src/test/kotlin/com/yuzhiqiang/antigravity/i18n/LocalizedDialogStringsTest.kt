package com.yuzhiqiang.antigravity.i18n

import com.yuzhiqiang.antigravity.i18n.sections.ActivityStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.AdvancedStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.AdvancedStringsZh
import com.yuzhiqiang.antigravity.i18n.sections.CoreStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.CoreStringsZh
import com.yuzhiqiang.antigravity.i18n.sections.SettingsStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.SettingsStringsZh
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class LocalizedDialogStringsTest {
    @Test
    fun screeningArgumentsPreserveCountsAndRecommendation() {
        assertEquals("3次 (推荐)", CoreStringsZh.accountsClaudeScreeningRoundOption(3, true))
        assertEquals("3 rounds (Recommended)", CoreStringsEn.accountsClaudeScreeningRoundOption(3, true))
        for (rounds in listOf(4, 5)) {
            assertEquals("${rounds}次", CoreStringsZh.accountsClaudeScreeningRoundOption(rounds, false))
            assertEquals("$rounds rounds", CoreStringsEn.accountsClaudeScreeningRoundOption(rounds, false))
        }
        assertEquals("选择待检测账号 (2/17)", CoreStringsZh.accountsClaudeScreeningSelectAccounts(2, 17))
        assertEquals("Select accounts to test (2/17)", CoreStringsEn.accountsClaudeScreeningSelectAccounts(2, 17))
        for (count in listOf(0, 23)) {
            assertEquals("已保存 $count 个账号的检测结果", CoreStringsZh.accountsClaudeScreeningResultsSaved(count))
            assertEquals("Saved test results for $count accounts", CoreStringsEn.accountsClaudeScreeningResultsSaved(count))
        }
    }

    @Test
    fun retentionArgumentsPreserveDatabaseSizeAndDays() {
        val size = "12.5 MB"
        assertEquals(
            "超出设定天数的历史数据将自动清理（当前数据库文件：$size）",
            SettingsStringsZh.settingsActivityRetentionDesc(size)
        )
        assertEquals(
            "History older than the retention period is automatically deleted (current database size: $size)",
            SettingsStringsEn.settingsActivityRetentionDesc(size)
        )
        for (days in listOf(3L, 7L, 14L, 30L)) {
            assertEquals("${days}天", AdvancedStringsZh.formatCountdownDays(days))
            assertEquals("${days}d", AdvancedStringsEn.formatCountdownDays(days))
        }
    }

    @Test
    fun touchedEnglishStringsAreNonBlankAndContainNoChinese() {
        // 只检查本轮替换的展示字段，不扫描全库或协议字符串。
        val texts = listOf(
            CoreStringsEn.accountsClaudeScreeningSyncingModels,
            CoreStringsEn.accountsClaudeScreeningNoModels,
            CoreStringsEn.accountsClaudeScreeningRefreshModels,
            CoreStringsEn.accountsClaudeScreeningRoundOption(3, true),
            CoreStringsEn.accountsClaudeScreeningRoundOption(5, false),
            CoreStringsEn.accountsClaudeScreeningSelectAccounts(2, 17),
            CoreStringsEn.accountsClaudeScreeningStatusPending,
            CoreStringsEn.accountsClaudeScreeningStatusOccasionalRateLimit,
            CoreStringsEn.accountsClaudeScreeningStatusFirstRateLimit,
            CoreStringsEn.accountsClaudeScreeningResultsSaved(23),
            CoreStringsEn.accountsClaudeScreeningRunInBackground,
            SettingsStringsEn.settingsActivityPersistenceTitle,
            SettingsStringsEn.settingsActivityPersistenceDesc,
            SettingsStringsEn.settingsActivityRetentionTitle,
            SettingsStringsEn.settingsActivityRetentionDesc("12.5 MB"),
            AdvancedStringsEn.formatCountdownDays(7),
            SettingsStringsEn.settingsActivityClearDatabase,
            SettingsStringsEn.settingsCustomPricingFileDialogTitle,
            SettingsStringsEn.settingsAiTitleCloudTitle,
            SettingsStringsEn.settingsAiTitleCloudDesc,
            ActivityStringsEn.activityDetailCopyCurl,
            ActivityStringsEn.activityDetailCurlCopied
        )
        for (text in texts) {
            assertTrue(text.isNotBlank())
            assertFalse(Regex("\\p{IsHan}").containsMatchIn(text), text)
        }
    }
}
