package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.isNetworkError
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

import com.yuzhiqiang.antigravity.contracts.port.QuotaSnapshotStore
import com.yuzhiqiang.antigravity.logging.AppLog

/**
 * 多线程/高并发配额智能轮询器。
 * 支持磁盘缓存极速秒开、多协程并发极速拉取配额（Semaphore 并发限流为 8）。
 */
class QuotaPoller(
    private val quotaFetchService: com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource,
    private val coroutineScope: CoroutineScope = CoroutineScope(Dispatchers.IO + SupervisorJob()),
    private val snapshotStore: QuotaSnapshotStore,
    private val onAccountSnapshotUpdated: ((snapshot: AccountQuotaSnapshot) -> Unit)? = null
) : com.yuzhiqiang.antigravity.contracts.app.account.QuotaService {
    private val concurrencySemaphore = Semaphore(permits = 8)
    private var pollerJob: Job? = null
    private var isRunning = false

    private val _quotaSnapshots = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
    override val quotaSnapshots: StateFlow<Map<String, AccountQuotaSnapshot>> = _quotaSnapshots.asStateFlow()

    private val _isRefreshing = MutableStateFlow(false)
    override val isRefreshing: StateFlow<Boolean> = _isRefreshing.asStateFlow()

    private val _refreshingAccountIds = MutableStateFlow<Set<String>>(emptySet())
    override val refreshingAccountIds: StateFlow<Set<String>> = _refreshingAccountIds.asStateFlow()

    private val persistMutex = Mutex()
    private var lastPersistedSnapshots: Map<String, AccountQuotaSnapshot>? = null
    private val persistLock = Any()
    private var nextPersistDeferred = CompletableDeferred<Unit>()
    private var persistChannel = Channel<Unit>(Channel.CONFLATED)
    private var isPersistChannelClosed = false
    private var persistConsumerJob: Job? = null

    init {
        loadCachedSnapshots()
        startPersistenceConsumer()
    }

    private fun startPersistenceConsumer() {
        if (persistConsumerJob?.isActive != true) {
            synchronized(persistLock) {
                if (isPersistChannelClosed) {
                    persistChannel = Channel(Channel.CONFLATED)
                    isPersistChannelClosed = false
                }
                if (nextPersistDeferred.isCompleted) {
                    nextPersistDeferred = CompletableDeferred()
                }
            }
            persistConsumerJob = coroutineScope.launch(Dispatchers.IO) {
                for (req in persistChannel) {
                    delay(100.milliseconds) // 汇聚 100ms 内突发并发刷新，批量单次落盘
                    val currentBatchDeferred = synchronized(persistLock) {
                        val current = nextPersistDeferred
                        nextPersistDeferred = CompletableDeferred()
                        current
                    }
                    try {
                        doPersist()
                        currentBatchDeferred.complete(Unit)
                    } catch (cancelled: CancellationException) {
                        currentBatchDeferred.complete(Unit)
                        throw cancelled
                    } catch (error: Throwable) {
                        currentBatchDeferred.complete(Unit)
                    }
                }
            }
        }
    }

    private fun loadCachedSnapshots() {
        snapshotStore.load().fold(
            onSuccess = { snapshots ->
                _quotaSnapshots.value = snapshots.mapValues { (_, snapshot) ->
                    if (snapshot.isForbidden && snapshot.isNetworkError) {
                        snapshot.copy(isForbidden = false, isError = true)
                    } else {
                        snapshot
                    }
                }
            },
            onFailure = { error ->
                AppLog.w("Quota/Poller", error) { "配额缓存读取失败：${error.message ?: "未知错误"}" }
            }
        )
    }

    suspend fun flush() {
        val currentBatchDeferred = synchronized(persistLock) {
            val current = nextPersistDeferred
            nextPersistDeferred = CompletableDeferred()
            current
        }
        try {
            doPersist()
            currentBatchDeferred.complete(Unit)
        } catch (cancelled: CancellationException) {
            currentBatchDeferred.complete(Unit)
            throw cancelled
        } catch (error: Throwable) {
            currentBatchDeferred.complete(Unit)
        }
    }

    internal fun persistSnapshots(): Job = coroutineScope.launch(Dispatchers.IO) {
        val deferred = synchronized(persistLock) {
            if (isPersistChannelClosed) {
                return@launch
            }
            persistChannel.trySend(Unit)
            nextPersistDeferred
        }
        deferred.await()
    }

    private suspend fun doPersist() {
        persistMutex.withLock {
            try {
                val latestSnapshots = _quotaSnapshots.value
                // 排队期间可能已由前一个任务写入相同快照，失败不推进此标记。
                if (latestSnapshots == lastPersistedSnapshots) return@withLock
                snapshotStore.save(latestSnapshots).getOrThrow()
                lastPersistedSnapshots = latestSnapshots
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                AppLog.w("Quota/Poller", error) {
                    "配额快照持久化失败：${error.message ?: "未知错误"}"
                }
            }
        }
    }

    companion object {
        /**
         * 根据账号总数自适应计算最优并发数：
         * 账号少时保底 8 并发，账号多时为账号总数的 1/2，上限封顶 32 并发。
         */
        fun calculateConcurrency(accountsCount: Int): Int {
            val dynamic = (accountsCount + 1) / 2
            return dynamic.coerceIn(8, 32)
        }
    }

    private var lastBackgroundFetchTime = 0L
    private var lastActiveFetchTime = 0L
    private var currentAccountsProvider: (() -> List<AccountInfo>)? = null
    private var currentActiveAccountsProvider: (() -> List<AccountInfo>)? = null
    private var currentConfigProvider: (() -> com.yuzhiqiang.antigravity.domain.model.AppConfig)? = null

    fun start(
        accountsProvider: () -> List<AccountInfo>,
        activeAccountsProvider: () -> List<AccountInfo>,
        configProvider: (() -> com.yuzhiqiang.antigravity.domain.model.AppConfig)? = null
    ) {
        currentAccountsProvider = accountsProvider
        currentActiveAccountsProvider = activeAccountsProvider
        currentConfigProvider = configProvider

        startPersistenceConsumer()

        if (isRunning) return
        isRunning = true
        pollerJob = coroutineScope.launch {
            while (isActive) {
                val cfg = configProvider?.invoke()
                val isEnabled = cfg?.quotaAutoRefreshEnabled ?: true
                val activeIntervalSec = cfg?.quotaActiveIntervalSeconds ?: 60
                val backgroundIntervalSec = cfg?.quotaBackgroundIntervalSeconds ?: 600

                val activeIntervalMs = activeIntervalSec.toLong() * 1000L
                val backgroundIntervalMs = backgroundIntervalSec.toLong() * 1000L

                val canRefreshActive = isEnabled && activeIntervalSec > 0
                val canRefreshBg = isEnabled && backgroundIntervalSec > 0

                val now = System.currentTimeMillis()
                val shouldFetchActive = canRefreshActive && (now - lastActiveFetchTime) >= activeIntervalMs
                val shouldFetchBg = canRefreshBg && (now - lastBackgroundFetchTime) >= backgroundIntervalMs

                if (shouldFetchActive || shouldFetchBg) {
                    try {
                        val accounts = accountsProvider()
                        val activeAccounts = activeAccountsProvider().distinctBy { it.id }
                        if (accounts.isNotEmpty()) {
                            // 1. 优先并发刷新所有激活宿主账号 (IDE / App / CLI)
                            if (shouldFetchActive) {
                                lastActiveFetchTime = now
                                activeAccounts.forEach { active ->
                                    launch { refreshSingleInternal(active, isActiveAccount = true) }
                                }
                            }

                            // 2. 非阻塞异步并发刷新后台账号
                            if (shouldFetchBg) {
                                lastBackgroundFetchTime = now
                                val activeIds = activeAccounts.map { it.id }.toSet()
                                val backgroundAccounts = accounts.filter { it.id !in activeIds }
                                if (backgroundAccounts.isNotEmpty()) {
                                    val bgSemaphore = Semaphore(calculateConcurrency(backgroundAccounts.size))
                                    backgroundAccounts.forEach { bgAccount ->
                                        launch {
                                            refreshSingleInternal(
                                                bgAccount,
                                                isActiveAccount = false,
                                                customSemaphore = bgSemaphore
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    } catch (_: Exception) {
                    }
                }

                val nextActiveDelay = if (canRefreshActive) {
                    (lastActiveFetchTime + activeIntervalMs - System.currentTimeMillis()).coerceAtLeast(1_000L)
                } else Long.MAX_VALUE

                val nextBgDelay = if (canRefreshBg) {
                    (lastBackgroundFetchTime + backgroundIntervalMs - System.currentTimeMillis()).coerceAtLeast(1_000L)
                } else Long.MAX_VALUE

                val sleepMs = when {
                    !isEnabled || (!canRefreshActive && !canRefreshBg) -> 30_000L
                    else -> minOf(nextActiveDelay, nextBgDelay).coerceIn(1_000L, 30_000L)
                }
                delay(sleepMs.milliseconds)
            }
        }
    }

    /**
     * 立即重置轮询器并按照最新配置或活跃账号集合重新启动
     */
    override fun restart() {
        val accs = currentAccountsProvider ?: return
        val actives = currentActiveAccountsProvider ?: return
        val cfg = currentConfigProvider
        stop()
        start(accs, actives, cfg)
    }

    /**
     * 立即对所有当前活跃账号触发一次刷新
     */
    override fun refreshActiveAccountsNow() {
        val activeAccounts = currentActiveAccountsProvider?.invoke()?.distinctBy { it.id }.orEmpty()
        if (activeAccounts.isNotEmpty()) {
            coroutineScope.launch {
                activeAccounts.forEach { active ->
                    launch { refreshSingleInternal(active, isActiveAccount = true) }
                }
            }
        }
    }

    fun stop() {
        isRunning = false
        pollerJob?.cancel()
        pollerJob = null
        isPersistChannelClosed = true
        persistChannel.close()
        persistConsumerJob?.cancel()
        persistConsumerJob = null
        synchronized(persistLock) {
            try {
                val latestSnapshots = _quotaSnapshots.value
                if (latestSnapshots != lastPersistedSnapshots) {
                    snapshotStore.save(latestSnapshots).getOrThrow()
                    lastPersistedSnapshots = latestSnapshots
                }
            } catch (error: Exception) {
                AppLog.w("Quota/Poller", error) { "stop() 刷盘失败：${error.message ?: "未知错误"}" }
            }
            nextPersistDeferred.complete(Unit)
        }
    }

    /**
     * 手动触发全量动态自适应并发极速刷新
     */
    override suspend fun refreshAllNow(
        accounts: List<AccountInfo>,
        activeAccounts: List<AccountInfo>
    ): Result<Unit> {
        if (accounts.isEmpty()) {
            return Result.success(Unit)
        }

        _isRefreshing.value = true
        val dynamicPermits = calculateConcurrency(accounts.size)
        val dynamicSemaphore = Semaphore(permits = dynamicPermits)
        val activeIds = activeAccounts.map { it.id }.toSet()

        return try {
            coroutineScope {
                val tasks = accounts.map { account ->
                    val isActive = account.id in activeIds
                    async {
                        refreshSingleInternal(account, isActive, customSemaphore = dynamicSemaphore)
                    }
                }
                tasks.awaitAll()
            }
            lastBackgroundFetchTime = System.currentTimeMillis()
            Result.success(Unit)
        } finally {
            _isRefreshing.value = false
        }
    }

    /**
     * 刷新单个账号配额（支持多卡片同时并发点击触发）
     */
    override suspend fun refreshSingle(account: AccountInfo, isActive: Boolean): Result<AccountQuotaSnapshot> {
        return refreshSingleInternal(account, isActive)
    }

    private suspend fun refreshSingleInternal(
        account: AccountInfo,
        isActiveAccount: Boolean,
        customSemaphore: Semaphore? = null
    ): Result<AccountQuotaSnapshot> {
        val semaphoreToUse = customSemaphore ?: concurrencySemaphore
        return semaphoreToUse.withPermit {
            _refreshingAccountIds.update { it + account.id }
            try {
                val result = if (isActiveAccount) {
                    quotaFetchService.fetchActiveAccountQuota(account)
                } else {
                    quotaFetchService.fetchRemoteAccountQuota(account)
                }

                result.fold(
                    onSuccess = { snapshot ->
                        _quotaSnapshots.update { current ->
                            current + (account.id to snapshot)
                        }
                        persistSnapshots()
                        onAccountSnapshotUpdated?.invoke(snapshot)
                    },
                    onFailure = { error ->
                        // 如果失败，更新或生成快照记录错误，确保 UI 能够感知到异常
                        _quotaSnapshots.update { current ->
                            val existing = current[account.id]
                            val updated = existing?.copy(
                                isError = true,
                                isForbidden = false, // 显式重置为 false，消除历史受限/待验证脏状态残留
                                errorMessage = error.message ?: "刷新配额失败"
                            ) ?: AccountQuotaSnapshot(
                                accountId = account.id,
                                email = account.email,
                                fetchedAt = System.currentTimeMillis(),
                                tierName = account.profile.tier.name,
                                tier = account.profile.tier,
                                isPro = account.profile.tier != com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE,
                                models = emptyList(),
                                groups = emptyList(),
                                isForbidden = false,
                                isError = true,
                                errorMessage = error.message ?: "刷新配额失败"
                            )
                            current + (account.id to updated)
                        }
                        persistSnapshots()
                    }
                )

                result
            } finally {
                _refreshingAccountIds.update { it - account.id }
            }
        }
    }
}
