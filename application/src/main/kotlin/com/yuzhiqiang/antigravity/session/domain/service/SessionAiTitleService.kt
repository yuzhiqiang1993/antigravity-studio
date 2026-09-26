package com.yuzhiqiang.antigravity.session.domain.service

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.session.domain.service.title.*
import io.ktor.client.HttpClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File

typealias SessionDbStepReader = com.yuzhiqiang.antigravity.session.domain.service.title.SessionDbStepReader
typealias DefaultSessionDbStepReader = com.yuzhiqiang.antigravity.session.domain.service.title.DefaultSessionDbStepReader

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
        accountClientProvider = com.yuzhiqiang.antigravity.network.AccountHttpClientRegistry::getApiClient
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
        language: AppLanguage = I18nManager.currentLanguage
    ): String = try {
        val isZh = language == AppLanguage.ZH_CN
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
        titleRefiner.localSemanticRefine("", currentTitle, sessionId, planFile, walkthroughFile, taskFile, language == AppLanguage.ZH_CN)
    }

    internal fun parseLlmTitleResponse(bodyText: String, language: AppLanguage = AppLanguage.ZH_CN): String? =
        titleParser.parseLlmTitleResponse(bodyText, language == AppLanguage.ZH_CN)

    internal fun extractConversationContext(
        transcriptFile: File?, taskFile: File?, dbFile: File?, cliHistoryFile: File?,
        sessionId: String, planFile: File? = null, walkthroughFile: File? = null,
        workspaceName: String? = null, language: AppLanguage = AppLanguage.ZH_CN
    ): String = contextExtractor.extractConversationContext(
        transcriptFile, taskFile, dbFile, cliHistoryFile, sessionId, planFile, walkthroughFile, workspaceName, language == AppLanguage.ZH_CN
    )

    fun localSemanticRefine(
        contextText: String, currentTitle: String?, sessionId: String,
        planFile: File? = null, walkthroughFile: File? = null, taskFile: File? = null,
        language: AppLanguage = AppLanguage.ZH_CN
    ): String = titleRefiner.localSemanticRefine(contextText, currentTitle, sessionId, planFile, walkthroughFile, taskFile, language == AppLanguage.ZH_CN)

    internal fun distillVerbObject(rawText: String, isZh: Boolean, contextText: String = ""): String? =
        titleRefiner.distillVerbObject(rawText, isZh, contextText)
}
