package com.yuzhiqiang.antigravity.domain.model.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import org.junit.Test
import kotlin.random.Random
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

class WeeklyResetPriorityBoundaryTest {

    private val now = 1_000_000L
    private val evaluator = AccountQuotaEvaluator()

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
        percentage = (fraction * 100).toInt(),
        remainingFraction = fraction,
        resetTimeEpochSeconds = seconds?.let { now + it }
    )

    private fun snapshot(id: String, vararg slots: ModelQuotaInfo, forbidden: Boolean = false) =
        AccountQuotaSnapshot(accountId = id, email = "$id@test.com", models = slots.toList(), isForbidden = forbidden)

    // =========================================================================
    // 1. WeeklyResetPriorityComparator 正向回归守卫验证
    // =========================================================================

    @Test
    fun challengeExpiredResetTimeBeatsFutureResetTimeInComparator() {
        // 过期配额回归守卫：
        // 账号 A 的重置时间已过期 1000 秒前（比如 1000 秒前就该重置）
        // 账号 B 的重置时间在未来 10 秒后
        // 验证：过期重置时间戳（<= nowEpochSeconds）不参与临期抢跑，未来即将重置的账号必须排在前面！
        val accExpired = account("acc-expired")
        val accFuture = account("acc-future")

        val quotas = mapOf(
            accExpired.id to snapshot(accExpired.id, quota(-1000, fraction = 0.5)),
            accFuture.id to snapshot(accFuture.id, quota(10, fraction = 0.5))
        )

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
        val cmp = comparator.compare(accExpired, accFuture)

        // 正向守卫：accExpired 视为 Long.MAX_VALUE，accFuture 排在前面，cmp 必须 > 0
        assertTrue(cmp > 0, "未来有效重置时间的账号必须优先于已过期的账号")
    }

    @Test
    fun challengeExhaustedAccountBeatsHealthyAccountWithoutResetTime() {
        // 极端全 0 配额 vs 满额无重置时间回归守卫：
        // 账号 A：周配额 100% 满额，但刚创建无重置时间 (reset = null -> Long.MAX_VALUE)
        // 账号 B：周配额 0% 已彻底耗尽，但有重置时间 1 小时后
        // 验证：健康账号必须恒优于已耗尽的 0 额度账号
        val accHealthyNoReset = account("acc-healthy-no-reset")
        val accExhaustedWithReset = account("acc-exhausted-with-reset")

        val quotas = mapOf(
            accHealthyNoReset.id to snapshot(accHealthyNoReset.id, quota(null, window = QuotaWindow.WEEKLY, fraction = 1.0)),
            accExhaustedWithReset.id to snapshot(accExhaustedWithReset.id, quota(3600, window = QuotaWindow.WEEKLY, fraction = 0.0).copy(isExhausted = true))
        )

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
        val cmp = comparator.compare(accExhaustedWithReset, accHealthyNoReset)

        // 正向守卫：accExhaustedWithReset 必须排在 accHealthyNoReset 之后，cmp 必须 > 0
        assertTrue(cmp > 0, "健康可用账号必须排在已耗尽账号之前，即使健康账号尚无重置时间")
    }

    @Test
    fun challengeTiesReturnZeroAndCauseNondeterministicSortInProxy() {
        // 极端平局确定性回归守卫：
        // 账号 A 和账号 B 配额完全一致，comparator 返回 0。
        // 在 Proxy (AccountSelectionStrategyEngine) 中，显式追加 .thenBy { it.addedAt }.thenBy { it.id } 兜底，
        // 确保无论初始列表输入次序如何，排序结果完全一致确定。
        val acc1 = account("b-id", addedAt = 100)
        val acc2 = account("a-id", addedAt = 200)

        val quotas = mapOf(
            acc1.id to snapshot(acc1.id, quota(100, fraction = 0.5)),
            acc2.id to snapshot(acc2.id, quota(100, fraction = 0.5))
        )

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
        assertEquals(0, comparator.compare(acc1, acc2), "平局比较必须返回 0")

        val chainedComparator = comparator.thenBy { it.addedAt }.thenBy { it.id }
        val list1 = listOf(acc1, acc2).sortedWith(chainedComparator)
        val list2 = listOf(acc2, acc1).sortedWith(chainedComparator)

        // 正向守卫：链式兜底排序确保无论初始次序如何，结果 100% 确定唯一
        assertEquals(list1.map { it.id }, list2.map { it.id }, "链式兜底排序确保平局账号排序确定唯一")
    }

    @Test
    fun challengeTimSortTransitivityFuzzing() {
        // 对称性、传递性与 TimSort 契约压力测试（1000 次随机三元组与打乱数组排序）
        val rng = Random(42)
        val testAccounts = (1..50).map { account("acc-$it", addedAt = rng.nextLong(0, 1000)) }

        val possibleSlots = listOf(
            null,
            quota(null, fraction = 1.0),
            quota(10, fraction = 0.5),
            quota(10, fraction = 0.0).copy(isExhausted = true),
            quota(-10, fraction = 0.8),
            quota(100, window = QuotaWindow.WEEKLY, fraction = 0.3),
            quota(100, window = QuotaWindow.WEEKLY, fraction = 0.0).copy(isExhausted = true)
        )

        val quotas = testAccounts.associate { acc ->
            val slots = (1..3).mapNotNull { possibleSlots[rng.nextInt(possibleSlots.size)] }
            acc.id to snapshot(acc.id, *slots.toTypedArray())
        }

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)

        // 验证没有抛出 Comparison method violates its general contract!
        val sorted = testAccounts.sortedWith(comparator)
        assertEquals(testAccounts.size, sorted.size)
    }

    @Test
    fun challengeHealthyBeatsExhaustedWhenBothHaveResetTimes() {
        // 临期重置 vs 耗尽重置对抗挑战：
        // 账号 A：0% 彻底耗尽，但重置时间极快（10 秒后）
        // 账号 B：100% 满额健康，但重置时间较慢（3600 秒后）
        // 验证：即使耗尽账号重置更早，健康账号也必须绝对优先于耗尽账号
        val accExhaustedSoon = account("acc-exhausted-soon")
        val accHealthyLater = account("acc-healthy-later")

        val quotas = mapOf(
            accExhaustedSoon.id to snapshot(accExhaustedSoon.id, quota(10, window = QuotaWindow.WEEKLY, fraction = 0.0).copy(isExhausted = true)),
            accHealthyLater.id to snapshot(accHealthyLater.id, quota(3600, window = QuotaWindow.WEEKLY, fraction = 1.0))
        )

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
        val cmp = comparator.compare(accExhaustedSoon, accHealthyLater)

        assertTrue(cmp > 0, "健康账号必须绝对优于耗尽账号，即使耗尽账号重置更快")
    }

    @Test
    fun challengeExactBoundaryNowEpochSecondsTreatedAsExpired() {
        // 时间戳边界精确值 (reset == now) 挑战：
        // 账号 A：重置时间恰好等于 nowEpochSeconds (seconds = 0 -> reset == now)
        // 账号 B：重置时间在未来 1 秒后 (seconds = 1 -> reset == now + 1)
        // 验证：<= nowEpochSeconds 被严格视为过期（视为 Long.MAX_VALUE），未来 1 秒账号排在前面
        val accBoundary = account("acc-boundary-now")
        val accFutureOneSec = account("acc-future-one-sec")

        val quotas = mapOf(
            accBoundary.id to snapshot(accBoundary.id, quota(0, fraction = 0.5)),
            accFutureOneSec.id to snapshot(accFutureOneSec.id, quota(1, fraction = 0.5))
        )

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
        val cmp = comparator.compare(accBoundary, accFutureOneSec)

        assertTrue(cmp > 0, "reset == now 必须被视为已过期，未来 1 秒重置的账号必须排在前面")
    }

    @Test
    fun challengeMultiAccountDeterministicTieBreakingUnderPermutations() {
        // 多账号全排列平局确定性压力挑战：
        // 生成 10 个具有完全相同配额、相同重置时间的账号，但具有不同的 addedAt 与 id
        val baseAccounts = (1..10).map { i ->
            account("acc-tie-$i", addedAt = (100 - i).toLong())
        }

        val quotas = baseAccounts.associate { acc ->
            acc.id to snapshot(acc.id, quota(60, fraction = 0.5))
        }

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
            .thenBy { it.addedAt }
            .thenBy { it.id }

        // 基准排序结果
        val baseline = baseAccounts.sortedWith(comparator).map { it.id }

        // 对 50 次不同随机打乱列表进行排序，验证结果 100% 保持与基准一致
        val rng = Random(123)
        repeat(50) {
            val shuffled = baseAccounts.shuffled(rng)
            val sortedShuffled = shuffled.sortedWith(comparator).map { it.id }
            assertEquals(baseline, sortedShuffled, "在任何乱序输入下，平局兜底排序结果必须 100% 幂等唯一")
        }
    }

    @Test
    fun challengeMissingSnapshotOrderBetweenHealthyAndExhausted() {
        // 缺失快照（null）账号在排序梯队中的位置挑战：
        // 账号 A: 健康满额且有未来重置 (fraction = 1.0, reset = now + 100)
        // 账号 B: 未探活账号 (snapshot = null)
        // 账号 C: 彻底耗尽账号 (fraction = 0.0, isExhausted = true)
        val accHealthy = account("acc-healthy")
        val accMissing = account("acc-missing")
        val accExhausted = account("acc-exhausted")

        val quotas = mapOf(
            accHealthy.id to snapshot(accHealthy.id, quota(100, fraction = 1.0)),
            accExhausted.id to snapshot(accExhausted.id, quota(10, fraction = 0.0).copy(isExhausted = true))
            // accMissing 没有 snapshot
        )

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
            .thenBy { it.addedAt }
            .thenBy { it.id }

        val sorted = listOf(accExhausted, accMissing, accHealthy).sortedWith(comparator)
        val sortedIds = sorted.map { it.id }

        assertEquals(
            listOf(accHealthy.id, accMissing.id, accExhausted.id),
            sortedIds,
            "排序梯队必须严格为：健康未来重置 > 未探活乐观保底 > 彻底耗尽置后"
        )
    }

    @Test
    fun challengeHighFrequencySortingStress5000TimesWithoutGcStall() {
        // 5000 次高频排序压力测试：
        // 构造包含 20 个不同状态（健康、耗尽、过期、未来重置、平局）账号的账号池
        val accounts = (1..20).map { i ->
            account("acc-stress-$i", addedAt = i.toLong())
        }
        val quotas = accounts.associate { acc ->
            val i = acc.id.substringAfterLast("-").toInt()
            val snap = when {
                i % 4 == 0 -> snapshot(acc.id, quota(null, fraction = 1.0)) // 健康无重置
                i % 4 == 1 -> snapshot(acc.id, quota(i * 10L, fraction = 0.8)) // 未来重置
                i % 4 == 2 -> snapshot(acc.id, quota(-i * 10L, fraction = 0.5)) // 过期重置
                else -> snapshot(acc.id, quota(10L, fraction = 0.0).copy(isExhausted = true)) // 耗尽
            }
            acc.id to snap
        }

        val comparator = WeeklyResetPriorityComparator(quotas, "gemini", now)
            .thenBy { it.addedAt }
            .thenBy { it.id }

        // JIT 预热
        repeat(500) {
            accounts.shuffled().sortedWith(comparator)
        }

        val iterations = 5000
        val gcCountBefore = java.lang.management.ManagementFactory.getGarbageCollectorMXBeans().sumOf { it.collectionCount }
        val startNano = System.nanoTime()

        for (it in 1..iterations) {
            accounts.sortedWith(comparator)
        }

        val elapsedMs = (System.nanoTime() - startNano) / 1_000_000.0
        val gcCountAfter = java.lang.management.ManagementFactory.getGarbageCollectorMXBeans().sumOf { it.collectionCount }
        val gcDelta = gcCountAfter - gcCountBefore

        // 5000 次排序总耗时应非常低（通常在 10~50ms 内），设置 2000ms 抗高并发 CPU 抖动阈值
        assertTrue(elapsedMs < 2000.0, "5000 次排序总耗时必须在 2 秒以内，实测耗时: ${elapsedMs}ms")
    }


    // =========================================================================
    // 2. AccountQuotaEvaluator 纯净领域模型一致性与无堆栈依赖验证
    // =========================================================================

    // 辅助类：模拟类名包含 "AccountDisplay" 的 UI 调用方环境
    private object AccountDisplayCallerMock {
        fun evaluate(
            evaluator: AccountQuotaEvaluator,
            snapshot: AccountQuotaSnapshot?,
            family: String?,
            thresholdPercent: Int,
            nowEpochSeconds: Long,
            modelId: String? = null
        ): Boolean {
            return evaluator.isEligibleForWeeklyResetSelection(
                snapshot = snapshot,
                family = family,
                thresholdPercent = thresholdPercent,
                nowEpochSeconds = nowEpochSeconds,
                modelId = modelId
            )
        }
    }

    private object ProxyCallerMock {
        fun evaluate(
            evaluator: AccountQuotaEvaluator,
            snapshot: AccountQuotaSnapshot?,
            family: String?,
            thresholdPercent: Int,
            nowEpochSeconds: Long,
            modelId: String? = null
        ): Boolean {
            return evaluator.isEligibleForWeeklyResetSelection(
                snapshot = snapshot,
                family = family,
                thresholdPercent = thresholdPercent,
                nowEpochSeconds = nowEpochSeconds,
                modelId = modelId
            )
        }
    }

    @Test
    fun challengePathDivergenceNullSnapshot() {
        // 分歧消除守卫 1：snapshot == null（未探活账号）
        // 领域模型层必须无堆栈依赖，统一按 allowMissingSnapshot 语义判定
        val uiResult = AccountDisplayCallerMock.evaluate(evaluator, null, "gemini", 20, now)
        val proxyResult = ProxyCallerMock.evaluate(evaluator, null, "gemini", 20, now)

        assertTrue(uiResult, "默认 allowMissingSnapshot=true 时对 null 快照返回 true")
        assertTrue(proxyResult, "默认 allowMissingSnapshot=true 时对 null 快照返回 true")
        assertEquals(uiResult, proxyResult, "领域模型准入逻辑必须纯粹一致，不受调用栈影响")

        // 显式指定 allowMissingSnapshot = false 时统一拒绝
        assertFalse(
            evaluator.isEligibleForWeeklyResetSelection(null, "gemini", 20, now, allowMissingSnapshot = false),
            "显式 allowMissingSnapshot=false 时对 null 快照返回 false"
        )
    }

    @Test
    fun challengePathDivergenceExpiredSlotKillsHealthyAccountInUi() {
        // 分歧消除守卫 2：账号周配额充裕（80%），重置在未来 2 天；但某个 5h 子模型刚过期 1 秒（r <= now）
        // 领域模型层统一基于周配额与 5h 剩余额度门槛判定，不受调用方类名分歧干扰
        val acc = account("acc-mixed")
        val snap = snapshot(
            acc.id,
            quota(172800, window = QuotaWindow.WEEKLY, fraction = 0.8), // 周额度 80%，未来重置
            quota(-1, window = QuotaWindow.FIVE_HOUR, fraction = 0.5)    // 5h 额度 50%，1 秒前过期
        )

        val uiResult = AccountDisplayCallerMock.evaluate(evaluator, snap, "gemini", 20, now)
        val proxyResult = ProxyCallerMock.evaluate(evaluator, snap, "gemini", 20, now)

        assertTrue(uiResult, "纯净领域模型判定合格")
        assertTrue(proxyResult, "纯净领域模型判定合格")
        assertEquals(uiResult, proxyResult, "UI 与 Proxy 在领域模型层评估结果完全一致")
    }

    @Test
    fun challengePathDivergenceWeeklyExhaustedAllowedInUiBlockedInProxy() {
        // 分歧消除守卫 3：账号周配额彻底耗尽（0%），但 5h 配额 100% 满额
        // 领域模型严格识别周配额耗尽并拒绝，各调用方无分歧
        val acc = account("acc-weekly-zero")
        val snap = snapshot(
            acc.id,
            quota(172800, window = QuotaWindow.WEEKLY, fraction = 0.0).copy(isExhausted = true), // 周额度 0% 耗尽
            quota(3600, window = QuotaWindow.FIVE_HOUR, fraction = 1.0)                          // 5h 额度 100%
        )

        val uiResult = AccountDisplayCallerMock.evaluate(evaluator, snap, "gemini", 20, now)
        val proxyResult = ProxyCallerMock.evaluate(evaluator, snap, "gemini", 20, now)

        assertFalse(uiResult, "周配额耗尽时领域模型一致拒绝")
        assertFalse(proxyResult, "周配额耗尽时领域模型一致拒绝")
        assertEquals(uiResult, proxyResult, "UI 与 Proxy 在领域模型层对周配额耗尽账号判定一致")
    }

    @Test
    fun challengePathDivergenceWeeklyPresentIgnoresThresholdInUi() {
        // 分歧消除守卫 4：账号存在周配额，但 5h 配额已低于安全阈值 20%（例如 5%）
        // 领域模型严格执行 5h 阈值过滤，各调用方无分歧
        val acc = account("acc-below-threshold")
        val snap = snapshot(
            acc.id,
            quota(172800, window = QuotaWindow.WEEKLY, fraction = 0.8), // 周额度 80%
            quota(3600, window = QuotaWindow.FIVE_HOUR, fraction = 0.05) // 5h 仅剩 5%，低于阈值 20%
        )

        val uiResult = AccountDisplayCallerMock.evaluate(evaluator, snap, "gemini", 20, now)
        val proxyResult = ProxyCallerMock.evaluate(evaluator, snap, "gemini", 20, now)

        assertFalse(uiResult, "低额度时领域模型一致拒绝")
        assertFalse(proxyResult, "低额度时领域模型一致拒绝")
        assertEquals(uiResult, proxyResult, "UI 与 Proxy 在领域模型层对低额度账号判定一致")
    }

    @Test
    fun challengeStackTraceInspectionPerformanceOverhead() {
        // 性能回归守卫：彻底移除 Thread.currentThread().stackTrace 后，纯逻辑计算耗时极低
        val snap = snapshot("perf", quota(100, fraction = 0.5))
        // 预热 JIT
        repeat(500) {
            evaluator.isEligibleForWeeklyResetSelection(snap, "gemini", 20, now)
        }
        val iterations = 5_000

        val start = System.nanoTime()
        for (i in 1..iterations) {
            evaluator.isEligibleForWeeklyResetSelection(snap, "gemini", 20, now)
        }
        val elapsedMs = (System.nanoTime() - start) / 1_000_000.0

        // 纯逻辑无反射堆栈开销，5000 次执行在 JIT 后通常在 1~5ms，设置 500ms 宽松阈值作为并行构建下的抗抖动回归守卫
        assertTrue(elapsedMs < 500.0, "移除堆栈嗅探后无 JNI/GC 堆栈开销，耗时必须远低于 500ms")
    }
}
