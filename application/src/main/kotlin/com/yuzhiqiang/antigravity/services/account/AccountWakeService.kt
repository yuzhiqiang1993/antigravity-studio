package com.yuzhiqiang.antigravity.services.account

import com.yuzhiqiang.antigravity.contracts.app.account.AccountWakeServiceContract
import com.yuzhiqiang.antigravity.contracts.app.account.QuotaService
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.contracts.port.AccountWakePort
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

class AccountWakeService(
    private val googleAuthService: AccountTokenRefresher,
    private val wakePort: AccountWakePort,
    private val quotaService: QuotaService? = null,
    private val accountStore: AccountPersistence? = null,
    dispatcher: CoroutineDispatcher = Dispatchers.IO
) : AccountWakeServiceContract {

    companion object {
        private const val TAG = "AccountWakeService"
    }

    private val runtimeJob = SupervisorJob()
    private val scope = CoroutineScope(runtimeJob + dispatcher)

    private val _progress = MutableStateFlow(AccountWakeProgress())
    override val progress: StateFlow<AccountWakeProgress> = _progress.asStateFlow()

    private var wakeJob: Job? = null

    override fun prepareWakeup(accounts: List<AccountInfo>) {
        if (_progress.value.isRunning) {
            AppLog.w(TAG) { "唤醒任务正在执行中，忽略重新初始化请求" }
            return
        }

        val existingStates = _progress.value.states
        val initialStates = accounts.associate { acc ->
            val existing = existingStates[acc.id]
            val isSelected = existing?.isSelected ?: acc.tokens.refreshToken.isNotBlank()
            acc.id to AccountWakeItemState(
                accountId = acc.id,
                email = acc.email,
                status = AccountWakeStatus.PENDING,
                isSelected = isSelected
            )
        }

        _progress.value = AccountWakeProgress(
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

    override fun setAccountsSelected(accountIds: Collection<String>, selected: Boolean) {
        val targetSet = accountIds.toSet()
        _progress.update { current ->
            val updatedStates = current.states.mapValues { (id, state) ->
                if (id in targetSet) state.copy(isSelected = selected) else state
            }
            current.copy(
                totalCount = updatedStates.count { it.value.isSelected },
                states = updatedStates
            )
        }
    }

    override fun selectOnlyInactive(
        accounts: List<AccountInfo>,
        inactiveAccountIds: Set<String>,
        scopeAccountIds: Collection<String>?
    ) {
        val scopeSet = scopeAccountIds?.toSet()
        _progress.update { current ->
            val updatedStates = current.states.mapValues { (id, state) ->
                if (scopeSet == null || id in scopeSet) {
                    state.copy(isSelected = id in inactiveAccountIds)
                } else {
                    state
                }
            }
            current.copy(
                totalCount = updatedStates.count { it.value.isSelected },
                states = updatedStates
            )
        }
    }

    @Synchronized
    override fun startWakeup(
        accounts: List<AccountInfo>,
        targets: Set<AccountWakeTarget>,
        concurrency: Int,
        prompt: String,
        geminiModel: String?,
        claudeModel: String?,
        onComplete: ((successCount: Int, failedCount: Int) -> Unit)?
    ): Job? {
        if (_progress.value.isRunning) {
            AppLog.w(TAG) { "唤醒任务已在运行中，请勿重复提交" }
            return null
        }

        if (targets.isEmpty()) {
            AppLog.w(TAG) { "未选择任何激活目标模型族，终止唤醒" }
            return null
        }

        val targetAccounts = accounts.filter { acc ->
            val isSelected = _progress.value.states[acc.id]?.isSelected ?: true
            isSelected && (acc.tokens.refreshToken.isNotBlank() || acc.tokens.accessToken.isNotBlank())
        }

        if (targetAccounts.isEmpty()) {
            AppLog.w(TAG) { "没有选中的有效账号可供唤醒" }
            return null
        }

        val clampedConcurrency = concurrency.coerceIn(1, targetAccounts.size)
        val initialStates = _progress.value.states.toMutableMap()
        val effectivePrompt = prompt.ifBlank { "hi，你是什么模型" }
        targetAccounts.forEach { acc ->
            initialStates[acc.id] = initialStates[acc.id]?.copy(
                status = AccountWakeStatus.PENDING,
                errorMessage = null,
                geminiSuccess = null,
                claudeSuccess = null,
                geminiMessage = null,
                claudeMessage = null,
                prompt = effectivePrompt,
                geminiModel = geminiModel,
                geminiResponse = null,
                claudeModel = claudeModel,
                claudeResponse = null
            ) ?: AccountWakeItemState(
                accountId = acc.id,
                email = acc.email,
                status = AccountWakeStatus.PENDING,
                isSelected = true,
                prompt = effectivePrompt,
                geminiModel = geminiModel,
                claudeModel = claudeModel
            )
        }

        _progress.value = AccountWakeProgress(
            isRunning = true,
            totalCount = targetAccounts.size,
            finishedCount = 0,
            successCount = 0,
            failedCount = 0,
            states = initialStates
        )

        wakeJob = scope.launch {
            val semaphore = Semaphore(clampedConcurrency)

            val jobs = targetAccounts.map { account ->
                launch {
                    semaphore.withPermit {
                        if (!isActive) return@withPermit

                        // 标记账号为正在运行
                        updateAccountStatus(account.id, AccountWakeStatus.RUNNING)

                        val result = performAccountWake(account, targets, effectivePrompt, geminiModel, claudeModel)
                        val isSuccess = result.allSuccess || result.partialSuccess
                        val finalStatus = when {
                            result.allSuccess -> AccountWakeStatus.SUCCESS
                            result.partialSuccess -> AccountWakeStatus.PARTIAL_SUCCESS
                            result.isRateLimited -> AccountWakeStatus.RATE_LIMITED
                            else -> AccountWakeStatus.FAILED
                        }

                        // 自动同步 Gemini 和 Claude 可用性状态至账号存储（无需用户同意，一视同仁直接同步）
                        if (result.geminiAssignedStatus != null) {
                            try {
                                accountStore?.updateGeminiStatus(account.id, result.geminiAssignedStatus)
                                AppLog.i(TAG) { "已同步账号 [${account.email}] 的 Gemini 可用性状态: ${result.geminiAssignedStatus}" }
                            } catch (e: CancellationException) {
                                throw e
                            } catch (e: Exception) {
                                AppLog.w(TAG) { "同步账号 [${account.email}] Gemini 状态异常: ${e.message}" }
                            }
                        }
                        if (result.claudeAssignedStatus != null) {
                            try {
                                accountStore?.updateClaudeStatus(account.id, result.claudeAssignedStatus)
                                AppLog.i(TAG) { "已同步账号 [${account.email}] 的 Claude 可用性状态: ${result.claudeAssignedStatus}" }
                            } catch (e: CancellationException) {
                                throw e
                            } catch (e: Exception) {
                                AppLog.w(TAG) { "同步账号 [${account.email}] Claude 状态异常: ${e.message}" }
                            }
                        }

                        _progress.update { cur ->
                            val updatedItem = cur.states[account.id]?.copy(
                                status = finalStatus,
                                geminiSuccess = result.geminiSuccess,
                                claudeSuccess = result.claudeSuccess,
                                geminiMessage = result.geminiMessage,
                                claudeMessage = result.claudeMessage,
                                errorMessage = result.errorMessage,
                                prompt = result.prompt,
                                geminiModel = result.geminiModel,
                                geminiResponse = result.geminiResponse,
                                claudeModel = result.claudeModel,
                                claudeResponse = result.claudeResponse,
                                geminiAssignedStatus = result.geminiAssignedStatus,
                                claudeAssignedStatus = result.claudeAssignedStatus
                            ) ?: return@update cur

                            cur.copy(
                                finishedCount = cur.finishedCount + 1,
                                successCount = if (isSuccess) cur.successCount + 1 else cur.successCount,
                                failedCount = if (!isSuccess) cur.failedCount + 1 else cur.failedCount,
                                states = cur.states + (account.id to updatedItem)
                            )
                        }

                        // 闭环刷新：若任意模型唤醒成功，自动拉取最新配额以更新重置倒计时
                        if (result.geminiSuccess == true || result.claudeSuccess == true) {
                            try {
                                quotaService?.refreshSingle(account, isActive = false)
                            } catch (e: CancellationException) {
                                throw e
                            } catch (e: Exception) {
                                AppLog.d(TAG) { "唤醒成功后静默拉取账号配额异常: ${e.message}" }
                            }
                        }
                    }
                }
            }

            try {
                jobs.joinAll()
                val finalProgress = _progress.value
                AppLog.i(TAG) { "账号唤醒任务结束：成功 ${finalProgress.successCount}，失败 ${finalProgress.failedCount}，总计 ${finalProgress.finishedCount}" }
                onComplete?.invoke(finalProgress.successCount, finalProgress.failedCount)
            } catch (e: CancellationException) {
                AppLog.i(TAG) { "账号唤醒任务已取消或终止" }
                throw e
            } finally {
                _progress.update { cur ->
                    val resetStates = cur.states.mapValues { (_, item) ->
                        if (item.status == AccountWakeStatus.RUNNING) {
                            item.copy(status = AccountWakeStatus.PENDING)
                        } else item
                    }
                    cur.copy(isRunning = false, states = resetStates)
                }
            }
        }

        return wakeJob
    }

    override fun stopWakeup() {
        wakeJob?.cancel()
        wakeJob = null
        _progress.update { cur ->
            val resetStates = cur.states.mapValues { (_, item) ->
                if (item.status == AccountWakeStatus.RUNNING) {
                    item.copy(status = AccountWakeStatus.PENDING)
                } else item
            }
            cur.copy(isRunning = false, states = resetStates)
        }
        AppLog.i(TAG) { "已主动停止账号唤醒任务" }
    }

    suspend fun closeAndJoin() {
        synchronized(this) {
            stopWakeup()
            runtimeJob.cancel()
        }
        runtimeJob.join()
    }

    private data class AccountWakeResult(
        val allSuccess: Boolean,
        val partialSuccess: Boolean,
        val isRateLimited: Boolean,
        val geminiSuccess: Boolean?,
        val claudeSuccess: Boolean?,
        val geminiMessage: String?,
        val claudeMessage: String?,
        val errorMessage: String?,
        val prompt: String,
        val geminiModel: String?,
        val geminiResponse: String?,
        val claudeModel: String?,
        val claudeResponse: String?,
        val geminiAssignedStatus: ModelAvailabilityStatus?,
        val claudeAssignedStatus: ModelAvailabilityStatus?
    )

    private suspend fun performAccountWake(
        account: AccountInfo,
        targets: Set<AccountWakeTarget>,
        prompt: String,
        targetGeminiModel: String?,
        targetClaudeModel: String?
    ): AccountWakeResult {
        var token = account.tokens.accessToken
        val nowSec = System.currentTimeMillis() / 1000L
        val isExpired = account.tokens.expiryTimestamp <= (nowSec + 60L)

        if ((token.isBlank() || isExpired) && account.tokens.refreshToken.isNotBlank()) {
            val refreshResult = googleAuthService.refreshAccessToken(account.tokens.refreshToken, account)
            if (refreshResult.isSuccess) {
                token = refreshResult.getOrThrow().accessToken
            }
        }

        if (token.isBlank()) {
            return AccountWakeResult(
                allSuccess = false,
                partialSuccess = false,
                isRateLimited = false,
                geminiSuccess = if (AccountWakeTarget.GEMINI in targets) false else null,
                claudeSuccess = if (AccountWakeTarget.CLAUDE in targets) false else null,
                geminiMessage = null,
                claudeMessage = null,
                errorMessage = "无有效 Access Token",
                prompt = prompt,
                geminiModel = targetGeminiModel,
                geminiResponse = null,
                claudeModel = targetClaudeModel,
                claudeResponse = null,
                geminiAssignedStatus = null,
                claudeAssignedStatus = null
            )
        }

        val projectId = wakePort.resolveProjectId(account, token)
        var geminiSuccess: Boolean? = null
        var claudeSuccess: Boolean? = null
        var geminiMessage: String? = null
        var claudeMessage: String? = null
        var geminiModel: String? = targetGeminiModel
        var geminiResponse: String? = null
        var claudeModel: String? = targetClaudeModel
        var claudeResponse: String? = null
        var anyRateLimited = false
        val errors = mutableListOf<String>()

        var attemptedRefreshOn401 = false
        for (target in targets) {
            val model = when (target) {
                AccountWakeTarget.GEMINI -> (targetGeminiModel?.ifBlank { null } ?: AccountWakeModelCatalog.DEFAULT_GEMINI_OPTIONS.first().id)
                AccountWakeTarget.CLAUDE -> (targetClaudeModel?.ifBlank { null } ?: AccountWakeModelCatalog.DEFAULT_CLAUDE_OPTIONS.first().id)
            }

            var result = wakePort.wakeAccount(account, target, model, token, projectId, prompt)
            if (result.isFailure && result.exceptionOrNull()?.message?.contains("401") == true && !attemptedRefreshOn401 && account.tokens.refreshToken.isNotBlank()) {
                attemptedRefreshOn401 = true
                val refreshResult = googleAuthService.refreshAccessToken(account.tokens.refreshToken, account)
                if (refreshResult.isSuccess) {
                    token = refreshResult.getOrThrow().accessToken
                    result = wakePort.wakeAccount(account, target, model, token, projectId, prompt)
                }
            }
            if (result.isSuccess) {
                val callResult = result.getOrNull()
                when (target) {
                    AccountWakeTarget.GEMINI -> {
                        geminiSuccess = true
                        geminiMessage = "Gemini 额度窗口已激活"
                        geminiModel = callResult?.model ?: model
                        geminiResponse = callResult?.responseText
                    }
                    AccountWakeTarget.CLAUDE -> {
                        claudeSuccess = true
                        claudeMessage = "Claude 额度窗口已激活"
                        claudeModel = callResult?.model ?: model
                        claudeResponse = callResult?.responseText
                    }
                }
            } else {
                val err = result.exceptionOrNull()?.message ?: "未知错误"
                if (err.contains("429")) {
                    anyRateLimited = true
                }
                when (target) {
                    AccountWakeTarget.GEMINI -> {
                        geminiSuccess = false
                        geminiMessage = err
                        geminiModel = model
                    }
                    AccountWakeTarget.CLAUDE -> {
                        claudeSuccess = false
                        claudeMessage = err
                        claudeModel = model
                    }
                }
                errors.add("${target.name}: $err")
            }
        }

        val targetCount = targets.size
        val successCount = listOfNotNull(geminiSuccess, claudeSuccess).count { it }
        val allSuccess = successCount == targetCount
        val partialSuccess = successCount in 1 until targetCount

        val geminiAssignedStatus = if (AccountWakeTarget.GEMINI in targets) {
            when {
                geminiSuccess == true -> ModelAvailabilityStatus.AVAILABLE
                geminiSuccess == false -> {
                    val is403 = errors.any { it.contains("GEMINI") && (it.contains("403") || it.contains("Forbidden", ignoreCase = true)) }
                    val is429 = errors.any { it.contains("GEMINI") && (it.contains("429") || it.contains("TooManyRequests", ignoreCase = true)) }
                    when {
                        is403 -> ModelAvailabilityStatus.RESTRICTED
                        is429 -> if (account.geminiStatus == ModelAvailabilityStatus.AVAILABLE) ModelAvailabilityStatus.AVAILABLE else ModelAvailabilityStatus.RATE_LIMITED
                        else -> ModelAvailabilityStatus.RESTRICTED
                    }
                }
                else -> null
            }
        } else null

        val claudeAssignedStatus = if (AccountWakeTarget.CLAUDE in targets) {
            when {
                claudeSuccess == true -> ModelAvailabilityStatus.AVAILABLE
                claudeSuccess == false -> {
                    val is403 = errors.any { it.contains("CLAUDE") && (it.contains("403") || it.contains("Forbidden", ignoreCase = true)) }
                    val is429 = errors.any { it.contains("CLAUDE") && (it.contains("429") || it.contains("TooManyRequests", ignoreCase = true)) }
                    when {
                        is403 -> ModelAvailabilityStatus.RESTRICTED
                        is429 -> if (account.claudeStatus == ModelAvailabilityStatus.AVAILABLE) ModelAvailabilityStatus.AVAILABLE else ModelAvailabilityStatus.RATE_LIMITED
                        else -> ModelAvailabilityStatus.RESTRICTED
                    }
                }
                else -> null
            }
        } else null

        return AccountWakeResult(
            allSuccess = allSuccess,
            partialSuccess = partialSuccess,
            isRateLimited = anyRateLimited && successCount == 0,
            geminiSuccess = geminiSuccess,
            claudeSuccess = claudeSuccess,
            geminiMessage = geminiMessage,
            claudeMessage = claudeMessage,
            errorMessage = if (allSuccess) null else errors.joinToString("; "),
            prompt = prompt,
            geminiModel = geminiModel,
            geminiResponse = geminiResponse,
            claudeModel = claudeModel,
            claudeResponse = claudeResponse,
            geminiAssignedStatus = geminiAssignedStatus,
            claudeAssignedStatus = claudeAssignedStatus
        )
    }

    private fun updateAccountStatus(accountId: String, status: AccountWakeStatus) {
        _progress.update { cur ->
            val item = cur.states[accountId] ?: return@update cur
            cur.copy(states = cur.states + (accountId to item.copy(status = status)))
        }
    }
}
