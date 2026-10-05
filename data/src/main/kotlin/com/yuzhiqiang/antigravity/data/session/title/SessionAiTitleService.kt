package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.network.StudioHttpClientFactory
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import io.ktor.client.HttpClient
import java.io.File

/**
 * AI 会话标题生成门面：
 * 组合上下文抽取与云端调用；保留本地辅助入口供兼容调用。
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
    // 每次调用独立持有网络请求，取消及模型、文件、拒绝列表的变化自然隔离。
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
        isZh: Boolean = true,
        rejectedTitles: List<String> = emptyList()
    ): List<String> {
        val context = contextExtractor.extractConversationContext(
            transcriptFile, taskFile, dbFile, cliHistoryFile, sessionId,
            planFile, walkthroughFile, workspaceName, isZh
        )
        check(context.isNotBlank()) { "没有可用于生成标题的会话内容" }
        return cloudClient.tryGenerateWithLlm(context, currentTitle, isZh, rejectedTitles)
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
