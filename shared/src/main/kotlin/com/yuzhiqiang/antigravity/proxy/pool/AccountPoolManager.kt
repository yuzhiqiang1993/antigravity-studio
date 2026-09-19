package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import kotlinx.coroutines.ExperimentalForInheritanceCoroutinesApi
import kotlinx.coroutines.awaitCancellation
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

    // 记录各宿主主账号独立的接力服务映射 (hostAccountId -> servingAccountId)
    private val _hostServingAccounts = MutableStateFlow<Map<String, String>>(emptyMap())
    val hostServingAccounts: StateFlow<Map<String, String>> = _hostServingAccounts.asStateFlow()
    private val hostServingMap: Map<String, String> get() = _hostServingAccounts.value

    private fun setHostServingAccount(hostId: String, servingId: String?, family: String? = null) {
        val targetFamily = family ?: "default"
        val key = "$hostId:$targetFamily"
        if (servingId == null || servingId == hostId) {
            hostServingAccountsByFamily.remove(key)
        } else {
            hostServingAccountsByFamily[key] = servingId
        }
        syncHostServingAccountsState()
    }

    private fun getHostServingAccount(hostId: String, family: String? = null): String? {
        val targetFamily = family ?: "default"
        return hostServingAccountsByFamily["$hostId:$targetFamily"]
    }

    private fun syncHostServingAccountsState() {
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
        get() = configStore.currentConfig.accountPoolRelayConfig.enabled

    private fun restoreRecoveredAccounts() {
        val quotas = quotasProvider()
        val config = configStore.currentConfig.accountPoolRelayConfig
        val thresholdFraction = config.preemptiveThresholdPercent / 100.0
        exhaustedQuotaVersions.forEach { (exhaustedKey, failedVersion) ->
            val accountId = exhaustedKey.substringBefore(":")
            val targetFamily = exhaustedKey.substringAfter(":", "default")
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
                !it.isExhausted && it.remainingFraction > thresholdFraction && it.percentage > config.preemptiveThresholdPercent
            }
            if (isHealthy && exhaustedQuotaVersions.remove(exhaustedKey, failedVersion)) {
                AppLog.i(logTag) { "账号 $accountId 针对模型族 [$targetFamily] 配额已恢复健康，自动解除耗尽状态" }
            }
        }
    }

    /**
     * 判断账号是否已耗尽或低于用户设置的临界值（按会话模型池动态仲裁，严格“先周额度，后 5 小时额度”），不修改恢复状态。
     */
    fun isAccountBelowThreshold(accountId: String, modelId: String? = null): Boolean {
        val config = configStore.currentConfig.accountPoolRelayConfig
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val isExhausted = if (family != null) {
            exhaustedQuotaVersions.containsKey("$accountId:$family") ||
                    exhaustedQuotaVersions.containsKey("$accountId:default") ||
                    exhaustedQuotaVersions.containsKey(accountId)
        } else {
            exhaustedQuotaVersions.keys.any { it.startsWith("$accountId:") || it == accountId }
        }
        if (isExhausted) return true

        if (!config.enablePreemptiveRelay || config.preemptiveThresholdPercent <= 0) {
            return false
        }
        val quotas = quotasProvider()
        val snapshot = quotas[accountId] ?: return false
        return snapshot.findBelowThresholdQuota(
            thresholdPercent = config.preemptiveThresholdPercent,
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
        if (hintAccount != null) return hintAccount
        val allAccounts = accountStore.currentAccounts()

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
     * 获取当前用于转发的有效账号。
     * 核心规则：
     * - 各宿主主账号（如 IDE 宿主 vs App&CLI 宿主）接力状态彼此隔离，互不踩踏；
     * - 仅当对应宿主主账号额度低于用户设置的临界阈值时，接力账号才会介入接管；
     * - 只要对应宿主账号额度充足，严格使用该宿主主账号原生服务。
     */
    fun getOrSelectServingAccount(
        hostAccount: AccountInfo? = null,
        clientSource: String? = null,
        modelId: String? = null
    ): AccountInfo? {
        val allAccounts = accountStore.currentAccounts()
        if (allAccounts.isEmpty()) return null

        val effectiveHost = getEffectiveHostAccount(hostAccount, clientSource)

        if (!isRelayEnabled) {
            hostServingAccountsByFamily.clear()
            _hostServingAccounts.value = emptyMap()
            return effectiveHost
        }

        if (effectiveHost == null) {
            return selectCandidate(failedAccountId = null, hostAccountId = null, modelId = modelId)
        }

        restoreRecoveredAccounts()

        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        // 检查当前宿主主账号针对当前请求模型的健康状态 (额度是否低于临界阈值)
        val isHostBelowThreshold = isAccountBelowThreshold(effectiveHost.id, modelId = modelId)

        // 1. 当前宿主主账号针对该模型状态健康 (额度高于临界阈值)：
        if (!isHostBelowThreshold) {
            // 如果该宿主此前针对该模型族处于被接力状态，解除该模型族的接力恢复由主账号原生服务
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
                // 检查当前接力账号自身针对该模型是否也需要交接
                if (isAccountBelowThreshold(currentRelay.id, modelId = modelId)) {
                    val next = selectCandidate(failedAccountId = currentRelay.id, hostAccountId = effectiveHost.id, modelId = modelId)
                    if (next != null && next.id != currentRelay.id) {
                        setHostServingAccount(effectiveHost.id, next.id, family)
                        val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
                        _relayEvents.tryEmit(
                            AccountRelayEvent(
                                fromAccount = currentRelay,
                                toAccount = next,
                                reason = s.accountsRelayReasonThreshold(threshold)
                            )
                        )
                        return next
                    }
                }
                setHostServingAccount(effectiveHost.id, currentRelay.id, family)
                return currentRelay
            } else if (isExcluded) {
                setHostServingAccount(effectiveHost.id, null, family)
            }
        }

        // 首次为该宿主主账号针对当前模型挑选接力账号
        val candidate = selectCandidate(failedAccountId = effectiveHost.id, hostAccountId = effectiveHost.id, modelId = modelId)
        if (candidate != null) {
            setHostServingAccount(effectiveHost.id, candidate.id, family)
            val threshold = configStore.currentConfig.accountPoolRelayConfig.preemptiveThresholdPercent
            val reason = s.accountsRelayReasonThreshold(threshold)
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
                    reason = reason
                )
            )
            return candidate
        }

        // 池内无可用备用账号，回退由主账号勉力响应
        setHostServingAccount(effectiveHost.id, null, family)
        return effectiveHost
    }

    /**
     * 当遇到 429 或需要强制换号时，立即获取下一个可用备用账号。
     */
    fun handle429AndSelectNext(
        failedAccountId: String,
        hostAccountId: String? = null,
        reason: String = s.accountsRelayReasonRateLimit,
        modelId: String? = null
    ): AccountInfo? {
        val family = AccountQuotaSnapshot.resolveModelFamily(modelId)
        val targetFamily = family ?: "default"
        exhaustedQuotaVersions["$failedAccountId:$targetFamily"] = quotasProvider()[failedAccountId]?.fetchedAt ?: 0L
        val allAccounts = accountStore.currentAccounts()
        val fromAccount = allAccounts.firstOrNull { it.id == failedAccountId }
        val effectiveHostId = hostAccountId ?: hostServingMap.entries.firstOrNull { it.value == failedAccountId }?.key
            ?: failedAccountId
        val nextAccount = selectCandidate(failedAccountId = failedAccountId, hostAccountId = effectiveHostId, modelId = modelId)

        if (nextAccount != null) {
            setHostServingAccount(effectiveHostId, nextAccount.id, family)
            if (fromAccount != null && fromAccount.id != nextAccount.id) {
                AppLog.i(logTag) {
                    "⚡️ 触发自动接力：账号 ${fromAccount.email} 针对模型族 [$targetFamily] 额度耗尽(429)，已自动切换至 ${nextAccount.email} 接力服务"
                }
                _relayEvents.tryEmit(
                    AccountRelayEvent(
                        fromAccount = fromAccount,
                        toAccount = nextAccount,
                        reason = reason
                    )
                )
            }
        } else {
            AppLog.w(logTag) { "⚠️ 账号池针对模型族 [$targetFamily] 所有备用账号均已排除或无可用候选账号！" }
            setHostServingAccount(effectiveHostId, null, family)
        }

        return nextAccount
    }

    /**
     * 获取当前按优先级排序的可用备用账号队列（自动排除宿主主账号与已排除账号，按会话模型池动态仲裁短板）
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
                exhaustedQuotaVersions.containsKey("${account.id}:$family") ||
                        exhaustedQuotaVersions.containsKey("${account.id}:default") ||
                        exhaustedQuotaVersions.containsKey(account.id)
            } else {
                exhaustedQuotaVersions.keys.any { it.startsWith("${account.id}:") || it == account.id }
            }
            !activeHostIds.contains(account.id) &&
                    !excludedIds.contains(account.id) &&
                    !isExhaustedForFamily &&
                    account.tokens.refreshToken.isNotBlank()
        }

        if (candidates.isEmpty()) {
            return emptyList()
        }

        // 优先筛选高于临界阈值且满足备用号最低额度门槛 (candidateMinPercent) 的健康备用账号 (按对应模型池周额度与5小时额度严格过滤)
        val aboveThreshold = if (config.enablePreemptiveRelay && config.preemptiveThresholdPercent > 0) {
            val candidateMinFraction = (if (config.candidateMinPercent > 0) config.candidateMinPercent else 10) / 100.0
            val qualified = candidates.filter { acc ->
                if (isAccountBelowThreshold(acc.id, modelId = modelId)) return@filter false
                val snapshot = quotasProvider()[acc.id] ?: return@filter true
                val checkQuotas = snapshot.relevantQuotasForFamily(family, modelId)
                if (checkQuotas.isEmpty()) return@filter true
                checkQuotas.all { !it.isExhausted && it.remainingFraction >= candidateMinFraction }
            }
            if (qualified.isNotEmpty()) qualified else candidates.filter { !isAccountBelowThreshold(it.id, modelId = modelId) }
        } else {
            candidates
        }

        val effectiveCandidates = if (aboveThreshold.isNotEmpty()) aboveThreshold else candidates

        return effectiveCandidates.sortedByDescending { acc ->
            val snapshot = quotasProvider()[acc.id] ?: return@sortedByDescending 0.0
            snapshot.relevantQuotasForFamily(family, modelId).map { it.remainingFraction }.minOrNull() ?: 0.0
        }
    }

    /**
     * 获取当前处于高优先级的接力账号梯队（包含当前最高接力账号与下一个待命接力账号）
     */
    fun getTopRelayBackupAccounts(
        hostAccountId: String? = null,
        modelId: String? = null
    ): List<AccountInfo> {
        val config = configStore.currentConfig.accountPoolRelayConfig
        if (!config.enabled) return emptyList()

        val allAccounts = accountStore.currentAccounts()
        val candidates = getRankedBackupCandidates(hostAccountId, modelId)
        val servingId = if (hostAccountId != null) hostServingMap[hostAccountId] else hostServingMap.values.firstOrNull()

        // 判断当前是否正在接力 (非主账号提供接力服务)
        val isCurrentlyRelaying = servingId != null && servingId != hostAccountId

        val result = mutableListOf<AccountInfo>()

        // 1. 最高接力账号: 优先取当前正在提供接力服务的账号，否则取候选池首位
        val topRelay = if (isCurrentlyRelaying) {
            allAccounts.firstOrNull { it.id == servingId } ?: candidates.firstOrNull()
        } else {
            candidates.firstOrNull()
        }
        if (topRelay != null) {
            result.add(topRelay)
        }

        // 2. 下一个接力账号: 排除当前最高接力账号后的下一顺位账号
        val nextRelay = if (isCurrentlyRelaying) {
            candidates.firstOrNull { it.id != servingId }
        } else {
            candidates.getOrNull(1)
        }
        if (nextRelay != null && nextRelay.id != topRelay?.id) {
            result.add(nextRelay)
        }

        return result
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
        hostServingAccountsByFamily.clear()
        _hostServingAccounts.value = emptyMap()
        AppLog.i(logTag) { "已重置代理层出口，恢复由主账号原生服务" }
    }

    private companion object {
        val JWT_EMAIL_REGEX = Regex(""""email"\s*:\s*"([^"]+)"""")
    }
}
