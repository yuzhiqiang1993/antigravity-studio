package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortDirection
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.ui.screens.AccountModelTab
import com.yuzhiqiang.antigravity.ui.screens.tabAwareFieldLabel
import com.yuzhiqiang.antigravity.ui.screens.tabAwareChipLabel
import com.yuzhiqiang.antigravity.ui.screens.label
import com.yuzhiqiang.antigravity.ui.screens.fieldLabel
import com.yuzhiqiang.antigravity.ui.screens.directionLabel
import kotlin.test.Test
import kotlin.test.assertEquals

class AccountDisplayDirectionTest {
    private val now = 1_000_000L
    private val quotaModes = setOf(AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC, AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC)
    private val windowModes = AccountsSortMode.entries.filter { it != AccountsSortMode.EMAIL_ASC && it != AccountsSortMode.CLAUDE_AVAILABILITY && it != AccountsSortMode.CLAUDE_PRIORITY }

    private fun account(id: String, addedAt: Long = 0) = AccountInfo(
        id = id, profile = AccountProfile(email = "$id@test.com", name = id),
        tokens = OAuthTokens("access", "refresh", 0), addedAt = addedAt
    )

    private fun slot(seconds: Long, fraction: Double, window: QuotaWindow = QuotaWindow.FIVE_HOUR) = ModelQuotaInfo(
        id = "gemini-$seconds-$fraction", displayName = "Gemini", family = "gemini", window = window,
        remainingFraction = fraction, resetTimeEpochSeconds = now + seconds
    )

    private fun snapshot(id: String, vararg slots: ModelQuotaInfo, restricted: Boolean = false) = AccountQuotaSnapshot(
        accountId = id, email = "$id@test.com", models = slots.toList(), isForbidden = restricted
    )

    private fun sort(
        accounts: List<AccountInfo>, quotas: Map<String, AccountQuotaSnapshot>, mode: AccountsSortMode,
        direction: AccountsSortDirection = mode.defaultDirection, pinActive: Boolean = false,
        host: AccountInfo? = null, active: Set<String> = emptySet(), bound: Map<String, Int> = emptyMap()
    ) = AccountDisplaySorter.calculateDisplayAccounts(
        accounts = accounts, searchQuery = "", sortMode = mode, quotas = quotas,
        effectiveHostAccount = host, ideActiveEmail = host?.email, appCliActiveEmail = null,
        isRelayEnabled = true, topRelayAccounts = emptyList(), strategy = AccountPoolRelayStrategy.STICKY_SESSION,
        currentlyActiveAccountIds = active,
        activeAccountStartTimes = mapOf("activeEarly" to 10, "activeLate" to 20),
        boundAccountIds = bound.keys, boundAccountCounts = bound,
        pinActive = pinActive, direction = direction, nowEpochSeconds = now
    ).map { it.id }

    @Test
    fun everyModeDeclaresItsExpectedDefaultDirection() {
        val descModes = quotaModes + setOf(AccountsSortMode.DEFAULT, AccountsSortMode.CLAUDE_PRIORITY)
        for (mode in AccountsSortMode.entries) {
            assertEquals(if (mode in descModes) AccountsSortDirection.DESC else AccountsSortDirection.ASC,
                mode.defaultDirection, mode.name)
        }
    }

    @Test
    fun everyModeSortsKnownValuesExactlyInBothDirections() {
        val accounts = listOf(
            account("a").copy(claudeStatus = ClaudeStatus.UNTESTED),
            account("b").copy(claudeStatus = ClaudeStatus.AVAILABLE),
            account("c").copy(claudeStatus = ClaudeStatus.RESTRICTED),
            account("d").copy(claudeStatus = ClaudeStatus.RATE_LIMITED)
        )
        val quotas = mapOf(
            "a" to snapshot("a", slot(40, 0.8), slot(10, 0.2, QuotaWindow.WEEKLY)),
            "b" to snapshot("b", slot(30, 0.2), slot(60, 0.9, QuotaWindow.WEEKLY)),
            "c" to snapshot("c", slot(20, 0.6), slot(70, 0.4, QuotaWindow.WEEKLY)),
            "d" to snapshot("d", slot(50, 0.4), slot(15, 0.6, QuotaWindow.WEEKLY))
        )
        val ascending = mapOf(
            AccountsSortMode.DEFAULT to listOf("c", "b", "d", "a"),
            AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC to listOf("b", "d", "c", "a"),
            AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC to listOf("a", "c", "d", "b"),
            AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC to listOf("c", "b", "a", "d"),
            AccountsSortMode.GEMINI_WEEKLY_RESET_ASC to listOf("a", "d", "b", "c"),
            AccountsSortMode.CLAUDE_AVAILABILITY to listOf("b", "d", "a", "c"),
            AccountsSortMode.EMAIL_ASC to listOf("a", "b", "c", "d")
        )
        // CLAUDE_PRIORITY 排除：测试数据没有 claude 配额，无法区分方向
        val coveredModes = AccountsSortMode.entries.toSet() - AccountsSortMode.CLAUDE_PRIORITY
        assertEquals(coveredModes, ascending.keys)
        val descDefaultModes = quotaModes + setOf(AccountsSortMode.DEFAULT)
        for ((mode, ids) in ascending) {
            assertEquals(ids, sort(accounts.reversed(), quotas, mode, AccountsSortDirection.ASC), "$mode / ASC")
            assertEquals(ids.reversed(), sort(accounts, quotas, mode, AccountsSortDirection.DESC), "$mode / DESC")
            assertEquals(if (mode in descDefaultModes) ids.reversed() else ids, sort(accounts, quotas, mode), "$mode / default")
        }
    }

