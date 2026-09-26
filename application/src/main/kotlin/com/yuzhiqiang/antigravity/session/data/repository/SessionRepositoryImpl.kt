package com.yuzhiqiang.antigravity.session.data.repository

import com.yuzhiqiang.antigravity.core.concurrency.AppDispatchers
import com.yuzhiqiang.antigravity.session.data.cache.SafeLruDetailCache
import com.yuzhiqiang.antigravity.session.data.source.SessionDataSource
import com.yuzhiqiang.antigravity.session.domain.model.*
import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.withContext
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.session.domain.service.SessionAiTitleService
import java.io.File

/**
 * 会话统一仓储实现类
 */
class SessionRepositoryImpl(
    private val dispatchers: AppDispatchers,
    customUserHome: File? = null,
    accountStore: AccountPersistence? = null,
    googleAuthService: AccountTokenRefresher? = null,
    private val configStore: ConfigRepository? = null,
    readExternalAccount: () -> com.yuzhiqiang.antigravity.domain.model.account.AccountInfo? = { null },
    private val scanSource: (SessionDataSource) -> List<SessionSummary> = SessionDataSource::scanSessions
) : SessionRepository {

    private val aiTitleService = SessionAiTitleService(accountStore, googleAuthService, configStore, readExternalAccount = readExternalAccount)

    private val userHome = customUserHome ?: File(System.getProperty("user.home") ?: "")
    private val osName = System.getProperty("os.name", "").lowercase()

    private val ideStateDbFile: File by lazy {
        when {
            osName.contains("mac") -> File(userHome, "Library/Application Support/Antigravity IDE/User/globalStorage/state.vscdb")
            osName.contains("win") -> {
                val appData = System.getenv("APPDATA") ?: File(userHome, "AppData/Roaming").absolutePath
                File(appData, "Antigravity IDE/User/globalStorage/state.vscdb")
            }
            else -> {
                val configHome = System.getenv("XDG_CONFIG_HOME") ?: File(userHome, ".config").absolutePath
                File(configHome, "Antigravity IDE/User/globalStorage/state.vscdb")
            }
        }
    }

    private val dataSources = listOf(
        SessionDataSource(
            sourceType = SessionSourceType.IDE,
            rootDir = File(userHome, ".gemini/antigravity-ide"),
            stateDbFile = ideStateDbFile
        ),
        SessionDataSource(
            sourceType = SessionSourceType.STANDALONE_APP,
            rootDir = File(userHome, ".gemini/antigravity")
        ),
        SessionDataSource(
            sourceType = SessionSourceType.CLI,
            rootDir = File(userHome, ".gemini/antigravity-cli")
        )
    )

    private fun getDataSourceFor(sourceType: SessionSourceType): SessionDataSource? {
        val targetType = when (sourceType) {
            SessionSourceType.VSCODE,
            @Suppress("DEPRECATION")
            SessionSourceType.VSCODE_EXTENSION -> SessionSourceType.STANDALONE_APP
            else -> sourceType
        }
        return dataSources.find { it.sourceType == targetType }
    }

    private val _sessionsFlow = MutableStateFlow<List<SessionSummary>>(emptyList())
    override val sessionsFlow: Flow<List<SessionSummary>> = _sessionsFlow.asStateFlow()

    private val detailCache = SafeLruDetailCache(maxEntries = 10)
    private val sessionMutex = Mutex()

    private suspend fun <T> withSessionLock(action: suspend () -> T): T = withContext(dispatchers.io) {
        sessionMutex.withLock { action() }
    }

    override suspend fun syncSessions(force: Boolean): Result<Int> = withSessionLock {
        scanSessionsLocked()
    }

    private suspend fun scanSessionsLocked(): Result<Int> {
        return try {
            val allSummaries = mutableListOf<SessionSummary>()
            for (source in dataSources) {
                if (source.isAvailable()) {
                    allSummaries += scanSource(source)
                }
            }

            val sorted = allSummaries.filter { !it.isSubagent }.sortedWith(
                compareByDescending<SessionSummary> { it.isPinned }
                    .thenByDescending { it.updatedAtEpochMillis }
            )

            currentCoroutineContext().ensureActive()
            val oldMap = _sessionsFlow.value.associateBy { it.id }
            for (newSession in sorted) {
                val old = oldMap[newSession.id]
                if (old != null && (old.updatedAtEpochMillis != newSession.updatedAtEpochMillis || old.stepCount != newSession.stepCount)) {
                    detailCache.remove(newSession.id)
                }
            }

            _sessionsFlow.value = sorted
            Result.success(sorted.size)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }

    override suspend fun getAvailableWorkspaces(): List<String> = withContext(dispatchers.default) {
        _sessionsFlow.value
            .flatMap { it.workspacePaths.ifEmpty { listOf(it.workspacePath) } }
            .map { WorkspacePathUtils.sanitizeWorkspacePath(it) }
            .filter { it.isNotBlank() }
            .distinct()
            .sorted()
    }

    override suspend fun getSessionDetail(sessionId: String): Result<SessionDetail> = withSessionLock {
        try {
            val cached = detailCache.get(sessionId)
            if (cached != null) {
                return@withSessionLock Result.success(cached)
            }

            val summary = _sessionsFlow.value.find { it.id == sessionId }
                ?: return@withSessionLock Result.failure(NoSuchElementException("未找到会话 $sessionId"))

            val source = getDataSourceFor(summary.sourceType)
                ?: return@withSessionLock Result.failure(IllegalStateException("未找到数据源 ${summary.sourceType}"))

            val detail = source.loadSessionDetail(summary, limit = 50)
            currentCoroutineContext().ensureActive()
            detailCache.put(sessionId, detail)

            Result.success(detail)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }

    override suspend fun loadMessagesPaged(
        sessionId: String,
        offset: Int,
        limit: Int
    ): Result<List<SessionMessage>> = withContext(dispatchers.io) {
        try {
            val summary = _sessionsFlow.value.find { it.id == sessionId }
                ?: return@withContext Result.failure(NoSuchElementException("未找到会话 $sessionId"))
            val source = getDataSourceFor(summary.sourceType)
                ?: return@withContext Result.failure(IllegalStateException("未找到数据源 ${summary.sourceType}"))

            val pagedMessages = source.loadMessagesPaged(sessionId, offset = offset, limit = limit)
            Result.success(pagedMessages)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }

    override suspend fun searchContent(query: String, limit: Int): Result<List<SearchMatch>> = withContext(dispatchers.default) {
        if (query.isBlank()) return@withContext Result.success(emptyList())
        val trimmed = query.trim().lowercase()
        val matches = mutableListOf<SearchMatch>()

        for (summary in _sessionsFlow.value) {
            if (summary.title.lowercase().contains(trimmed) || summary.workspacePath.lowercase().contains(trimmed)) {
                matches.add(
                    SearchMatch(
                        sessionId = summary.id,
                        sessionTitle = summary.title,
                        matchedStepIndex = 0,
                        role = MessageRole.USER,
                        snippetWithHighlight = summary.title,
                        timestampEpochMillis = summary.updatedAtEpochMillis
                    )
                )
            }
            if (matches.size >= limit) break
        }

        Result.success(matches)
    }

    override suspend fun renameSession(sessionId: String, newTitle: String): Result<Unit> = withSessionLock {
        try {
            val summary = _sessionsFlow.value.find { it.id == sessionId }
                ?: return@withSessionLock Result.failure(NoSuchElementException("未找到会话 $sessionId"))
            val source = getDataSourceFor(summary.sourceType)
                ?: return@withSessionLock Result.failure(IllegalStateException("未找到数据源"))

            val success = source.renameSession(sessionId, newTitle, summary.sourceType)
            if (!success) return@withSessionLock Result.failure(IllegalStateException("修改会话标题失败"))

            _sessionsFlow.update { current ->
                current.map {
                    if (it.id == sessionId) it.copy(title = newTitle) else it
                }
            }
            detailCache.remove(sessionId)
            Result.success(Unit)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }

    override suspend fun moveSessionWorkspace(sessionId: String, newWorkspacePath: String): Result<Unit> = withSessionLock {
        try {
            val summary = _sessionsFlow.value.find { it.id == sessionId }
                ?: return@withSessionLock Result.failure(NoSuchElementException("未找到会话 $sessionId"))
            val source = getDataSourceFor(summary.sourceType)
                ?: return@withSessionLock Result.failure(IllegalStateException("未找到数据源"))

            val clean = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
            if (clean.isBlank()) return@withSessionLock Result.failure(IllegalArgumentException("目标工作区路径不能为空"))

            val success = source.moveSessionWorkspace(sessionId, clean)
            if (!success) return@withSessionLock Result.failure(IllegalStateException("迁移工作区失败"))

            val newName = File(clean).name.ifBlank { clean }
            _sessionsFlow.update { current ->
                current.map {
                    if (it.id == sessionId) {
                        it.copy(
                            workspacePath = clean,
                            workspacePaths = listOf(clean),
                            workspaceName = newName
                        )
                    } else it
                }
            }
            detailCache.remove(sessionId)
            Result.success(Unit)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }

    override suspend fun suggestAiTitle(
        sessionId: String,
        languageCode: String
    ): Result<String> = withContext(dispatchers.io) {
        try {
            val summary = _sessionsFlow.value.find { it.id == sessionId }
                ?: return@withContext Result.failure(NoSuchElementException("未找到会话 $sessionId"))
            val source = getDataSourceFor(summary.sourceType)
                ?: return@withContext Result.failure(IllegalStateException("未找到数据源"))

            val sessionBrainDir = File(source.brainDir, sessionId)
            val transcriptFile = File(sessionBrainDir, ".system_generated/logs/transcript.jsonl")
            val transcriptFullFile = File(sessionBrainDir, ".system_generated/logs/transcript_full.jsonl")
            val targetTranscript = when {
                transcriptFile.exists() && transcriptFile.length() > 0L -> transcriptFile
                transcriptFullFile.exists() && transcriptFullFile.length() > 0L -> transcriptFullFile
                else -> null
            }

            val dbFile = File(source.conversationsDir, "$sessionId.db")
            val suggested = aiTitleService.suggestTitle(
                sessionId = sessionId,
                currentTitle = summary.title,
                transcriptFile = targetTranscript,
                taskFile = if (sessionBrainDir.exists()) File(sessionBrainDir, "task.md") else null,
                planFile = if (sessionBrainDir.exists()) File(sessionBrainDir, "implementation_plan.md") else null,
                walkthroughFile = if (sessionBrainDir.exists()) File(sessionBrainDir, "walkthrough.md") else null,
                dbFile = if (dbFile.exists()) dbFile else null,
                cliHistoryFile = if (summary.sourceType == SessionSourceType.CLI) File(source.rootDir, "history.jsonl") else null,
                workspaceName = summary.workspaceName.takeIf { it.isNotBlank() },
                language = com.yuzhiqiang.antigravity.i18n.AppLanguage.fromCode(languageCode)
            )

            // suggestAiTitle 只负责提炼返回建议标题，严禁在未获用户弹窗确认前直接调用 renameSession 触发物理写盘
            Result.success(suggested)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }

    override suspend fun togglePin(sessionId: String): Result<Unit> = withSessionLock {
        try {
            val summary = _sessionsFlow.value.find { it.id == sessionId }
                ?: return@withSessionLock Result.failure(NoSuchElementException("未找到会话 $sessionId"))
            val source = getDataSourceFor(summary.sourceType)
                ?: return@withSessionLock Result.failure(IllegalStateException("未找到数据源"))

            val success = source.togglePin(sessionId)
            if (!success) return@withSessionLock Result.failure(IllegalStateException("切换置顶失败"))

            _sessionsFlow.update { current ->
                current.map {
                    if (it.id == sessionId) it.copy(isPinned = !it.isPinned) else it
                }.sortedWith(
                    compareByDescending<SessionSummary> { it.isPinned }
                        .thenByDescending { it.updatedAtEpochMillis }
                )
            }
            detailCache.remove(sessionId)
            Result.success(Unit)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }

    override suspend fun deleteSessions(sessionIds: List<String>): Result<List<String>> = withSessionLock {
        val deleted = mutableListOf<String>()
        for (id in sessionIds) {
            val summary = _sessionsFlow.value.find { it.id == id }
            val preferredSource = if (summary != null) getDataSourceFor(summary.sourceType) else null
            val sourcesToTry = if (preferredSource != null) {
                listOf(preferredSource) + dataSources.filter { it != preferredSource }
            } else {
                dataSources
            }
            var anyDeleted = false
            for (source in sourcesToTry) {
                if (source.deleteSession(id)) {
                    anyDeleted = true
                    break
                }
            }
            if (anyDeleted) {
                deleted.add(id)
                detailCache.remove(id)
            }
        }
        _sessionsFlow.update { current ->
            current.filterNot { it.id in deleted }
        }
        Result.success(deleted)
    }

    override suspend fun fixBrokenSessions(): Result<Int> = withSessionLock {
        try {
            val abnormalSessions = _sessionsFlow.value.filter { it.isAbnormal }
            if (abnormalSessions.isEmpty()) {
                scanSessionsLocked().getOrThrow()
                return@withSessionLock Result.success(0)
            }

            var repairedCount = 0
            for (session in abnormalSessions) {
                val preferredSource = getDataSourceFor(session.sourceType)
                val sourcesToTry = if (preferredSource != null) {
                    listOf(preferredSource) + dataSources.filter { it != preferredSource }
                } else {
                    dataSources
                }
                var anyDeleted = false
                for (source in sourcesToTry) {
                    if (source.deleteSession(session.id)) {
                        anyDeleted = true
                        break
                    }
                }
                if (anyDeleted) {
                    detailCache.remove(session.id)
                    repairedCount++
                }
            }

            scanSessionsLocked().getOrThrow()
            Result.success(repairedCount)
        } catch (ce: kotlinx.coroutines.CancellationException) {
            throw ce
        } catch (e: Throwable) {
            Result.failure(e)
        }
    }
}
