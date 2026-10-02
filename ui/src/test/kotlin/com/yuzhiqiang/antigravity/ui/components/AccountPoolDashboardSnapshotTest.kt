package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSummary
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.runtime.remember
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Alignment
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.presentation.PoolQuotaAggregator
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import kotlin.test.Test
import kotlin.test.assertTrue

/**
 * 账号池调度看板视觉快照自检
 */
@OptIn(ExperimentalComposeUiApi::class)
class AccountPoolDashboardSnapshotTest {

    @Test
    fun renderDashboardSnapshotsLight() {
        render("light")
    }

    @Test
    fun renderDashboardSnapshotsDark() {
        render("dark")
    }

    @Test
    fun renderSingleAccountSnapshotsLight() {
        renderSingleAccount("light")
    }

    @Test
    fun renderSingleAccountSnapshotsDark() {
        renderSingleAccount("dark")
    }

    @Test
    fun renderCompactSnapshotsLight() {
        renderCompact("light")
    }

    @Test
    fun renderCompactSnapshotsDark() {
        renderCompact("dark")
    }

    @Test
    fun renderCompactSnapshotsEnglish() {
        renderCompact("light", isEnglish = true)
    }

    private fun render(themeMode: String) {
        val accounts = mockAccounts()
        val quotas = mockQuotas(accounts)
        val hostAccount = accounts.first()
        val standbyAccounts = listOf(accounts[1])

        val scene = ImageComposeScene(
            width = 2400,
            height = 3600,
            density = Density(2f)
        ) {
            val isDarkTheme = themeMode == "dark"
            AntigravityTheme(themeMode = if (isDarkTheme) "dark" else "light") {
                CompositionLocalProvider(LocalDesktopPlatform provides remember { FakeDesktopPlatform() }) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.surface)
                            .padding(24.dp)
                    ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        // 1. 主备接力（待命中）
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                                candidateMinPercent = 5
                            ),
                            hostAccount = hostAccount,
                            servingAccount = null,
                            standbyAccounts = standbyAccounts,
                            isRelaying = false,
                            isPrivacyMode = false,
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )

                        // 2. 主备接力（接力代跑中）
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                                candidateMinPercent = 5
                            ),
                            hostAccount = hostAccount,
                            servingAccount = standbyAccounts.first(),
                            standbyAccounts = standbyAccounts,
                            isRelaying = true,
                            isPrivacyMode = false,
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )

                        // 3. 负载均衡
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.ROUND_ROBIN,
                                candidateMinPercent = 5
                            ),
                            hostAccount = hostAccount,
                            servingAccount = standbyAccounts.first(),
                            standbyAccounts = standbyAccounts,
                            isRelaying = false,
                            isPrivacyMode = false,
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )

                        // 4. 会话隔离
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.STICKY_SESSION,
                                candidateMinPercent = 5
                            ),
                            hostAccount = hostAccount,
                            servingAccount = null,
                            standbyAccounts = standbyAccounts,
                            isRelaying = false,
                            isPrivacyMode = false,
                            boundAccountCounts = mapOf(accounts[1].id to 2),
                            sessionServingAccounts = mapOf(
                                "sess-frontend-opt:gemini" to accounts[1].id,
                                "sess-backend-api:claude" to accounts[1].id
                            ),
                            sessions = listOf(
                                SessionSummary(
                                    id = "sess-frontend-opt",
                                    title = "优化会话隔离交互与设置图标位置",
                                    sourceType = SessionSourceType.VSCODE,
                                    workspacePath = "/workspace/project",
                                    workspaceName = "antigravity-studio-core",
                                    stepCount = 12,
                                    updatedAtEpochMillis = 1774315200000L,
                                    createdAtEpochMillis = 1774311600000L
                                ),
                                SessionSummary(
                                    id = "sess-backend-api",
                                    title = "跨端账号调度与配额聚合计算",
                                    sourceType = SessionSourceType.IDE,
                                    workspacePath = "/workspace/project",
                                    workspaceName = "antigravity-studio-core",
                                    stepCount = 8,
                                    updatedAtEpochMillis = 1774313400000L,
                                    createdAtEpochMillis = 1774308000000L
                                )
                            ),
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )

                        // 5. 未开启状态
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = false,
                                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                                candidateMinPercent = 5
                            ),
                            hostAccount = hostAccount,
                            servingAccount = null,
                            standbyAccounts = standbyAccounts,
                            isRelaying = false,
                            isPrivacyMode = false,
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )

                        Spacer(modifier = Modifier.height(16.dp))

                        // 6. 内嵌顶栏模拟（主备接力 · 待命）
                        SimulatedTopBar(
                            dashboard = {
                                AccountPoolDashboard(
                                    accounts = accounts,
                                    quotas = quotas,
                                    relayConfig = AccountPoolRelayConfig(
                                        enabled = true,
                                        strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                                        candidateMinPercent = 5
                                    ),
                                    hostAccount = hostAccount,
                                    servingAccount = null,
                                    standbyAccounts = standbyAccounts,
                                    isRelaying = false,
                                    isPrivacyMode = false,
                                    onOpenSettings = {},
                                    onToggleEnabled = {},
                                    wrapInCard = false
                                )
                            }
                        )

                        // 7. 内嵌顶栏模拟（主备接力 · 接力代跑中）
                        SimulatedTopBar(
                            dashboard = {
                                AccountPoolDashboard(
                                    accounts = accounts,
                                    quotas = quotas,
                                    relayConfig = AccountPoolRelayConfig(
                                        enabled = true,
                                        strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                                        candidateMinPercent = 5
                                    ),
                                    hostAccount = hostAccount,
                                    servingAccount = standbyAccounts.first(),
                                    standbyAccounts = standbyAccounts,
                                    isRelaying = true,
                                    isPrivacyMode = false,
                                    onOpenSettings = {},
                                    onToggleEnabled = {},
                                    wrapInCard = false
                                )
                            }
                        )

                        // 8. 内嵌顶栏模拟（负载均衡）
                        SimulatedTopBar(
                            dashboard = {
                                AccountPoolDashboard(
                                    accounts = accounts,
                                    quotas = quotas,
                                    relayConfig = AccountPoolRelayConfig(
                                        enabled = true,
                                        strategy = AccountPoolRelayStrategy.ROUND_ROBIN,
                                        candidateMinPercent = 5
                                    ),
                                    hostAccount = hostAccount,
                                    servingAccount = standbyAccounts.first(),
                                    standbyAccounts = standbyAccounts,
                                    isRelaying = false,
                                    isPrivacyMode = false,
                                    onOpenSettings = {},
                                    onToggleEnabled = {},
                                    wrapInCard = false
                                )
                            }
                        )

                        // 9. 内嵌顶栏模拟（未开启状态）
                        SimulatedTopBar(
                            dashboard = {
                                AccountPoolDashboard(
                                    accounts = accounts,
                                    quotas = quotas,
                                    relayConfig = AccountPoolRelayConfig(
                                        enabled = false,
                                        strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                                        candidateMinPercent = 5
                                    ),
                                    hostAccount = hostAccount,
                                    servingAccount = null,
                                    standbyAccounts = standbyAccounts,
                                    isRelaying = false,
                                    isPrivacyMode = false,
                                    onOpenSettings = {},
                                    onToggleEnabled = {},
                                    wrapInCard = false
                                )
                            }
                        )

                        Spacer(modifier = Modifier.height(16.dp))

                        // 10. 三类调度详情 Popover 弹窗直接展开视觉渲染
                        Text(
                            text = "—— 调度详情浮层视觉自检 (三类模式详情) ——",
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(16.dp)
                        ) {
                            // 会话隔离浮层 (500dp)
                            Surface(
                                shape = RoundedCornerShape(12.dp),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                                modifier = Modifier.width(500.dp)
                            ) {
                                val assignedSessions = listOf(
                                    AssignedSessionUiModel(
                                        sessionId = "43434ef2-efe6-44c8-83b0-9e232dd0a5e3",
                                        title = "UI and Interaction Redesign for Session Popover",
                                        clientSource = "Antigravity 2.0",
                                        accountId = accounts[1].id,
                                        accountEmail = accounts[1].email,
                                        updatedAtEpochMillis = 1774315200000L,
                                        isSubagent = false
                                    ),
                                    AssignedSessionUiModel(
                                        sessionId = "89ab32c1-12de-4f56-a789-0123456789ab",
                                        title = "跨端账号调度与配额聚合计算优化实践方案",
                                        clientSource = "VS Code",
                                        accountId = accounts[0].id,
                                        accountEmail = accounts[0].email,
                                        updatedAtEpochMillis = 1774313400000L,
                                        isSubagent = true
                                    ),
                                    AssignedSessionUiModel(
                                        sessionId = "32ac21fc-fade-4262-9ec4-a2dcd0851a54",
                                        title = "子代理任务 (32ac21fc)",
                                        clientSource = "Antigravity 2.0",
                                        accountId = accounts[1].id,
                                        accountEmail = accounts[1].email,
                                        updatedAtEpochMillis = 1774311600000L,
                                        isSubagent = true
                                    )
                                )
                                SessionIsolationPopoverContent(
                                    assignedSessions = assignedSessions,
                                    boundAccountCounts = mapOf(accounts[1].id to 3),
                                    accounts = accounts,
                                    bindingCount = 3,
                                    isPrivacyMode = false,
                                    isDark = isDarkTheme
                                )
                            }

                            // 主备接力浮层 (480dp)
                            Surface(
                                shape = RoundedCornerShape(12.dp),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                                modifier = Modifier.width(480.dp)
                            ) {
                                RelayDispatchPopoverContent(
                                    servingAccount = accounts.first(),
                                    standbyAccounts = standbyAccounts,
                                    summaries = quotas.values.toList(),
                                    isRelaying = false,
                                    isPrivacyMode = false,
                                    threshold = 15,
                                    isDark = isDarkTheme
                                )
                            }
                        }

                        // 负载均衡浮层 (480dp)
                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                            modifier = Modifier.width(480.dp)
                        ) {
                            RoundRobinPoolPopoverContent(
                                accounts = accounts,
                                summaries = quotas.values.toList(),
                                relayConfig = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.ROUND_ROBIN),
                                isPrivacyMode = false,
                                isDark = isDarkTheme
                            )
                        }
                    }
                }
            }
        }
    }

        try {
            val image = scene.render()
            val data = image.encodeToData(EncodedImageFormat.PNG) ?: error("PNG 编码失败")
            val target = File("build/dashboard_snapshot_$themeMode.png")
            target.parentFile?.mkdirs()
            target.writeBytes(data.bytes)
            assertTrue(target.length() > 5_000, "快照应包含完整看板内容（$themeMode）")
            println("快照已输出: ${target.absolutePath}")

            // 拷贝至脑图目录方便检查
            val brainDir = File("/Users/fixture/.gemini/antigravity/brain/51f62722-b0a9-46c3-88c2-b19d03538001")
            if (brainDir.exists()) {
                File(brainDir, "dashboard_snapshot_$themeMode.png").writeBytes(data.bytes)
            }
        } finally {
            scene.close()
        }
    }

    private fun mockAccounts(): List<AccountInfo> {
        val emails = listOf(
            "demo032@lab.test",
            "demo033@lab.test",
            "long.account.demo@lab.test",
            "demo028@lab.test"
        ) + (5..16).map { "sample$it@example.com" }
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
        val percents = listOf(73, 87, 92, 96)
        return accounts.mapIndexed { index, account ->
            val pct = percents.getOrElse(index) { 94 }
            account.id to AccountQuotaSnapshot(
                accountId = account.id,
                email = account.email,
                tier = AccountTier.PRO,
                isPro = true,
                groups = listOf(
                    quotaGroup("gemini", pct, pct - 5),
                    quotaGroup("claude", pct, pct - 5)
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

    private fun renderCompact(themeMode: String, isEnglish: Boolean = false) {
        val accounts = mockAccounts()
        val quotas = mockQuotas(accounts)
        val scene = ImageComposeScene(
            width = 1040,
            height = 1900,
            density = Density(2f)
        ) {
            AntigravityTheme(themeMode = themeMode) {
                CompositionLocalProvider(LocalDesktopPlatform provides remember { FakeDesktopPlatform() }, LocalStrings provides if (isEnglish) StringsEn else StringsZh) {
                    Column(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.surface)
                            .padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.STICKY_SESSION
                            ),
                            hostAccount = accounts.first(),
                            servingAccount = null,
                            standbyAccounts = accounts.drop(1),
                            isRelaying = false,
                            isPrivacyMode = false,
                            boundAccountCounts = mapOf(accounts[1].id to 2, accounts[2].id to 1),
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
                            ),
                            hostAccount = accounts.first(),
                            servingAccount = accounts[1],
                            standbyAccounts = accounts.drop(1),
                            isRelaying = true,
                            isPrivacyMode = true,
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
                            ),
                            hostAccount = accounts.first(),
                            servingAccount = null,
                            standbyAccounts = emptyList(),
                            isRelaying = false,
                            isPrivacyMode = true,
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(16.dp),
                            verticalAlignment = Alignment.Top
                        ) {
                            // 选项浮层演示
                            Surface(
                                shape = RoundedCornerShape(10.dp),
                                color = MaterialTheme.colorScheme.surface,
                                border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                                shadowElevation = 8.dp,
                                modifier = Modifier.width(160.dp)
                            ) {
                                Column(modifier = Modifier.padding(4.dp)) {
                                    StudioDropdownMenuItem(text = "智能接力", isSelected = false, showCheckSlot = true, onClick = {})
                                    StudioDropdownMenuItem(text = "会话隔离", isSelected = true, showCheckSlot = true, onClick = {})
                                    StudioDropdownMenuItem(text = "负载均衡", isSelected = false, showCheckSlot = true, onClick = {})
                                }
                            }

                            // 配额大盘浮层演示
                            StudioCard(modifier = Modifier.weight(1f)) {
                                PoolQuotaRunway(PoolQuotaAggregator.calculate(accounts, quotas))
                            }
                        }
                    }
                }
            }
        }

        try {
            val data = scene.render().encodeToData(EncodedImageFormat.PNG) ?: error("PNG 编码失败")
            val target = File("build/dashboard_compact_${if (isEnglish) "en_" else ""}$themeMode.png")
            target.parentFile?.mkdirs()
            target.writeBytes(data.bytes)
            assertTrue(target.length() > 5_000, "窄窗口快照应包含完整状态栏与配额详情")
        } finally {
            scene.close()
        }
    }

    @Composable
    private fun SimulatedTopBar(
        dashboard: (@Composable () -> Unit)? = null
    ) {
        StudioGlassSurface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
            elevation = 0.dp
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                // 第一行：操作检索工具栏
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 8.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    // 左侧模拟搜索框
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f)),
                            modifier = Modifier.size(width = 220.dp, height = 36.dp)
                        ) {
                            Box(contentAlignment = Alignment.CenterStart, modifier = Modifier.padding(horizontal = 10.dp)) {
                                Text("🔍 搜索账号...", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }

                    // 右侧模拟添加按钮
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(width = 90.dp, height = 36.dp)
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Text("+ 添加账号", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onPrimary)
                            }
                        }
                    }
                }

                // 第二行：账号池调度栏 (仅当有调度内容时展示，细线平滑过渡)
                if (dashboard != null) {
                    HorizontalDivider(
                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                        thickness = 1.dp
                    )
                    dashboard()
                }
            }
        }
    }

    private fun renderSingleAccount(themeMode: String) {
        val singleAccountList = listOf(mockAccounts().first())
        val quotas = mockQuotas(singleAccountList)
        val hostAccount = singleAccountList.first()

        val scene = ImageComposeScene(
            width = 1600,
            height = 900,
            density = Density(2f)
        ) {
            val isDarkTheme = themeMode == "dark"
            AntigravityTheme(themeMode = if (isDarkTheme) "dark" else "light") {
                CompositionLocalProvider(LocalDesktopPlatform provides remember { FakeDesktopPlatform() }) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(MaterialTheme.colorScheme.surface)
                            .padding(24.dp)
                    ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(20.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        // 场景 1：只有一个账号（accounts.size == 1） -> 调度策略自动关闭且绝对不显示，顶栏纯单行
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(
                                "【仅 1 个账号】调度策略必定关闭且绝对不显示，顶栏保持极致纯净（单行）：",
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.primary
                            )
                            SimulatedTopBar(
                                dashboard = null // accounts.size < 2 时严格禁止传入 dashboard
                            )
                        }

                        // 场景 2：不少于 2 个账号（主备接力开启态） -> 双行无间距卡片，展示待命备用号
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(
                                "【对比：不少于 2 个账号 · 开启主备接力】双行无间距卡片展开，清晰展示待命号与状态：",
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.primary
                            )
                            SimulatedTopBar(
                                dashboard = {
                                    AccountPoolDashboard(
                                        accounts = mockAccounts(),
                                        quotas = mockQuotas(mockAccounts()),
                                        relayConfig = AccountPoolRelayConfig(
                                            enabled = true,
                                            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
                                        ),
                                        hostAccount = hostAccount,
                                        servingAccount = null,
                                        standbyAccounts = listOf(mockAccounts()[1]),
                                        isRelaying = false,
                                        isPrivacyMode = false,
                                        onOpenSettings = {},
                                        onToggleEnabled = {},
                                        wrapInCard = false
                                    )
                                }
                            )
                        }

                        // 场景 3：不少于 2 个账号（负载均衡开启态） -> 双行无间距卡片，展示协同账号数与活跃账号
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(
                                "【对比：不少于 2 个账号 · 开启负载均衡】双行无间距卡片展开，展示全池协同：",
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.primary
                            )
                            SimulatedTopBar(
                                dashboard = {
                                    AccountPoolDashboard(
                                        accounts = mockAccounts(),
                                        quotas = mockQuotas(mockAccounts()),
                                        relayConfig = AccountPoolRelayConfig(
                                            enabled = true,
                                            strategy = AccountPoolRelayStrategy.ROUND_ROBIN
                                        ),
                                        hostAccount = hostAccount,
                                        servingAccount = mockAccounts().first(),
                                        standbyAccounts = mockAccounts().drop(1),
                                        isRelaying = false,
                                        isPrivacyMode = false,
                                        onOpenSettings = {},
                                        onToggleEnabled = {},
                                        wrapInCard = false
                                    )
                                }
                            )
                        }

                        // 场景 4：不少于 2 个账号（未开启调度态） -> 双行无间距卡片，展示引导文案与一键开启按钮
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text(
                                "【对比：不少于 2 个账号 · 未开启调度】双行无间距卡片展开，展示引导说明与一键开启：",
                                style = MaterialTheme.typography.titleSmall,
                                color = MaterialTheme.colorScheme.primary
                            )
                            SimulatedTopBar(
                                dashboard = {
                                    AccountPoolDashboard(
                                        accounts = mockAccounts(),
                                        quotas = mockQuotas(mockAccounts()),
                                        relayConfig = AccountPoolRelayConfig(
                                            enabled = false,
                                            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
                                        ),
                                        hostAccount = hostAccount,
                                        servingAccount = null,
                                        standbyAccounts = mockAccounts().drop(1),
                                        isRelaying = false,
                                        isPrivacyMode = false,
                                        onOpenSettings = {},
                                        onToggleEnabled = {},
                                        wrapInCard = false
                                    )
                                }
                            )
                        }
                    }
                }
            }
        }
    }

        try {
            val image = scene.render()
            val data = image.encodeToData(EncodedImageFormat.PNG) ?: error("PNG 编码失败")
            val target = File("build/single_account_snapshot_$themeMode.png")
            target.parentFile?.mkdirs()
            target.writeBytes(data.bytes)
            assertTrue(target.length() > 5_000, "单账号快照应包含完整内容")
            println("单账号快照已输出: ${target.absolutePath}")

            val brainDir = File("/Users/fixture/.gemini/antigravity/brain/51f62722-b0a9-46c3-88c2-b19d03538001")
            if (brainDir.exists()) {
                File(brainDir, "single_account_snapshot_$themeMode.png").writeBytes(data.bytes)
            }
        } finally {
            scene.close()
        }
    }

    @Test
    fun testMultiModelRelayPopoverAndDashboardRendering() {
        val accounts = mockAccounts()
        val quotas = mockQuotas(accounts)
        val isDarkTheme = false

        val activeRelays = listOf(
            ActiveRelayAccountUiModel(
                account = accounts[1],
                families = listOf("gemini"),
                hostAccountIds = listOf(accounts[0].id)
            ),
            ActiveRelayAccountUiModel(
                account = accounts[2],
                families = listOf("claude"),
                hostAccountIds = listOf(accounts[0].id)
            )
        )

        val scene = ImageComposeScene(
            width = 1000,
            height = 800,
            density = Density(2f)
        )

        scene.setContent {
            CompositionLocalProvider(LocalDesktopPlatform provides remember { FakeDesktopPlatform() }, LocalStrings provides StringsZh) {
                AntigravityTheme(themeMode = if (isDarkTheme) "dark" else "light") {
                    Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                        AccountPoolDashboard(
                            accounts = accounts,
                            quotas = quotas,
                            relayConfig = AccountPoolRelayConfig(
                                enabled = true,
                                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
                            ),
                            hostAccount = accounts[0],
                            activeRelayAccounts = activeRelays,
                            isRelaying = true,
                            isPrivacyMode = false,
                            onOpenSettings = {},
                            onToggleEnabled = {}
                        )

                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                            modifier = Modifier.width(480.dp)
                        ) {
                            RelayDispatchPopoverContent(
                                activeRelayAccounts = activeRelays,
                                summaries = quotas.values.toList(),
                                isRelaying = true,
                                isPrivacyMode = false,
                                threshold = 5,
                                isDark = isDarkTheme
                            )
                        }

                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                            modifier = Modifier.width(480.dp)
                        ) {
                            RelayDispatchPopoverContent(
                                activeRelayAccounts = emptyList(),
                                summaries = quotas.values.toList(),
                                isRelaying = false,
                                isPrivacyMode = false,
                                threshold = 5,
                                isDark = isDarkTheme
                            )
                        }
                    }
                }
            }
        }

        try {
            val image = scene.render()
            val data = image.encodeToData(EncodedImageFormat.PNG) ?: error("PNG 编码失败")
            assertTrue(data.bytes.isNotEmpty())
        } finally {
            scene.close()
        }
    }
}
