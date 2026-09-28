package com.yuzhiqiang.antigravity.ui.i18n

import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.i18n.StringsZh

val LocalStrings = compositionLocalOf<Strings> { StringsZh }
val LocalAppLanguage = compositionLocalOf { AppLanguage.ZH_CN }

@Composable
fun strings(): Strings = LocalStrings.current
