package com.yuzhiqiang.antigravity.session.domain.service.title

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import io.ktor.client.HttpClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File

/**
 * 工业级 AI 会话标题智能提炼引擎门面：
 * 组合上下文抽取、云端调用、LLM 响应解析与本地语义兜底等子模块。
 */
class SessionAiTitleService(
    accountStore: AccountPersistence? = null,
    googleAuthService: AccountTokenRefresher? = null,
    configStore: ConfigRepository? = null,
    httpClient: HttpClient = StudioHttpClientFactory.apiClient,
    sessionDbStepReader: SessionDbStepReader = DefaultSessionDbStepReader(),
    private val contextExtractor: ConversationContextExtractor = ConversationContextExtractor(sessionDbStepReader),
    private val titleParser: LlmTitleResponseParser = LlmTitleResponseParser(),
    private val titleRefiner: LocalSemanticTitleRefiner = LocalSemanticTitleRefiner(),
    readExternalAccount: () -> com.yuzhiqiang.antigravity.domain.model.account.AccountInfo? = { null },
    private val cloudClient: CloudCodeAiTitleClient = CloudCodeAiTitleClient(
        accountStore = accountStore,
        tokenRefresher = googleAuthService?.let { svc -> { svc.refreshAccessToken(it) } },
        configStore = configStore,
        httpClient = httpClient,
        responseParser = titleParser,
        readExternalAccount = readExternalAccount,
        accountClientProvider = com.yuzhiqiang.antigravity.data.network.AccountHttpClientRegistry::getApiClient
    )
) {
    suspend fun suggestTitle(
        sessionId: String,
        currentTitle: String?,
        transcriptFile: File?,
        taskFile: File?,
        dbFile: File?,
        cliHistoryFile: File?,
        planFile: File? = null,
        walkthroughFile: File? = null,
        workspaceName: String? = null,
        isZh: Boolean = true
    ): String = try {
        val context = contextExtractor.extractConversationContext(
            transcriptFile, taskFile, dbFile, cliHistoryFile, sessionId,
            planFile, walkthroughFile, workspaceName, isZh
        )
        val llmTitle = if (context.isNotBlank()) withTimeoutOrNull(15_000L) {
            cloudClient.tryGenerateWithLlm(context, currentTitle, isZh)
        } else null

        if (!llmTitle.isNullOrBlank() && !llmTitle.equals(currentTitle?.trim(), ignoreCase = true)) {
            llmTitle
        } else {
            titleRefiner.localSemanticRefine(context, currentTitle, sessionId, planFile, walkthroughFile, taskFile, isZh)
        }
    } catch (ce: CancellationException) {
        throw ce
    } catch (error: Exception) {
        AppLog.w("SessionAiTitleService", error) { "AI 标题提炼异常降级: ${error.message}" }
        titleRefiner.localSemanticRefine("", currentTitle, sessionId, planFile, walkthroughFile, taskFile, isZh)
    }

    fun parseLlmTitleResponse(bodyText: String, isZh: Boolean = true): String? =
        titleParser.parseLlmTitleResponse(bodyText, isZh)

    internal fun extractConversationContext(
        transcriptFile: File?, taskFile: File?, dbFile: File?, cliHistoryFile: File?,
        sessionId: String, planFile: File? = null, walkthroughFile: File? = null,
        workspaceName: String? = null, isZh: Boolean = true
    ): String = contextExtractor.extractConversationContext(
        transcriptFile, taskFile, dbFile, cliHistoryFile, sessionId, planFile, walkthroughFile, workspaceName, isZh
    )

    fun localSemanticRefine(
        contextText: String,
        currentTitle: String?,
        sessionId: String,
        planFile: File? = null,
        walkthroughFile: File? = null,
        taskFile: File? = null,
        isZh: Boolean = true
    ): String = titleRefiner.localSemanticRefine(
        contextText = contextText,
        currentTitle = currentTitle,
        sessionId = sessionId,
        planFile = planFile,
        walkthroughFile = walkthroughFile,
        taskFile = taskFile,
        isZh = isZh
    )
}
