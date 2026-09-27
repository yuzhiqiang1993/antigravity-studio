package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Density
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

/**
 * 接力设置弹窗的视觉快照自检（用于本地核对布局高度与信息密度）。
 */
@OptIn(ExperimentalComposeUiApi::class)
class RelayDialogSnapshotTest {

    @Test
    fun renderPanelSnapshot() {
        render("light", AccountPoolRelayStrategy.FAILOVER_RELAY)
    }

    @Test
    fun renderPanelSnapshotDark() {
        render("dark", AccountPoolRelayStrategy.FAILOVER_RELAY)
    }

    @Test
    fun renderPanelSnapshotRoundRobin() {
        render("round_robin", AccountPoolRelayStrategy.ROUND_ROBIN)
    }

    @Test
    fun renderPanelSnapshotEn() {
        render("en_light", AccountPoolRelayStrategy.FAILOVER_RELAY, com.yuzhiqiang.antigravity.i18n.AppLanguage.EN_US)
    }

    @Test
    fun renderPanelSnapshotEnDark() {
        render("en_dark", AccountPoolRelayStrategy.FAILOVER_RELAY, com.yuzhiqiang.antigravity.i18n.AppLanguage.EN_US)
    }

    private fun render(
        themeMode: String,
        strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
        language: com.yuzhiqiang.antigravity.i18n.AppLanguage = com.yuzhiqiang.antigravity.i18n.AppLanguage.ZH_CN
    ) {
        val accounts = mockAccounts()
        val scene = ImageComposeScene(
            width = 1600,
            height = 1180,
            density = Density(2f)
        ) {
            val isDarkTheme = themeMode.contains("dark")
            AntigravityTheme(themeMode = if (isDarkTheme) "dark" else "light") {
                androidx.compose.runtime.CompositionLocalProvider(
                    com.yuzhiqiang.antigravity.ui.i18n.LocalStrings provides (if (language == com.yuzhiqiang.antigravity.i18n.AppLanguage.EN_US) com.yuzhiqiang.antigravity.i18n.StringsEn else com.yuzhiqiang.antigravity.i18n.StringsZh)
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.surfaceVariant)
                    ) {
                        AccountPoolRelayPanel(
                            config = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = strategy
                            ),
                        accounts = accounts,
                        hostAccounts = listOf(accounts.first()),
                        hostServingAccounts = emptyMap(),
                        quotas = mockQuotas(accounts),
                        onSave = {},
                        onDismiss = {}
                    )
                }
            }
        }
    }
        try {
            val image = scene.render()
            val data = image.encodeToData(EncodedImageFormat.PNG) ?: error("PNG 编码失败")
            val target = File("build/relay_panel_snapshot_$themeMode.png")
            target.parentFile?.mkdirs()
            target.writeBytes(data.bytes)
            assertTrue(target.length() > 5_000, "快照应包含完整弹窗内容（$themeMode）")
            println("快照已输出: ${target.absolutePath}")

            val brainDir = File("/Users/fixture/.gemini/antigravity/brain/51f62722-b0a9-46c3-88c2-b19d03538001")
            if (brainDir.exists()) {
                File(brainDir, "relay_panel_snapshot_$themeMode.png").writeBytes(data.bytes)
            }
        } finally {
            scene.close()
        }
    }

    private fun mockAccounts(): List<AccountInfo> {
        val emails = listOf(
            "demo032@lab.test",
            "demo016@lab.test",
            "demo033@lab.test",
            "long.account.demo@lab.test",
            "demo028@lab.test",
            "demo035@lab.test",
            "demo036@lab.test",
            "demo037@lab.test"
        )
        return emails.mapIndexed { index, email ->
            AccountInfo(
                id = "acc_$index",
                profile = AccountProfile(email = email, tier = AccountTier.PRO),
                tokens = OAuthTokens(
                    accessToken = "token_$index",
                    refreshToken = "refresh_$index",
                    expiryTimestamp = System.currentTimeMillis() / 1000 + 3600
                ),
                isActive = index == 0
            )
        }
    }

    private fun mockQuotas(accounts: List<AccountInfo>): Map<String, AccountQuotaSnapshot> {
        val percents = listOf(87, 96, 91, 71, 75, 63, 45, 28)
        return accounts.mapIndexed { index, account ->
            val pct = percents.getOrElse(index) { 50 }
            account.id to AccountQuotaSnapshot(
                accountId = account.id,
                email = account.email,
                tier = AccountTier.PRO,
                isPro = true,
                groups = listOf(
                    quotaGroup("gemini", pct, pct - 4),
                    quotaGroup("claude", pct - 2, pct - 6)
                )
            )
        }.toMap()
    }

    private fun quotaGroup(family: String, fiveHour: Int, weekly: Int): QuotaGroup = QuotaGroup(
        family = family,
        label = family,
        displayName = family,
        buckets = listOf(
            ModelQuotaInfo(
                id = "$family-5h",
                displayName = "五小时额度",
                family = family,
                window = QuotaWindow.FIVE_HOUR,
                remainingFraction = fiveHour / 100.0,
                percentage = fiveHour
            ),
            ModelQuotaInfo(
                id = "$family-weekly",
                displayName = "周额度",
                family = family,
                window = QuotaWindow.WEEKLY,
                remainingFraction = weekly / 100.0,
                percentage = weekly
            )
        )
    )
}
