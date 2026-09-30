package com.yuzhiqiang.antigravity.services.account

import com.yuzhiqiang.antigravity.contracts.app.account.ClaudeScreening
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.contracts.port.ClaudeScreeningPort
import com.yuzhiqiang.antigravity.contracts.port.ClaudeTestExecutor
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeModelCatalog.extractClaudeModels
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.util.concurrent.ConcurrentHashMap

/** 429 限流导致的测试失败，不代表账号无 Claude 权限 */
internal class RateLimitedException(message: String) : IllegalStateException(message)

class ClaudeScreeningService(
    private val accountStore: AccountPersistence,
    private val googleAuthService: AccountTokenRefresher,
    private val screeningPort: ClaudeScreeningPort,
    dispatcher: CoroutineDispatcher = Dispatchers.IO
) : ClaudeScreening {
    private val runtimeJob = SupervisorJob()
    private val scope = CoroutineScope(runtimeJob + dispatcher)
    private var generation = 0L
    override val catalogUpdates: StateFlow<List<OfficialCatalogModel>> get() = screeningPort.officialModelsFlow

    companion object {
        private const val TAG = "ClaudeScreeningService"
    }

    private val _progress = MutableStateFlow(ClaudeScreeningProgress())
    override val progress: StateFlow<ClaudeScreeningProgress> = _progress.asStateFlow()

    private var screeningJob: Job? = null

    override fun getAvailableClaudeModels(): List<ClaudeModelOption> {
        val models = screeningPort.officialModelsFlow.value.ifEmpty {
            screeningPort.lastParsedModels
        }
        return extractClaudeModels(models)
    }

    override suspend fun fetchOfficialClaudeModels(account: AccountInfo?): Result<List<ClaudeModelOption>> {
        val allAccounts = accountStore.currentAccounts()
        if (allAccounts.isEmpty()) {
            return Result.failure(IllegalStateException("无可用账号拉取官方模型"))
        }

        val accountsToTry = if (account != null) {
            listOf(account)
        } else {
            buildList {
                val primary = accountStore.currentActiveAccount() ?: allAccounts.first()
                add(primary)
                addAll(allAccounts.filter { it.id != primary.id })
            }
        }

        var lastFailure: Throwable? = null
        for (candidateAccount in accountsToTry) {
            val result = screeningPort.fetchOfficialModels(candidateAccount) { refreshToken ->
                googleAuthService.refreshAccessToken(refreshToken).map { it.accessToken }
            }
            currentCoroutineContext().ensureActive()
            (result.exceptionOrNull() as? CancellationException)?.let { throw it }
            if (result.isSuccess) {
                val models = result.getOrThrow()
                val claudeModels = extractClaudeModels(models)
                if (claudeModels.isNotEmpty()) {
                    AppLog.i(TAG) { "成功从官方账号 [${candidateAccount.email}] 拉取到 ${claudeModels.size} 个官方 Claude 模型" }
                    return Result.success(claudeModels)
                }
            } else {
                lastFailure = result.exceptionOrNull()
            }
        }

        val fallbackModels = getAvailableClaudeModels()
        return if (fallbackModels.isNotEmpty()) {
            Result.success(fallbackModels)
        } else {
            Result.failure(lastFailure ?: IllegalStateException("未从官方账号探针获取到 Claude 族模型"))
        }
    }

    override fun prepareScreening(
        accounts: List<AccountInfo>,
        defaultRounds: Int,
        modelCount: Int
    ) {
        if (_progress.value.isRunning) {
            AppLog.w(TAG) { "筛查正在进行中，忽略重新初始化请求以保护运行状态" }
            return
        }

        val totalSteps = (defaultRounds * modelCount).coerceAtLeast(1)
        val existingStates = _progress.value.states
        val initialStates = accounts.associate { acc ->
            val existing = existingStates[acc.id]
            val isSelected = existing?.isSelected ?: acc.tokens.refreshToken.isNotBlank()
            acc.id to AccountClaudeScreeningState(
                accountId = acc.id,
                email = acc.email,
                status = ClaudeScreeningStatus.PENDING,
                currentAttempt = 0,
                totalAttempts = totalSteps,
                isSelected = isSelected
            )
        }
        _progress.value = ClaudeScreeningProgress(
            isRunning = false,
            totalCount = initialStates.count { it.value.isSelected },
            finishedCount = 0,
            successCount = 0,
            failedCount = 0,
            states = initialStates
        )
    }

    override fun toggleAccountSelection(accountId: String, isSelected: Boolean) {
        _progress.update { current ->
            val state = current.states[accountId] ?: return@update current
            val updatedStates = current.states + (accountId to state.copy(isSelected = isSelected))
            current.copy(
                totalCount = updatedStates.count { it.value.isSelected },
                states = updatedStates
            )
        }
    }

    override fun setAllSelected(selected: Boolean) {
        _progress.update { current ->
            val updatedStates = current.states.mapValues { it.value.copy(isSelected = selected) }
            current.copy(
                totalCount = updatedStates.count { it.value.isSelected },
                states = updatedStates
            )
        }
    }

    @Synchronized
    override fun startScreening(
        accounts: List<AccountInfo>,
        selectedModels: List<ClaudeModelOption>,
        rounds: Int,
        concurrency: Int,
        onComplete: ((successCount: Int, failedCount: Int) -> Unit)?
    ): Job? {
        if (!runtimeJob.isActive || _progress.value.isRunning) return null
        screeningJob?.cancel()

        val models = selectedModels.ifEmpty { getAvailableClaudeModels() }
        if (models.isEmpty()) {
            AppLog.w(TAG) { "未获取到任何官方 Claude 族模型，无法开始筛查" }
            return null
        }
        val runGeneration = ++generation
        val totalSteps = models.size * rounds

        val targetAccounts = accounts.filter { acc ->
            _progress.value.states[acc.id]?.isSelected == true
        }

        _progress.update {
            it.copy(
                isRunning = true,
                totalCount = targetAccounts.size,
                finishedCount = 0,
                successCount = 0,
                failedCount = 0
            )
        }

        val job = scope.launch {
            val successfulAccountIds = ConcurrentHashMap.newKeySet<String>()
            val failedAccountIds = ConcurrentHashMap.newKeySet<String>()
            val semaphore = kotlinx.coroutines.sync.Semaphore(concurrency)

            val jobs = targetAccounts.map { acc ->
                launch {
                    semaphore.acquire()
                    try {
                        updateAccountState(acc.id) {
                            it.copy(
                                status = ClaudeScreeningStatus.TESTING,
                                currentAttempt = 0,
                                totalAttempts = totalSteps,
                                message = "准备测试..."
                            )
                        }

                        val result = testAccountClaude(
                            account = acc,
                            selectedModels = models,
                            totalRounds = rounds
                        ) { step, total, msg ->
                            updateAccountState(acc.id) {
                                it.copy(
                                    currentAttempt = step,
                                    totalAttempts = total,
                                    message = msg
                                )
                            }
                        }

                        currentCoroutineContext().ensureActive()
                        (result.exceptionOrNull() as? CancellationException)?.let { throw it }
                        if (result.isSuccess) {
                            successfulAccountIds.add(acc.id)
                            accountStore.updateClaudeStatus(acc.id, ClaudeStatus.AVAILABLE)
                            val successMsg = if (models.size > 1) {
                                "通过 ${models.joinToString("、") { it.displayName }} 各 $rounds 轮检测，确认稳定可用"
                            } else {
                                "通过 ${models.first().displayName} $rounds 次发信检测，确认稳定可用"
                            }
                            updateAccountState(acc.id) {
                                it.copy(
                                    status = ClaudeScreeningStatus.SUCCESS,
                                    currentAttempt = totalSteps,
                                    totalAttempts = totalSteps,
                                    message = successMsg,
                                    assignedStatus = ClaudeStatus.AVAILABLE
                                )
                            }
                        } else {
                            failedAccountIds.add(acc.id)
                            val err = result.exceptionOrNull()
                            val errMsg = err?.message ?: "检测未通过"
                            val isRateLimited = err is RateLimitedException || (err?.message?.contains("429") == true)
                            val isNetworkOrServerTimeout = err is SocketTimeoutException ||
                                    err is ConnectException ||
                                    err is UnknownHostException ||
                                    (err?.message?.contains("timed out", ignoreCase = true) == true) ||
                                    (err?.message?.contains("timeout", ignoreCase = true) == true) ||
                                    (err?.message?.contains("500") == true) ||
                                    (err?.message?.contains("502") == true) ||
                                    (err?.message?.contains("503") == true) ||
                                    (err?.message?.contains("504") == true)
                            val lastStep = _progress.value.states[acc.id]?.currentAttempt ?: 0

                            val assignedStatus = when {
                                isRateLimited -> if (lastStep <= 1) ClaudeStatus.RESTRICTED else ClaudeStatus.RATE_LIMITED
                                isNetworkOrServerTimeout -> ClaudeStatus.UNTESTED // 网络抖动保持未测状态，不永久打上受限！
                                else -> ClaudeStatus.RESTRICTED
                            }

                            accountStore.updateClaudeStatus(acc.id, assignedStatus)

                            updateAccountState(acc.id) {
                                it.copy(
                                    status = ClaudeScreeningStatus.FAILED,
                                    message = errMsg,
                                    isRateLimited = isRateLimited,
                                    assignedStatus = assignedStatus
                                )
                            }
                        }
                    } finally {
                        semaphore.release()
                    }
                }
            }

            jobs.joinAll()
            if (jobs.any { it.isCancelled }) throw CancellationException("Screening cancelled")
            AppLog.i(TAG) { "Claude 筛查完成：${successfulAccountIds.size} 个账号标记为可用，${failedAccountIds.size} 个账号标记为受限" }

            currentCoroutineContext().ensureActive()
            onComplete?.invoke(successfulAccountIds.size, failedAccountIds.size)
        }
        job.invokeOnCompletion {
            synchronized(this) {
                if (generation == runGeneration) resetRunningState()
            }
        }
        screeningJob = job
        return job
    }

    @Synchronized
    override fun stopScreening() {
        generation++
        screeningJob?.cancel()
        screeningJob = null
        resetRunningState()
    }

    private fun resetRunningState() {
        _progress.update { curr ->
            val updatedStates = curr.states.mapValues { (_, state) ->
                if (state.status == ClaudeScreeningStatus.TESTING) {
                    state.copy(status = ClaudeScreeningStatus.PENDING, message = "测试已中止")
                } else state
            }
            curr.copy(isRunning = false, states = updatedStates)
        }
    }

    override suspend fun applyScreeningResults(): Result<Int> {
        val updates = _progress.value.states.values.mapNotNull { state ->
            when (state.status) {
                ClaudeScreeningStatus.SUCCESS -> state.accountId to ClaudeStatus.AVAILABLE
                ClaudeScreeningStatus.FAILED -> state.accountId to state.assignedStatus
                else -> null
            }
        }.toMap()
        if (updates.isEmpty()) return Result.success(0)
        val res = accountStore.updateClaudeStatuses(updates)
        return if (res.isSuccess) Result.success(updates.size) else Result.failure(res.exceptionOrNull() ?: IllegalStateException("更新状态失败"))
    }

    suspend fun closeAndJoin() {
        synchronized(this) {
            stopScreening()
            runtimeJob.cancel()
        }
        runtimeJob.join()
    }

    private fun updateAccountState(
        accountId: String,
        transform: (AccountClaudeScreeningState) -> AccountClaudeScreeningState
    ) {
        _progress.update { current ->
            val state = current.states[accountId] ?: return@update current
            val updatedStates = current.states + (accountId to transform(state))
            val finished = updatedStates.count {
                it.value.status == ClaudeScreeningStatus.SUCCESS || it.value.status == ClaudeScreeningStatus.FAILED
            }
            val success = updatedStates.count { it.value.status == ClaudeScreeningStatus.SUCCESS }
            val failed = updatedStates.count { it.value.status == ClaudeScreeningStatus.FAILED }
            current.copy(
                states = updatedStates,
                finishedCount = finished,
                successCount = success,
                failedCount = failed
            )
        }
    }

    suspend fun testAccountClaude(
        account: AccountInfo,
        selectedModels: List<ClaudeModelOption> = getAvailableClaudeModels(),
        totalRounds: Int = 3,
        onProgress: (currentStep: Int, totalSteps: Int, message: String) -> Unit = { _, _, _ -> }
    ): Result<Unit> {
        val models = selectedModels.ifEmpty { getAvailableClaudeModels() }
        if (models.isEmpty()) {
            return Result.failure(IllegalStateException("未从官方模型探针获取到 Claude 族模型，请确保已登录官方账号并同步模型"))
        }

        var token = account.tokens.accessToken
        val nowSec = System.currentTimeMillis() / 1000L
        val isExpired = account.tokens.expiryTimestamp <= (nowSec + 60L)
        val totalSteps = models.size * totalRounds

        if ((token.isBlank() || isExpired) && account.tokens.refreshToken.isNotBlank()) {
            onProgress(0, totalSteps, "正在刷新 Access Token...")
            val refreshResult = googleAuthService.refreshAccessToken(account.tokens.refreshToken)
            if (refreshResult.isFailure) {
                return Result.failure(IllegalStateException("Token 刷新失败: ${refreshResult.exceptionOrNull()?.message}"))
            }
            val newTokens = refreshResult.getOrThrow()
            token = newTokens.accessToken
            accountStore.updateTokens(account.email, newTokens)
        }

        if (token.isBlank()) {
            return Result.failure(IllegalStateException("账号缺少可用 Access Token"))
        }

        val projectId = screeningPort.resolveProjectId(account, token)
        currentCoroutineContext().ensureActive()

        var currentStep = 0
        for (model in models) {
            for (round in 1..totalRounds) {
                currentStep++
                val stepMessage = if (models.size > 1) {
                    "正在测试 ${model.displayName} (第 $round/$totalRounds 轮)..."
                } else {
                    "正在进行第 $round/$totalRounds 次发信测试..."
                }
                onProgress(currentStep, totalSteps, stepMessage)

                val roundRes = screeningPort.testExecutor.executeRound(account, model, round, totalRounds, token, projectId)
                if (roundRes.isFailure) {
                    val originalErr = roundRes.exceptionOrNull()
                    return Result.failure(originalErr ?: IllegalStateException("测试失败"))
                }
                if (currentStep < totalSteps) {
                    delay(50L)
                }
            }
        }

        return Result.success(Unit)
    }
}
