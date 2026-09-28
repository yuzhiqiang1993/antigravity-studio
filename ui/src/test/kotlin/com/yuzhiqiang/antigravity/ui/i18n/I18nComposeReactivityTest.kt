package com.yuzhiqiang.antigravity.ui.i18n

import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.screens.usage.UsageNumberFormatter
import com.yuzhiqiang.antigravity.ui.session.components.cleanDisplayTitle
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertSame

class I18nComposeReactivityTest {

    @Test
    fun testAppLanguageDirectStringsProperty() {
        assertSame(StringsZh, AppLanguage.ZH_CN.strings)
        assertSame(StringsEn, AppLanguage.EN_US.strings)
        assertSame(StringsZh, I18nManager.getStrings(AppLanguage.ZH_CN))
        assertSame(StringsEn, I18nManager.getStrings(AppLanguage.EN_US))
    }

    @Test
    fun testExplicitLanguageFormattingWithoutGlobalStateMutation() {
        // 验证即使 I18nManager 处于英文状态，显式传入 ZH_CN 时仍产出确定性的中文格式
        val initialLanguage = I18nManager.currentLanguage
        try {
            I18nManager.currentLanguage = AppLanguage.EN_US

            val zhFormatted = UsageNumberFormatter.formatTokens(50_000, AppLanguage.ZH_CN)
            assertEquals("5 万", zhFormatted)

            val enFormatted = UsageNumberFormatter.formatTokens(50_000, AppLanguage.EN_US)
            assertEquals("50.0K", enFormatted)

            val zhTitle = cleanDisplayTitle("", "session-abcdef", AppLanguage.ZH_CN)
            assertEquals("研发任务 session-", zhTitle)

            val enTitle = cleanDisplayTitle("", "session-abcdef", AppLanguage.EN_US)
            assertEquals("Dev Task session-", enTitle)
        } finally {
            I18nManager.currentLanguage = initialLanguage
        }
    }

    @Test
    fun testLanguageSwitchUpdatesCurrentStringsAndLocalStrings() {
        val initialLanguage = I18nManager.currentLanguage
        try {
            var languageCode by mutableStateOf("zh-CN")

            fun resolveStrings(code: String): Strings {
                val lang = AppLanguage.fromCode(code)
                I18nManager.currentLanguage = lang
                return lang.strings
            }

            val stringsZh = resolveStrings(languageCode)
            assertSame(StringsZh, stringsZh)
            assertEquals(AppLanguage.ZH_CN, I18nManager.currentLanguage)

            languageCode = "en-US"
            val stringsEn = resolveStrings(languageCode)
            assertSame(StringsEn, stringsEn)
            assertEquals(AppLanguage.EN_US, I18nManager.currentLanguage)

            languageCode = "zh-CN"
            val stringsZhAgain = resolveStrings(languageCode)
            assertSame(StringsZh, stringsZhAgain)
            assertEquals(AppLanguage.ZH_CN, I18nManager.currentLanguage)
        } finally {
            I18nManager.currentLanguage = initialLanguage
        }
    }
}

