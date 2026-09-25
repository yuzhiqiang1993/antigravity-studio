package com.yuzhiqiang.antigravity.i18n

import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf

val LocalStrings = compositionLocalOf<Strings> { StringsZh }

@Composable
fun strings(): Strings = LocalStrings.current
