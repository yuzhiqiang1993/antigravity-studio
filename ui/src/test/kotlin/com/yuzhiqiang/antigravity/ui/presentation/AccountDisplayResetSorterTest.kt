package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.screens.AccountsScope
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class AccountDisplayResetSorterTest {
    private val now = 1_000_000L

    private fun account(id: String, addedAt: Long = 0) = AccountInfo(
        id = id,
        profile = AccountProfile(email = "$id@test.com", name = id),
        tokens = OAuthTokens(accessToken = "token", refreshToken = "refresh", expiryTimestamp = 0),
        addedAt = addedAt
    )

    private fun quota(
        seconds: Long?,
        family: String? = "gemini",
        window: QuotaWindow = QuotaWindow.FIVE_HOUR,
        fraction: Double = 0.5,
        id: String = "${family}-${window.name}"
    ) = ModelQuotaInfo(
        id = id,
        displayName = id,
        family = family,
        window = window,
        remainingFraction = fraction,
        resetTimeEpochSeconds = seconds?.let { now + it }
    )

    private fun snapshot(id: String, vararg slots: ModelQuotaInfo, forbidden: Boolean = false) =
        AccountQuotaSnapshot(accountId = id, email = "$id@test.com", models = slots.toList(), isForbidden = forbidden)

    private fun sort(
        accounts: List<AccountInfo>,
        quotas: Map<String, AccountQuotaSnapshot> = emptyMap(),
        mode: AccountsSortMode = AccountsSortMode.DEFAULT,
        strategy: AccountPoolRelayStrategy = AccountPoolRelayStrategy.FAILOVER_RELAY,
        enabled: Boolean = true,
        active: Set<String> = emptySet(),
        bound: Map<String, Int> = emptyMap(),
        history: Map<String, Long> = emptyMap(),
        starts: Map<String, Long> = emptyMap(),
        query: String = "",
        host: AccountInfo? = null,
        scope: AccountsScope = AccountsScope.ALL,
        pinActive: Boolean = true
    ) = AccountDisplaySorter.calculateDisplayAccounts(
        accounts = accounts,
        searchQuery = query,
        sortMode = mode,
        quotas = quotas,
        effectiveHostAccount = host,
        ideActiveEmail = host?.email,
        appCliActiveEmail = null,
        isRelayEnabled = enabled,
        topRelayAccounts = accounts.filter { it.id == "standby" },
        servingAccountIds = setOf("serving"),
        strategy = strategy,
        boundAccountIds = bound.keys,
        boundAccountCounts = bound,
        poolAccountIds = setOf("standby", "pool", "bound"),
        currentlyActiveAccountIds = active,
        accountLastActiveTime = history,
        activeAccountStartTimes = starts,
        scope = scope,
        pinActive = pinActive,
        nowEpochSeconds = now
    ).map { it.id }

    @Test
    fun restrictedAccountsFollowEveryNormalAccountInAllModesAndStrategies() {
        val accounts = listOf("host", "active", "serving", "bound", "standby", "pool", "normal").map { account(it) }
        val restrictedSets = listOf(setOf("host"), setOf("active", "serving", "bound", "standby", "pool"))
        for (mode in AccountsSortMode.entries) {
            for (strategy in AccountPoolRelayStrategy.entries) {
                for (restricted in restrictedSets) {
                    val quotas = accounts.associate { it.id to snapshot(it.id, quota(1), forbidden = it.id in restricted) }
                    val sorted = sort(
                        accounts, quotas, mode, strategy,
                        active = setOf("active"), bound = mapOf("bound" to 10),
                        history = mapOf("pool" to 999L), host = accounts.first()
                    )
                    assertEquals(accounts.size, sorted.size)
                    assertEquals(accounts.map { it.id }.toSet(), sorted.toSet())
                    assertEquals(restricted, sorted.takeLast(restricted.size).toSet(), "$mode / $strategy")
                }
            }
        }
    }

    @Test
    fun allRestrictedAccountsUseStableOrderDespiteStaleActivity() {
        val accounts = listOf(account("host", 30), account("active", 20), account("b", 10), account("a", 10))
        val quotas = accounts.associate { it.id to snapshot(it.id, quota(1), forbidden = true) }
        assertEquals(listOf("a", "b", "active", "host"), sort(accounts, quotas, active = setOf("active"), host = accounts.first()))
    }

    @Test
    fun activeRequestsAndSessionBindingsStayAheadOfUrgentIdleAccounts() {
        val accounts = listOf("idle", "recent", "boundFew", "activeLate", "boundMany", "activeEarly", "host").map { account(it) }
        val quotas = accounts.associate { it.id to snapshot(it.id, quota(if (it.id == "idle") 1 else 3600)) }
        val sorted = sort(
            accounts, quotas, strategy = AccountPoolRelayStrategy.STICKY_SESSION,
            active = setOf("activeEarly", "activeLate"),
            bound = mapOf("boundFew" to 1, "boundMany" to 3),
            history = mapOf("recent" to 9999L, "boundMany" to 50L),
            starts = mapOf("activeEarly" to 100L, "activeLate" to 200L), host = accounts.last()
        )
        assertEquals(listOf("host", "activeEarly", "activeLate", "boundMany", "boundFew", "idle", "recent"), sorted)
    }

    @Test
    fun activeStartFallsBackToLastActiveAndBindingCountWinsInEveryMode() {
        val accounts = listOf("missing", "late", "early", "fallback", "boundFew", "boundMany").map { account(it) }
        for (mode in AccountsSortMode.entries) {
            assertEquals(
                listOf("early", "fallback", "late", "missing", "boundMany", "boundFew"),
                sort(accounts, mode = mode, strategy = AccountPoolRelayStrategy.STICKY_SESSION,
                    active = setOf("early", "late", "fallback", "missing"),
                    starts = mapOf("early" to 10, "late" to 30),
                    history = mapOf("early" to 999, "late" to 1, "fallback" to 20),
                    bound = mapOf("boundFew" to 1, "boundMany" to 3)),
                mode.name
            )
        }
    }

    @Test
    fun historyStandbyAndPoolMembershipDoNotSplitDefaultIdleGroup() {
        val accounts = listOf("history", "standby", "pool", "normal").map { account(it) }
        val quotas = accounts.mapIndexed { index, acc -> acc.id to snapshot(acc.id, quota((4 - index) * 600L)) }.toMap()
        for (strategy in AccountPoolRelayStrategy.entries) {
            assertEquals(
                listOf("normal", "pool", "standby", "history"),
                sort(accounts, quotas, strategy = strategy, enabled = false, history = mapOf("history" to 100L))
            )
            val expectedEnabled = if (strategy == AccountPoolRelayStrategy.ROUND_ROBIN) {
                listOf("pool", "standby", "normal", "history")
            } else {
                listOf("standby", "pool", "normal", "history")
            }
            assertEquals(
                expectedEnabled,
                sort(accounts, quotas, strategy = strategy, enabled = true, history = mapOf("history" to 100L))
            )
        }
    }

    @Test
    fun earliestGeminiFiveHourOrWeeklyResetWinsWithoutQuotaWeighting() {
        val accounts = listOf("a", "b", "c", "d").map { account(it) }
        val quotas = mapOf(
            "a" to snapshot("a", quota(7200), quota(259200, window = QuotaWindow.WEEKLY), quota(1, family = "claude")),
            "b" to snapshot("b", quota(2400, fraction = 1.0)),
            "c" to snapshot("c", quota(null, fraction = 1.0), quota(1200, window = QuotaWindow.WEEKLY, fraction = 0.01)),
            "d" to snapshot("d", quota(null, fraction = 1.0), quota(1, family = "claude"))
        )
        // c 的周余量仅 1% (<=5% 濒死红线后置)，b 与 a 按选号策略 5h 紧迫度排序，d 无重置时间排最后
        assertEquals(listOf("b", "a", "c", "d"), sort(accounts, quotas))
        // 当 b 也降为 1% 濒死时，唯一健康的 a 排第一，濒死组内 c 的 5h 满额优于 b
        assertEquals(
            listOf("a", "c", "b", "d"),
            sort(accounts, quotas + ("b" to snapshot("b", quota(600, fraction = 0.01))))
        )
    }

    @Test
    fun allGeminiModelAndGroupSlotsAreConsidered() {
        val accounts = listOf("models", "groups", "legacy", "normal").map { account(it) }
        val groupSnapshot = snapshot("groups").copy(groups = listOf(
            QuotaGroup("claude", "Claude", "Claude", listOf(quota(1, family = "claude"))),
            QuotaGroup("GEMINI", "Gemini", "Gemini", listOf(
                quota(1000, family = null, id = "generic-5h"),
                quota(100, family = null, window = QuotaWindow.WEEKLY, id = "generic-weekly")
            ))
        ))
        val quotas = mapOf(
            "models" to snapshot("models", quota(2000, id = "gemini-pro"), quota(200, id = "gemini-flash")),
            "groups" to groupSnapshot,
            "legacy" to snapshot("legacy", quota(300, family = null, id = "models/GEMINI-PRO")),
            "normal" to snapshot("normal", quota(400))
        )
        assertEquals(listOf("groups", "models", "legacy", "normal"), sort(accounts, quotas))
    }

    @Test
    fun claudeDataAndAvailabilityNeverChangeDefaultIdleOrder() {
        val original = listOf(
            account("later").copy(claudeStatus = ClaudeStatus.AVAILABLE),
            account("earlier"),
            account("claudeOnly").copy(claudeStatus = ClaudeStatus.AVAILABLE)
        )
        for (status in ClaudeStatus.entries) {
            for (fraction in listOf(0.0, 0.2, 1.0)) {
                val accounts = original.map { if (it.id == "earlier") it.copy(claudeStatus = status) else it }
                val quotas = mapOf(
                    "later" to snapshot("later", quota(200), quota(1, family = "claude", fraction = fraction)),
                    "earlier" to snapshot("earlier", quota(100)),
                    "claudeOnly" to snapshot("claudeOnly", quota(1, family = "claude", fraction = fraction))
                )
                assertEquals(listOf("earlier", "later", "claudeOnly"), sort(accounts, quotas))
            }
        }
    }

    @Test
    fun invalidExhaustedPastAndNonGeminiSlotsDoNotCreateUrgency() {
        val invalid = account("a-invalid")
        val valid = account("z-valid")
        val slots = listOf(
            quota(null), quota(-1), quota(0), quota(1, fraction = 0.0),
            quota(1, fraction = Double.NaN), quota(1, fraction = Double.POSITIVE_INFINITY),
            quota(1, fraction = -1.0), quota(1, fraction = 1.1),
            quota(1).copy(isExhausted = true),
            quota(1, family = "claude"), quota(1, family = "gpt"),
            quota(1, family = "claude", id = "gemini-looking-id"),
            quota(1, window = QuotaWindow.DAILY), quota(1, window = QuotaWindow.UNKNOWN)
        )
        for (slot in slots) {
            val quotas = mapOf("a-invalid" to snapshot("a-invalid", slot), "z-valid" to snapshot("z-valid", quota(100)))
            assertEquals(listOf("z-valid", "a-invalid"), sort(listOf(invalid, valid), quotas), slot.toString())
        }
    }

    @Test
    fun equalOrMissingResetTimesUseAddedAtThenIdRegardlessOfInputOrder() {
        val accounts = listOf(account("b", 10), account("c", 20), account("a", 10))
        val snapshots = listOf(
            emptyMap(),
            accounts.associate { it.id to snapshot(it.id, quota(null, fraction = 1.0)) },
            accounts.associate { it.id to snapshot(it.id, quota(100)) }
        )
        for (quotas in snapshots) {
            for (input in listOf(accounts, accounts.reversed(), accounts.drop(1) + accounts.take(1))) {
                assertEquals(listOf("a", "b", "c"), sort(input, quotas))
            }
        }
    }

    @Test
    fun refreshedRestrictionChangesOrderAndSearchDoesNotDropRestrictedMatches() {
        val a = account("a")
        val b = account("b")
        val accounts = listOf(a, b)
        val healthy = mapOf("a" to snapshot("a", quota(10)), "b" to snapshot("b", quota(20)))
        val restricted = healthy + ("a" to healthy.getValue("a").copy(isForbidden = true))
        assertEquals(listOf("a", "b"), sort(accounts, healthy))
        assertEquals(listOf("b", "a"), sort(accounts, restricted))
        assertEquals(listOf("a", "b"), sort(accounts, healthy))
        assertEquals(listOf("a"), sort(accounts, restricted, query = " A@test "))
        assertEquals(emptyList(), sort(accounts, restricted, query = "missing"))
        assertEquals(emptyList(), sort(emptyList()))
    }

    @Test
    fun restrictedGroupRetainsExplicitSortModeSemantics() {
        val accounts = listOf(
            account("a", 30).copy(claudeStatus = ClaudeStatus.UNTESTED),
            account("b", 10).copy(claudeStatus = ClaudeStatus.AVAILABLE),
            account("c", 20).copy(claudeStatus = ClaudeStatus.RESTRICTED),
            account("normal")
        )
        val quotas = mapOf(
            "a" to snapshot("a", quota(100, fraction = 0.6), forbidden = true),
            "b" to snapshot("b", quota(100, fraction = 0.2), forbidden = true),
            "c" to snapshot("c", quota(100, fraction = 1.0), forbidden = true)
        )
        assertEquals(listOf("normal", "a", "b", "c"), sort(accounts, quotas, mode = AccountsSortMode.EMAIL_ASC))
        assertEquals(listOf("normal", "c", "a", "b"), sort(accounts, quotas, mode = AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC))
        assertEquals(listOf("normal", "b", "a", "c"), sort(accounts, quotas, mode = AccountsSortMode.CLAUDE_AVAILABILITY))
    }

    @Test
    fun allEightModesHaveExactFieldOrderWithoutHiddenIdleRanks() {
        val accounts = listOf(
            account("history").copy(claudeStatus = ClaudeStatus.UNTESTED),
            account("standby").copy(claudeStatus = ClaudeStatus.AVAILABLE),
            account("pool").copy(claudeStatus = ClaudeStatus.RESTRICTED),
            account("normal").copy(claudeStatus = ClaudeStatus.RATE_LIMITED)
        )
        val quotas = mapOf(
            "history" to snapshot("history", quota(40, fraction = 0.8), quota(10, window = QuotaWindow.WEEKLY, fraction = 0.2)),
            "standby" to snapshot("standby", quota(30, fraction = 0.2), quota(60, window = QuotaWindow.WEEKLY, fraction = 0.9)),
            "pool" to snapshot("pool", quota(20, fraction = 0.6), quota(70, window = QuotaWindow.WEEKLY, fraction = 0.4)),
            "normal" to snapshot("normal", quota(50, fraction = 0.4), quota(15, window = QuotaWindow.WEEKLY, fraction = 0.6))
        )
        val expected = mapOf(
            AccountsSortMode.DEFAULT to listOf("standby", "pool", "normal", "history"),
            AccountsSortMode.CLAUDE_PRIORITY to listOf("history", "normal", "pool", "standby"),
            AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC to listOf("history", "pool", "normal", "standby"),
            AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC to listOf("standby", "normal", "pool", "history"),
            AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC to listOf("pool", "standby", "history", "normal"),
            AccountsSortMode.GEMINI_WEEKLY_RESET_ASC to listOf("history", "normal", "standby", "pool"),
            AccountsSortMode.CLAUDE_AVAILABILITY to listOf("standby", "normal", "history", "pool"),
            AccountsSortMode.EMAIL_ASC to listOf("history", "normal", "pool", "standby")
        )
        assertEquals(AccountsSortMode.entries.toSet(), expected.keys)
        for ((mode, ids) in expected) {
            for (strategy in AccountPoolRelayStrategy.entries) {
                assertEquals(ids, sort(accounts.reversed(), quotas, mode, strategy, history = mapOf("history" to 1)), "$mode / $strategy")
            }
        }
    }

    @Test
    fun pinSwitchControlsEveryActivityKindInEveryModeButNeverOverridesRestriction() {
        val accounts = listOf("z-host", "y-active", "x-bound", "serving", "a-idle", "0-restricted").map { account(it) }
        // 空闲账号在所有字段上都优于活动账号，受限账号即使字段最好也必须最后。
        val ranked = accounts.map { it.copy(claudeStatus = if (it.id == "a-idle" || it.id == "0-restricted") ClaudeStatus.AVAILABLE else ClaudeStatus.RESTRICTED) }
        val quotas = ranked.associate { acc ->
            val preferred = acc.id == "a-idle" || acc.id == "0-restricted"
            acc.id to snapshot(acc.id, quota(if (preferred) 1 else 100, fraction = if (preferred) 1.0 else 0.1),
                quota(if (preferred) 1 else 100, window = QuotaWindow.WEEKLY, fraction = if (preferred) 1.0 else 0.1),
                forbidden = acc.id == "0-restricted")
        }
        for (mode in AccountsSortMode.entries) {
            for (strategy in listOf(AccountPoolRelayStrategy.FAILOVER_RELAY, AccountPoolRelayStrategy.STICKY_SESSION)) {
                fun sorted(pin: Boolean) = sort(
                    ranked, quotas, mode, strategy, active = setOf("y-active", "0-restricted"),
                    bound = mapOf("x-bound" to 3, "0-restricted" to 99),
                    starts = mapOf("y-active" to 20, "serving" to 10), host = ranked.first(), pinActive = pin
                )
                val pinned = if (strategy == AccountPoolRelayStrategy.FAILOVER_RELAY) {
                    listOf("z-host", "serving", "y-active", "a-idle", "x-bound", "0-restricted")
                } else {
                    listOf("z-host", "y-active", "x-bound", "a-idle", "serving", "0-restricted")
                }
                assertEquals(pinned, sorted(true), "$mode / $strategy / pinned")
                assertEquals(listOf("a-idle", "serving", "x-bound", "y-active", "z-host", "0-restricted"), sorted(false), "$mode / $strategy / unpinned")
            }
        }
    }

    @Test
    fun realGroupsWinPerWindowAndMissingWindowFallsBackToRawModels() {
        val fiveHour = quota(200, fraction = 0.6, id = "group-five")
        val rawWeekly = quota(30, window = QuotaWindow.WEEKLY, fraction = 0.4, id = "raw-week")
        val data = snapshot("a", quota(1, fraction = 0.01), rawWeekly,
            quota(1, family = "claude", window = QuotaWindow.WEEKLY)).copy(groups = listOf(
            QuotaGroup("GEMINI", "Gemini", "Gemini", listOf(fiveHour)),
            QuotaGroup("claude", "Claude", "Claude", listOf(quota(1, family = "claude")))
        ))
        assertEquals(fiveHour, AccountDisplaySorter.sortingQuota(data, AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC, now))
        assertEquals(fiveHour, AccountDisplaySorter.sortingQuota(data, AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC, now))
        assertEquals(rawWeekly, AccountDisplaySorter.sortingQuota(data, AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC, now))
        assertEquals(rawWeekly, AccountDisplaySorter.sortingQuota(data, AccountsSortMode.DEFAULT, now))
        val weekly = quota(300, window = QuotaWindow.WEEKLY, fraction = 0.8, id = "group-week")
        val withBothGroups = data.copy(groups = listOf(QuotaGroup("gemini", "Gemini", "Gemini", listOf(fiveHour, weekly))))
        assertEquals(weekly, AccountDisplaySorter.sortingQuota(withBothGroups, AccountsSortMode.GEMINI_WEEKLY_RESET_ASC, now))
        assertEquals(fiveHour, AccountDisplaySorter.sortingQuota(withBothGroups, AccountsSortMode.DEFAULT, now))
        val fiveHourOnly = data.copy(models = listOf(quota(1)))
        assertNull(AccountDisplaySorter.sortingQuota(fiveHourOnly, AccountsSortMode.GEMINI_WEEKLY_RESET_ASC, now))
        assertNull(AccountDisplaySorter.sortingQuota(fiveHourOnly, AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC, now))
        // 桶存在但时间未知时也不挖原始模型来覆盖卡片的真实数据。
        val unknownGroup = data.copy(groups = listOf(QuotaGroup("gemini", "Gemini", "Gemini", listOf(fiveHour.copy(resetTimeEpochSeconds = null)))))
        assertNull(AccountDisplaySorter.sortingQuota(unknownGroup, AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC, now))
    }

    @Test
    fun multipleSlotsUseMinimumRemainingOrEarliestResetRatherThanFirstSlot() {
        for (window in listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY)) {
            val low = quota(300, window = window, fraction = 0.2, id = "gemini-low")
            val early = quota(10, window = window, fraction = 0.8, id = "gemini-early")
            val slots = listOf(quota(100, window = window), low, early)
            val remainingMode = if (window == QuotaWindow.FIVE_HOUR) AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC else AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC
            val resetMode = if (window == QuotaWindow.FIVE_HOUR) AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC else AccountsSortMode.GEMINI_WEEKLY_RESET_ASC
            for (grouped in listOf(false, true)) {
                val data = if (grouped) snapshot("a").copy(groups = listOf(
                    QuotaGroup("gemini", "Pro", "Pro", slots.take(1)),
                    QuotaGroup("gemini", "Flash", "Flash", slots.drop(1))
                )) else snapshot("a", *slots.toTypedArray())
                assertEquals(low, AccountDisplaySorter.sortingQuota(data, remainingMode, now))
                assertEquals(early, AccountDisplaySorter.sortingQuota(data, resetMode, now))
                assertEquals(early, AccountDisplaySorter.sortingQuota(data, AccountsSortMode.DEFAULT, now))
            }
        }
    }

    @Test
    fun explicitResetIncludesExhaustedFutureButRejectsPastMissingAndOtherWindows() {
        for (window in listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY)) {
            val mode = if (window == QuotaWindow.FIVE_HOUR) AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC else AccountsSortMode.GEMINI_WEEKLY_RESET_ASC
            val accounts = listOf("past", "missing", "zero", "full", "flagged", "now", "other").map { account(it) }
            val quotas = mapOf(
                "zero" to snapshot("zero", quota(10, window = window, fraction = 0.0)),
                "flagged" to snapshot("flagged", quota(20, window = window).copy(isExhausted = true)),
                "full" to snapshot("full", quota(30, window = window, fraction = 1.0)),
                "past" to snapshot("past", quota(-1, window = window)),
                "now" to snapshot("now", quota(0, window = window)),
                "other" to snapshot("other", quota(1, window = QuotaWindow.DAILY))
            )
            assertEquals(listOf("zero", "flagged", "full", "missing", "now", "other", "past"), sort(accounts, quotas, mode))
            assertEquals(listOf("full", "flagged", "missing", "now", "other", "past", "zero"), sort(accounts, quotas))
        }
    }

    @Test
    fun remainingSortTreatsExhaustionAsZeroAndUnknownAsLast() {
        for (window in listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY)) {
            val mode = if (window == QuotaWindow.FIVE_HOUR) AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC else AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC
            val accounts = listOf("unknown", "zero", "flagged", "healthy").map { account(it) }
            for (unknown in listOf(Double.NaN, Double.POSITIVE_INFINITY, -1.0, 1.1)) {
                val flagged = quota(10, window = window, fraction = 0.9, id = "flagged").copy(isExhausted = true)
                val quotas = mapOf(
                    "unknown" to snapshot("unknown", quota(1, window = window, fraction = unknown).copy(isExhausted = false)),
                    "zero" to snapshot("zero", quota(10, window = window, fraction = 0.0)),
                    "flagged" to snapshot("flagged", quota(5, window = window), flagged),
                    "healthy" to snapshot("healthy", quota(20, window = window, fraction = 0.1))
                )
                assertEquals(listOf("healthy", "flagged", "zero", "unknown"), sort(accounts, quotas, mode), "$window / $unknown")
                val selected = AccountDisplaySorter.sortingQuota(quotas["flagged"], mode, now)
                assertEquals("flagged", selected?.id)
                assertEquals(0.0, selected?.remainingFraction)
                assertNull(AccountDisplaySorter.sortingQuota(quotas["unknown"], mode, now))
            }
        }
    }

    @Test
    fun everyModeBreaksFieldTiesByAddedAtThenId() {
        val accounts = listOf(account("c", 20), account("b", 10), account("a", 10)).map {
            it.copy(profile = AccountProfile(email = "same@test.com"))
        }
        val quotas = accounts.associate { it.id to snapshot(it.id, quota(100), quota(100, window = QuotaWindow.WEEKLY)) }
        for (mode in AccountsSortMode.entries) {
            for (input in listOf(accounts, accounts.reversed(), accounts.drop(1) + accounts.take(1))) {
                assertEquals(listOf("a", "b", "c"), sort(input, quotas, mode), mode.name)
                assertEquals(listOf("a", "b", "c"), sort(input, mode = mode), "$mode / unknown")
            }
        }
    }

    @Test
    fun scopeAndCaseInsensitiveTrimmedSearchIntersectInEveryMode() {
        val accounts = listOf(account("b").copy(profile = AccountProfile(email = "beta@test.com", name = "共同名字")),
            account("a").copy(profile = AccountProfile(email = "ALPHA@test.com", name = "共同名字")), account("c"))
        val quotas = mapOf("b" to snapshot("b", forbidden = true))
        for (mode in AccountsSortMode.entries) {
            for (scope in AccountsScope.entries) {
                val expected = when (scope) {
                    AccountsScope.ALL -> listOf("a", "b")
                    AccountsScope.UNRESTRICTED -> listOf("a")
                    AccountsScope.RESTRICTED -> listOf("b")
                }
                assertEquals(expected, sort(accounts, quotas, mode, query = "  共同名字 ", scope = scope), "$mode / $scope")
                assertEquals(if (scope == AccountsScope.RESTRICTED) emptyList() else listOf("a"),
                    sort(accounts, quotas, mode, query = " alpha@TEST ", scope = scope))
                assertEquals(emptyList(), sort(accounts, quotas, mode, query = "missing", scope = scope))
                assertEquals(emptyList(), sort(emptyList(), mode = mode, scope = scope))
            }
        }
    }
}
