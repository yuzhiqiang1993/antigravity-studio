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
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class StickySessionAccountSelectorTest {

    private fun createAccount(id: String, email: String): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            claudeStatus = ClaudeStatus.UNTESTED
        )
    }

    private fun createSnapshot(account: AccountInfo, pct: Int): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "五小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct / 100.0,
                            percentage = pct
                        )
                    )
                )
            )
        )
    }

    @Test
    fun testLruEvictionWhenExceedingCapacity() {
        runBlocking {
            // 创建容量为 300 的选择器
            val selector = StickySessionAccountSelector(maxCapacity = 300)

            // 分阶段并发插入以保证早期会话 (1..200) 先于晚期会话 (201..500) 完成，同时充分测试高并发线程安全
            val earlyJobs = (1..200).map { i ->
                async(Dispatchers.Default) {
                    selector.bindSession("session_$i:gemini", "acc_${i % 5}")
                }
            }
            earlyJobs.awaitAll()

            val lateJobs = (201..500).map { i ->
                async(Dispatchers.Default) {
                    selector.bindSession("session_$i:gemini", "acc_${i % 5}")
                }
            }
            lateJobs.awaitAll()

            // 验证容量严格限制在 300 阈值内
            val bindings = selector.currentBindings()
            assertEquals(300, bindings.size, "LRU 会话映射表必须将容量严格控制在 300 限制阈值内")

            // 验证较早插入的未访问会话 (如 1~100) 被驱逐
            assertNull(selector.getBoundAccountId("session_1:gemini"), "早期未访问的会话 1 应已被安全驱逐")
            assertNull(selector.getBoundAccountId("session_100:gemini"), "早期未访问的会话 100 应已被安全驱逐")

            // 验证晚期插入的会话 (如 450~500) 依然健在
            assertNotNull(selector.getBoundAccountId("session_450:gemini"), "较新的会话 450 应健在")
            assertNotNull(selector.getBoundAccountId("session_500:gemini"), "较新的会话 500 应健在")
        }
    }

    @Test
    fun testLruAccessOrderProtectsAccessedSessions() {
        val selector = StickySessionAccountSelector(maxCapacity = 3)

        selector.bindSession("s1", "acc_1")
        selector.bindSession("s2", "acc_2")
        selector.bindSession("s3", "acc_3")

        // 访问 s1，使其成为最近使用的 MRU
        val boundS1 = selector.getBoundAccountId("s1")
        assertEquals("acc_1", boundS1)

        // 插入第 4 个会话，此时应该淘汰 s2 (因为 s1 刚被访问过，s2 变成最老)
        selector.bindSession("s4", "acc_4")

        assertEquals(3, selector.currentBindings().size)
        assertNotNull(selector.getBoundAccountId("s1"), "刚访问过的 s1 不应被淘汰")
        assertNull(selector.getBoundAccountId("s2"), "较久未访问的 s2 应该被淘汰")
        assertNotNull(selector.getBoundAccountId("s3"), "s3 应健在")
        assertNotNull(selector.getBoundAccountId("s4"), "最新插入的 s4 应健在")
    }

    @Test
    fun testSubagentSessionInheritsParentSession() {
        val selector = StickySessionAccountSelector(parentSessionQuery = { com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.resolveCached(it) })
        val accountA = createAccount("acc_a", "a@example.com")
        val accountB = createAccount("acc_b", "b@example.com")
        val allAccounts = listOf(accountA, accountB)

        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val quotas = mapOf(
            accountA.id to createSnapshot(accountA, 80),
            accountB.id to createSnapshot(accountB, 90)
        )

        val parentSid = "parent_session_123"
        val subagentSid = "${parentSid}_subagent_child_1"

        com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.registerParent(subagentSid, parentSid)
        try {
            val contextParent = AccountSelectionContext(
                allAccounts = allAccounts,
                effectiveHost = null,
                config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.STICKY_SESSION),
                quotas = quotas,
                effectiveCooldownMs = 60_000L,
                modelId = "gemini-2.5-pro",
                sessionId = parentSid
            )

            // 父会话首次选号
            val selectedParent = selector.selectAccount(contextParent, tracker, evaluator)
            assertNotNull(selectedParent)

            // 子代理选号：必须继承父会话绑定的账号
            val contextSubagent = contextParent.copy(sessionId = subagentSid)
            val selectedSubagent = selector.selectAccount(contextSubagent, tracker, evaluator)

            assertEquals(selectedParent.id, selectedSubagent?.id, "子代理必须透明复用父会话绑定账号")
            // 且子代理不应在映射表中新增冗余条目
            assertNull(selector.getBoundAccountId("$subagentSid:gemini"), "子代理不应在映射表中创建独立冗余 key")
        } finally {
            com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.clearCache()
        }
    }

    @Test
    fun testAuxiliaryTaskDoesNotCreateNewBinding() {
        val selector = StickySessionAccountSelector()
        val accountA = createAccount("acc_a", "a@example.com")
        val allAccounts = listOf(accountA)

        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val quotas = mapOf(accountA.id to createSnapshot(accountA, 80))

        val auxContext = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = null,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.STICKY_SESSION),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = "random_unbound_session",
            isAuxiliaryTask = true
        )

        val selected = selector.selectAccount(auxContext, tracker, evaluator)
        assertNotNull(selected)
        // 辅助任务绝不能创建绑定
        assertTrue(selector.currentBindings().isEmpty(), "后台辅助轻量任务严禁创建独立会话绑定")
    }

    @Test
    fun testExclusiveBindingWhenAccountsAreSufficient() {
        val selector = StickySessionAccountSelector()
        val accountA = createAccount("acc_a", "a@example.com")
        val accountB = createAccount("acc_b", "b@example.com")
        val accountC = createAccount("acc_c", "c@example.com")
        val allAccounts = listOf(accountA, accountB, accountC)

        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val quotas = mapOf(
            accountA.id to createSnapshot(accountA, 95),
            accountB.id to createSnapshot(accountB, 90),
            accountC.id to createSnapshot(accountC, 85)
        )

        // 1. 会话 1 (如 App 对话)：应从 3 个空闲账号中独占最优的 accountA
        val context1 = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = null,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.STICKY_SESSION),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = "session_app_1"
        )
        val selected1 = selector.selectAccount(context1, tracker, evaluator)
        assertEquals(accountA.id, selected1?.id, "会话 1 应独占绑定当时全池最优的账号 A")

        // 2. 会话 2 (如 IDE 对话)：池中还有空闲账号 B 和 C (账号充裕！必须独占！绝不抢 A！)
        val context2 = context1.copy(sessionId = "session_ide_1")
        val selected2 = selector.selectAccount(context2, tracker, evaluator)
        assertEquals(accountB.id, selected2?.id, "账号充裕时，会话 2 必须独占全新的空闲账号 B，绝不与会话 1 挤占账号 A")

        // 3. 会话 3 (又一个新会话)：池中还有空闲账号 C
        val context3 = context1.copy(sessionId = "session_other_1")
        val selected3 = selector.selectAccount(context3, tracker, evaluator)
        assertEquals(accountC.id, selected3?.id, "账号充裕时，会话 3 必须独占全新的空闲账号 C")

        // 4. 验证长效强粘性：切回会话 1 (App 对话) 再次发请求
        val selected1Again = selector.selectAccount(context1, tracker, evaluator)
        assertEquals(accountA.id, selected1Again?.id, "切回会话 1 必须 100% 保持在账号 A 上，Prompt Cache 完美命中！")

        // 5. 验证长效强粘性：切回会话 2 (IDE 对话) 再次发请求
        val selected2Again = selector.selectAccount(context2, tracker, evaluator)
        assertEquals(accountB.id, selected2Again?.id, "切回会话 2 必须 100% 保持在账号 B 上，IDE 代码库 Cache 完美命中！")
    }

    @Test
    fun testGracefulSharingWhenAccountsAreInsufficient() {
        val selector = StickySessionAccountSelector()
        val accountA = createAccount("acc_a", "a@example.com")
        val accountB = createAccount("acc_b", "b@example.com")
        val allAccounts = listOf(accountA, accountB)

        val tracker = AccountCooldownTracker()
        val evaluator = AccountQuotaEvaluator()

        val quotas = mapOf(
            accountA.id to createSnapshot(accountA, 95),
            accountB.id to createSnapshot(accountB, 90)
        )

        val baseContext = AccountSelectionContext(
            allAccounts = allAccounts,
            effectiveHost = null,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.STICKY_SESSION),
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            modelId = "gemini-2.5-pro",
            sessionId = "s1"
        )

        // 会话 1 独占 A，会话 2 独占 B
        val s1 = selector.selectAccount(baseContext.copy(sessionId = "s1"), tracker, evaluator)
        val s2 = selector.selectAccount(baseContext.copy(sessionId = "s2"), tracker, evaluator)
        assertEquals(accountA.id, s1?.id)
        assertEquals(accountB.id, s2?.id)

        // 会话 3 到来：此时所有账号已被绑定，账号不够用！退化为在绑定数最少的账号中按评分挑最优 (A 评分高于 B)
        val s3 = selector.selectAccount(baseContext.copy(sessionId = "s3"), tracker, evaluator)
        assertEquals(accountA.id, s3?.id, "账号不足时，平滑分摊到评分最高的账号 A")

        // 会话 4 到来：此时 A 绑了 2 个，B 绑了 1 个，B 的绑定数更少，分给 B
        val s4 = selector.selectAccount(baseContext.copy(sessionId = "s4"), tracker, evaluator)
        assertEquals(accountB.id, s4?.id, "账号不足时，平滑分摊到当前绑定数最少的账号 B")
    }
}

