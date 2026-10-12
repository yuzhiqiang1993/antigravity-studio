package com.yuzhiqiang.antigravity.data.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import io.ktor.client.HttpClient
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import io.ktor.http.isSuccess
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.*
import java.time.Instant

/**
 * 账号配额抓取服务 (1:1 深度对齐 Cockpit 插件 QuotaApiService & quotaSummary 规范)：
 * 1. 支持通过 loadCodeAssist 精确解析项目 ID、订阅层级 (Paid/Current/User Tier) 及 Google One AI 积分；
 * 2. 通过 retrieveUserQuotaSummary 并传入 {"project": projectId} 完整拉取双模型 (Claude/Gemini) 5小时与周额度；
 * 3. 支持官方模型族鲁棒分类 (Claude / Gemini / 3P / Anthropic / GPT) 与窗口顺序归一化；
 * 4. 具备 Token 401 自动检测与重试容错机制。
 */
import com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier
import com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory

class QuotaFetchService(
    private val tokenRefreshCallback: (suspend (refreshToken: String) -> Result<String>)? = null,
    private val httpClient: HttpClient = StudioHttpClientFactory.apiClient,
    private val claudeStatusUpdateCallback: (suspend (accountId: String, status: ModelAvailabilityStatus) -> Unit)? = null
) : com.yuzhiqiang.antigravity.contracts.port.AccountQuotaSource {

    companion object {
        private val CLOUD_CODE_HOSTS = listOf(
            "https://daily-cloudcode-pa.googleapis.com"
        )
        private const val DEFAULT_PROJECT_ID = "cloudaicompanion-enterprise"
        private const val USER_AGENT = "Antigravity/4.1.29 Chrome/132.0.6834.160 Electron/39.2.3"
    }

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    private val prettyJson = Json {
        prettyPrint = true
        isLenient = true
        ignoreUnknownKeys = true
    }

    /**
     * 直接通过官方 REST API 拉取账号实时配额与订阅层级数据
     */
    override suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot> = withContext(Dispatchers.IO) {
        fetchRemoteAccountQuota(activeAccount)
    }

    override suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot> = withContext(Dispatchers.IO) {
        if (account.tokens.accessToken.isBlank() && account.tokens.refreshToken.isBlank()) {
            return@withContext Result.failure(IllegalStateException("账号暂无可用凭据"))
        }

        var currentToken = account.tokens.accessToken
        var attemptedRefresh = false

        // 预检：如果 token 为空或即将过期（1分钟内），直接预先通过 refreshToken 刷新出最新 accessToken
        val nowSec = System.currentTimeMillis() / 1000L
        val isExpired = account.tokens.expiryTimestamp <= (nowSec + 60L)

        if ((currentToken.isBlank() || isExpired) && account.tokens.refreshToken.isNotBlank() && tokenRefreshCallback != null) {
            attemptedRefresh = true
            val refreshResult = tokenRefreshCallback.invoke(account.tokens.refreshToken)
            if (refreshResult.isSuccess) {
                currentToken = refreshResult.getOrThrow()
            }
        }

        if (currentToken.isBlank()) {
            return@withContext Result.failure(IllegalStateException("无法获取有效的 Access Token"))
        }

        while (true) {
            val result = executeQuotaFetch(account, currentToken)
            if (result.isSuccess) {
                return@withContext result
            }

            val error = result.exceptionOrNull()
            val isUnauthorized = error?.message?.contains("401") == true ||
                    error?.message?.contains("UNAUTHENTICATED", ignoreCase = true) == true

            // 如果遇到 401 且尚未重试过，尝试换取新的 access token 并重试
            if (isUnauthorized && !attemptedRefresh && tokenRefreshCallback != null && account.tokens.refreshToken.isNotBlank()) {
                attemptedRefresh = true
                val refreshResult = tokenRefreshCallback.invoke(account.tokens.refreshToken)
                if (refreshResult.isSuccess) {
                    currentToken = refreshResult.getOrThrow()
                    continue
                }
            }

            return@withContext result
        }
        @Suppress("UNREACHABLE_CODE")
        Result.failure(IllegalStateException("Unreachable"))
    }


    private suspend fun executeQuotaFetch(account: AccountInfo, token: String): Result<AccountQuotaSnapshot> {
        if (token.isBlank()) {
            return Result.failure(IllegalStateException("缺少有效的 Access Token"))
        }
        var lastError: Exception? = null

        // 1. 尝试调用 loadCodeAssist 获取项目 ID、订阅层级及 Google One AI 积分
        var projectId = DEFAULT_PROJECT_ID
        var tierName: String? = null
        var isPro = false
        var detectedTier: com.yuzhiqiang.antigravity.domain.model.account.AccountTier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE
        var aiCredits: Double? = null

        val client = if (account.proxyConfig?.isValid() == true) {
            com.yuzhiqiang.antigravity.data.network.AccountHttpClientRegistry.getApiClient(account)
        } else {
            httpClient
        }

        for (host in CLOUD_CODE_HOSTS) {
            try {
                val url = "$host/v1internal:loadCodeAssist"
                val response: HttpResponse = client.post(url) {
                    header(HttpHeaders.Authorization, "Bearer $token")
                    header(HttpHeaders.UserAgent, USER_AGENT)
                    contentType(ContentType.Application.Json)
                    setBody("""{"metadata":{"ideType":"ANTIGRAVITY"}}""")
                }

                if (response.status == HttpStatusCode.Unauthorized) {
                    return Result.failure(IllegalStateException("HTTP 401 Unauthorized: Access Token 已失效"))
                }

                if (response.status == HttpStatusCode.Forbidden) {
                    val responseText = response.bodyAsText()
                    if (isGoogleValidationChallenge(responseText)) {
                        val rawErrorResponse = formatRawErrorResponse(responseText)
                        return Result.success(
                            AccountQuotaSnapshot(
                                accountId = account.id,
                                email = account.email,
                                fetchedAt = System.currentTimeMillis(),
                                tierName = tierName,
                                tier = detectedTier,
                                isPro = isPro,
                                aiCredits = aiCredits,
                                models = emptyList(),
                                groups = emptyList(),
                                isForbidden = true,
                                isError = false,
                                errorMessage = rawErrorResponse
                            )
                        )
                    } else {
                        lastError = IllegalStateException("HTTP 403 Forbidden: 非官方风控响应或代理网关拦截: ${responseText.take(200)}")
                        continue
                    }
                }

                if (!response.status.isSuccess()) {
                    lastError = IllegalStateException("loadCodeAssist HTTP ${response.status.value}: ${response.status.description}")
                    continue
                }

                val responseText = response.bodyAsText()
                val root = json.parseToJsonElement(responseText) as? JsonObject
                if (root != null) {
                    // 解析项目 ID
                    root["cloudaicompanionProject"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }?.let {
                        projectId = it
                    }

                    val paidTier = root["paidTier"] as? JsonObject
                    val currentTier = root["currentTier"] as? JsonObject
                    val userTier = root["userTier"] as? JsonObject

                    val combinedTierText = "${paidTier?.get("id")?.jsonPrimitive?.contentOrNull.orEmpty()} " +
                            "${paidTier?.get("name")?.jsonPrimitive?.contentOrNull.orEmpty()} " +
                            "${currentTier?.get("id")?.jsonPrimitive?.contentOrNull.orEmpty()} " +
                            "${currentTier?.get("name")?.jsonPrimitive?.contentOrNull.orEmpty()} " +
                            "${userTier?.get("id")?.jsonPrimitive?.contentOrNull.orEmpty()} " +
                            "${userTier?.get("name")?.jsonPrimitive?.contentOrNull.orEmpty()}"

                    detectedTier = when {
                        combinedTierText.contains("ultra", ignoreCase = true) -> com.yuzhiqiang.antigravity.domain.model.account.AccountTier.ULTRA
                        combinedTierText.contains("enterprise", ignoreCase = true) -> com.yuzhiqiang.antigravity.domain.model.account.AccountTier.ENTERPRISE
                        combinedTierText.contains("pro", ignoreCase = true) ||
                                combinedTierText.contains("premium", ignoreCase = true) ||
                                (paidTier != null && paidTier.isNotEmpty()) -> com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO
                        else -> com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE
                    }

                    isPro = detectedTier != com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE
                    tierName = when (detectedTier) {
                        com.yuzhiqiang.antigravity.domain.model.account.AccountTier.ULTRA -> "Google AI Ultra"
                        com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO -> "Google AI Pro"
                        com.yuzhiqiang.antigravity.domain.model.account.AccountTier.ENTERPRISE -> "Enterprise"
                        com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE -> "FREE"
                    }




                    // 解析 Google One AI 积分 (aiCredits)
                    val rawCredits = userTier?.get("availableCredits") as? JsonArray
                        ?: paidTier?.get("availableCredits") as? JsonArray
                        ?: currentTier?.get("availableCredits") as? JsonArray
                        ?: root["availableCredits"] as? JsonArray

                    if (rawCredits != null) {
                        for (creditElem in rawCredits) {
                            val creditObj = creditElem as? JsonObject ?: continue
                            val creditType = creditObj["creditType"]?.jsonPrimitive?.contentOrNull
                            if (creditType == "GOOGLE_ONE_AI" || creditType == "FREE_TIER") {
                                val amountStr = creditObj["creditAmount"]?.jsonPrimitive?.contentOrNull
                                val parsed = amountStr?.toDoubleOrNull()
                                if (parsed != null) {
                                    aiCredits = parsed
                                    break
                                }
                            }
                        }
                    }

                    break
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                lastError = e
            }
        }

        // 2. 尝试调用 retrieveUserQuotaSummary 并传入精准的 {"project": "$projectId"}
        val quotaGroups = mutableListOf<QuotaGroup>()
        for (host in CLOUD_CODE_HOSTS) {
            try {
                val url = "$host/v1internal:retrieveUserQuotaSummary"
                val response: HttpResponse = client.post(url) {
                    header(HttpHeaders.Authorization, "Bearer $token")
                    header(HttpHeaders.UserAgent, USER_AGENT)
                    contentType(ContentType.Application.Json)
                    setBody("""{"project":"$projectId"}""")
                }

                if (response.status == HttpStatusCode.Unauthorized) {
                    return Result.failure(IllegalStateException("HTTP 401 Unauthorized: Access Token 已失效"))
                }

                if (response.status == HttpStatusCode.Forbidden) {
                    val responseText = response.bodyAsText()
                    if (isGoogleValidationChallenge(responseText)) {
                        val rawErrorResponse = formatRawErrorResponse(responseText)
                        // 403 Forbidden 权限不足/需安全验证，返回待验证标记与详细原始错误响应体
                        return Result.success(
                            AccountQuotaSnapshot(
                                accountId = account.id,
                                email = account.email,
                                fetchedAt = System.currentTimeMillis(),
                                tierName = tierName,
                                tier = detectedTier,
                                isPro = isPro,
                                aiCredits = aiCredits,
                                models = emptyList(),
                                groups = emptyList(),
                                isForbidden = true,
                                isError = false,
                                errorMessage = rawErrorResponse
                            )
                        )
                    } else {
                        // 代理/网关拦截或 daily host 403，记录异常并继续尝试下一个 host (如 cloudcode-pa)
                        lastError = IllegalStateException("retrieveUserQuotaSummary HTTP 403 Forbidden: 非官方风控响应或代理网关拦截: ${responseText.take(200)}")
                        continue
                    }
                }

                if (!response.status.isSuccess()) {
                    lastError = IllegalStateException("retrieveUserQuotaSummary HTTP ${response.status.value}: ${response.status.description}")
                    continue
                }

                val responseText = response.bodyAsText()
                val parsedGroups = parseQuotaSummaryGroups(responseText)
                if (parsedGroups.isNotEmpty()) {
                    quotaGroups.addAll(parsedGroups)
                    break
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                lastError = e
            }
        }

        // 3. 尝试调用 fetchAvailableModels 获取具体模型池列表
        val modelQuotas = mutableListOf<ModelQuotaInfo>()
        var hasClaudeExpiringNotice = false
        for (host in CLOUD_CODE_HOSTS) {
            try {
                val url = "$host/v1internal:fetchAvailableModels"
                val response: HttpResponse = client.post(url) {
                    header(HttpHeaders.Authorization, "Bearer $token")
                    header(HttpHeaders.UserAgent, USER_AGENT)
                    contentType(ContentType.Application.Json)
                    setBody("""{"project":"$projectId"}""")
                }

                if (response.status == HttpStatusCode.Unauthorized) {
                    return Result.failure(IllegalStateException("HTTP 401 Unauthorized: Access Token 已失效"))
                }

                if (response.status == HttpStatusCode.Forbidden) {
                    val responseText = response.bodyAsText()
                    // 局部非核心端点 403 隔离：若阶段 2 已成功拉取到配额组 (quotaGroups.isNotEmpty())，
                    // 细分模型池拉取失败绝不把整个快照标记为 isForbidden = true！
                    if (quotaGroups.isEmpty() && isGoogleValidationChallenge(responseText)) {
                        val rawErrorResponse = formatRawErrorResponse(responseText)
                        return Result.success(
                            AccountQuotaSnapshot(
                                accountId = account.id,
                                email = account.email,
                                fetchedAt = System.currentTimeMillis(),
                                tierName = tierName,
                                tier = detectedTier,
                                isPro = isPro,
                                proChannelTier = AccountProChannelTier.FREE,
                                aiCredits = aiCredits,
                                models = emptyList(),
                                groups = emptyList(),
                                isForbidden = true,
                                isError = false,
                                errorMessage = rawErrorResponse
                            )
                        )
                    } else {
                        // 细分模型池拉取失败属于非核心衰减或代理拦截，记录警告并继续尝试下一个 host
                        lastError = IllegalStateException("fetchAvailableModels HTTP 403 Forbidden: 非官方风控或局部模型限制: ${responseText.take(200)}")
                        continue
                    }
                }

                if (!response.status.isSuccess()) {
                    lastError = IllegalStateException("fetchAvailableModels HTTP ${response.status.value}: ${response.status.description}")
                    continue
                }

                val responseText = response.bodyAsText()
                if (hasClaudeExpiringNotice(responseText)) {
                    hasClaudeExpiringNotice = true
                }
                val models = parseModelsFromCatalogJson(responseText)
                if (models.isNotEmpty()) {
                    modelQuotas.addAll(models)
                    break
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                lastError = e
            }
        }

        if (modelQuotas.isEmpty() && quotaGroups.isEmpty()) {
            return Result.failure(lastError ?: IllegalStateException("未能从 Google 官方端点解析到有效配额数据"))
        }

        val hasClaudeGroup = quotaGroups.any { it.family.equals("claude", ignoreCase = true) }
        val hasClaudeModel = modelQuotas.any { it.family.equals("claude", ignoreCase = true) }
        val hasQuotaGroups = quotaGroups.isNotEmpty()
        val hasClaudeAccess = if (hasQuotaGroups) hasClaudeGroup else (hasClaudeGroup || hasClaudeModel)

        val proChannelTier = resolveProChannelTier(
            isPro = isPro,
            hasClaudeGroup = hasClaudeGroup,
            hasClaudeModel = hasClaudeModel,
            hasExpiringNotice = hasClaudeExpiringNotice,
            hasQuotaGroups = hasQuotaGroups
        )

        if (isPro) {
            try {
                if (!hasClaudeAccess && account.claudeStatus != ModelAvailabilityStatus.RESTRICTED) {
                    claudeStatusUpdateCallback?.invoke(account.id, ModelAvailabilityStatus.RESTRICTED)
                } else if (hasClaudeAccess && account.claudeStatus == ModelAvailabilityStatus.RESTRICTED) {
                    claudeStatusUpdateCallback?.invoke(account.id, ModelAvailabilityStatus.AVAILABLE)
                }
            } catch (_: Exception) {
            }
        }

        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            fetchedAt = System.currentTimeMillis(),
            tierName = tierName,
            tier = detectedTier,
            isPro = isPro,
            proChannelTier = proChannelTier,
            aiCredits = aiCredits,
            models = modelQuotas,
            groups = quotaGroups,
            isForbidden = false,
            isError = false
        )

        return Result.success(snapshot)
    }

    /**
     * 根据会员状态与 Claude 模型及配额情况综合判定 Pro 细分渠道
     *
     * 判定逻辑严格对齐规范决策树：
     * 1. 非 Pro 账号直接判定为 FREE；
     * 2. 当存在配额汇总分组时，retrieveUserQuotaSummary 下是否存在 Claude / 3P 分组是最高权威判定依据；
     *    若不存在 Claude 分组，即判定为 PROMO_GEMINI_ONLY（Jio / 促销受限号）；
     * 3. 当配额汇总分组为空时（如离线单测或仅有模型池目录场景），回退至通过模型池中是否存在 Claude 模型判定；
     * 4. 在具备 Claude 权限的前提下，若 Claude 模型上携带退场退订告警，判定为 PROMO_EXPIRING，否则为 COMMERCIAL_PAID。
     */
    fun resolveProChannelTier(
        isPro: Boolean,
        hasClaudeGroup: Boolean,
        hasClaudeModel: Boolean,
        hasExpiringNotice: Boolean,
        hasQuotaGroups: Boolean = true
    ): AccountProChannelTier {
        if (!isPro) return AccountProChannelTier.FREE

        val hasClaude = if (hasQuotaGroups) {
            hasClaudeGroup
        } else {
            hasClaudeGroup || hasClaudeModel
        }

        return when {
            !hasClaude -> AccountProChannelTier.PROMO_GEMINI_ONLY
            hasExpiringNotice -> AccountProChannelTier.PROMO_EXPIRING
            else -> AccountProChannelTier.COMMERCIAL_PAID
        }
    }

    /**
     * 检查模型目录中 Claude 模型是否携带 2026-11-02 退场退订告警
     */
    fun hasClaudeExpiringNotice(rawCatalogJson: String): Boolean {
        return try {
            val root = json.parseToJsonElement(rawCatalogJson) as? JsonObject ?: return false
            val responseObj = root["response"] as? JsonObject ?: root
            val modelsObj = responseObj["models"] as? JsonObject ?: return false

            modelsObj.any { (key, value) ->
                val item = value as? JsonObject ?: return@any false
                val is3pModel = key.contains("claude", ignoreCase = true) ||
                        item["apiProvider"]?.jsonPrimitive?.contentOrNull?.contains("ANTHROPIC", ignoreCase = true) == true ||
                        item["modelProvider"]?.jsonPrimitive?.contentOrNull?.contains("ANTHROPIC", ignoreCase = true) == true
                if (!is3pModel) return@any false

                val tagDesc = item["tagDescription"]?.jsonPrimitive?.contentOrNull.orEmpty()
                val tagTitle = item["tagTitle"]?.jsonPrimitive?.contentOrNull.orEmpty()
                val combinedTag = "$tagTitle $tagDesc"
                combinedTag.contains("November 2, 2026", ignoreCase = true) ||
                        combinedTag.contains("will no longer be available", ignoreCase = true)
            }
        } catch (_: Exception) {
            false
        }
    }

    /**
     * 从官方 GetAvailableModels JSON 报文中解析模型配额
     */
    fun parseQuotaFromOfficialCatalogJson(account: AccountInfo, rawJson: String): AccountQuotaSnapshot {
        val models = parseModelsFromCatalogJson(rawJson)
        val groups = parseQuotaSummaryGroups(rawJson)
        val hasExpiringNotice = hasClaudeExpiringNotice(rawJson)
        val hasClaudeGroup = groups.any { it.family.equals("claude", ignoreCase = true) }
        val hasClaudeModel = models.any { it.family.equals("claude", ignoreCase = true) }
        val isPro = account.profile.tier.name == "PRO" || account.profile.tier == com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO

        val hasQuotaGroups = groups.isNotEmpty()
        val proChannelTier = resolveProChannelTier(
            isPro = isPro,
            hasClaudeGroup = hasClaudeGroup,
            hasClaudeModel = hasClaudeModel,
            hasExpiringNotice = hasExpiringNotice,
            hasQuotaGroups = hasQuotaGroups
        )

        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            fetchedAt = System.currentTimeMillis(),
            tierName = if (isPro) "Google AI Pro" else "FREE",
            tier = if (isPro) com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO else com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE,
            isPro = isPro,
            proChannelTier = proChannelTier,
            models = models,
            groups = groups
        )
    }

    private fun parseModelsFromCatalogJson(rawJson: String): List<ModelQuotaInfo> {
        val list = mutableListOf<ModelQuotaInfo>()
        try {
            val root = json.parseToJsonElement(rawJson) as? JsonObject ?: return emptyList()
            val responseObj = root["response"] as? JsonObject ?: root
            val modelsObj = responseObj["models"] as? JsonObject ?: return emptyList()

            for ((modelKey, modelVal) in modelsObj) {
                val item = modelVal as? JsonObject ?: continue
                val displayName = item["displayName"]?.jsonPrimitive?.contentOrNull
                    ?: item["label"]?.jsonPrimitive?.contentOrNull
                    ?: modelKey

                val quotaInfo = item["quotaInfo"] as? JsonObject
                val remainingFraction = quotaInfo?.get("remainingFraction")?.jsonPrimitive?.doubleOrNull
                    ?: quotaInfo?.get("remaining_fraction")?.jsonPrimitive?.doubleOrNull
                    ?: 1.0

                val resetTimeIso = quotaInfo?.get("resetTime")?.jsonPrimitive?.contentOrNull
                    ?: quotaInfo?.get("reset_time")?.jsonPrimitive?.contentOrNull

                val resetEpochSeconds = resetTimeIso?.let { parseIsoToEpochSeconds(it) }

                val keyLower = modelKey.lowercase()
                val family = when {
                    keyLower.contains("claude") || keyLower.contains("anthropic") || keyLower.contains("3p") -> "claude"
                    keyLower.contains("gemini") -> "gemini"
                    keyLower.contains("gpt") -> "gpt"
                    else -> "other"
                }

                val window = if (resetEpochSeconds != null) {
                    val nowSec = System.currentTimeMillis() / 1000L
                    val secondsToReset = resetEpochSeconds - nowSec
                    if (secondsToReset > 6 * 3600) QuotaWindow.WEEKLY else QuotaWindow.FIVE_HOUR
                } else {
                    QuotaWindow.FIVE_HOUR
                }

                list.add(
                    ModelQuotaInfo(
                        id = modelKey,
                        displayName = displayName,
                        family = family,
                        window = window,
                        remainingFraction = remainingFraction.coerceIn(0.0, 1.0),
                        resetTimeIso = resetTimeIso,
                        resetTimeEpochSeconds = resetEpochSeconds,
                        isExhausted = remainingFraction <= 0.0
                    )
                )
            }
        } catch (_: Exception) {
        }
        return list
    }

    /**
     * 1:1 对齐插件 normalizeQuotaSummaryResponse 算法
     */
    private fun parseQuotaSummaryGroups(rawJson: String): List<QuotaGroup> {
        val result = mutableListOf<QuotaGroup>()
        try {
            val root = json.parseToJsonElement(rawJson) as? JsonObject ?: return emptyList()
            val payload = root["response"] as? JsonObject ?: root
            val groupsArray = payload["groups"] as? JsonArray ?: return emptyList()

            for (groupElem in groupsArray) {
                val groupObj = groupElem as? JsonObject ?: continue
                val rawDisplayName = groupObj["displayName"]?.jsonPrimitive?.contentOrNull ?: ""
                val rawDescription = groupObj["description"]?.jsonPrimitive?.contentOrNull ?: ""

                // 鲁棒的模型族分类检测 (融合 displayName, description 与 bucketId)
                val bucketsArray = groupObj["buckets"] as? JsonArray ?: continue
                val bucketIdsText = bucketsArray.joinToString(" ") { b ->
                    val bObj = b as? JsonObject
                    bObj?.get("bucketId")?.jsonPrimitive?.contentOrNull
                        ?: bObj?.get("bucket_id")?.jsonPrimitive?.contentOrNull
                        ?: ""
                }

                val fullKey = "$rawDisplayName $rawDescription $bucketIdsText".lowercase()
                val family = when {
                    fullKey.contains("gemini") -> "gemini"
                    fullKey.contains("claude") || fullKey.contains("anthropic") || fullKey.contains("gpt") || fullKey.contains("3p") -> "claude"
                    else -> continue
                }
                val label = if (family == "claude") "Claude" else "Gemini"

                val buckets = mutableListOf<ModelQuotaInfo>()

                for (bucketElem in bucketsArray) {
                    val bucketObj = bucketElem as? JsonObject ?: continue
                    val windowRaw = bucketObj["window"]?.jsonPrimitive?.contentOrNull?.lowercase() ?: ""
                    val bucketId = bucketObj["bucketId"]?.jsonPrimitive?.contentOrNull
                        ?: bucketObj["bucket_id"]?.jsonPrimitive?.contentOrNull
                        ?: ""
                    val bucketKey = "$windowRaw $bucketId".lowercase()

                    val window = when {
                        bucketKey.contains("weekly") -> QuotaWindow.WEEKLY
                        bucketKey.contains("5h") || bucketKey.contains("fivehour") -> QuotaWindow.FIVE_HOUR
                        else -> QuotaWindow.FIVE_HOUR
                    }

                    val remainingFraction = bucketObj["remainingFraction"]?.jsonPrimitive?.doubleOrNull
                        ?: bucketObj["remaining_fraction"]?.jsonPrimitive?.doubleOrNull
                        ?: 1.0

                    val resetTimeIso = bucketObj["resetTime"]?.jsonPrimitive?.contentOrNull
                        ?: bucketObj["reset_time"]?.jsonPrimitive?.contentOrNull
                    val resetEpochSeconds = resetTimeIso?.let { parseIsoToEpochSeconds(it) }

                    buckets.add(
                        ModelQuotaInfo(
                            id = "$family-${window.name.lowercase()}",
                            displayName = if (window == QuotaWindow.FIVE_HOUR) "五小时额度" else "周额度",
                            family = family,
                            window = window,
                            remainingFraction = remainingFraction.coerceIn(0.0, 1.0),
                            resetTimeIso = resetTimeIso,
                            resetTimeEpochSeconds = resetEpochSeconds,
                            isExhausted = remainingFraction <= 0.0
                        )
                    )
                }

                // 严格排序：5小时额度在前 (0)，周额度在后 (1)
                buckets.sortBy { if (it.window == QuotaWindow.FIVE_HOUR) 0 else 1 }

                if (buckets.isNotEmpty()) {
                    result.add(
                        QuotaGroup(
                            family = family,
                            label = label,
                            displayName = rawDisplayName.takeIf { it.isNotBlank() } ?: "$label 模型",
                            buckets = buckets
                        )
                    )
                }
            }
        } catch (_: Exception) {
        }
        // 严格排序模型族：Gemini 模型族置顶 (0)，Claude 模型族在后 (1)
        result.sortBy { if (it.family == "gemini") 0 else 1 }
        return result
    }

    private fun parseIsoToEpochSeconds(isoString: String): Long? {
        return try {
            Instant.parse(isoString.trim()).epochSecond
        } catch (_: Exception) {
            null
        }
    }

    internal fun formatRawErrorResponse(responseText: String): String {
        val trimmed = responseText.trim()
        if (trimmed.isEmpty()) return "HTTP 403 Forbidden"
        return try {
            val element = json.parseToJsonElement(trimmed)
            prettyJson.encodeToString(JsonElement.serializer(), element)
        } catch (_: Exception) {
            trimmed
        }
    }

    /**
     * 校验 403 响应是否属于真正的 Google 官方安全验证/风控拦截挑战 (Semantic Guard)
     */
    internal fun isGoogleValidationChallenge(responseText: String): Boolean {
        val text = responseText.trim()
        if (text.isEmpty()) return false
        // Google RPC 异常必须是 JSON 对象格式，排除纯文本与反向代理网关报错
        if (!text.startsWith("{") || !text.endsWith("}")) return false
        // 排除代理/WAF返回的 HTML 页面
        if (text.contains("<html", ignoreCase = true) || text.contains("<!doctype", ignoreCase = true)) {
            return false
        }
        // 1. Google 官方风控原因码
        if (text.contains("VALIDATION_REQUIRED", ignoreCase = true)) {
            return true
        }
        // 2. Google 官方安全验证引导 URL
        val hasValidationUrlKey = text.contains("validation_url", ignoreCase = true)
        val hasGoogleAccountsUrl = text.contains("accounts.google.com", ignoreCase = true) &&
                (text.contains("signin", ignoreCase = true) ||
                 text.contains("challenge", ignoreCase = true) ||
                 text.contains("continue", ignoreCase = true) ||
                 text.contains("ServiceLogin", ignoreCase = true))
        return hasValidationUrlKey || hasGoogleAccountsUrl
    }
}
