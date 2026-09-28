package com.yuzhiqiang.antigravity.i18n

enum class AppLanguage(val code: String, val displayName: String) {
    ZH_CN("zh-CN", "简体中文"),
    EN_US("en-US", "English");

    val strings: Strings
        get() = if (this == ZH_CN) StringsZh else StringsEn

    companion object {
        fun fromCode(code: String): AppLanguage =
            entries.firstOrNull { it.code.equals(code, ignoreCase = true) } ?: ZH_CN
    }
}

object I18nManager {
    @Volatile
    var currentLanguage: AppLanguage = AppLanguage.ZH_CN

    fun getStrings(language: AppLanguage): Strings = language.strings

    val strings: Strings
        get() = currentLanguage.strings
}

fun currentStrings(): Strings = I18nManager.strings

