package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue
import kotlin.test.assertEquals

@OptIn(ExperimentalComposeUiApi::class)
class AccountTagSearchFieldSnapshotTest {
    @Test
    fun renderSearchAndTagMenuInBothLanguagesAndThemes() {
        for (english in listOf(false, true)) {
            for (theme in listOf("light", "dark")) {
                val s = if (english) StringsEn else StringsZh
                val tag = if (english) "Reserved" else "保留"
                var selectedResult: String? = "initial"
                var queryResult = "initial"
                var manageRequested = false
                val scene = ImageComposeScene(width = 760, height = 720, density = Density(2f)) {
                    CompositionLocalProvider(LocalStrings provides s) {
                        AntigravityTheme(themeMode = theme, themePalette = "white") {
                            Column(
                                modifier = Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surface).padding(20.dp),
                                verticalArrangement = Arrangement.spacedBy(12.dp)
                            ) {
                                for ((query, selected) in listOf("" to null, "" to tag, "alice" to tag)) {
                                    AccountTagSearchField(
                                        searchQuery = query, onSearchQueryChange = { queryResult = it },
                                        selectedTag = selected, onSelectTag = { selectedResult = it },
                                        allAvailableTags = listOf(tag), tagCounts = mapOf(tag to 3),
                                        totalCount = 20, onManageTags = {}, s = s,
                                        modifier = Modifier.width(340.dp)
                                    )
                                }
                                Surface(color = MaterialTheme.colorScheme.surfaceContainerHigh) {
                                    Column(modifier = Modifier.width(220.dp).padding(4.dp)) {
                                        AccountTagFilterMenuContent(
                                            selectedTag = tag, onSelectTag = { selectedResult = it },
                                            allAvailableTags = listOf(tag), tagCounts = mapOf(tag to 3),
                                            totalCount = 20, onManageTags = { manageRequested = true }, s = s
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
                try {
                    val bytes = requireNotNull(scene.render().encodeToData(EncodedImageFormat.PNG)).bytes
                    val output = File("build/account_tag_search_${if (english) "en" else "zh"}_$theme.png")
                    output.parentFile.mkdirs()
                    output.writeBytes(bytes)
                    assertTrue(bytes.size > 5000)
                    fun click(x: Float, y: Float) {
                        scene.sendPointerEvent(PointerEventType.Press, Offset(x, y))
                        scene.sendPointerEvent(PointerEventType.Release, Offset(x, y))
                        scene.render()
                    }
                    click(if (english) 196f else 140f, 184f)
                    assertEquals(null, selectedResult, "Tag clear button must reset the filter")
                    click(554f, 288f)
                    assertEquals("", queryResult, "Search clear button must only clear search text")
                    click(200f, 456f)
                    assertEquals(null, selectedResult, "Selecting the active tag must reset the filter")
                    click(200f, 392f)
                    assertEquals(null, selectedResult, "All must show accounts regardless of their tags")
                    click(200f, 536f)
                    assertTrue(manageRequested, "Manage tags must open independently of filtering")
                } finally {
                    scene.close()
                }
            }
        }
    }
}
