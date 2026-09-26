package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector
import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.account.*
import java.io.File
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Synchronizes host evidence and persisted accounts independently of presentation lifetimes. */
class DefaultHostAccountService(
    private val configStore: ConfigRepository,
    private val accountStore: AccountPersistence,
    private val hostActiveState: HostActiveStateHolder,
    private val credentialsFile: () -> File,
    private val detectAppCli: suspend (File, String?) -> List<HostAccountDetector.AccountProbeResult>,
    private val detectIde: suspend (String?) -> List<HostAccountDetector.AccountProbeResult>,
    private val findRefreshToken: (String) -> String?,
    private val clearPortCache: () -> Unit,
    private val refreshAccount: suspend (AccountInfo, Boolean) -> Unit,
    private val refreshActiveAccounts: () -> Unit,
    private val activeAccountsProvider: () -> List<AccountInfo>,
    private val nowMillis: () -> Long = System::currentTimeMillis,
    dispatcher: CoroutineDispatcher = Dispatchers.IO
) : HostAccountService {
    private val job = SupervisorJob()
    private val scope = CoroutineScope(job + dispatcher)
    private val syncMutex = Mutex()
    private val stateLock = Any()
    private var probeGeneration = 0L
    override val appCliActiveEmail: StateFlow<String?> get() = hostActiveState.appCliActiveEmail
    override val ideActiveEmail: StateFlow<String?> get() = hostActiveState.ideActiveEmail

    companion object {
        internal const val DEFAULT_HOST_ACTIVE_GRACE_PERIOD_MS = 60_000L
    }

    internal var hostActiveGracePeriodMs: Long = DEFAULT_HOST_ACTIVE_GRACE_PERIOD_MS

    private var lastAppCliActiveMs: Long = 0L

    private var lastAppCliActiveEmail: String? = null

    private var lastIdeActiveMs: Long = 0L

    private var lastIdeActiveEmail: String? = null

    override fun syncHostAccounts(): Job {
        return scope.launch {
            syncMutex.withLock {
                try {
                    val generation = synchronized(stateLock) { probeGeneration }
                    val customHostPaths = configStore.currentConfig.customHostPaths
                    val appCliProbes = detectAppCli(
                        credentialsFile(), customHostPaths["app"]
                    )
                    val ideProbes = detectIde(customHostPaths["ide"])
                    currentCoroutineContext().ensureActive()
                    val appCliRuntimeProfile = appCliProbes.firstOrNull { probe ->
                        probe.source == HostAccountDetector.AccountProbeSource.RUNTIME_API
                    }?.profile
                    val ideRuntimeProfile = ideProbes.firstOrNull { probe ->
                        probe.source == HostAccountDetector.AccountProbeSource.RUNTIME_API
                    }?.profile
                    val appCliProfile = appCliRuntimeProfile ?: appCliProbes.firstOrNull { probe ->
                        probe.source == HostAccountDetector.AccountProbeSource.SHARED_CREDENTIALS
                    }?.profile
                    val ideProfile = ideRuntimeProfile ?: ideProbes.firstOrNull { probe ->
                        probe.source == HostAccountDetector.AccountProbeSource.STATE_DB
                    }?.profile

                    val activeChanged = synchronized(stateLock) {
                        // A switch invalidates evidence collected before its grace reset.
                        if (generation != probeGeneration) return@withLock
                        // 活跃账号标签基于运行态证据，并提供 Grace Period 失活防抖缓冲，避免偶发系统命令或网络超时导致 UI 掉标闪烁
                        val prevAppCliEmail = appCliActiveEmail.value
                        val prevIdeEmail = ideActiveEmail.value
                        val now = nowMillis()

                        val nextAppCliEmail = when {
                            appCliRuntimeProfile != null -> {
                                lastAppCliActiveMs = now
                                lastAppCliActiveEmail = appCliRuntimeProfile.email
                                appCliRuntimeProfile.email
                            }
                            (now - lastAppCliActiveMs) <= hostActiveGracePeriodMs -> {
                                lastAppCliActiveEmail
                            }
                            else -> {
                                lastAppCliActiveEmail = null
                                null
                            }
                        }

                        val nextIdeEmail = when {
                            ideRuntimeProfile != null -> {
                                lastIdeActiveMs = now
                                lastIdeActiveEmail = ideRuntimeProfile.email
                                ideRuntimeProfile.email
                            }
                            (now - lastIdeActiveMs) <= hostActiveGracePeriodMs -> {
                                lastIdeActiveEmail
                            }
                            else -> {
                                lastIdeActiveEmail = null
                                null
                            }
                        }

                        hostActiveState.updateAppCliActiveEmail(nextAppCliEmail)
                        hostActiveState.updateIdeActiveEmail(nextIdeEmail)

                        (prevAppCliEmail != hostActiveState.appCliActiveEmail.value) ||
                                (prevIdeEmail != hostActiveState.ideActiveEmail.value)
                    }

                    // 1. 自动同步 IDE 宿主账号至 Studio 账号列表
                    if (ideProfile != null && ideProfile.email.isNotBlank()) {
                        val currentList = accountStore.currentAccounts()
                        val existing = currentList.firstOrNull { it.email.equals(ideProfile.email, ignoreCase = true) }
                        val tier = when {
                            ideProfile.tierText?.contains("ultra", ignoreCase = true) == true -> AccountTier.ULTRA
                            ideProfile.tierText?.contains("pro", ignoreCase = true) == true -> AccountTier.PRO
                            ideProfile.tierText?.contains("enterprise", ignoreCase = true) == true -> AccountTier.ENTERPRISE
                            else -> existing?.profile?.tier ?: AccountTier.FREE
                        }
                        val rt = existing?.tokens?.refreshToken?.takeIf { it.isNotBlank() }
                            ?: findRefreshToken(ideProfile.email)
                            ?: ""

                        if (existing == null) {
                            val newAccount = AccountInfo(
                                id = newAccountId(ideProfile.email),
                                profile = AccountProfile(
                                    email = ideProfile.email,
                                    name = ideProfile.name,
                                    avatarUrl = ideProfile.avatarUrl,
                                    tier = tier
                                ),
                                tokens = OAuthTokens(
                                    accessToken = "",
                                    refreshToken = rt,
                                    expiryTimestamp = nowMillis() / 1000L + 3600L
                                ),
                                isActive = ideRuntimeProfile != null,
                                status = AccountStatus.ACTIVE
                            )
                            accountStore.importAuthenticatedAccount(newAccount).getOrThrow()
                            if (rt.isNotBlank()) {
                                refreshSingleAccountQuota(newAccount.id)
                            }
                        } else {
                            val needsUpdate = (existing.profile.name != ideProfile.name && ideProfile.name != null) ||
                                    (existing.profile.avatarUrl != ideProfile.avatarUrl && ideProfile.avatarUrl != null) ||
                                    (existing.tokens.refreshToken.isBlank() && rt.isNotBlank())
                            if (needsUpdate) {
                                val updated = existing.copy(
                                    profile = existing.profile.copy(
                                        name = ideProfile.name ?: existing.profile.name,
                                        avatarUrl = ideProfile.avatarUrl ?: existing.profile.avatarUrl,
                                        tier = tier
                                    ),
                                    tokens = if (existing.tokens.refreshToken.isBlank() && rt.isNotBlank()) {
                                        existing.tokens.copy(refreshToken = rt)
                                    } else existing.tokens
                                )
                                accountStore.upsertAccount(updated).getOrThrow()
                                if (rt.isNotBlank()) {
                                    refreshSingleAccountQuota(updated.id)
                                }
                            }
                        }
                    }

                    // 2. 自动同步 App & CLI 宿主账号至 Studio 账号列表
                    if (appCliProfile != null && appCliProfile.email.isNotBlank()) {
                        val currentList = accountStore.currentAccounts()
                        val existing = currentList.firstOrNull {
                            it.email.equals(appCliProfile.email, ignoreCase = true)
                        }
                        val rt = existing?.tokens?.refreshToken?.takeIf { it.isNotBlank() }
                            ?: findRefreshToken(appCliProfile.email)
                            ?: ""

                        if (existing == null) {
                            val newAccount = AccountInfo(
                                id = newAccountId(appCliProfile.email),
                                profile = AccountProfile(
                                    email = appCliProfile.email,
                                    name = appCliProfile.name,
                                    avatarUrl = appCliProfile.avatarUrl,
                                    tier = AccountTier.PRO
                                ),
                                tokens = OAuthTokens(
                                    accessToken = "",
                                    refreshToken = rt,
                                    expiryTimestamp = nowMillis() / 1000L + 3600L
                                ),
                                isActive = appCliRuntimeProfile != null,
                                status = AccountStatus.ACTIVE
                            )
                            accountStore.importAuthenticatedAccount(newAccount).getOrThrow()
                            if (rt.isNotBlank()) {
                                refreshSingleAccountQuota(newAccount.id)
                            }
                        } else {
                            val needsUpdate = (existing.tokens.refreshToken.isBlank() && rt.isNotBlank()) ||
                                    (existing.profile.name != appCliProfile.name && appCliProfile.name != null)
                            if (needsUpdate) {
                                val updated = existing.copy(
                                    profile = existing.profile.copy(
                                        name = appCliProfile.name ?: existing.profile.name,
                                        avatarUrl = appCliProfile.avatarUrl ?: existing.profile.avatarUrl
                                    ),
                                    tokens = if (existing.tokens.refreshToken.isBlank() && rt.isNotBlank()) {
                                        existing.tokens.copy(refreshToken = rt)
                                    } else existing.tokens
                                )
                                accountStore.upsertAccount(updated).getOrThrow()
                                if (rt.isNotBlank()) {
                                    refreshSingleAccountQuota(updated.id)
                                }
                            }
                        }
                    }

                    if (activeChanged) {
                        refreshActiveAccounts()
                    }
                } catch (e: Throwable) {
                    if (e is kotlinx.coroutines.CancellationException) throw e
                }
            }
        }
    }

    override fun prepareForSwitch(appCli: Boolean, ide: Boolean) {
        if (!appCli && !ide) return
        synchronized(stateLock) {
            probeGeneration++
            if (appCli) {
                lastAppCliActiveMs = 0L
                lastAppCliActiveEmail = null
            }
            if (ide) {
                lastIdeActiveMs = 0L
                lastIdeActiveEmail = null
            }
            clearPortCache()
        }
    }

    override fun currentHostActiveAccounts(): List<AccountInfo> =
        hostActiveState.resolveActiveHostAccounts(accountStore)

    private fun refreshSingleAccountQuota(accountId: String) {
        val account = accountStore.currentAccounts().firstOrNull { it.id == accountId } ?: return
        val active = activeAccountsProvider().any { it.id == account.id }
        scope.launch { refreshAccount(account, active) }
    }

    suspend fun closeAndJoin() {
        job.cancelAndJoin()
    }
}
