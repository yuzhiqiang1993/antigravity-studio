package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
import kotlin.test.Test
import kotlin.test.assertEquals

class AccountDisplaySorterTest {

    private fun createDummyAccount(
        id: String,
        email: String,
        isActive: Boolean = false,
        addedAt: Long = 0L,
        claudeStatus: ClaudeStatus = ClaudeStatus.UNTESTED
    ): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(email = email, name = id, tier = AccountTier.FREE),
            tokens = OAuthTokens(accessToken = "token", refreshToken = "refresh", expiryTimestamp = 0L),
            isActive = isActive,
            addedAt = addedAt,
            claudeStatus = claudeStatus
        )
    }

    @Test
    fun testHostActiveRankPrioritizesIdeAndAppCliLoginsInEveryMode() {
        val ide = createDummyAccount("z-ide", "IDE@test.com")
        val cli = createDummyAccount("y-cli", "cli@test.com")
        val fallback = createDummyAccount("x-fallback", "fallback@test.com", isActive = true)
        val idle = createDummyAccount("a-idle", "idle@test.com")
        val accounts = listOf(idle, fallback, cli, ide)
        for (mode in AccountsSortMode.entries) {
            fun sorted(ideEmail: String?, cliEmail: String?) = AccountDisplaySorter.calculateDisplayAccounts(
                accounts = accounts,
                searchQuery = "",
                sortMode = mode,
                quotas = emptyMap(),
                effectiveHostAccount = fallback,
                ideActiveEmail = ideEmail,
                appCliActiveEmail = cliEmail,
                isRelayEnabled = false,
                topRelayAccounts = emptyList()
            ).map { it.id }
            val idleOrder = if (mode == AccountsSortMode.EMAIL_ASC) listOf("x-fallback", "a-idle") else listOf("a-idle", "x-fallback")
            assertEquals(listOf("z-ide", "y-cli") + idleOrder, sorted("ide@test.com", cli.email), mode.name)
            val afterBoth = if (mode == AccountsSortMode.EMAIL_ASC) listOf("x-fallback", "z-ide", "a-idle") else listOf("a-idle", "x-fallback", "z-ide")
            assertEquals(listOf("y-cli") + afterBoth, sorted(cli.email, cli.email), "$mode / 双宿主")
            val afterFallback = if (mode == AccountsSortMode.EMAIL_ASC) listOf("y-cli", "z-ide", "a-idle") else listOf("a-idle", "y-cli", "z-ide")
            assertEquals(listOf("x-fallback") + afterFallback, sorted(null, null), "$mode / 无显式宿主")
        }
    }

    @Test
    fun testSearchQueryFiltersAccountsByEmailOrName() {
        val a1 = createDummyAccount("1", "alice@google.com")
        val a2 = createDummyAccount("2", "bob@openai.com")

        val filtered = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = listOf(a1, a2),
            searchQuery = "alice",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = null,
            ideActiveEmail = null,
            appCliActiveEmail = null,
            isRelayEnabled = false,
            topRelayAccounts = emptyList()
        )

        assertEquals(1, filtered.size)
        assertEquals("alice@google.com", filtered.first().email)
    }



    @Test
    fun testRelayModePrioritizesServingThenTreatsStandbyAsIdle() {
        val accApp = createDummyAccount("app", "app@example.com")
        val accServing = createDummyAccount("serving", "serving@example.com")
        val accStandby = createDummyAccount("standby", "standby@example.com")
        val accNormal1 = createDummyAccount("normal1", "normal1@example.com")
        val accNormal2 = createDummyAccount("normal2", "normal2@example.com")

        val accounts = listOf(accNormal1, accStandby, accServing, accNormal2, accApp)

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = accApp,
            ideActiveEmail = null,
            appCliActiveEmail = "app@example.com",
            isRelayEnabled = true,
            topRelayAccounts = listOf(accStandby),
            servingAccountIds = setOf(accServing.id)
        )

        assertEquals("app@example.com", sorted[0].email, "第 1 位应为当前已登录的宿主账号")
        assertEquals("serving@example.com", sorted[1].email, "第 2 位应为正在执行接力消耗额度的账号")
        assertEquals(listOf("standby", "normal1", "normal2"), sorted.drop(2).map { it.id }, "默认排序下待命候补紧随其后，其余空闲账号按稳定兜底排序")
    }

    @Test
    fun testRelayQuotaSortingPinsServingButNotStandby() {
        val host = createDummyAccount("host", "host@example.com")
        val serving = createDummyAccount("serving", "serving@example.com")
        val standby = createDummyAccount("standby", "standby@example.com")
        val normal = createDummyAccount("normal", "normal@example.com")
        val accounts = listOf(normal, standby, serving, host)
        val quotas = accounts.zip(listOf(1.0, 0.96, 0.89, 0.0)).associate { (account, fraction) ->
            account.id to com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                accountId = account.id,
                email = account.email,
                models = listOf(com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-pro", displayName = "Gemini Pro", remainingFraction = fraction,
                    window = com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR
                ))
            )
        }
        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
            quotas = quotas,
            effectiveHostAccount = host,
            ideActiveEmail = null,
            appCliActiveEmail = host.email,
            isRelayEnabled = true,
            topRelayAccounts = listOf(standby),
            servingAccountIds = setOf(serving.id)
        )

        assertEquals(listOf("host", "serving", "normal", "standby"), sorted.map { it.id })
    }

    @Test
    fun testRelayDisabledDoesNotElevateServingOrStandbyAccounts() {
        val accNormal1 = createDummyAccount("normal1", "a@example.com", addedAt = 10)
        val accServing = createDummyAccount("serving", "b@example.com", addedAt = 20)
        val accStandby = createDummyAccount("standby", "c@example.com", addedAt = 30)

        val accounts = listOf(accServing, accStandby, accNormal1)

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = null,
            ideActiveEmail = null,
            appCliActiveEmail = null,
            isRelayEnabled = false,
            topRelayAccounts = listOf(accStandby),
            servingAccountIds = setOf(accServing.id)
        )

        // 接力关闭且无明确宿主登录时，按默认添加时间排序
        assertEquals("a@example.com", sorted[0].email)
        assertEquals("b@example.com", sorted[1].email)
        assertEquals("c@example.com", sorted[2].email)
    }

    @Test
    fun testSortByClaudeAvailabilityPrioritizesAvailableAfterActiveHosts() {
        val hostAccount = createDummyAccount("1", "host@example.com", claudeStatus = ClaudeStatus.RESTRICTED)
        val accAvailable = createDummyAccount("2", "available@example.com", claudeStatus = ClaudeStatus.AVAILABLE)
        val accRateLimited = createDummyAccount("3", "warn@example.com", claudeStatus = ClaudeStatus.RATE_LIMITED)
        val accUntested = createDummyAccount("4", "untested@example.com", claudeStatus = ClaudeStatus.UNTESTED)
        val accRestricted = createDummyAccount("5", "restricted@example.com", claudeStatus = ClaudeStatus.RESTRICTED)

        val accounts = listOf(accRestricted, accAvailable, accUntested, hostAccount, accRateLimited)

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.CLAUDE_AVAILABILITY,
            quotas = emptyMap(),
            effectiveHostAccount = hostAccount,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = false,
            topRelayAccounts = emptyList()
        )

        // 1. 已登录账号排在最前面 (即使 Claude 受限)
        assertEquals("host@example.com", sorted[0].email, "第 1 位应为已登录账号")
        // 2. 之后 Claude 可用账号 (AVAILABLE) 排在前面
        assertEquals("available@example.com", sorted[1].email, "第 2 位应为 Claude 可用账号")
        // 3. 偶发限流 (RATE_LIMITED) 排第三
        assertEquals("warn@example.com", sorted[2].email, "第 3 位应为偶发限流账号")
        // 4. 未检测 (UNTESTED) 排第四
        assertEquals("untested@example.com", sorted[3].email, "第 4 位应为未检测账号")
        // 5. 受限账号 (RESTRICTED) 排最后
        assertEquals("restricted@example.com", sorted[4].email, "第 5 位应为受限账号")
    }

    @Test
    fun testRoundRobinModeTreatsAllPoolMembersEqually() {
        val hostAccount = createDummyAccount("host", "host@example.com")
        val poolAccount1 = createDummyAccount("pool1", "pool1@example.com")
        val poolAccount2 = createDummyAccount("pool2", "pool2@example.com")
        val normalAccount = createDummyAccount("normal", "normal@example.com")

        val accounts = listOf(normalAccount, poolAccount2, poolAccount1, hostAccount)

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = hostAccount,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = true,
            topRelayAccounts = listOf(poolAccount1, poolAccount2),
            servingAccountIds = setOf("pool1"),
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN
        )

        // 宿主排第 1
        assertEquals("host@example.com", sorted[0].email)
        // 在池身份和非接力策略的旧 serving 映射不等于当前活动。
        assertEquals(listOf("normal", "pool1", "pool2"), sorted.drop(1).map { it.id })
    }

    @Test
    fun testStickySessionModePrioritizesBoundAccounts() {
        val hostAccount = createDummyAccount("host", "host@example.com")
        val boundAccount = createDummyAccount("bound", "bound@example.com")
        val idleCandidate = createDummyAccount("idle", "idle@example.com")
        val normalAccount = createDummyAccount("normal", "normal@example.com")

        val accounts = listOf(normalAccount, idleCandidate, boundAccount, hostAccount)

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = hostAccount,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = true,
            topRelayAccounts = listOf(idleCandidate),
            servingAccountIds = emptySet(),
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION,
            boundAccountIds = setOf("bound")
        )

        assertEquals("host@example.com", sorted[0].email, "宿主账号永远排第 1")
        assertEquals("bound@example.com", sorted[1].email, "已绑定会话、正在消耗额度的账号紧随宿主之后排第 2")
        assertEquals("idle@example.com", sorted[2].email, "待分配候选账号排第 3")
        assertEquals("normal@example.com", sorted[3].email, "普通账号排第 4")
    }

    @Test
    fun testRoundRobinWithExplicitPoolAccountIdsTreatsAllIdleAccountsEqually() {
        val hostAccount = createDummyAccount("host", "host@example.com")
        val pool1 = createDummyAccount("pool1", "p1@example.com", addedAt = 10)
        val pool2 = createDummyAccount("pool2", "p2@example.com", addedAt = 20)
        val pool3 = createDummyAccount("pool3", "p3@example.com", addedAt = 30)
        val excluded = createDummyAccount("excluded", "ex@example.com", addedAt = 5)

        val accounts = listOf(excluded, pool3, pool2, pool1, hostAccount)

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = hostAccount,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = true,
            topRelayAccounts = emptyList(),
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN,
            poolAccountIds = setOf("pool1", "pool2", "pool3")
        )

        assertEquals("host@example.com", sorted[0].email, "宿主排第 1")
        // 默认排序按选号策略将池内候选排在手动排除出池的账号之前。
        assertEquals(listOf("pool1", "pool2", "pool3", "excluded"), sorted.drop(1).map { it.id })
    }

    @Test
    fun testStickySessionWithExplicitPoolAccountIdsRanksCorrectly() {
        val hostAccount = createDummyAccount("host", "host@example.com")
        val boundAccount = createDummyAccount("bound", "bound@example.com", addedAt = 10)
        val idleCandidate = createDummyAccount("idle", "idle@example.com", addedAt = 20)
        val excludedAccount = createDummyAccount("excluded", "ex@example.com", addedAt = 5)

        val accounts = listOf(excludedAccount, idleCandidate, boundAccount, hostAccount)

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = hostAccount,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = true,
            topRelayAccounts = emptyList(),
            servingAccountIds = emptySet(),
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION,
            boundAccountIds = setOf("bound"),
            poolAccountIds = setOf("bound", "idle")
        )

        assertEquals("host@example.com", sorted[0].email, "宿主账号永远排第 1")
        assertEquals("bound@example.com", sorted[1].email, "已绑定会话、正在消耗额度的账号紧随宿主之后排第 2")
        assertEquals("idle@example.com", sorted[2].email, "池内待分配候选排在池外排除账号之前")
        assertEquals("ex@example.com", sorted[3].email)
    }

    @Test
    fun testSortModeEmailAsc() {
        val aZ = createDummyAccount("1", "zebra@example.com")
        val aA = createDummyAccount("2", "alice@example.com")
        val aM = createDummyAccount("3", "mango@example.com")

        val sorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = listOf(aZ, aA, aM),
            searchQuery = "",
            sortMode = AccountsSortMode.EMAIL_ASC,
            quotas = emptyMap(),
            effectiveHostAccount = null,
            ideActiveEmail = null,
            appCliActiveEmail = null,
            isRelayEnabled = false,
            topRelayAccounts = emptyList()
        )

        assertEquals("alice@example.com", sorted[0].email)
        assertEquals("mango@example.com", sorted[1].email)
        assertEquals("zebra@example.com", sorted[2].email)
    }

    @Test
    fun testI18nAccountSortAndScreeningStrings() {
        val zh = com.yuzhiqiang.antigravity.i18n.sections.AdvancedStringsZh
        assertEquals("按邮箱排序", zh.accountsSortByEmailAsc)
        assertEquals("按邮箱字母顺序排列", zh.accountsSortByEmailAscTooltip)
        assertEquals("Claude 可用性检测后台运行中 (3/10)，点击查看进度", zh.accountsClaudeScreeningRunningTooltip(3, 10))

        val en = com.yuzhiqiang.antigravity.i18n.sections.AdvancedStringsEn
        assertEquals("Sort by Email", en.accountsSortByEmailAsc)
        assertEquals("Sort alphabetically by account email", en.accountsSortByEmailAscTooltip)
        assertEquals("Claude screening running in background (3/10), click to view progress", en.accountsClaudeScreeningRunningTooltip(3, 10))
    }

    @Test
    fun testHostAccountIsAlwaysAtFrontRegardlessOfStrategyAndRelayOrBoundAccounts() {
        val accHost = createDummyAccount("host", "host@example.com")
        val accServingOrBound = createDummyAccount("target", "target@example.com")
        val accCandidate = createDummyAccount("candidate", "candidate@example.com")
        val accNormal = createDummyAccount("normal", "normal@example.com")

        val accounts = listOf(accNormal, accCandidate, accServingOrBound, accHost)

        // 1. FAILOVER_RELAY: 宿主排第 1，接力代跑账号排第 2
        val sortedFailover = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = accHost,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = true,
            topRelayAccounts = listOf(accCandidate),
            servingAccountIds = setOf(accServingOrBound.id),
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY
        )
        assertEquals("host@example.com", sortedFailover[0].email, "FAILOVER_RELAY 下宿主账号必须排在最前方")
        assertEquals("target@example.com", sortedFailover[1].email, "FAILOVER_RELAY 下接力代跑账号必须紧随宿主排第 2")

        // 2. STICKY_SESSION: 宿主排第 1，会话命中账号排第 2
        val sortedSticky = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = accHost,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = true,
            topRelayAccounts = listOf(accCandidate),
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION,
            boundAccountIds = setOf(accServingOrBound.id)
        )
        assertEquals("host@example.com", sortedSticky[0].email, "STICKY_SESSION 下宿主账号必须排在最前方")
        assertEquals("target@example.com", sortedSticky[1].email, "STICKY_SESSION 下会话命中账号必须紧随宿主排第 2")

        // 3. ROUND_ROBIN: 宿主排第 1，池内成员排其后
        val sortedRoundRobin = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = accHost,
            ideActiveEmail = "host@example.com",
            appCliActiveEmail = null,
            isRelayEnabled = true,
            topRelayAccounts = listOf(accServingOrBound, accCandidate),
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN,
            poolAccountIds = setOf(accServingOrBound.id, accCandidate.id)
        )
        assertEquals("host@example.com", sortedRoundRobin[0].email, "ROUND_ROBIN 下宿主账号必须排在最前方")
    }

    @Test
    fun testUserScenarioActiveOrderRetentionAndReturnToIdle() {
        val acc1 = createDummyAccount("1", "acc1@test.com", addedAt = 100)
        val acc2 = createDummyAccount("2", "acc2@test.com", addedAt = 200)
        val acc3 = createDummyAccount("3", "acc3@test.com", addedAt = 300)
        val acc4 = createDummyAccount("4", "acc4@test.com", addedAt = 400)
        val acc5 = createDummyAccount("5", "acc5@test.com", addedAt = 500)
        val acc6 = createDummyAccount("6", "acc6@test.com", addedAt = 600)
        val acc7 = createDummyAccount("7", "acc7@test.com", addedAt = 700)
        val acc8 = createDummyAccount("8", "acc8@test.com", addedAt = 800)
        val acc9 = createDummyAccount("9", "acc9@test.com", addedAt = 900)
        val acc10 = createDummyAccount("10", "acc10@test.com", addedAt = 1000)

        val accounts = listOf(acc1, acc2, acc3, acc4, acc5, acc6, acc7, acc8, acc9, acc10)

        fun sort(
            activeIds: Set<String>,
            lastTimes: Map<String, Long>,
            startTimes: Map<String, Long>,
            quotas: Map<String, com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot> = emptyMap()
        ): List<AccountInfo> {
            return AccountDisplaySorter.calculateDisplayAccounts(
                accounts = accounts,
                searchQuery = "",
                sortMode = AccountsSortMode.DEFAULT,
                quotas = quotas,
                effectiveHostAccount = acc1,
                ideActiveEmail = "acc1@test.com",
                appCliActiveEmail = "acc2@test.com",
                isRelayEnabled = true,
                topRelayAccounts = emptyList(),
                currentlyActiveAccountIds = activeIds,
                accountLastActiveTime = lastTimes,
                activeAccountStartTimes = startTimes
            )
        }

        // 场景 1: 会话命中了账号 6 -> 账号 6 换到第 3 位 (紧随两个宿主之后)
        val step1 = sort(
            activeIds = setOf("6"),
            lastTimes = mapOf("6" to 1000L),
            startTimes = mapOf("6" to 1000L)
        )
        assertEquals("acc1@test.com", step1[0].email)
        assertEquals("acc2@test.com", step1[1].email)
        assertEquals("acc6@test.com", step1[2].email, "账号 6 命中活跃时必须排在第 3 位")

        // 场景 2: 账号 6 会话结束后回归空闲组；无重置时间时按添加时间兜底
        val step2 = sort(
            activeIds = emptySet(),
            lastTimes = mapOf("6" to 1000L),
            startTimes = emptyMap()
        )
        assertEquals(accounts.map { it.id }, step2.map { it.id }, "结束后历史使用时间不再置顶")

        // 场景 3: 账号 6 正在活跃 (第 3 位)，账号 8 又被命中 -> 账号 6 在第 3，账号 8 在第 4
        val step3 = sort(
            activeIds = setOf("6", "8"),
            lastTimes = mapOf("6" to 1000L, "8" to 2000L),
            startTimes = mapOf("6" to 1000L, "8" to 2000L)
        )
        assertEquals("acc6@test.com", step3[2].email, "先命中的账号 6 依然在第 3 位")
        assertEquals("acc8@test.com", step3[3].email, "后命中的账号 8 排在第 4 位")

        // 场景 4: 账号 6 结束后回归空闲组，仍执行的账号 8 升到第 3 位
        val step4 = sort(
            activeIds = setOf("8"),
            lastTimes = mapOf("6" to 1000L, "8" to 2000L),
            startTimes = mapOf("8" to 2000L)
        )
        assertEquals("acc8@test.com", step4[2].email, "仍在执行的账号 8 升至第 3 位")
        assertEquals("acc3@test.com", step4[3].email, "空闲账号恢复添加顺序，不保留历史活动位置")

        // 场景 5: 全部请求结束后恢复空闲顺序
        val step5 = sort(
            activeIds = emptySet(),
            lastTimes = mapOf("6" to 1000L, "8" to 2000L),
            startTimes = emptyMap()
        )
        assertEquals(accounts.map { it.id }, step5.map { it.id })
    }

    @Test
    fun testActiveAndBoundTieBreakersUseSelectedSortFieldBeforeAddedAt() {
        val host = createDummyAccount("host", "host@test.com", addedAt = 10)
        // boundA 添加更早但配额更低；boundB 添加更晚但配额更高
        val boundA = createDummyAccount("boundA", "z-bound@test.com", addedAt = 20)
        val boundB = createDummyAccount("boundB", "a-bound@test.com", addedAt = 30)
        // activeA 与 activeB 同样处于接力 serving（无不同 startTimes），按字段决胜
        val activeA = createDummyAccount("activeA", "z-active@test.com", addedAt = 40)
        val activeB = createDummyAccount("activeB", "a-active@test.com", addedAt = 50)
        val idle = createDummyAccount("idle", "idle@test.com", addedAt = 5)

        val quotas = mapOf(
            "boundA" to com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                accountId = "boundA", email = boundA.email,
                models = listOf(com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-pro", displayName = "Gemini Pro", remainingFraction = 0.2,
                    window = com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR
                ))
            ),
            "boundB" to com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                accountId = "boundB", email = boundB.email,
                models = listOf(com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-pro", displayName = "Gemini Pro", remainingFraction = 0.9,
                    window = com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR
                ))
            ),
            "activeA" to com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                accountId = "activeA", email = activeA.email,
                models = listOf(com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-pro", displayName = "Gemini Pro", remainingFraction = 0.3,
                    window = com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR
                ))
            ),
            "activeB" to com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot(
                accountId = "activeB", email = activeB.email,
                models = listOf(com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo(
                    id = "gemini-pro", displayName = "Gemini Pro", remainingFraction = 0.8,
                    window = com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow.FIVE_HOUR
                ))
            )
        )

        val accounts = listOf(idle, activeA, activeB, boundA, boundB, host)

        // 5 小时余量最多（DESC）：相同开始时间的 activeB (0.8) 先于 activeA (0.3)；相同绑定数 (2) 的 boundB (0.9) 先于 boundA (0.2)
        val sortedByQuotaDesc = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC,
            quotas = quotas,
            effectiveHostAccount = host,
            ideActiveEmail = host.email,
            appCliActiveEmail = null,
            isRelayEnabled = true,
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION,
            currentlyActiveAccountIds = setOf("activeA", "activeB"),
            boundAccountCounts = mapOf("boundA" to 2, "boundB" to 2)
        ).map { it.id }

        assertEquals(listOf("host", "activeB", "activeA", "boundB", "boundA", "idle"), sortedByQuotaDesc)
    }

    @Test
    fun testRoundRobinSuppressesTransientActiveJumpToPreventGridShuffling() {
        val host = createDummyAccount("host", "host@test.com", addedAt = 10)
        val p1 = createDummyAccount("p1", "p1@test.com", addedAt = 20)
        val p2 = createDummyAccount("p2", "p2@test.com", addedAt = 30)
        val p3 = createDummyAccount("p3", "p3@test.com", addedAt = 40)
        val accounts = listOf(p1, p2, p3, host)

        // ROUND_ROBIN 下 p3 触发瞬时请求进入 currentlyActiveAccountIds，不应跳到 p1、p2 之前
        val rrSorted = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = accounts,
            searchQuery = "",
            sortMode = AccountsSortMode.DEFAULT,
            quotas = emptyMap(),
            effectiveHostAccount = host,
            ideActiveEmail = host.email,
            appCliActiveEmail = null,
            isRelayEnabled = true,
            strategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN,
            currentlyActiveAccountIds = setOf("p3"),
            activeAccountStartTimes = mapOf("p3" to 500L)
        ).map { it.id }

        assertEquals(listOf("host", "p1", "p2", "p3"), rrSorted)
    }

    @Test
    fun testSearchMatchesProfileNameEvenWhenCustomNoteIsPresent() {
        val acc = AccountInfo(
            id = "1",
            profile = AccountProfile(email = "dev@company.com", name = "OriginalProfileName", tier = AccountTier.PRO),
            tokens = OAuthTokens(accessToken = "t", refreshToken = "r", expiryTimestamp = 0L),
            customNote = "主力开发号"
        )

        for (q in listOf("dev@company", "OriginalProfileName", "originalprofile", "主力开发", "  主力开发号  ")) {
            val res = AccountDisplaySorter.calculateDisplayAccounts(
                accounts = listOf(acc),
                searchQuery = q,
                sortMode = AccountsSortMode.DEFAULT,
                quotas = emptyMap(),
                effectiveHostAccount = null,
                ideActiveEmail = null,
                appCliActiveEmail = null,
                isRelayEnabled = false
            )
            assertEquals(1, res.size, "Search query '$q' should match account")
        }
    }

    @Test
    fun testSelectedTagFilter() {
        val acc1 = AccountInfo(
            id = "1",
            profile = AccountProfile(email = "acc1@test.com", name = "One", tier = AccountTier.FREE),
            tokens = OAuthTokens(accessToken = "t", refreshToken = "r", expiryTimestamp = 0L),
            tags = listOf("主力", "高额度")
        )
        val acc2 = AccountInfo(
            id = "2",
            profile = AccountProfile(email = "acc2@test.com", name = "Two", tier = AccountTier.FREE),
            tokens = OAuthTokens(accessToken = "t", refreshToken = "r", expiryTimestamp = 0L),
            tags = listOf("备用")
        )
        val acc3 = AccountInfo(
            id = "3",
            profile = AccountProfile(email = "acc3@test.com", name = "Three", tier = AccountTier.FREE),
            tokens = OAuthTokens(accessToken = "t", refreshToken = "r", expiryTimestamp = 0L),
            tags = emptyList()
        )
        val all = listOf(acc1, acc2, acc3)

        // 1. 无标签过滤（全部）
        val allResult = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = all,
            searchQuery = "",
            sortMode = AccountsSortMode.EMAIL_ASC,
            quotas = emptyMap(),
            effectiveHostAccount = null,
            ideActiveEmail = null,
            appCliActiveEmail = null,
            isRelayEnabled = false,
            selectedTag = null
        ).map { it.id }
        assertEquals(listOf("1", "2", "3"), allResult)

        // 2. 筛选 "主力"
        val primaryResult = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = all,
            searchQuery = "",
            sortMode = AccountsSortMode.EMAIL_ASC,
            quotas = emptyMap(),
            effectiveHostAccount = null,
            ideActiveEmail = null,
            appCliActiveEmail = null,
            isRelayEnabled = false,
            selectedTag = "主力"
        ).map { it.id }
        assertEquals(listOf("1"), primaryResult)

        // 3. 筛选无标签 "__UNTAGGED__"
        val untaggedResult = AccountDisplaySorter.calculateDisplayAccounts(
            accounts = all,
            searchQuery = "",
            sortMode = AccountsSortMode.EMAIL_ASC,
            quotas = emptyMap(),
            effectiveHostAccount = null,
            ideActiveEmail = null,
            appCliActiveEmail = null,
            isRelayEnabled = false,
            selectedTag = "__UNTAGGED__"
        ).map { it.id }
        assertEquals(listOf("3"), untaggedResult)
    }
}

