package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class AccountsSortMenuSnapshotTest {
    @Test
    fun renderSortMenuInBothLanguagesAndThemes() {
        for (english in listOf(false, true)) {
            for (theme in listOf("light", "dark")) {
                val strings = if (english) StringsEn else StringsZh
                val scene = ImageComposeScene(width = 800, height = 1800, density = Density(2f)) {
                    CompositionLocalProvider(LocalStrings provides strings) {
                        AntigravityTheme(themeMode = theme) {
                            Column(
                                modifier = Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface).padding(16.dp),
                                verticalArrangement = Arrangement.spacedBy(12.dp)
                            ) {
                                Surface(color = MaterialTheme.colorScheme.surfaceContainerHigh) {
                                    Column(modifier = Modifier.width(352.dp).padding(4.dp)) {
                                        AccountsSortMenuContent(
                                            sortMode = AccountsSortMode.GEMINI_WEEKLY_RESET_ASC,
                                            onSortModeChange = {},
                                            direction = AccountsSortDirection.DESC,
                                            onDirectionChange = {},
                                            scope = AccountsScope.UNRESTRICTED,
                                            onScopeChange = {},
                                            pinActive = true,
                                            onPinActiveChange = {},
                                            s = strings,
                                            totalCount = 3,
                                            normalCount = 2,
                                            restrictedCount = 1
                                        )
                                    }
                                }
                                Text("1/3 · ${strings.accountsCountNormal} 2 · ${strings.accountsBadgeRestricted} 1")
                                Text(strings.accountsGeminiStandbyHint, style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                }
                try {
                    val bytes = requireNotNull(scene.render().encodeToData(EncodedImageFormat.PNG)).bytes
                    val output = File("build/accounts_sort_menu_${if (english) "en" else "zh"}_$theme.png")
                    output.parentFile.mkdirs()
                    output.writeBytes(bytes)
                    assertTrue(bytes.size > 5000)
                } finally {
                    scene.close()
                }
            }
        }
    }

}
