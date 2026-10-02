package com.yuzhiqiang.antigravity.i18n

import com.yuzhiqiang.antigravity.i18n.sections.ActivityStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.AdvancedStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.AdvancedStringsZh
import com.yuzhiqiang.antigravity.i18n.sections.SettingsStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.SettingsStringsZh
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class LocalizedDialogStringsTest {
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
            SettingsStringsEn.settingsActivityPersistenceTitle,
            SettingsStringsEn.settingsActivityPersistenceDesc,
            SettingsStringsEn.settingsActivityRetentionTitle,
            SettingsStringsEn.settingsActivityRetentionDesc("12.5 MB"),
            AdvancedStringsEn.formatCountdownDays(7),
            SettingsStringsEn.settingsActivityClearDatabase,
            SettingsStringsEn.settingsCustomPricingFileDialogTitle,
            ActivityStringsEn.activityDetailCopyCurl,
            ActivityStringsEn.activityDetailCurlCopied
        )
        for (text in texts) {
            assertTrue(text.isNotBlank())
            assertFalse(Regex("\\p{IsHan}").containsMatchIn(text), text)
        }
    }
}
