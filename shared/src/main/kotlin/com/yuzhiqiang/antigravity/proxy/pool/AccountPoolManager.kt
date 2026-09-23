package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import kotlinx.coroutines.ExperimentalForInheritanceCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.launch
import kotlinx.coroutines.flow.FlowCollector
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

/**
 * 账号接力事件，当代理层因 429 发生无感换号时向外广播。
 */
data class AccountRelayEvent(
    val fromAccount: AccountInfo,
    val toAccount: AccountInfo,
    val reason: String,
    val strategy: AccountPoolRelayStrategy? = null,
    val timestamp: Long = System.currentTimeMillis()
)

/**
 * 代理层账号池运行时管理器。
 *
 * 核心职能：
 * 1. 监控池内账号健康状态与 429 冷却倒计时；
 * 2. 毫秒级调度当前出口凭据（支持主备故障转移与平滑轮询）；
 * 3. 监控配额临界值并支持自动提前平滑接力；
 * 4. 协调 401 令牌并发安全刷新；
 * 5. 广播换号接力事件以供通知与用量归因。
 */
class AccountPoolManager(
    private val accountStore: AccountStore,
    private val configStore: ConfigStore,
    private val googleAuthService: GoogleAuthService = GoogleAuthService(),
    initialQuotasProvider: () -> Map<String, AccountQuotaSnapshot> = { emptyMap() }
) {
    private val logTag = "Proxy/AccountPool"
    private val s get() = com.yuzhiqiang.antigravity.i18n.currentStrings()

    var quotasProvider: () -> Map<String, AccountQuotaSnapshot> = initialQuotasProvider

    /**
     * 宿主（IDE 与 App&CLI）当前登录主账号提供者
     */
    var activeHostAccountsProvider: (() -> List<AccountInfo>)? = null
    var ideActiveEmailProvider: (() -> String?)? = null
    var appCliActiveEmailProvider: (() -> String?)? = null

    // 记录各宿主主账号按模型族细分的接力服务映射 ("hostAccountId:family" -> servingAccountId)
    private val hostServingAccountsByFamily = ConcurrentHashMap<String, String>()
    private val servingLock = Any()

    // 记录各宿主主账号独立的接力服务映射 (hostAccountId -> servingAccountId)
    private val _hostServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    val hostServingAccounts: StateFlow<Map<String, String>> = _hostServingAccounts.asStateFlow()
    private val hostServingMap: Map<String, String> get() = _hostServingAccounts.value

    // 记录会话隔离模式下各会话绑定的账号 ("sessionKey:family" -> servingAccountId)
    private val sessionServingAccountsMap = ConcurrentHashMap<String, String>()
    private val _sessionServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    val sessionServingAccounts: StateFlow<Map<String, String>> = _sessionServingAccounts.asStateFlow()

    private fun syncSessionServingAccountsState() = synchronized(servingLock) {
        _sessionServingAccounts.value = sessionServingAccountsMap.toMap()
    }

    private fun cleanInvalidSessionKeys() {
        if (sessionServingAccountsMap.isNotEmpty()) {
            val removed = sessionServingAccountsMap.keys.filter { isInvalidSessionKey(it) }
            if (removed.isNotEmpty()) {
                removed.forEach { sessionServingAccountsMap.remove(it) }
                syncSessionServingAccountsState()
                AppLog.d(logTag) { "已清洗无效或非持久会话绑定: $removed" }
            }
        }
    }

    private fun isInvalidSessionKey(key: String): Boolean {
        val rawId = key.substringBeforeLast(':').trim()
        return rawId.isBlank() ||
                rawId.equals("default_session", ignoreCase = true) ||
                rawId.equals("Antigravity 2.0", ignoreCase = true) ||
                rawId.equals("VS Code", ignoreCase = true) ||
                rawId.equals("VS Code Extension", ignoreCase = true) ||
                rawId.equals("CLI", ignoreCase = true)
    }

    private fun setHostServingAccount(hostId: String, servingId: String?, family: String? = null) = synchronized(servingLock) {
        val targetFamily = family ?: "default"
        val key = "$hostId:$targetFamily"
        if (servingId == null || servingId == hostId) {
            hostServingAccountsByFamily.remove(key)
        } else {
            hostServingAccountsByFamily[key] = servingId
        }
        syncHostServingAccountsState()
    }

    private fun getHostServingAccount(hostId: String, family: String? = null): String? = synchronized(servingLock) {
        val targetFamily = family ?: "default"
        return@synchronized hostServingAccountsByFamily["$hostId:$targetFamily"]
    }

    private fun syncHostServingAccountsState() = synchronized(servingLock) {
        val map = mutableMapOf<String, String>()
        for ((key, servingId) in hostServingAccountsByFamily) {
            val hostId = key.substringBefore(":")
            map[hostId] = servingId
        }
        _hostServingAccounts.value = map
    }

    /**
     * 获取用于控制面与非生成类请求（如 loadCodeAssist、fetchUserInfo 等）的有效账号。
     * 控制面请求不消耗大模型配额，严禁主动触发模型额度抢先换号；
     * 始终使用宿主原生主账号，仅在主账号发生过 429 故障转移时才跟随接力账号。
     */
    fun getActiveServingAccountForControlPlane(
        hostAccount: AccountInfo? = null,
        clientSource: String? = null
    ): AccountInfo? {
        val effectiveHost = getEffectiveHostAccount(hostAccount, clientSource) ?: return null
        if (!isRelayEnabled) return effectiveHost

        val hasExhaustion = exhaustedQuotaVersions.keys.any { it.startsWith("${effectiveHost.id}:") || it == effectiveHost.id }
        if (hasExhaustion) {
            val servingId = _hostServingAccounts.value[effectiveHost.id]
            if (servingId != null) {
                accountStore.currentAccounts().firstOrNull { it.id == servingId }?.let { return it }
            }
        }
        return effectiveHost
    }

    // 记录遭遇 429 时的配额版本；key 格式为 "$accountId:$family" 或 "$accountId:default"，确保 Gemini 与 Claude 耗尽严格隔离
    private val exhaustedQuotaVersions = ConcurrentHashMap<String, Long>()

    // 记录账号遭遇 429 限流的冷却截止时间戳 ("$accountId:$family" -> expiresAtMs)
    private val rateLimitExpirations = ConcurrentHashMap<String, Long>()

    // 单元测试中可临时覆盖冷却时间 (为 0L 时即时响应配额版本恢复)
    var testCooldownMsOverride: Long? = null
    val effectiveCooldownMs: Long
        get() = testCooldownMsOverride ?: (configStore.currentConfig.accountPoolRelayConfig.rateLimitCooldownSeconds * 1000L)

    // Token 刷新并发互斥锁池 (accountId -> Mutex)
    private val refreshLocks = ConcurrentHashMap<String, Mutex>()

    // 轮询计数器
    private val roundRobinCounter = AtomicInteger(0)

    // 兼容单出口摘要；作为 _hostServingAccounts 的衍生状态保持单一真实源 (SSOT)。
    @OptIn(ExperimentalForInheritanceCoroutinesApi::class)
    val servingAccountId: StateFlow<String?> = object : StateFlow<String?> {
        override val value: String? get() = _hostServingAccounts.value.values.firstOrNull()
        override val replayCache: List<String?> get() = listOf(value)
        override suspend fun collect(collector: FlowCollector<String?>): Nothing {
            _hostServingAccounts
                .map { it.values.firstOrNull() }
                .distinctUntilChanged()
                .collect(collector)
            awaitCancellation()
        }
    }

    // 接力事件广播流
    private val _relayEvents = MutableSharedFlow<AccountRelayEvent>(extraBufferCapacity = 64)
    val relayEvents: SharedFlow<AccountRelayEvent> = _relayEvents.asSharedFlow()

    val isRelayEnabled: Boolean
        get() = configStore.currentConfig.accountPoolRelayConfig.enabled && accountStore.currentAccounts().size >= 2

    val activeStrategy: AccountPoolRelayStrategy
        get() = configStore.currentConfig.accountPoolRelayConfig.strategy

    /**
     * 判断账号是否正处于 429 限流冷静期内或标记为 429 耗尽。
     */
    fun isAccountRateLimited(accountId: String, family: String?): Boolean {
        val cooldownMs = effectiveCooldownMs
        if (cooldownMs > 0L) {
            val now = System.currentTimeMillis()
            val targetFamily = family ?: "default"
            val expFamily = rateLimitExpirations["$accountId:$targetFamily"] ?: 0L
            if (expFamily > now) return true
            val expDefault = rateLimitExpirations["$accountId:default"] ?: 0L
            if (expDefault > now) return true
            val expGlobal = rateLimitExpirations[accountId] ?: 0L
            if (expGlobal > now) return true
        }

        return if (family != null) {
            exhaustedQuotaVersions.containsKey("$accountId:$family") ||
                    exhaustedQuotaVersions.containsKey("$accountId:default") ||
                    exhaustedQuotaVersions.containsKey(accountId)
        } else {
            exhaustedQuotaVersions.keys.any { it.startsWith("$accountId:") || it == accountId }
        }
    }

    /**
     * 准确解析账号发生接力时的原因描述（精准区分 429 限流、配额彻底耗尽、配额触达接力阈值及 Claude 权限异常）。
     */
    fun resolveRelayReason(accountId: String, family: String?, modelId: String? = null): String {
        if (isAccountRateLimited(accountId, family)) {
            return s.accountsRelayReasonRateLimit
        }
        val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
        val lowQuota = quotasProvider()[accountId]?.findBelowThresholdQuota(
            thresholdPercent = threshold,
            targetFamily = family,
            specificModelId = modelId
        )
        if (lowQuota != null) {
            if (lowQuota.isExhausted || lowQuota.percentage <= 0 || lowQuota.remainingFraction <= 0.0) {
                return s.accountsRelayReasonThreshold(0)
            }
            return s.accountsRelayReasonThreshold(threshold)
        }
        if (family == "claude") {
            val acc = accountStore.currentAccounts().firstOrNull { it.id == accountId }
            if (acc?.claudeStatus == ClaudeStatus.RESTRICTED) {
                return "Claude 会话避障调度 (账号受限)"
            }
        }
        return s.accountsRelayReasonThreshold(threshold)
    }

    /**
     * 检查并自动恢复已恢复健康的账号：
     * 1. 恢复处于 429 耗尽记录但已拉取到健康新配额且冷却期已过的账号；
     * 2. 针对主备接力模式（FAILOVER_RELAY）：检查所有当前正在被接力代跑的宿主主账号。
     *    若主账号冷却期已过且配额已恢复高于阈值，立即自动解除接力映射，接力状态及时调整为待命中。
     */
    fun checkAndRestoreHostRelay() {
        val config = configStore.currentConfig.accountPoolRelayConfig
        if (!config.enabled) {
            synchronized(servingLock) {
                if (hostServingAccountsByFamily.isNotEmpty()) {
                    hostServingAccountsByFamily.clear()
                    syncHostServingAccountsState()
                }
                if (sessionServingAccountsMap.isNotEmpty()) {
                    sessionServingAccountsMap.clear()
                    syncSessionServingAccountsState()
                }
            }
            return
        }

        val quotas = quotasProvider()
        val thresholdFraction = if (config.enablePreemptiveRelay && config.preemptiveThresholdPercent > 0) {
            config.preemptiveThresholdPercent / 100.0
        } else {
            0.0
        }
        val thresholdPercent = (thresholdFraction * 100).toInt()
        val now = System.currentTimeMillis()

        // 1. 检查并清理所有账号的 429 耗尽记录（冷却期内坚决不清除）
        exhaustedQuotaVersions.forEach { (exhaustedKey, failedVersion) ->
            val accountId = exhaustedKey.substringBefore(":")
            val targetFamily = exhaustedKey.substringAfter(":", "default")

            // 若仍在 429 冷却期内，严禁过早清除
            val cooldownMs = effectiveCooldownMs
            if (cooldownMs > 0L) {
                val expiration = rateLimitExpirations[exhaustedKey] ?: 0L
                if (now < expiration) {
                    return@forEach
                }
            }

            val snapshot = quotas[accountId] ?: return@forEach
            if (failedVersion <= 0 || snapshot.fetchedAt <= failedVersion || snapshot.isError || snapshot.isForbidden) {
                return@forEach
            }
            val checkQuotas = if (targetFamily != "default") {
                snapshot.relevantQuotasForFamily(targetFamily, null)
            } else {
                snapshot.relayCheckQuotas()
            }
            val isHealthy = checkQuotas.isNotEmpty() && checkQuotas.all {
                !it.isExhausted && it.remainingFraction > thresholdFraction && it.percentage > thresholdPercent
            }
            if (isHealthy && exhaustedQuotaVersions.remove(exhaustedKey, failedVersion)) {
                rateLimitExpirations.remove(exhaustedKey)
                AppLog.i(logTag) { "账号 $accountId 针对模型族 [$targetFamily] 配额已恢复健康且冷却期已满，自动解除耗尽标记" }
            }
        }

        // 2. 针对多策略检查一致性与主备接力模式宿主主账号
        synchronized(servingLock) {
            if (!config.enabled || config.strategy != AccountPoolRelayStrategy.FAILOVER_RELAY) {
                if (hostServingAccountsByFamily.isNotEmpty()) {
                    hostServingAccountsByFamily.clear()
                    syncHostServingAccountsState()
                }
            }
            if (!config.enabled || config.strategy != AccountPoolRelayStrategy.STICKY_SESSION) {
                if (sessionServingAccountsMap.isNotEmpty()) {
                    sessionServingAccountsMap.clear()
                    syncSessionServingAccountsState()
                }
            }
        }

        if (config.strategy == AccountPoolRelayStrategy.FAILOVER_RELAY) {
            val allAccounts = accountStore.currentAccounts()
            val currentEntries = hostServingAccountsByFamily.entries.toList()
            for (entry in currentEntries) {
                val hostKey = entry.key
                val hostId = hostKey.substringBefore(":")
                val targetFamily = hostKey.substringAfter(":", "default")
                val hostAccount = allAccounts.firstOrNull { it.id == hostId } ?: continue

                // 若该宿主仍在 429 冷却期或限流耗尽记录中，坚决不解除接力
                if (isAccountRateLimited(hostId, targetFamily)) continue

                val snapshot = quotas[hostId]
                if (snapshot == null || snapshot.isError || snapshot.isForbidden) continue

                val checkQuotas = if (targetFamily != "default") {
                    snapshot.relevantQuotasForFamily(targetFamily, null)
                } else {
                    snapshot.relayCheckQuotas()
                }
                val isHealthy = checkQuotas.isNotEmpty() && checkQuotas.all {
                    !it.isExhausted && it.remainingFraction > thresholdFraction && it.percentage > thresholdPercent
                }

                if (isHealthy) {
                    val familyArg = if (targetFamily == "default") null else targetFamily
                    setHostServingAccount(hostId, null, familyArg)
                    AppLog.i(logTag) { "宿主主账号 ${hostAccount.email} 配额已恢复健康 (余量高于阈值)，自动解除接力代跑，接力状态调整为待命中" }
                }
            }
        }
    }

    private fun restoreRecoveredAccounts() {
        checkAndRestoreHostRelay()
    }

    /**
     * 判断账号是否已耗尽或低于用户设置的临界值（按会话模型池动态仲裁，严格“先周额度，后 5 小时额度”），不修改恢复状态。
     */
    fun isAccountBelowThreshold(accountId: String, modelId: String? = null): Boolean {
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        if (isAccountRateLimited(accountId, family)) return true

        val config = configStore.currentConfig.accountPoolRelayConfig
        val quotas = quotasProvider()
        val snapshot = quotas[accountId] ?: return false
        val threshold = if (config.enablePreemptiveRelay && config.preemptiveThresholdPercent > 0) {
            config.preemptiveThresholdPercent
        } else {
            0
        }
        return snapshot.findBelowThresholdQuota(
            thresholdPercent = threshold,
            targetFamily = family,
            specificModelId = modelId
        ) != null
    }

    /**
     * 根据请求头中的 Token 匹配对应的已知账号 (支持 AccessToken、IdToken 及 JWT Payload 邮箱匹配)
     */
    fun findAccountByToken(token: String): AccountInfo? {
        if (token.isBlank()) return null
        val accounts = accountStore.currentAccounts()
        accounts.firstOrNull { it.tokens.accessToken == token }?.let { return it }
        accounts.firstOrNull { it.tokens.idToken == token }?.let { return it }

        if (token.startsWith("ey") && token.contains(".")) {
            try {
                val parts = token.split(".")
                if (parts.size >= 2) {
                    val payloadBytes = java.util.Base64.getUrlDecoder().decode(parts[1])
                    val payloadJson = String(payloadBytes, Charsets.UTF_8)
                    val email = JWT_EMAIL_REGEX.find(payloadJson)?.groupValues?.get(1)
                    if (!email.isNullOrBlank()) {
                        accounts.firstOrNull { it.email.equals(email, ignoreCase = true) }?.let { return it }
                    }
                }
            } catch (_: Exception) {}
        }
        return null
    }

    /**
     * 解析当前环境或指定客户端来源下的有效宿主主账号（IDE / App&CLI）
     */
    fun getEffectiveHostAccount(
        hintAccount: AccountInfo? = null,
        clientSource: String? = null
    ): AccountInfo? {
        val allAccounts = accountStore.currentAccounts()
        if (hintAccount != null) {
            return allAccounts.firstOrNull { it.id == hintAccount.id } ?: hintAccount
        }

        // 1. 若指明了客户端来源，精准定位对应宿主绑定的活跃账号
        if (!clientSource.isNullOrBlank()) {
            val isAppOrCli = clientSource.contains("App", ignoreCase = true) ||
                    clientSource.contains("CLI", ignoreCase = true) ||
                    clientSource.contains("2.0", ignoreCase = true) ||
                    clientSource.contains("VS Code", ignoreCase = true) ||
                    clientSource.contains("vscode", ignoreCase = true)
            val isIde = clientSource.contains("IDE", ignoreCase = true) ||
                    clientSource.contains("Plugin", ignoreCase = true) ||
                    clientSource.contains("Cockpit", ignoreCase = true) ||
                    clientSource.contains("JetBrains", ignoreCase = true) ||
                    clientSource.contains("Zed", ignoreCase = true) ||
                    clientSource.contains("Xcode", ignoreCase = true)

            if (isAppOrCli) {
                val appCliEmail = appCliActiveEmailProvider?.invoke()
                if (!appCliEmail.isNullOrBlank()) {
                    allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { return it }
                }
            } else if (isIde) {
                val ideEmail = ideActiveEmailProvider?.invoke()
                if (!ideEmail.isNullOrBlank()) {
                    allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { return it }
                }
            }
        }

        // 2. 回退到首个已知活跃宿主
        val hosts = activeHostAccountsProvider?.invoke().orEmpty()
        return hosts.firstOrNull()
            ?: accountStore.currentActiveAccount()
            ?: allAccounts.firstOrNull()
    }

    /**
     * 获取账号针对指定模型族的周额度比例（0.0 ~ 1.0）。若快照缺失或账号失效，返回 0.0。
     */
    fun getWeeklyFraction(accountId: String, family: String?): Double {
        val snapshot = quotasProvider()[accountId] ?: return 0.0
        if (snapshot.isForbidden || snapshot.isError) return 0.0
        val targetFamily = family?.lowercase()
        if (targetFamily != null) {
            val weekly = snapshot.weeklyQuotaForFamily(targetFamily)
            if (weekly != null) {
                return if (weekly.isExhausted) 0.0 else weekly.remainingFraction
            }
            // 若该快照中未配置独立的周额度槽位，则退回取当前该模型族的配额比例；严禁跨模型族穿透
            return getFiveHourFraction(accountId, targetFamily)
        }
        val allWeekly = snapshot.weeklyQuotas()
        if (allWeekly.isNotEmpty()) {
            return allWeekly.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
        }
        // 若该快照中未配置独立的周额度槽位，则退回取当前该模型/模型族的配额比例
        return getFiveHourFraction(accountId, family)
    }

    /**
     * 获取账号针对指定模型族/模型的 5 小时额度比例（0.0 ~ 1.0）。若快照缺失或账号失效，返回 0.0。
     */
    fun getFiveHourFraction(accountId: String, family: String?, modelId: String? = null): Double {
        val snapshot = quotasProvider()[accountId] ?: return 0.0
        if (snapshot.isForbidden || snapshot.isError) return 0.0
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        val checkQuotas = if (targetFamily != null) {
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
        } else {
            snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        }
        if (checkQuotas.isNotEmpty()) {
            return checkQuotas.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
        }
        if (targetFamily != null) {
            // 指定了特定模型族（如 claude）但该族无任何 5 小时配额槽位，严禁穿透回退到 Gemini 配额！
            return 0.0
        }
        val primary = snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        if (primary.isNotEmpty()) {
            return primary.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
        }
        val fiveHourModels = snapshot.models.filter { it.window == QuotaWindow.FIVE_HOUR }
        if (fiveHourModels.isNotEmpty()) {
            return fiveHourModels.map { if (it.isExhausted) 0.0 else it.remainingFraction }.minOrNull() ?: 0.0
        }
        return 0.0
    }

    /**
     * 周额度优先、5小时额度次之的字典序比较器（降序：余量多的排在前面）。
     * 返回负数表示 a 优于 b（a 排在前面），正数表示 b 优于 a，0 表示相当。
     */
    fun compareAccountsByWeeklyThenFiveHour(
        a: AccountInfo,
        b: AccountInfo,
        family: String?,
        modelId: String? = null
    ): Int {
        val aWeekly = getWeeklyFraction(a.id, family)
        val bWeekly = getWeeklyFraction(b.id, family)
        // 浮点比较，周额度差异超过 0.001 视为有显著区别
        if (kotlin.math.abs(aWeekly - bWeekly) > 0.001) {
            return bWeekly.compareTo(aWeekly) // 降序：大值在前
        }
        val a5h = getFiveHourFraction(a.id, family, modelId)
        val b5h = getFiveHourFraction(b.id, family, modelId)
        return b5h.compareTo(a5h) // 降序：大值在前
    }

    /**
     * 判断账号是否还有可用的 5 小时额度（用于极端保底榨干模式）。
     * 只要未被记录在 429 耗尽名单中，且 5 小时额度 > 0% 且未标记 exhausted，即可使用。
     */
    fun hasFiveHourQuotaRemaining(
        accountId: String,
        family: String?,
        modelId: String? = null
    ): Boolean {
        val targetFamily = (family ?: AccountQuotaSnapshot.resolveModelFamily(modelId))?.lowercase()
        if (isAccountRateLimited(accountId, targetFamily)) return false

        val snapshot = quotasProvider()[accountId] ?: return true
        if (snapshot.isForbidden || snapshot.isError) return false

        val checkQuotas = if (targetFamily != null) {
            snapshot.fiveHourQuotasForFamily(targetFamily, modelId)
        } else {
            snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        }
        if (checkQuotas.isNotEmpty()) {
            return checkQuotas.any { !it.isExhausted && (it.percentage > 0 || it.remainingFraction > 0.0) }
        }
        if (targetFamily != null) {
            // 指定了模型族但无任何该族配额，返回 false，严禁穿透回退到 Gemini！
            return false
        }
        val primary = snapshot.primaryQuotas().filter { it.window == QuotaWindow.FIVE_HOUR }
        if (primary.isNotEmpty()) {
            return primary.any { !it.isExhausted && (it.percentage > 0 || it.remainingFraction > 0.0) }
        }
        val fiveHourModels = snapshot.models.filter { it.window == QuotaWindow.FIVE_HOUR }
        if (fiveHourModels.isNotEmpty()) {
            return fiveHourModels.any { !it.isExhausted && (it.percentage > 0 || it.remainingFraction > 0.0) }
        }
        return true
    }

    /**
     * 检查当前账号池内（宿主主账号与所有已勾选备用账号）是否仍有任意账号具备可用的 5 小时额度。
     * 若全池所有账号的 5 小时额度均已见底或全部遭遇 429 限流，返回 false。
     */
    fun hasAnyAccountWithFiveHourQuota(
        family: String?,
        modelId: String? = null,
        clientSource: String? = null
    ): Boolean {
        val allAccounts = accountStore.currentAccounts()
        if (allAccounts.isEmpty()) return false

        val config = configStore.currentConfig.accountPoolRelayConfig
        val excludedIds = config.excludedAccountIds.toSet()

        val candidateAccounts = mutableListOf<AccountInfo>()
        val effectiveHost = getEffectiveHostAccount(clientSource = clientSource)
        if (effectiveHost != null && !excludedIds.contains(effectiveHost.id)) {
            candidateAccounts.add(effectiveHost)
        }
        for (acc in allAccounts) {
            if (!excludedIds.contains(acc.id) &&
                (acc.tokens.refreshToken.isNotBlank() || acc.tokens.accessToken.isNotBlank()) &&
                candidateAccounts.none { it.id == acc.id }
            ) {
                candidateAccounts.add(acc)
            }
        }

        if (candidateAccounts.isEmpty()) return false
        val resolvedFamily = family ?: AccountQuotaSnapshot.resolveModelFamily(modelId)
        return candidateAccounts.any { hasFiveHourQuotaRemaining(it.id, resolvedFamily, modelId) }
    }

    /**
     * 榨干模式兜底选择：当全池没有任何账号满足策略健康阈值（>5%）时触发。
     * 1. 优先使用主账号（只要主账号 5 小时额度 > 0 且未 429）；
     * 2. 若主账号已无 5 小时额度或已 429，则从备用账号池中选取 5 小时额度 > 0 的账号（按 5 小时余量降序，Claude 模型优先选用 claude 分组账号）；
     * 3. 实在没有则返回 null，由调度层做终极决策。
     */
    fun selectLastGaspFallbackAccount(
        effectiveHost: AccountInfo?,
        family: String?,
        modelId: String? = null
    ): AccountInfo? {
        val allAccounts = accountStore.currentAccounts()
        val config = configStore.currentConfig.accountPoolRelayConfig
        val excludedIds = config.excludedAccountIds.toSet()

        // 1. 若为 Claude 会话且宿主主号未标记为可用，优先检查是否有标记为可用且有 5 小时额度的备用号
        if (family == "claude" && effectiveHost != null && effectiveHost.claudeStatus != ClaudeStatus.AVAILABLE) {
            val claudeBackups = allAccounts.filter { acc ->
                acc.id != effectiveHost.id &&
                        !excludedIds.contains(acc.id) &&
                        acc.tokens.refreshToken.isNotBlank() &&
                        acc.claudeStatus == ClaudeStatus.AVAILABLE &&
                        hasFiveHourQuotaRemaining(acc.id, family, modelId)
            }
            val bestClaudeBackup = claudeBackups.maxByOrNull { getFiveHourFraction(it.id, family, modelId) }
            if (bestClaudeBackup != null) {
                AppLog.i(logTag) { "⚡️ [榨干模式] Claude 会话优先选用标记为可用的备用账号 ${bestClaudeBackup.email} 保底服务" }
                return bestClaudeBackup
            }

            // 若宿主为 RESTRICTED，优先寻找 UNTESTED 备用号，避免使用已知受限的宿主
            if (effectiveHost.claudeStatus == ClaudeStatus.RESTRICTED) {
                val untestedBackups = allAccounts.filter { acc ->
                    acc.id != effectiveHost.id &&
                            !excludedIds.contains(acc.id) &&
                            acc.tokens.refreshToken.isNotBlank() &&
                            acc.claudeStatus == ClaudeStatus.UNTESTED &&
                            hasFiveHourQuotaRemaining(acc.id, family, modelId)
                }
                val bestUntested = untestedBackups.maxByOrNull { getFiveHourFraction(it.id, family, modelId) }
                if (bestUntested != null) {
                    AppLog.i(logTag) { "⚡️ [榨干模式] 宿主主号 Claude 受限，优先选用未检测备用账号 ${bestUntested.email} 保底服务" }
                    return bestUntested
                }
            }
        }

        // 2. 检查主账号是否有 5 小时可用额度 (非 Claude 会话，或主号 Claude 可用，或无可用的 Claude 备用号)
        if (effectiveHost != null && !excludedIds.contains(effectiveHost.id)) {
            if (hasFiveHourQuotaRemaining(effectiveHost.id, family, modelId)) {
                AppLog.i(logTag) { "⚡️ [榨干模式] 全池已无健康账号，优先使用宿主主号 ${effectiveHost.email} 剩余 5 小时额度保底服务" }
                return effectiveHost
            }
        }

        // 3. 主号不可用，检查勾选的备用账号中是否有 5 小时额度 > 0 的账号 (Claude 会话优先选用 AVAILABLE > UNTESTED > RESTRICTED)
        val availableBackups = allAccounts.filter { acc ->
            acc.id != effectiveHost?.id &&
                    !excludedIds.contains(acc.id) &&
                    acc.tokens.refreshToken.isNotBlank() &&
                    hasFiveHourQuotaRemaining(acc.id, family, modelId)
        }
        if (availableBackups.isNotEmpty()) {
            val fallback = if (family == "claude") {
                availableBackups.filter { it.claudeStatus == ClaudeStatus.AVAILABLE }
                    .maxByOrNull { getFiveHourFraction(it.id, family, modelId) }
                    ?: availableBackups.filter { it.claudeStatus == ClaudeStatus.UNTESTED }
                        .maxByOrNull { getFiveHourFraction(it.id, family, modelId) }
                    ?: availableBackups.filter { it.claudeStatus == ClaudeStatus.RATE_LIMITED }
                        .maxByOrNull { getFiveHourFraction(it.id, family, modelId) }
                    ?: availableBackups.maxByOrNull { getFiveHourFraction(it.id, family, modelId) }
            } else {
                availableBackups.maxByOrNull { getFiveHourFraction(it.id, family, modelId) }
            }
            if (fallback != null) {
                AppLog.i(logTag) { "⚡️ [榨干模式] 宿主主号已耗尽，调度备用账号 ${fallback.email} (5小时额度仍有剩余) 顶上保底" }
                return fallback
            }
        }

        // 3. 全池所有账号均无可用额度或均处于 429 状态
        return null
    }

    /**
     * 获取参与平滑路由（负载均衡与会话隔离）的可用健康账号列表。
     * 包括健康的宿主主号（未排除且高于最低安全红线）与已勾选备用号。
     * 若为 Claude 会话且存在健康的 claude 分组账号，优先只在该分组内轮询。
     */
    fun getHealthyRoutingPool(
        effectiveHost: AccountInfo?,
        modelId: String? = null
    ): List<AccountInfo> {
        restoreRecoveredAccounts()
        val config = configStore.currentConfig.accountPoolRelayConfig
        val allAccounts = accountStore.currentAccounts()
        val excludedIds = config.excludedAccountIds.toSet()

        fun isAccountUsableAndHealthy(account: AccountInfo): Boolean {
            if (excludedIds.contains(account.id)) return false
            if (account.tokens.refreshToken.isBlank()) return false
            return !isAccountBelowThreshold(account.id, modelId = modelId)
        }

        val pool = mutableListOf<AccountInfo>()
        // 1. 宿主主号：只要未被用户在排除列表中排除且高于安全红线，即参与全池平摊
        if (effectiveHost != null && isAccountUsableAndHealthy(effectiveHost)) {
            pool.add(effectiveHost)
        }

        // 2. 备用账号：已勾选（未排除）且高于安全红线
        val activeHostIds = mutableSetOf<String>()
        if (effectiveHost != null) activeHostIds.add(effectiveHost.id)
        activeHostAccountsProvider?.invoke()?.map { it.id }?.let { activeHostIds.addAll(it) }
        val ideEmail = ideActiveEmailProvider?.invoke()
        if (!ideEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }
        val appCliEmail = appCliActiveEmailProvider?.invoke()
        if (!appCliEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }

        val backups = allAccounts.filter { !activeHostIds.contains(it.id) && isAccountUsableAndHealthy(it) }
        pool.addAll(backups)

        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        if (family == "claude") {
            val availableClaudeAccounts = pool.filter { it.claudeStatus == ClaudeStatus.AVAILABLE }
            if (availableClaudeAccounts.isNotEmpty()) {
                return availableClaudeAccounts
            }
            val untestedAccounts = pool.filter { it.claudeStatus == ClaudeStatus.UNTESTED }
            if (untestedAccounts.isNotEmpty()) {
                return untestedAccounts
            }
            val rateLimitedAccounts = pool.filter { it.claudeStatus == ClaudeStatus.RATE_LIMITED }
            if (rateLimitedAccounts.isNotEmpty()) {
                return rateLimitedAccounts
            }
            val nonRestricted = pool.filter { it.claudeStatus != ClaudeStatus.RESTRICTED }
            if (nonRestricted.isNotEmpty()) {
                return nonRestricted
            }
        }

        return pool
    }

    /**
     * 获取当前用于转发的有效账号。
     * 核心规则：
     * - FAILOVER_RELAY（主备接力）：主号优先，额度健康直接走主号；仅在主号额度低于临界阈值或 429 耗尽时由备用号接力；
     * - ROUND_ROBIN（负载均衡）：首笔请求即在全池（宿主主号 + 勾选备用号）间平滑轮询，最大化规避频控；
     * - STICKY_SESSION（会话隔离）：首笔请求即为各会话独立分配账号并持久粘性绑定，互不干扰；
     */
    fun getOrSelectServingAccount(
        hostAccount: AccountInfo? = null,
        clientSource: String? = null,
        modelId: String? = null,
        sessionId: String? = null,
        isAuxiliaryTask: Boolean = false
    ): AccountInfo? {
        val allAccounts = accountStore.currentAccounts()
        if (allAccounts.isEmpty()) return null

        val effectiveHost = getEffectiveHostAccount(hostAccount, clientSource)

        if (!isRelayEnabled) {
            synchronized(servingLock) {
                hostServingAccountsByFamily.clear()
                _hostServingAccounts.value = emptyMap()
                sessionServingAccountsMap.clear()
                syncSessionServingAccountsState()
            }
            return effectiveHost
        }

        cleanInvalidSessionKeys()
        restoreRecoveredAccounts()

        val config = configStore.currentConfig.accountPoolRelayConfig
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)

        return when (config.strategy) {
            AccountPoolRelayStrategy.ROUND_ROBIN -> {
                // 负载均衡：首笔请求即在全健康池（宿主主号 + 备用号）间平滑轮询
                val routingPool = getHealthyRoutingPool(effectiveHost, modelId)
                if (routingPool.isNotEmpty()) {
                    val idx = (roundRobinCounter.getAndIncrement() and Int.MAX_VALUE) % routingPool.size
                    routingPool[idx]
                } else {
                    // 全池账号额度均低于安全红线，进入保底榨干模式
                    selectLastGaspFallbackAccount(effectiveHost, family, modelId)
                }
            }

            AccountPoolRelayStrategy.STICKY_SESSION -> {
                val routingPool = getHealthyRoutingPool(effectiveHost, modelId)

                // 场景 A：无明确会话 ID 的孤立/单次请求（如单次无状态探测、底层系统调用）：
                // 绝不伪造或退化使用 clientSource 作为会话 ID，避免污染长期粘性绑定
                if (sessionId.isNullOrBlank()) {
                    return routingPool.firstOrNull() ?: selectLastGaspFallbackAccount(effectiveHost, family, modelId)
                }

                // 场景 B：后台辅助轻量任务（标题生成、联网搜索、终端判断、上下文压缩等）：
                // 优先直接复用该会话（或其父会话）已绑定的账号；若未绑定，走健康池或保底，绝不创建独立的新会话占用
                if (isAuxiliaryTask) {
                    val existingBoundId = sessionServingAccountsMap["$sessionId:${family ?: "default"}"]
                        ?: sessionServingAccountsMap.entries.firstOrNull { it.key.startsWith("$sessionId:") }?.value
                    if (existingBoundId != null) {
                        val boundAccount = routingPool.firstOrNull { it.id == existingBoundId }
                        if (boundAccount != null) return boundAccount
                    }
                    val parentId = com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.resolveParentSessionId(sessionId)
                    if (!parentId.isNullOrBlank()) {
                        val parentBoundId = sessionServingAccountsMap["$parentId:${family ?: "default"}"]
                            ?: sessionServingAccountsMap.entries.firstOrNull { it.key.startsWith("$parentId:") }?.value
                        if (parentBoundId != null) {
                            val parentAccount = routingPool.firstOrNull { it.id == parentBoundId }
                            if (parentAccount != null) return parentAccount
                        }
                    }
                    return routingPool.firstOrNull() ?: selectLastGaspFallbackAccount(effectiveHost, family, modelId)
                }

                // 场景 C：真实交互会话（包含主会话与子代理会话）：
                val sessionKey = "$sessionId:${family ?: "default"}"
                synchronized(servingLock) {
                    // 1. 检查自身是否已经绑定有效账号
                    val currentBoundId = sessionServingAccountsMap[sessionKey]
                    val currentBoundAccount = if (currentBoundId != null) {
                        routingPool.firstOrNull { it.id == currentBoundId }
                    } else null

                    if (currentBoundAccount != null) {
                        return currentBoundAccount
                    }

                    // 2. 子代理会话继承：优先继承其宿主父会话绑定的健康账号
                    val parentSessionId = com.yuzhiqiang.antigravity.session.data.source.ParentSessionResolver.resolveParentSessionId(sessionId)
                    if (!parentSessionId.isNullOrBlank()) {
                        val parentBoundId = sessionServingAccountsMap["$parentSessionId:${family ?: "default"}"]
                            ?: sessionServingAccountsMap.entries.firstOrNull { it.key.startsWith("$parentSessionId:") }?.value
                        if (parentBoundId != null) {
                            val parentAccount = routingPool.firstOrNull { it.id == parentBoundId }
                            if (parentAccount != null) {
                                sessionServingAccountsMap[sessionKey] = parentAccount.id
                                syncSessionServingAccountsState()
                                AppLog.i(logTag) { "子代理会话 $sessionId 成功继承父会话 $parentSessionId 的绑定账号: ${parentAccount.email}" }
                                return parentAccount
                            }
                        }
                    }

                    // 3. 全新独立会话：分配新账号（优先挑选当前绑定数最少且额度最高的账号）
                    if (routingPool.isNotEmpty()) {
                        val boundCounts = mutableMapOf<String, Int>()
                        for ((_, accId) in sessionServingAccountsMap) {
                            boundCounts[accId] = (boundCounts[accId] ?: 0) + 1
                        }
                        val candidate = routingPool.minWithOrNull(
                            compareBy<AccountInfo> { boundCounts[it.id] ?: 0 }
                                .thenComparator { a, b ->
                                    compareAccountsByWeeklyThenFiveHour(a, b, family, modelId)
                                }
                        ) ?: routingPool.first()

                        sessionServingAccountsMap[sessionKey] = candidate.id
                        syncSessionServingAccountsState()
                        candidate
                    } else {
                        // 全池账号额度均低于安全红线，进入保底榨干模式
                        selectLastGaspFallbackAccount(effectiveHost, family, modelId)
                    }
                }
            }

            AccountPoolRelayStrategy.FAILOVER_RELAY -> {
                // 主备接力：主号优先，主号健康时直连主号；低于触发阈值时才交棒由备用号接力
                if (effectiveHost == null) {
                    return selectCandidate(failedAccountId = null, hostAccountId = null, modelId = modelId)
                        ?: selectLastGaspFallbackAccount(null, family, modelId)
                }

                val isHostBelowThreshold = isAccountBelowThreshold(effectiveHost.id, modelId = modelId)
                val prefersClaude = family == "claude"
                val hostClaudeAvailable = effectiveHost.claudeStatus == ClaudeStatus.AVAILABLE

                // 1. 如果请求是 Claude 模型，且主账号未标记为可用，优先使用标记为可用的健康备用账号
                if (prefersClaude && !hostClaudeAvailable) {
                    val currentRelayId = getHostServingAccount(effectiveHost.id, family)
                    if (currentRelayId != null && currentRelayId != effectiveHost.id) {
                        val currentRelay = allAccounts.firstOrNull { it.id == currentRelayId }
                        val isExcluded = configStore.currentConfig.accountPoolRelayConfig.excludedAccountIds.contains(currentRelayId)
                        val currentRelayValid = currentRelay != null && !isExcluded &&
                                !isAccountBelowThreshold(currentRelay.id, modelId = modelId) &&
                                (currentRelay.claudeStatus == ClaudeStatus.AVAILABLE ||
                                        (effectiveHost.claudeStatus != ClaudeStatus.AVAILABLE &&
                                                currentRelay.claudeStatus.isBetterThan(effectiveHost.claudeStatus)))
                        if (currentRelayValid) {
                            return currentRelay
                        }
                    }
                    val bestCandidate = selectCandidate(failedAccountId = currentRelayId, hostAccountId = effectiveHost.id, modelId = modelId)
                    val shouldRelay = bestCandidate != null && (
                            bestCandidate.claudeStatus == ClaudeStatus.AVAILABLE ||
                                    (effectiveHost.claudeStatus != ClaudeStatus.AVAILABLE &&
                                            bestCandidate.claudeStatus.isBetterThan(effectiveHost.claudeStatus))
                            )
                    if (bestCandidate != null && shouldRelay) {
                        setHostServingAccount(effectiveHost.id, bestCandidate.id, family)
                        val reasonText = if (bestCandidate.claudeStatus == ClaudeStatus.AVAILABLE) {
                            "Claude 会话优先调度 (Claude 可用账号)"
                        } else {
                            "Claude 会话避障调度 (宿主主号状态较差)"
                        }
                        AppLog.i(logTag) { "⚡️ Claude 会话调度：宿主主号 ${effectiveHost.email} (${effectiveHost.claudeStatus})，换由备用账号 ${bestCandidate.email} (${bestCandidate.claudeStatus}) 承载服务" }
                        _relayEvents.tryEmit(
                            AccountRelayEvent(
                                fromAccount = effectiveHost,
                                toAccount = bestCandidate,
                                reason = reasonText,
                                strategy = config.strategy
                            )
                        )
                        return bestCandidate
                    }
                    // 若主账号自身健康（额度充足且未处于限流冷却期）且非 RESTRICTED/RATE_LIMITED（即为 UNTESTED），且无可替代备用号，才由主账号尝试服务
                    if (!isHostBelowThreshold && effectiveHost.claudeStatus == ClaudeStatus.UNTESTED) {
                        setHostServingAccount(effectiveHost.id, null, family)
                        return effectiveHost
                    }
                } else if (!isHostBelowThreshold) {
                    // 当前宿主主账号针对该模型状态健康 (主账号 Claude 可用或非 Claude 模型)：恢复由主账号服务
                    val currentRelayForFamily = getHostServingAccount(effectiveHost.id, family)
                    if (currentRelayForFamily != null) {
                        setHostServingAccount(effectiveHost.id, null, family)
                        AppLog.i(logTag) { "宿主主账号 ${effectiveHost.email} 针对模型族 [${family ?: "默认"}] 状态健康，恢复由主账号服务" }
                    }
                    return effectiveHost
                }

                // 2. 当前宿主主账号额度低于临界阈值：接力账号生效接管
                val currentRelayId = getHostServingAccount(effectiveHost.id, family)
                if (currentRelayId != null && currentRelayId != effectiveHost.id) {
                    val currentRelay = allAccounts.firstOrNull { it.id == currentRelayId }
                    val isExcluded = configStore.currentConfig.accountPoolRelayConfig.excludedAccountIds.contains(currentRelayId)
                    if (currentRelay != null && !isExcluded) {
                        if (isAccountBelowThreshold(currentRelay.id, modelId = modelId)) {
                            val next = selectCandidate(failedAccountId = currentRelay.id, hostAccountId = effectiveHost.id, modelId = modelId)
                            if (next != null && next.id != currentRelay.id) {
                                setHostServingAccount(effectiveHost.id, next.id, family)
                                val reason = resolveRelayReason(currentRelay.id, family, modelId)
                                _relayEvents.tryEmit(
                                    AccountRelayEvent(
                                        fromAccount = currentRelay,
                                        toAccount = next,
                                        reason = reason,
                                        strategy = config.strategy
                                    )
                                )
                                return next
                            }
                        } else {
                            setHostServingAccount(effectiveHost.id, currentRelay.id, family)
                            return currentRelay
                        }
                    } else if (isExcluded) {
                        setHostServingAccount(effectiveHost.id, null, family)
                    }
                }

                // 首次为该宿主主账号针对当前模型挑选接力账号
                val candidate = selectCandidate(failedAccountId = effectiveHost.id, hostAccountId = effectiveHost.id, modelId = modelId)
                if (candidate != null) {
                    setHostServingAccount(effectiveHost.id, candidate.id, family)
                    val reason = resolveRelayReason(effectiveHost.id, family, modelId)
                    val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
                    val lowQuota = quotasProvider()[effectiveHost.id]?.findBelowThresholdQuota(
                        thresholdPercent = threshold,
                        targetFamily = family,
                        specificModelId = modelId
                    )
                    val detailMsg = if (lowQuota != null) {
                        val windowName = if (lowQuota.window == QuotaWindow.WEEKLY) "周额度" else "5小时额度"
                        " [${lowQuota.displayName ?: windowName} 剩余 ${lowQuota.percentage}%]"
                    } else ""
                    val modelMsg = if (modelId != null) " [模型: $modelId, 模型族: ${family ?: "未指定"}]" else ""
                    AppLog.i(logTag) {
                        "⚡️ 宿主主账号 ${effectiveHost.email}${if (clientSource != null) " [$clientSource]" else ""}$modelMsg$detailMsg $reason，自动换由备用账号 ${candidate.email} 接力服务"
                    }
                    _relayEvents.tryEmit(
                        AccountRelayEvent(
                            fromAccount = effectiveHost,
                            toAccount = candidate,
                            reason = reason,
                            strategy = config.strategy
                        )
                    )
                    return candidate
                }

                // 池内无满足健康阈值的备用账号，触发保底榨干模式（优先榨干主号 5 小时额度，其次备用号）
                val fallback = selectLastGaspFallbackAccount(effectiveHost, family, modelId)
                if (fallback != null) {
                    setHostServingAccount(effectiveHost.id, fallback.id, family)
                    return fallback
                }

                setHostServingAccount(effectiveHost.id, null, family)
                null
            }
        }
    }

    /**
     * 当遇到 429 或需要强制换号时，立即获取下一个可用备用账号。
     */
    fun handle429AndSelectNext(
        failedAccountId: String,
        hostAccountId: String? = null,
        reason: String = s.accountsRelayReasonRateLimit,
        modelId: String? = null,
        sessionId: String? = null
    ): AccountInfo? {
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val targetFamily = family ?: "default"
        val now = System.currentTimeMillis()
        val cooldown = effectiveCooldownMs
        if (cooldown > 0L) {
            rateLimitExpirations["$failedAccountId:$targetFamily"] = now + cooldown
        }
        exhaustedQuotaVersions["$failedAccountId:$targetFamily"] = quotasProvider()[failedAccountId]?.fetchedAt ?: 0L

        val isForbidden = reason.contains("403") ||
                reason.contains("Forbidden", ignoreCase = true) ||
                reason == s.accountsRelayReasonForbidden

        if (family == "claude" && isForbidden) {
            @OptIn(kotlinx.coroutines.DelicateCoroutinesApi::class)
            kotlinx.coroutines.GlobalScope.launch(kotlinx.coroutines.Dispatchers.IO) {
                runCatching { accountStore.updateClaudeStatus(failedAccountId, ClaudeStatus.RESTRICTED) }
                    .onFailure { e -> AppLog.e(logTag) { "更新 Claude 受限状态失败: ${e.message}" } }
            }
        }

        // 清除会话隔离中所有绑定到该失败账号的会话记录
        synchronized(servingLock) {
            sessionServingAccountsMap.entries.removeIf { it.value == failedAccountId }
            syncSessionServingAccountsState()
        }

        val allAccounts = accountStore.currentAccounts()
        val fromAccount = allAccounts.firstOrNull { it.id == failedAccountId }
        val effectiveHostId = hostAccountId ?: hostServingMap.entries.firstOrNull { it.value == failedAccountId }?.key
            ?: failedAccountId

        val config = configStore.currentConfig.accountPoolRelayConfig
        val nextAccount = if (config.strategy == AccountPoolRelayStrategy.ROUND_ROBIN || config.strategy == AccountPoolRelayStrategy.STICKY_SESSION) {
            val effectiveHost = allAccounts.firstOrNull { it.id == effectiveHostId }
            val pool = getHealthyRoutingPool(effectiveHost, modelId).filter { it.id != failedAccountId }
            pool.firstOrNull() ?: selectCandidate(failedAccountId = failedAccountId, hostAccountId = effectiveHostId, modelId = modelId)
        } else {
            selectCandidate(failedAccountId = failedAccountId, hostAccountId = effectiveHostId, modelId = modelId)
        }

        if (nextAccount != null) {
            if (config.strategy == AccountPoolRelayStrategy.FAILOVER_RELAY) {
                setHostServingAccount(effectiveHostId, nextAccount.id, family)
            }
            if (sessionId != null && config.strategy == AccountPoolRelayStrategy.STICKY_SESSION) {
                synchronized(servingLock) {
                    sessionServingAccountsMap["$sessionId:$targetFamily"] = nextAccount.id
                    syncSessionServingAccountsState()
                }
            }
            if (fromAccount != null && fromAccount.id != nextAccount.id) {
                AppLog.i(logTag) {
                    when (config.strategy) {
                        AccountPoolRelayStrategy.ROUND_ROBIN -> "🔄 负载均衡自动切号：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 遭遇限流(429)，已自动切换至 ${nextAccount.email}"
                        AccountPoolRelayStrategy.STICKY_SESSION -> "🔗 会话重新绑定：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 遭遇限流(429)，已自动绑定至 ${nextAccount.email}"
                        AccountPoolRelayStrategy.FAILOVER_RELAY -> "⚡️ 触发自动接力：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 额度耗尽(429)，已自动切换至 ${nextAccount.email} 接力服务"
                    }
                }
                _relayEvents.tryEmit(
                    AccountRelayEvent(
                        fromAccount = fromAccount,
                        toAccount = nextAccount,
                        reason = reason,
                        strategy = config.strategy
                    )
                )
            }
        } else {
            AppLog.w(logTag) { "⚠️ 账号池针对模型族 [$targetFamily] 所有备用账号均已排除或无可用候选账号！" }
            if (config.strategy == AccountPoolRelayStrategy.FAILOVER_RELAY) {
                setHostServingAccount(effectiveHostId, null, family)
            }
        }

        return nextAccount
    }

    /**
     * 获取当前按优先级排序的可用备用账号队列（自动排除宿主主账号与已排除账号，Claude模型优先使用claude分组，周额度优先，5小时额度次之）
     */
    fun getRankedBackupCandidates(
        hostAccountId: String? = null,
        modelId: String? = null
    ): List<AccountInfo> {
        restoreRecoveredAccounts()
        val config = configStore.currentConfig.accountPoolRelayConfig
        val allAccounts = accountStore.currentAccounts()
        val excludedIds = config.excludedAccountIds.toSet()

        val activeHostIds = mutableSetOf<String>()
        if (hostAccountId != null) activeHostIds.add(hostAccountId)
        activeHostAccountsProvider?.invoke()?.map { it.id }?.let { activeHostIds.addAll(it) }
        val ideEmail = ideActiveEmailProvider?.invoke()
        if (!ideEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }
        val appCliEmail = appCliActiveEmailProvider?.invoke()
        if (!appCliEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { activeHostIds.add(it.id) }
        }

        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val candidates = allAccounts.filter { account ->
            val isExhaustedForFamily = if (family != null) {
                isAccountRateLimited(account.id, family)
            } else {
                isAccountRateLimited(account.id, "default")
            }
            !activeHostIds.contains(account.id) &&
                    !excludedIds.contains(account.id) &&
                    !isExhaustedForFamily &&
                    account.tokens.refreshToken.isNotBlank() &&
                    hasFiveHourQuotaRemaining(account.id, family, modelId)
        }

        if (candidates.isEmpty()) {
            return emptyList()
        }

        // 备用号准入门槛与接力阈值对齐：备用号额度必须高于配置的接力阈值 (默认为 5%)
        val qualified = if (config.enablePreemptiveRelay && config.preemptiveThresholdPercent > 0) {
            candidates.filter { !isAccountBelowThreshold(it.id, modelId = modelId) }
        } else {
            candidates
        }

        // 优选规则：当模型族为 claude 时，优先使用标记为 Claude 可用的账号，其次为未检测账号，最后才考虑受限账号；同等状态下按周额度最多优先，5小时额度次之
        // 若非 claude（如 gemini），则 Claude 可用性状态不产生任何影响 (权重为 0)，完全依据配额多寡排序
        return qualified.sortedWith(
            compareByDescending<AccountInfo> {
                if (family == "claude") {
                    it.claudeStatus.priorityRank()
                } else 0
            }.thenComparator { a, b ->
                compareAccountsByWeeklyThenFiveHour(a, b, family, modelId)
            }
        )
    }

    /**
     * 获取当前处于高优先级的单一接力备用账号（按需即时选举，不提前预选多个备用号）
     * - 未接力时：选举出 1 个当前首选待命账号；
     * - 已落到备用账号接力中时：选举出 1 个下一个待命接力的备用账号。
     */
    fun getTopRelayBackupAccounts(
        hostAccountId: String? = null,
        modelId: String? = null
    ): List<AccountInfo> {
        val config = configStore.currentConfig.accountPoolRelayConfig
        if (!config.enabled) return emptyList()

        checkAndRestoreHostRelay()

        val candidates = getRankedBackupCandidates(hostAccountId, modelId)
        val servingId = if (hostAccountId != null) hostServingMap[hostAccountId] else hostServingMap.values.firstOrNull()

        // 判断当前是否正在接力 (非主账号提供接力服务)
        val isCurrentlyRelaying = servingId != null && servingId != hostAccountId

        // 只选举出 1 个当前生效或准备顶上的备用账号
        val standby = if (isCurrentlyRelaying) {
            // 已落到备用账号：即时选举出下一个备用账号
            candidates.firstOrNull { it.id != servingId }
        } else {
            // 主号正常：即时选举出唯一的首选备用账号
            candidates.firstOrNull()
        }

        return if (standby != null) listOf(standby) else emptyList()
    }

    /**
     * 从候选池中选出下一个可用备用账号（自动排除失败账号与主账号自身）
     */
    private fun selectCandidate(
        failedAccountId: String?,
        hostAccountId: String? = null,
        modelId: String? = null
    ): AccountInfo? {
        val candidates = getRankedBackupCandidates(hostAccountId, modelId).filter { it.id != failedAccountId }
        if (candidates.isEmpty()) return null

        val config = configStore.currentConfig.accountPoolRelayConfig
        return when (config.strategy) {
            AccountPoolRelayStrategy.FAILOVER_RELAY,
            AccountPoolRelayStrategy.STICKY_SESSION -> {
                candidates.firstOrNull()
            }

            AccountPoolRelayStrategy.ROUND_ROBIN -> {
                val idx = (roundRobinCounter.getAndIncrement() and Int.MAX_VALUE) % candidates.size
                candidates[idx]
            }
        }
    }

    /**
     * 带并发锁安全刷新指定账号的 OAuth Access Token
     */
    suspend fun refreshAccountToken(accountId: String): Result<AccountInfo> {
        val mutex = refreshLocks.computeIfAbsent(accountId) { Mutex() }
        return mutex.withLock {
            val account = accountStore.currentAccounts().firstOrNull { it.id == accountId }
                ?: return Result.failure(IllegalArgumentException("账号不存在: $accountId"))

            if (account.tokens.refreshToken.isBlank()) {
                return Result.failure(IllegalStateException("账号缺失 RefreshToken"))
            }

            AppLog.i(logTag) { "正在为账号 ${account.email} 刷新 Access Token..." }
            val refreshResult = googleAuthService.refreshAccessToken(account.tokens.refreshToken)
            if (refreshResult.isFailure) {
                val err = refreshResult.exceptionOrNull() ?: IllegalStateException("Token 刷新失败")
                AppLog.e(logTag, err) { "账号 ${account.email} Token 刷新失败" }
                return Result.failure(err)
            }

            val newTokens = refreshResult.getOrThrow()
            val mergedAccount = account.copy(tokens = account.tokens.mergeRefreshResult(newTokens))
            accountStore.updateTokens(
                email = mergedAccount.email,
                tokens = mergedAccount.tokens,
                name = mergedAccount.profile.name,
                avatarUrl = mergedAccount.profile.avatarUrl
            )
            AppLog.i(logTag) { "账号 ${account.email} Token 刷新成功并已持久化" }
            Result.success(mergedAccount)
        }
    }

    /**
     * 重置当前服务账号，恢复由宿主主账号原生服务
     */
    fun resetToHostActive() {
        exhaustedQuotaVersions.clear()
        rateLimitExpirations.clear()
        synchronized(servingLock) {
            hostServingAccountsByFamily.clear()
            _hostServingAccounts.value = emptyMap()
            sessionServingAccountsMap.clear()
            syncSessionServingAccountsState()
        }
        AppLog.i(logTag) { "已重置代理层出口，恢复由主账号原生服务" }
    }

    companion object {
        const val RATE_LIMIT_COOLDOWN_MS = 60_000L
        private val JWT_EMAIL_REGEX = Regex(""""email"\s*:\s*"([^"]+)"""")

        fun ClaudeStatus.priorityRank(): Int = when (this) {
            ClaudeStatus.AVAILABLE -> 3   // 绿点：稳定可用，最高优先级
            ClaudeStatus.RATE_LIMITED -> 2 // 黄点：偶发限流，冷静期后可用
            ClaudeStatus.UNTESTED -> 1    // 未检测：无状态记录
            ClaudeStatus.RESTRICTED -> 0   // 红点：受限/封禁，最低优先级
        }

        fun ClaudeStatus.isBetterThan(other: ClaudeStatus): Boolean = this.priorityRank() > other.priorityRank()
    }
}
