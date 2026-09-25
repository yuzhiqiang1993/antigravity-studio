package com.yuzhiqiang.antigravity.services.account

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.AccountHttpClientRegistry
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import io.ktor.client.request.*
import io.ktor.client.statement.*
import io.ktor.http.*
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.serialization.json.*
import java.util.concurrent.ConcurrentHashMap

/** 429 限流导致的测试失败，不代表账号无 Claude 权限 */
internal class RateLimitedException(message: String) : IllegalStateException(message)

enum class ClaudeScreeningStatus {
    PENDING,
    TESTING,
    SUCCESS,
    FAILED
}

data class ClaudeModelOption(
    val id: String,
    val displayName: String,
    val candidateIds: List<String> = listOf(id)
)

data class AccountClaudeScreeningState(
    val accountId: String,
    val email: String,
    val status: ClaudeScreeningStatus = ClaudeScreeningStatus.PENDING,
    val currentAttempt: Int = 0,
    val totalAttempts: Int = 3,
    val message: String = "",
    val isSelected: Boolean = true,
    val isRateLimited: Boolean = false,
    val assignedStatus: ClaudeStatus = ClaudeStatus.UNTESTED
)

data class ClaudeScreeningProgress(
    val isRunning: Boolean = false,
    val totalCount: Int = 0,
    val finishedCount: Int = 0,
    val successCount: Int = 0,
    val failedCount: Int = 0,
    val states: Map<String, AccountClaudeScreeningState> = emptyMap()
)

fun interface ClaudeTestExecutor {
    suspend fun executeRound(
        account: AccountInfo,
        model: ClaudeModelOption,
        round: Int,
        totalRounds: Int,
        token: String,
        projectId: String
    ): Result<Unit>
}