    @Test
    fun unknownValuesAndRestrictionsRemainLastInEitherDirection() {
        val accounts = listOf("unknown", "a", "b", "restricted").map { account(it) }
        val quotas = mapOf(
            "a" to snapshot("a", slot(10, 0.2), slot(10, 0.2, QuotaWindow.WEEKLY)),
            "b" to snapshot("b", slot(20, 0.8), slot(20, 0.8, QuotaWindow.WEEKLY)),
            "restricted" to snapshot("restricted", slot(1, 1.0), slot(1, 1.0, QuotaWindow.WEEKLY), restricted = true)
        )
        for (mode in windowModes) {
            val ascKnown = if (mode == AccountsSortMode.DEFAULT) listOf("b", "a") else listOf("a", "b")
            assertEquals(ascKnown + listOf("unknown", "restricted"), sort(accounts, quotas, mode, AccountsSortDirection.ASC), mode.name)
            assertEquals(ascKnown.reversed() + listOf("unknown", "restricted"), sort(accounts, quotas, mode, AccountsSortDirection.DESC), mode.name)
        }
    }

    @Test
    fun descendingStillUsesEachAccountsEarliestResetAndLowestRemaining() {
        val accounts = listOf(account("a"), account("b"))
        val quotas = accounts.associate { acc ->
            val slots = listOf(QuotaWindow.FIVE_HOUR, QuotaWindow.WEEKLY).flatMap { window ->
                if (acc.id == "a") listOf(slot(100, 0.9, window), slot(10, 0.1, window))
                else listOf(slot(30, 0.3, window), slot(20, 0.2, window))
            }
            acc.id to snapshot(acc.id, *slots.toTypedArray())
        }
        for (mode in windowModes) {
            val ascOrder = if (mode == AccountsSortMode.DEFAULT) listOf("b", "a") else listOf("a", "b")
            assertEquals(ascOrder, sort(accounts, quotas, mode, AccountsSortDirection.ASC), mode.name)
            assertEquals(ascOrder.reversed(), sort(accounts, quotas, mode, AccountsSortDirection.DESC), mode.name)
            val selected = AccountDisplaySorter.sortingQuota(quotas["a"], mode, now)
            assertEquals(now + 10, selected?.resetTimeEpochSeconds)
            assertEquals(0.1, selected?.remainingFraction)
        }
    }

    @Test
    fun directionNeverReversesPinnedHostActivityBindingsOrRestrictions() {
        val accounts = listOf("host", "activeEarly", "activeLate", "boundMany", "boundFew", "idle", "restricted").map { account(it) }
        val quotas = accounts.associate { acc ->
            acc.id to snapshot(acc.id, slot(10, 0.5), slot(10, 0.5, QuotaWindow.WEEKLY), restricted = acc.id == "restricted")
        }
        for (mode in AccountsSortMode.entries) {
            for (direction in AccountsSortDirection.entries) {
                fun withActivity(pin: Boolean) = sort(accounts.reversed(), quotas, mode, direction, pin,
                    host = accounts.first(), active = setOf("activeLate", "activeEarly", "restricted"),
                    bound = mapOf("boundFew" to 1, "boundMany" to 3, "restricted" to 99))
                assertEquals(listOf("host", "activeEarly", "activeLate", "boundMany", "boundFew", "idle", "restricted"),
                    withActivity(true), "$mode / $direction / pinned")
                assertEquals(sort(accounts, quotas, mode, direction), withActivity(false), "$mode / $direction / unpinned")
                assertEquals("restricted", withActivity(false).last())
            }
        }
    }

