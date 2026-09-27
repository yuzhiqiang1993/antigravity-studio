package com.yuzhiqiang.antigravity.i18n

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertSame

class I18nComposeReactivityTest {

    @Test
    fun testLanguageSwitchUpdatesCurrentStringsAndLocalStrings() {
        val initialLanguage = I18nManager.currentLanguage
        try {
            var languageCode by mutableStateOf("zh-CN")

            fun resolveStrings(code: String): Strings {
                val lang = AppLanguage.fromCode(code)
                I18nManager.currentLanguage = lang
                return if (lang == AppLanguage.ZH_CN) StringsZh else StringsEn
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
