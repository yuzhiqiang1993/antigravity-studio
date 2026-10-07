package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class FailoverRelayAccountSelectorTest {

    private fun createAccount(
        id: String,
        email: String,
        claudeStatus: ClaudeStatus = ClaudeStatus.UNTESTED
    ): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            claudeStatus = claudeStatus
        )
    }

    private fun createSnapshot(account: AccountInfo, pct: Int, family: String = "gemini"): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family,
                    displayName = family,
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "$family-5h",
                            displayName = "五小时额度",
                            family = family,
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct / 100.0,
                            percentage = pct
                        ),
                        ModelQuotaInfo(
                            id = "$family-weekly",
                            displayName = "周额度",
                            family = family,
                            window = QuotaWindow.WEEKLY,
                            remainingFraction = 0.8,
                            percentage = 80,
                            resetTimeEpochSeconds = System.currentTimeMillis() / 1000L + 7 * 86400L
                        )
                    )
                )
            )
        )
    }

    @Test
    fun testHealthyHostIsSelectedWhenAboveThresholdAndNotExcluded() {
        val host = createAccount("host", "host@example.com")
        val backup = createAccount("backup", "backup@example.com")
        val allAccounts = listOf(host, backup)
        val quotas = mapOf(
            host.id to createSnapshot(host, 100),
            backup.id to createSnapshot(backup, 100)
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()
        val selector = FailoverRelayAccountSelector()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = host,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.FAILOVER_RELAY),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        val selected = selector.selectAccount(context, tracker, evaluator)
        assertNotNull(selected)
        assertEquals(host.id, selected.id, "健康且未排除的宿主主账号必须直接响应")
        assertNull(selector.getHostServingAccount(host.id), "宿主直连时接力映射应保持为 null")
    }

    @Test
    fun testHostBelowThresholdTriggersRelayToBestCandidate() {
        val host = createAccount("host", "host@example.com")
        val backupA = createAccount("backupA", "a@example.com")
        val backupB = createAccount("backupB", "b@example.com")
        val allAccounts = listOf(host, backupA, backupB)

        val quotas = mapOf(
            host.id to createSnapshot(host, 0),
            backupA.id to createSnapshot(backupA, 80),
            backupB.id to createSnapshot(backupB, 60)
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()
        val selector = FailoverRelayAccountSelector()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = host,
            config = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                candidateMinPercent = 5
            ),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        val selected = selector.selectAccount(context, tracker, evaluator)
        assertNotNull(selected)
        assertEquals(backupA.id, selected.id, "主号耗尽时应由最高收益备用账号接力")
        assertEquals(backupA.id, selector.getHostServingAccount(host.id, "gemini"))
    }

    @Test
    fun testHostExcludedTriggersRelayEvenWhenHostQuotaIs100() {
        val host = createAccount("host", "host@example.com")
        val backup = createAccount("backup", "backup@example.com")
        val allAccounts = listOf(host, backup)

        val quotas = mapOf(
            host.id to createSnapshot(host, 100),
            backup.id to createSnapshot(backup, 100)
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()
        val selector = FailoverRelayAccountSelector()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = host,
            config = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                excludedAccountIds = listOf("host") // 宿主被用户手动排除
            ),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        val selected = selector.selectAccount(context, tracker, evaluator)
        assertNotNull(selected)
        assertEquals(backup.id, selected.id, "当宿主被用户排除在池外时，严禁选用宿主，必须接力至备用账号")
    }

    @Test
    fun testHostQuotaRecoveryRestoresHostUnlessExcluded() {
        val host = createAccount("host", "host@example.com")
        val backup = createAccount("backup", "backup@example.com")
        val allAccounts = listOf(host, backup)

        val tracker = AccountCooldownTracker()
        val selector = FailoverRelayAccountSelector()

        // 模拟正在接力代跑中
        selector.setHostServingAccount(host.id, backup.id, "gemini")
        assertEquals(backup.id, selector.getHostServingAccount(host.id, "gemini"))

        // 宿主配额恢复为 90%
        val healthyQuotas = mapOf(host.id to createSnapshot(host, 90))

        // 场景 1：宿主已被排除，checkAndRestoreHostRelay 坚决不解除接力
        selector.checkAndRestoreHostRelay(
            quotas = healthyQuotas,
            allAccounts = allAccounts,
            tracker = tracker,
            effectiveCooldownMs = 60_000L,
            thresholdFraction = 0.05,
            thresholdPercent = 5,
            excludedAccountIds = setOf("host")
        )
        assertEquals(backup.id, selector.getHostServingAccount(host.id, "gemini"), "被排除的宿主绝不能被自动恢复直连")

        // 场景 2：宿主未被排除，checkAndRestoreHostRelay 自动解除接力
        selector.checkAndRestoreHostRelay(
            quotas = healthyQuotas,
            allAccounts = allAccounts,
            tracker = tracker,
            effectiveCooldownMs = 60_000L,
            thresholdFraction = 0.05,
            thresholdPercent = 5,
            excludedAccountIds = emptySet()
        )
        assertNull(selector.getHostServingAccount(host.id, "gemini"), "未排除且额度健康的宿主应自动解除接力代跑")
    }

    @Test
    fun testSelectNextAfterFailureSwitchesToNextBackupAndFallsBack() {
        val host = createAccount("host", "host@example.com")
        val backup1 = createAccount("backup1", "b1@example.com")
        val backup2 = createAccount("backup2", "b2@example.com")
        val allAccounts = listOf(host, backup1, backup2)

        val quotas = mapOf(
            host.id to createSnapshot(host, 0),
            backup1.id to createSnapshot(backup1, 80),
            backup2.id to createSnapshot(backup2, 70)
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()
        val selector = FailoverRelayAccountSelector()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = host,
            config = AccountPoolRelayConfig(
                enabled = true,
                strategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
                candidateMinPercent = 5
            ),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = null
        )

        // backup1 遇到 429 故障转移
        val next = selector.selectNextAfterFailure("backup1", context, tracker, evaluator)
        assertNotNull(next)
        assertEquals(backup2.id, next.id, "backup1 故障后应切换至 backup2")
        assertEquals(backup2.id, selector.getHostServingAccount(host.id, "gemini"))
    }

    @Test
    fun testHostWithSufficientQuotaIsSelectedRegardlessOfClaudeStatus() {
        val host = createAccount("host", "host@example.com", claudeStatus = ClaudeStatus.RESTRICTED)
        val backup = createAccount("backup", "backup@example.com", claudeStatus = ClaudeStatus.AVAILABLE)
        val allAccounts = listOf(host, backup)

        val quotas = mapOf(
            host.id to createSnapshot(host, 80, family = "claude"),
            backup.id to createSnapshot(backup, 80, family = "claude")
        )
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()
        val selector = FailoverRelayAccountSelector()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = host,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.FAILOVER_RELAY),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "claude-3-7-sonnet",
            sessionId = null
        )

        val selected = selector.selectAccount(context, tracker, evaluator)
        assertNotNull(selected)
        assertEquals(host.id, selected.id, "主号配额充足且未限流时，无论探针状态为何值，一律优先走主号原生服务")
        assertNull(selector.getHostServingAccount(host.id, "claude"), "主号健康直连时接力映射应保持为 null")
    }

    @Test
    fun testMultiFamilyRelayMaintainsAllServingAccountIds() {
        val host = createAccount("host", "host@example.com")
        val backup1 = createAccount("backup1", "b1@example.com")
        val backup2 = createAccount("backup2", "b2@example.com")

        val selector = FailoverRelayAccountSelector()

        selector.setHostServingAccount(host.id, backup1.id, "gemini")
        selector.setHostServingAccount(host.id, backup2.id, "claude")

        val allServing = selector.allServingAccountIds.value
        assertEquals(2, allServing.size, "多模型族独立接力时应包含所有正在接力的账号")
        assertTrue(allServing.contains(backup1.id))
        assertTrue(allServing.contains(backup2.id))
    }

    @Test
    fun testCheckAndRestoreHostRelayClearsAllServingWhenOverallQuotasRecovered() {
        val host = createAccount("host", "host@example.com")
        val backup1 = createAccount("backup1", "b1@example.com")
        val allAccounts = listOf(host, backup1)
        val selector = FailoverRelayAccountSelector()
        val tracker = AccountCooldownTracker()

        // 模拟接力代跑中
        selector.setHostServingAccount(host.id, backup1.id, "default")
        assertEquals(mapOf(host.id to backup1.id), selector.hostServingAccounts.value)
        assertEquals(setOf(backup1.id), selector.allServingAccountIds.value)

        // 宿主配额整体恢复健康 (100%)
        val healthyQuotas = mapOf(host.id to createSnapshot(host, 100))

        selector.checkAndRestoreHostRelay(
            quotas = healthyQuotas,
            allAccounts = allAccounts,
            tracker = tracker,
            effectiveCooldownMs = 60_000L,
            thresholdFraction = 0.05,
            thresholdPercent = 5,
            excludedAccountIds = emptySet()
        )

        // 接力映射与代跑状态被平滑且彻底地清空
        assertTrue(selector.hostServingAccounts.value.isEmpty(), "主账号接力映射应被清空")
        assertTrue(selector.allServingAccountIds.value.isEmpty(), "代跑账号集合应被清空")
    }

    @Test
    fun testPrimaryFirstDoesNotYieldToUrgentBackupWhenHostIsHealthy() {
        val host = createAccount("host", "host@example.com")
        val urgentBackup = createAccount("urgent", "urgent@example.com")
        val now = System.currentTimeMillis() / 1000L

        // 主账号健康充裕 (100%)，周重置在 5 天后，无临期紧迫
        val hostSnapshot = AccountQuotaSnapshot(
            accountId = host.id,
            email = host.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "5h", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 1.0, percentage = 100, resetTimeEpochSeconds = now + 14400),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "Weekly", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.9, percentage = 90, resetTimeEpochSeconds = now + 5 * 86400)
                    )
                )
            )
        )

        // 备用账号处于周临期紧急状态: 周额度剩 60%，但周重置仅剩 2 小时 (7200s)
        val urgentSnapshot = AccountQuotaSnapshot(
            accountId = urgentBackup.id,
            email = urgentBackup.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(id = "gemini-5h", displayName = "5h", family = "gemini", window = QuotaWindow.FIVE_HOUR, remainingFraction = 0.9, percentage = 90, resetTimeEpochSeconds = now + 10000),
                        ModelQuotaInfo(id = "gemini-weekly", displayName = "Weekly", family = "gemini", window = QuotaWindow.WEEKLY, remainingFraction = 0.6, percentage = 60, resetTimeEpochSeconds = now + 7200)
                    )
                )
            )
        )

        val quotas = mapOf(host.id to hostSnapshot, urgentBackup.id to urgentSnapshot)
        val allAccounts = listOf(host, urgentBackup)
        val selector = FailoverRelayAccountSelector()
        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val context = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = host,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.FAILOVER_RELAY, candidateMinPercent = 5),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = "session_test"
        )

        // 在纯粹的 FAILOVER_RELAY (主力优先) 策略下：健康宿主 100% 只用主号，绝不主动让位
        val selected = selector.selectAccount(context, tracker, evaluator)
        assertNotNull(selected)
        assertEquals(host.id, selected.id, "主力优先策略在主号健康时坚决走主号，绝不主动让位给临期备用号")
        assertNull(selector.getHostServingAccount(host.id, "gemini"), "主号直连时接力映射应保持为 null")
    }

    @Test
    fun testActiveRelayAssignmentsPreservesBothGeminiAndClaudeRelays() {
        val host = createAccount("host", "host@example.com")
        val backupGemini = createAccount("backup_gemini", "gemini@example.com")
        val backupClaude = createAccount("backup_claude", "claude@example.com")

        val selector = FailoverRelayAccountSelector()

        // 为 host 分别设置 gemini 和 claude 接力
        selector.setHostServingAccount(host.id, backupGemini.id, "gemini")
        selector.setHostServingAccount(host.id, backupClaude.id, "claude")

        val assignments = selector.activeRelayAssignments.value
        assertEquals(2, assignments.size, "必须同时保留 Gemini 与 Claude 的活跃接力分配")

        val geminiAssignment = assignments.firstOrNull { it.family == "gemini" }
        assertNotNull(geminiAssignment)
        assertEquals(backupGemini.id, geminiAssignment.servingAccountId)
        assertEquals(host.id, geminiAssignment.hostAccountId)

        val claudeAssignment = assignments.firstOrNull { it.family == "claude" }
        assertNotNull(claudeAssignment)
        assertEquals(backupClaude.id, claudeAssignment.servingAccountId)
        assertEquals(host.id, claudeAssignment.hostAccountId)

        // 验证解除 gemini 接力后，claude 接力依然安全保留
        selector.setHostServingAccount(host.id, null, "gemini")
        val remaining = selector.activeRelayAssignments.value
        assertEquals(1, remaining.size)
        assertEquals("claude", remaining.first().family)
        assertEquals(backupClaude.id, remaining.first().servingAccountId)
    }
}