    @Test
    fun tieBreakersKeepAscendingAddedAtAndIdForBothDirections() {
        val accounts = listOf(account("c", 20), account("b", 10), account("a", 10)).map {
            it.copy(profile = AccountProfile(email = "same@test.com"))
        }
        val quotas = accounts.associate { it.id to snapshot(it.id, slot(10, 0.5), slot(10, 0.5, QuotaWindow.WEEKLY)) }
        for (mode in AccountsSortMode.entries) {
            for (direction in AccountsSortDirection.entries) {
                assertEquals(listOf("a", "b", "c"), sort(accounts, quotas, mode, direction), "$mode / $direction")
                assertEquals(listOf("a", "b", "c"), sort(accounts.reversed(), emptyMap(), mode, direction), "$mode / $direction / unknown")
            }
        }
    }
    @Test
    fun everyModeHasExactChineseAndEnglishLabelsInBothDirections() {
        val zhField = listOf("Gemini 选号顺位", "Claude 选号顺位", "Gemini 5小时余量", "Gemini 周余量", "Gemini 5小时重置时间", "Gemini 周重置时间", "Claude 可用性", "邮箱字母")
        val enField = listOf("Gemini Routing Order", "Claude Routing Order", "Gemini 5-hour remaining", "Gemini weekly remaining", "Gemini 5-hour reset", "Gemini weekly reset", "Claude Availability", "Email")
        val zhAsc = zhField.map { "$it · 升序" }
        val zhDesc = zhField.map { "$it · 降序" }
        val enAsc = enField.map { "$it · Ascending" }
        val enDesc = enField.map { "$it · Descending" }
        val zhAscOrder = List(zhField.size) { "升序" }
        val zhDescOrder = List(zhField.size) { "降序" }
        val enAscOrder = List(enField.size) { "Ascending" }
        val enDescOrder = List(enField.size) { "Descending" }
        AccountsSortMode.entries.forEachIndexed { index, mode ->
            assertEquals(zhAsc[index], mode.label(StringsZh, AccountsSortDirection.ASC))
            assertEquals(zhDesc[index], mode.label(StringsZh, AccountsSortDirection.DESC))
            assertEquals(enAsc[index], mode.label(StringsEn, AccountsSortDirection.ASC))
            assertEquals(enDesc[index], mode.label(StringsEn, AccountsSortDirection.DESC))
            assertEquals(zhAscOrder[index], mode.directionLabel(AccountsSortDirection.ASC, StringsZh))
            assertEquals(zhDescOrder[index], mode.directionLabel(AccountsSortDirection.DESC, StringsZh))
            assertEquals(enAscOrder[index], mode.directionLabel(AccountsSortDirection.ASC, StringsEn))
            assertEquals(enDescOrder[index], mode.directionLabel(AccountsSortDirection.DESC, StringsEn))
            assertEquals(zhField[index], mode.fieldLabel(StringsZh))
            assertEquals(enField[index], mode.fieldLabel(StringsEn))
            val isDescDefault = mode in quotaModes || mode == AccountsSortMode.DEFAULT || mode == AccountsSortMode.CLAUDE_PRIORITY
            assertEquals(if (isDescDefault) zhDesc[index] else zhAsc[index], mode.label(StringsZh))
            assertEquals(if (isDescDefault) enDesc[index] else enAsc[index], mode.label(StringsEn))
        }
    }

    @Test
    fun tabAwareLabelsAreConciseAndOmitRedundantPrefixes() {
        // 默认顺位在默认降序时只显示 "选号顺位"（去冗余 · 降序）
        assertEquals("选号顺位", AccountsSortMode.DEFAULT.tabAwareChipLabel(StringsZh, AccountsSortDirection.DESC, AccountModelTab.GEMINI))
        assertEquals("Routing Order", AccountsSortMode.DEFAULT.tabAwareChipLabel(StringsEn, AccountsSortDirection.DESC, AccountModelTab.GEMINI))
        assertEquals("选号顺位", AccountsSortMode.CLAUDE_PRIORITY.tabAwareChipLabel(StringsZh, AccountsSortDirection.DESC, AccountModelTab.CLAUDE))

        // 反转升序时带上方向
        assertEquals("选号顺位 · 升序", AccountsSortMode.DEFAULT.tabAwareChipLabel(StringsZh, AccountsSortDirection.ASC, AccountModelTab.GEMINI))
        assertEquals("Routing Order · Ascending", AccountsSortMode.DEFAULT.tabAwareChipLabel(StringsEn, AccountsSortDirection.ASC, AccountModelTab.GEMINI))

        // 配额字段去前缀
        assertEquals("5小时余量", AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC.tabAwareFieldLabel(StringsZh, AccountModelTab.GEMINI))
        assertEquals("5-Hour Quota", AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC.tabAwareFieldLabel(StringsEn, AccountModelTab.GEMINI))
        assertEquals("周余量", AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC.tabAwareFieldLabel(StringsZh, AccountModelTab.CLAUDE))
        assertEquals("周重置时间", AccountsSortMode.GEMINI_WEEKLY_RESET_ASC.tabAwareFieldLabel(StringsZh, AccountModelTab.GEMINI))
    }
}
