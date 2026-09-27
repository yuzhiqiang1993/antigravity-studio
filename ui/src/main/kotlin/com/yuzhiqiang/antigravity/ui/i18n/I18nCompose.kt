package com.yuzhiqiang.antigravity.ui.i18n

import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.i18n.StringsZh

val LocalStrings = compositionLocalOf<Strings> { StringsZh }

@Composable
fun strings(): Strings = LocalStrings.current