class ClaudeScreeningService(
    private val accountStore: AccountStore,
    private val googleAuthService: GoogleAuthService = GoogleAuthService(),
    private val testExecutor: ClaudeTestExecutor? = null,
    private val officialModelsFlow: StateFlow<List<OfficialCatalogModel>> = OfficialCatalogProbe.officialModelsFlow
) {
    companion object {
        private const val TAG = "ClaudeScreeningService"
        private const val DEFAULT_PROJECT_ID = "aicode-consumers"
        private const val USER_AGENT = "Antigravity/4.1.29 Chrome/132.0.6834.160 Electron/39.2.3"
        private const val CLIENT_HEADER = "antigravity-cockpit"

        /**
         * 判断指定官方目录模型是否属于 Claude 族
         */
        fun isClaudeModel(model: OfficialCatalogModel): Boolean {
            val vendor = model.providerVendor.orEmpty()
            val apiProvider = model.catalogApiProvider.orEmpty()
            if (vendor.contains("anthropic", ignoreCase = true) || apiProvider.contains("anthropic", ignoreCase = true)) {
                return true
            }

            val claudeKeywords = listOf("claude", "sonnet", "opus", "haiku")
            fun String?.matchesClaude(): Boolean = this != null && claudeKeywords.any { this.contains(it, ignoreCase = true) }

            return model.catalogModelId.matchesClaude() ||
                    model.displayName.matchesClaude() ||
                    model.canonicalModelId.matchesClaude() ||
                    model.providerModelId.matchesClaude() ||
                    model.baseModelId.matchesClaude() ||
                    model.runtimeModelId.matchesClaude() ||
                    model.tags?.title.matchesClaude() ||
                    model.tags?.description.matchesClaude()
        }

        /**
         * 从官方模型探针拉取的模型全集中，动态提取属于 Claude 族的官方模型列表
         */
        fun extractClaudeModels(models: List<OfficialCatalogModel>): List<ClaudeModelOption> {
            if (models.isEmpty()) return emptyList()

            val claudeModels = models.filter { isClaudeModel(it) }
            val nonDeprecated = claudeModels.filterNot { it.isDeprecated }
            val targetModels = if (nonDeprecated.isNotEmpty()) nonDeprecated else claudeModels

            val sorted = targetModels.sortedWith(
                compareBy<OfficialCatalogModel> { it.agentSortOrder ?: Long.MAX_VALUE }
                    .thenBy { it.catalogModelId }
            )

            return sorted.map { model ->
                val candidateIds = buildList {
                    add(model.catalogModelId)
                    model.runtimeModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                    model.canonicalModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                    model.providerModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                }.map { it.trim() }.distinct()

                ClaudeModelOption(
                    id = model.catalogModelId,
                    displayName = model.displayName.ifBlank { model.catalogModelId },
                    candidateIds = candidateIds.ifEmpty { listOf(model.catalogModelId) }
                )
            }.distinctBy { it.id }
        }

        fun getEndpoints(): List<String> {
            val envUrl = System.getenv("ANTIGRAVITY_CLOUD_CODE_URL")?.trim()?.trimEnd('/')
            val defaultEndpoints = listOf(
                "https://daily-cloudcode-pa.googleapis.com/v1internal:streamGenerateContent",
                "https://cloudcode-pa.googleapis.com/v1internal:streamGenerateContent"
            )
            return if (!envUrl.isNullOrBlank()) {
                listOf("$envUrl/v1internal:streamGenerateContent") + defaultEndpoints.filterNot { it.startsWith(envUrl) }
            } else {
                defaultEndpoints
            }
        }

        private val cachedProjectIds = ConcurrentHashMap<String, String>()
    }

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    private val _progress = MutableStateFlow(ClaudeScreeningProgress())
    val progress: StateFlow<ClaudeScreeningProgress> = _progress.asStateFlow()

    private var screeningJob: Job? = null

    /**
     * 获取当前可用的官方 Claude 族模型列表
     */
    fun getAvailableClaudeModels(): List<ClaudeModelOption> {
        val models = officialModelsFlow.value.ifEmpty {
            if (officialModelsFlow === OfficialCatalogProbe.officialModelsFlow) {
                OfficialCatalogProbe.lastParsedModels
            } else {
                emptyList()
            }
        }
        return extractClaudeModels(models)
    }

    /**
     * 主动通过官方账号请求并同步最新官方 Claude 族模型
     * 若未指定账号且首选账号未返回 Claude 模型，自动轮询本地所有已录入账号以发现 Claude 官方授权
     */
    suspend fun fetchOfficialClaudeModels(account: AccountInfo? = null): Result<List<ClaudeModelOption>> {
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
            val result = OfficialCatalogProbe.fetchOfficialModels(
                account = candidateAccount,
                tokenRefreshCallback = { refreshToken ->
                    googleAuthService.refreshAccessToken(refreshToken).map { it.accessToken }
                }
            )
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

    /**
     * 初始化或重置筛查列表，保留已有人工选择状态
     */
    fun prepareScreening(
        accounts: List<AccountInfo>,
        defaultRounds: Int = 3,
        modelCount: Int = getAvailableClaudeModels().size.coerceAtLeast(1)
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

    fun toggleAccountSelection(accountId: String, isSelected: Boolean) {
        _progress.update { current ->
            val state = current.states[accountId] ?: return@update current
            val updatedStates = current.states + (accountId to state.copy(isSelected = isSelected))
            current.copy(
                totalCount = updatedStates.count { it.value.isSelected },
                states = updatedStates
            )
        }
    }

    fun setAllSelected(selected: Boolean) {
        _progress.update { current ->
            val updatedStates = current.states.mapValues { it.value.copy(isSelected = selected) }
            current.copy(
                totalCount = updatedStates.count { it.value.isSelected },
                states = updatedStates
            )
        }
    }

    /**
     * 开始批量筛查
     */
    fun startScreening(
        scope: CoroutineScope,
        accounts: List<AccountInfo>,
        selectedModels: List<ClaudeModelOption> = getAvailableClaudeModels(),
        rounds: Int = 3,
        concurrency: Int = 2,
        onComplete: ((successCount: Int, failedCount: Int) -> Unit)? = null
    ): Job? {
        if (_progress.value.isRunning) return null
        screeningJob?.cancel()

        val models = selectedModels.ifEmpty { getAvailableClaudeModels() }
        if (models.isEmpty()) {
            AppLog.w(TAG) { "未获取到任何官方 Claude 族模型，无法开始筛查" }
            return null
        }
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

        val job = scope.launch(Dispatchers.IO) {
            try {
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
                                val lastStep = _progress.value.states[acc.id]?.currentAttempt ?: 0

                                // 用户明确规则：第一次就限流即为错误色 (RESTRICTED)，否则为警告色 (RATE_LIMITED)
                                val assignedStatus = if (isRateLimited) {
                                    if (lastStep <= 1) {
                                        ClaudeStatus.RESTRICTED
                                    } else {
                                        ClaudeStatus.RATE_LIMITED
                                    }
                                } else {
                                    ClaudeStatus.RESTRICTED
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
                AppLog.i(TAG) { "Claude 筛查完成：${successfulAccountIds.size} 个账号标记为可用，${failedAccountIds.size} 个账号标记为受限" }

                onComplete?.invoke(successfulAccountIds.size, failedAccountIds.size)
            } finally {
                _progress.update { it.copy(isRunning = false) }
            }
        }
        screeningJob = job
        return job
    }

    fun stopScreening() {
        screeningJob?.cancel()
        screeningJob = null
        _progress.update { curr ->
            val updatedStates = curr.states.mapValues { (_, state) ->
                if (state.status == ClaudeScreeningStatus.TESTING) {
                    state.copy(status = ClaudeScreeningStatus.PENDING, message = "测试已中止")
                } else state
            }
            curr.copy(isRunning = false, states = updatedStates)
        }
    }

    /**
     * 手动将筛查结果应用到账号存储（成功标记为可用，失败标记为受限）
     */
    suspend fun applyScreeningResults(): Result<Int> {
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

    /**
     * 单个账号连续多轮多模型 Claude 发信测试
     * 所有勾选的模型在每一轮中均发信成功且返回有效内容才算通过
     */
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

        // 1. 确保 Token 有效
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

        // 2. 解析 Project ID
        val projectId = resolveProjectId(account, token)

        // 若注入了测试执行器，优先委托给执行器
        val executor = testExecutor
        var currentStep = 0
        var tokenRefreshed = false

        for (model in models) {
            for (round in 1..totalRounds) {
                currentStep++
                val stepMessage = if (models.size > 1) {
                    "正在测试 ${model.displayName} (第 $round/$totalRounds 轮)..."
                } else {
                    "正在进行第 $round/$totalRounds 次发信测试..."
                }
                onProgress(currentStep, totalSteps, stepMessage)

                if (executor != null) {
                    val roundRes = executor.executeRound(account, model, round, totalRounds, token, projectId)
                    if (roundRes.isFailure) {
                        val originalErr = roundRes.exceptionOrNull()
                        return Result.failure(originalErr ?: IllegalStateException("测试失败"))
                    }
                    if (currentStep < totalSteps) {
                        delay(50L)
                    }
                    continue
                }

                val client = AccountHttpClientRegistry.getApiClient(account)
                var roundSuccess = false
                var lastCandidateError: String? = null
                var rateLimitRetryCount = 0
                var failedDueToRateLimit = false

                endpointLoop@ for (endpoint in getEndpoints()) {
                    for (candidateModel in model.candidateIds) {
                        var attemptCount = 0
                        while (attemptCount < 2) {
                            attemptCount++
                            try {
                                val requestPayload = buildJsonObject {
                                    put("project", projectId)
                                    put("model", candidateModel)
                                    putJsonObject("request") {
                                        putJsonArray("contents") {
                                            addJsonObject {
                                                put("role", "user")
                                                putJsonArray("parts") {
                                                    addJsonObject {
                                                        put("text", "ping")
                                                    }
                                                }
                                            }
                                        }
                                        putJsonObject("generationConfig") {
                                            put("candidateCount", 1)
                                            put("maxOutputTokens", 16)
                                        }
                                    }
                                }

                                val response: HttpResponse = client.post(endpoint) {
                                    contentType(ContentType.Application.Json)
                                    header(HttpHeaders.Authorization, "Bearer $token")
                                    header(HttpHeaders.UserAgent, USER_AGENT)
                                    header("X-Goog-Api-Client", CLIENT_HEADER)
                                    setBody(requestPayload.toString())
                                }

                                when (response.status) {
                                    HttpStatusCode.OK -> {
                                        val bodyText = response.bodyAsText()
                                        if (isValidClaudeResponse(bodyText)) {
                                            roundSuccess = true
                                            break@endpointLoop
                                        } else {
                                            lastCandidateError = "响应内容异常"
                                            break
                                        }
                                    }
                                    HttpStatusCode.Forbidden -> {
                                        lastCandidateError = "403 Forbidden: 无 Claude 访问权限"
                                        break@endpointLoop
                                    }
                                    HttpStatusCode.TooManyRequests -> {
                                        if (rateLimitRetryCount < 3) {
                                            rateLimitRetryCount++
                                            val backoffSec = rateLimitRetryCount * 3
                                            onProgress(currentStep, totalSteps,
                                                "遇到 429 限流，${backoffSec}s 后重试 ($rateLimitRetryCount/3)...")
                                            delay(backoffSec * 1000L)
                                            attemptCount-- // 不计入 401 重试次数
                                            continue
                                        }
                                        failedDueToRateLimit = true
                                        lastCandidateError = "429: 触发限流（已重试 3 次仍受限）"
                                        break
                                    }
                                    HttpStatusCode.NotFound -> {
                                        if (lastCandidateError == null || lastCandidateError.startsWith("404")) {
                                            lastCandidateError = "404: 模型未就绪 ($candidateModel)"
                                        }
                                        break
                                    }
                                    HttpStatusCode.Unauthorized -> {
                                        if (!tokenRefreshed && account.tokens.refreshToken.isNotBlank() && attemptCount < 2) {
                                            tokenRefreshed = true
                                            onProgress(currentStep, totalSteps, "遇到 401，正在刷新 Token...")
                                            val latestRefreshToken = accountStore.currentAccounts()
                                                .firstOrNull { it.email == account.email }?.tokens?.refreshToken
                                                ?: account.tokens.refreshToken
                                            val refreshResult = googleAuthService.refreshAccessToken(latestRefreshToken)
                                            if (refreshResult.isSuccess) {
                                                val newTokens = refreshResult.getOrThrow()
                                                token = newTokens.accessToken
                                                accountStore.updateTokens(account.email, newTokens)
                                                continue
                                            }
                                        }
                                        lastCandidateError = "401: Token 失效"
                                        break
                                    }
                                    else -> {
                                        lastCandidateError = "HTTP ${response.status.value}"
                                        break
                                    }
                                }
                            } catch (ce: CancellationException) {
                                throw ce
                            } catch (e: Exception) {
                                lastCandidateError = "网络异常: ${e.message}"
                                break
                            }
                        }
                    }
                }

                if (!roundSuccess) {
                    val detail = lastCandidateError ?: "发信未响应"
                    val msg = "${model.displayName} 第 $round 轮测试失败 ($detail)"
                    return if (failedDueToRateLimit) {
                        Result.failure(RateLimitedException(msg))
                    } else {
                        Result.failure(IllegalStateException(msg))
                    }
                }

                // 轮次间稍微间隔，避免瞬发撞到本地频控
                if (currentStep < totalSteps) {
                    delay(500L)
                }
            }
        }

        return Result.success(Unit)
    }

    internal fun isValidClaudeResponse(bodyText: String): Boolean {
        val trimmed = bodyText.trim()
        if (trimmed.isBlank()) return false
        try {
            val element = json.parseToJsonElement(trimmed)
            if (element is JsonArray) {
                return element.any { hasCandidateContent(it) }
            } else if (element is JsonObject) {
                return hasCandidateContent(element)
            }
        } catch (_: Exception) {
            // SSE 流式协议检查（可能以 data: 前缀单行输出）
            for (line in trimmed.lines()) {
                val clean = line.trim().removePrefix("data:").trim()
                if (clean.isNotBlank() && clean != "[DONE]") {
                    runCatching {
                        val el = json.parseToJsonElement(clean)
                        if (hasCandidateContent(el)) return true
                    }
                }
            }
        }
        return false
    }

    private fun hasCandidateContent(element: JsonElement): Boolean {
        val obj = element as? JsonObject ?: return false
        // 官方 CloudCode 报文外层通常包裹一层 "response"，例如 [{"response": {"candidates": [...]}}]
        val targetObj = (obj["response"] as? JsonObject) ?: obj
        val candidates = targetObj["candidates"]?.jsonArray
        if (candidates != null && candidates.isNotEmpty()) {
            val hasValidCandidate = candidates.any { cand ->
                val candObj = cand as? JsonObject ?: return@any false
                val parts = candObj["content"]?.jsonObject?.get("parts")?.jsonArray
                val hasTextOrThought = parts?.any { p ->
                    val pObj = p as? JsonObject ?: return@any false
                    val text = pObj["text"]?.jsonPrimitive?.contentOrNull
                    val thought = pObj["thought"]?.jsonPrimitive?.contentOrNull
                    !text.isNullOrBlank() || !thought.isNullOrBlank()
                } ?: false
                hasTextOrThought || candObj["finishReason"] != null
            }
            if (hasValidCandidate) return true
        }
        // 兜底：如果 usageMetadata 中包含生成的 candidatesTokenCount，说明模型已成功输出
        val candidatesTokenCount = targetObj["usageMetadata"]
            ?.jsonObject?.get("candidatesTokenCount")?.jsonPrimitive?.contentOrNull?.toIntOrNull()
        return candidatesTokenCount != null && candidatesTokenCount > 0
    }

    private suspend fun resolveProjectId(account: AccountInfo, token: String): String {
        cachedProjectIds[account.email]?.let { return it }
        return try {
            withTimeoutOrNull(3000L) {
                val client = AccountHttpClientRegistry.getApiClient(account)
                for (endpoint in getEndpoints()) {
                    val host = endpoint.substringBefore("/v1internal")
                    try {
                        val response = client.post("$host/v1internal:loadCodeAssist") {
                            header(HttpHeaders.Authorization, "Bearer $token")
                            header(HttpHeaders.UserAgent, USER_AGENT)
                            contentType(ContentType.Application.Json)
                            setBody("""{"metadata":{"ideType":"ANTIGRAVITY"}}""")
                        }
                        if (response.status == HttpStatusCode.OK) {
                            val root = json.parseToJsonElement(response.bodyAsText()) as? JsonObject
                            val p = root?.get("cloudaicompanionProject")?.jsonPrimitive?.contentOrNull
                            if (!p.isNullOrBlank()) {
                                cachedProjectIds[account.email] = p
                                return@withTimeoutOrNull p
                            }
                        }
                    } catch (ce: CancellationException) {
                        throw ce
                    } catch (e: Exception) {
                        AppLog.d(TAG) { "请求 loadCodeAssist 异常: ${e.message}" }
                    }
                }
                null
            } ?: DEFAULT_PROJECT_ID
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            AppLog.d(TAG) { "解析 CloudCode 项目 ID 异常: ${e.message}" }
            DEFAULT_PROJECT_ID
        }
    }
}
