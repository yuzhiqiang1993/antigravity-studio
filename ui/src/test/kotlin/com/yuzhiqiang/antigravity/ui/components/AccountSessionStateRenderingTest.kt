package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.layout.padding
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.runtime.remember
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.unit.dp
import androidx.compose.ui.use
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import java.io.File
import kotlin.test.*

@OptIn(ExperimentalComposeUiApi::class)
class AccountSessionStateRenderingTest {
    private val account = AccountInfo("sample", AccountProfile("sample@example.invalid"), OAuthTokens("", "", System.currentTimeMillis() / 1000 + 3600))
    private fun texts(node: SemanticsNode): List<String> =
        node.config.getOrNull(SemanticsProperties.Text).orEmpty().map { it.text } + node.children.flatMap(::texts)

    @Test
    fun unknownOnlyIsVisibleWhileWorkingAndCompletedRemainDistinctInBothLanguages() {
        for ((language, strings) in listOf("zh" to StringsZh, "en" to StringsEn)) {
            for (mode in listOf("light", "dark")) {
                for ((name, active, unknown) in listOf(Triple("unknown", false, true), Triple("working", true, true), Triple("completed", false, false))) {
                    ImageComposeScene(440, 460) {
                        CompositionLocalProvider(LocalDesktopPlatform provides remember { FakeDesktopPlatform() }, LocalStrings provides strings) {
                            AntigravityTheme(themeMode = mode) {
                                StudioAccountCard(
                                    account, null,
                                    AccountCardState(isIdeActive = true, isPrivacyMode = true, isActivelyServing = active, hasUncertainSession = unknown),
                                    AccountCardActions({}, {}, {}, {}, onWake = {}),
                                    Modifier.padding(12.dp)
                                )
                            }
                        }
                    }.use { scene ->
                        scene.render().use { image ->
                            val output = File("build/reports/session-card/$language-$mode-$name.png")
                            output.parentFile.mkdirs()
                            output.writeBytes(requireNotNull(image.encodeToData()).bytes)
                        }
                        val visible = scene.semanticsOwners.flatMap { texts(it.rootSemanticsNode) }
                        assertEquals(unknown && !active, strings.accountsSessionStateUnknown in visible)
                        assertFalse(account.email in visible, "隐私模式不展示完整邮箱")
                    }
                }
            }
        }
    }
}
