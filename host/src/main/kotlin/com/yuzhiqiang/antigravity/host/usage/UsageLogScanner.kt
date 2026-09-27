package com.yuzhiqiang.antigravity.host.usage

import com.yuzhiqiang.antigravity.contracts.port.ScannedUsageTarget
import com.yuzhiqiang.antigravity.contracts.port.UsageParseBatchResult
import com.yuzhiqiang.antigravity.contracts.port.UsageScanSnapshot
import com.yuzhiqiang.antigravity.contracts.port.UsageScannerPort
import com.yuzhiqiang.antigravity.domain.model.usage.ConversationUsageData
import com.yuzhiqiang.antigravity.domain.model.usage.TokenEntry
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.host.session.source.IdeSessionStorageHelper
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import java.io.File
import java.util.concurrent.ConcurrentHashMap

private val USAGE_UUID_REGEX = Regex(
    "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"
)

data class ScannedConversationTarget(
    val conversationId: String,
    val appSource: String,
    val targetFile: File,
    val isDatabase: Boolean,
    /** db、WAL、SHM 和共享日志共同生成的变更签名。 */
    val lastModified: Long,
    /** SQLite 读取失败或 usage 维度不完整时使用的本地 JSONL。 */
    val fallbackTranscriptFile: File? = null
)

private data class ParsedTargetResult(
    val key: String,
    val conversation: ConversationUsageData?,
    val complete: Boolean,
    val retry: Boolean = false
)

/**
 * 本地会话与轨迹日志扫描器，并在 SQLite 不完整时提供可选 LS 回退。
 *
 * 这里不把来源筛选提前到扫描阶段：缓存需要保留所有来源，重新勾选时才能
 * 直接恢复。扫描库存不完整时也会向仓库报告，仓库不能据此删除旧会话。
 */
class UsageLogScanner(
    private val customRootDir: File? = null,
    private val remoteReader: UsageRemoteReader? =
        if (customRootDir == null) LanguageServerUsageReader() else null
) : UsageScannerPort {

    private val cachedTargetsByKey = ConcurrentHashMap<String, ScannedConversationTarget>()

    /** 兼容旧调用方，仅返回当前磁盘上可见的目标。 */
    fun discoverTargets(): List<ScannedConversationTarget> = scanInternalSnapshot().first

    override fun discoverSnapshot(): UsageScanSnapshot {
        val (internalTargets, incompleteSources) = scanInternalSnapshot()
        cachedTargetsByKey.clear()
        internalTargets.forEach {
            cachedTargetsByKey[sourceKey(it.appSource, it.conversationId)] = it
        }
        val scannedTargets = internalTargets.map {
            ScannedUsageTarget(it.conversationId, it.appSource, it.lastModified)
        }.sortedWith(compareBy<ScannedUsageTarget> { it.appSource }.thenBy { it.conversationId })
        return UsageScanSnapshot(
            targets = scannedTargets,
            complete = incompleteSources.isEmpty(),
            incompleteSources = incompleteSources
        )
    }

    private fun scanInternalSnapshot(): Pair<List<ScannedConversationTarget>, Set<String>> {
        val targets = mutableListOf<ScannedConversationTarget>()
        val seenKeys = mutableSetOf<String>()
        val incompleteSources = mutableSetOf<String>()

        val vsCodeSessionMap = if (customRootDir == null) {
            try {
                IdeSessionStorageHelper.loadVsCodeSessionMap()
            } catch (_: Throwable) {
                emptyMap()
            }
        } else {
            emptyMap()
        }

        val roots = if (customRootDir != null) {
            listOf(customRootDir to "ide")
        } else {
            val home = File(System.getProperty("user.home") ?: "")
            listOf(
                File(home, ".gemini/antigravity-ide") to "ide",
                File(home, ".gemini/antigravity") to "standalone",
                File(home, ".gemini/antigravity-cli") to "cli"
            )
        }

        for ((root, appSource) in roots) {
            if (root.exists() && !root.isDirectory) {
                incompleteSources += appSource
                if (appSource == "standalone") incompleteSources += "vscode"
                continue
            }
            val conversationsComplete = scanConversationsDirectory(
                conversationsDir = File(root, "conversations"),
                appSource = appSource,
                out = targets,
                seenKeys = seenKeys,
                vsCodeSessionMap = vsCodeSessionMap
            )
            val brainComplete = scanBrainDirectory(
                brainDir = File(root, "brain"),
                appSource = appSource,
                out = targets,
                seenKeys = seenKeys,
                vsCodeSessionMap = vsCodeSessionMap
            )
            if (!conversationsComplete || !brainComplete) {
                incompleteSources += appSource
                if (appSource == "standalone") incompleteSources += "vscode"
            }
        }

        return targets.sortedWith(compareBy<ScannedConversationTarget> { it.appSource }.thenBy { it.conversationId }) to incompleteSources
    }

    override suspend fun parseConversationResults(
        changedTargets: List<ScannedUsageTarget>,
        cachedByKey: Map<String, ConversationUsageData>
    ): UsageParseBatchResult {
        val internalTargets = changedTargets.mapNotNull {
            cachedTargetsByKey[sourceKey(it.appSource, it.conversationId)]
        }
        return parseConversationResults(internalTargets, cachedByKey)
    }

    /**
     * 解析目标并返回成功/失败集合。
     * 合法的空数据库是 successful；数据库锁定、损坏或 Protobuf 截断是 failed，
     * 这样仓库可以保留旧快照并在下一轮继续重试。
     */
    @JvmName("parseInternalConversationResults")
    suspend fun parseConversationResults(
        targets: List<ScannedConversationTarget>,
        existingConversationsByKey: Map<String, ConversationUsageData> = emptyMap()
    ): UsageParseBatchResult = withContext(Dispatchers.IO) {
        if (targets.isEmpty()) {
            return@withContext UsageParseBatchResult(emptyList(), emptySet(), emptySet())
        }

        val startMs = System.currentTimeMillis()
        AppLog.d("Usage/Scanner") { "开始并发解析目标: 总数=${targets.size}, 分块大小=30" }
        val results = mutableListOf<ParsedTargetResult>()
        for (chunk in targets.chunked(30)) {
            results += coroutineScope {
                chunk.map { target ->
                    val key = sourceKey(target.appSource, target.conversationId)
                    val existing = existingConversationsByKey[key]
                    async { parseTarget(target, existing) }
                }.awaitAll()
            }
        }

        val batchResult = UsageParseBatchResult(
            conversations = results.mapNotNull { it.conversation },
            successfulKeys = results.filter { it.complete }.mapTo(mutableSetOf()) { it.key },
            failedKeys = results.filterNot { it.complete }.mapTo(mutableSetOf()) { it.key },
            retryKeys = results.filter { it.retry }.mapTo(mutableSetOf()) { it.key }
        )
        AppLog.d("Usage/Scanner") { "并发解析完成: 有效会话=${batchResult.conversations.size}, 成功Key=${batchResult.successfulKeys.size}, 失败Key=${batchResult.failedKeys.size}, 待补充Key=${batchResult.retryKeys.size}, 耗时=${System.currentTimeMillis() - startMs}ms" }
        batchResult
    }

    private suspend fun parseTarget(
        target: ScannedConversationTarget,
        existing: ConversationUsageData? = null
    ): ParsedTargetResult {
        val key = sourceKey(target.appSource, target.conversationId)
        return try {
            if (!target.targetFile.exists() || !target.targetFile.isFile) {
                return ParsedTargetResult(key, null, complete = false)
            }

            if (target.isDatabase) {
                val dbResult = SqliteConversationReader.readConversationDb(
                    dbFile = target.targetFile,
                    conversationId = target.conversationId,
                    appSource = target.appSource,
                    lastKnownIdx = existing?.lastKnownIdx ?: -1,
                    existingEntries = existing?.entries ?: emptyList(),
                    existingTitle = existing?.title.orEmpty()
                )
                if (dbResult.complete) {
                    var entries = dbResult.entries
                    val localResponseIds = entries.mapNotNull { it.responseId }.toSet()
                    val missingStepResponseIds = dbResult.stepUsageResponseIds - localResponseIds
                    var retryRemoteSteps = false
                    if ((!dbResult.stepInfoComplete || missingStepResponseIds.isNotEmpty()) && remoteReader != null) {
                        val remoteSteps = remoteReader.readSteps(
                            target.conversationId,
                            target.appSource,
                            missingStepResponseIds
                        )
                        val remoteEntries = remoteSteps?.entries.orEmpty()
                        if (remoteEntries.isNotEmpty()) {
                            entries = UsageExtractor.dedupEntries(entries + remoteEntries)
                        }
                        val mergedResponseIds = entries.mapNotNullTo(mutableSetOf()) { it.responseId }
                        retryRemoteSteps = remoteSteps?.complete != true ||
                                !mergedResponseIds.containsAll(missingStepResponseIds)
                    }
                    if (entries.any { it.missingUsageFields.isNotEmpty() }) {
                        val responseIds = entries.mapNotNull { it.responseId }.toSet()
                        val localEntries = readFallbackTranscript(target)
                            ?.filter { it.responseId != null && it.responseId in responseIds }
                        if (!localEntries.isNullOrEmpty()) {
                            entries = UsageExtractor.dedupEntries(entries + localEntries)
                        }
                    }
                    return ParsedTargetResult(
                        key = key,
                        conversation = ConversationUsageData(
                            conversationId = target.conversationId,
                            title = dbResult.title,
                            appSource = target.appSource,
                            entries = entries,
                            lastKnownIdx = dbResult.maxIdx
                        ),
                        complete = true,
                        retry = retryRemoteSteps
                    )
                }

                val localEntries = readFallbackTranscript(target)
                if (!localEntries.isNullOrEmpty()) {
                    return ParsedTargetResult(
                        key = key,
                        conversation = ConversationUsageData(
                            conversationId = target.conversationId,
                            title = dbResult.title.ifBlank { "会话 ${target.conversationId.take(8)}" },
                            appSource = target.appSource,
                            entries = localEntries,
                            lastKnownIdx = dbResult.maxIdx
                        ),
                        complete = true
                    )
                }

                val remote = remoteReader?.read(target.conversationId, target.appSource)
                if (remote?.complete == true && remote.entries.isNotEmpty()) {
                    return ParsedTargetResult(
                        key = key,
                        conversation = ConversationUsageData(
                            conversationId = target.conversationId,
                            title = "会话 ${target.conversationId.take(8)}",
                            appSource = target.appSource,
                            entries = remote.entries,
                            lastKnownIdx = dbResult.maxIdx
                        ),
                        complete = true
                    )
                }
                return ParsedTargetResult(key, null, complete = false)
            } else {
                if (target.targetFile.length() <= 0L) {
                    return ParsedTargetResult(key, null, complete = false)
                }
                val entries = target.targetFile.useLines { lines ->
                    UsageExtractor.extractFromTranscript(
                        lines = lines,
                        conversationId = target.conversationId,
                        appSource = target.appSource
                    )
                }
                ParsedTargetResult(
                    key = key,
                    conversation = ConversationUsageData(
                        conversationId = target.conversationId,
                        title = "会话 ${target.conversationId.take(8)}",
                        appSource = target.appSource,
                        entries = entries,
                        lastKnownIdx = -1
                    ),
                    complete = true
                )
            }
        } catch (_: Exception) {
            ParsedTargetResult(key, null, complete = false)
        }
    }

    private fun scanConversationsDirectory(
        conversationsDir: File,
        appSource: String,
        out: MutableList<ScannedConversationTarget>,
        seenKeys: MutableSet<String>,
        vsCodeSessionMap: Map<String, String> = emptyMap()
    ): Boolean {
        if (!conversationsDir.exists()) return true
        if (!conversationsDir.isDirectory) return false
        val files = conversationsDir.listFiles() ?: return false

        for (file in files) {
            if (!file.isFile || !file.name.endsWith(".db", ignoreCase = true)) continue
            val id = file.name.substringBeforeLast(".db")
            if (!USAGE_UUID_REGEX.matches(id)) continue

            val resolvedAppSource = resolveEffectiveAppSource(appSource, id, conversationsDir, vsCodeSessionMap)
            val key = sourceKey(resolvedAppSource, id)
            if (!seenKeys.add(key)) continue
            val fallbackTranscript = conversationsDir.parentFile
                ?.let { root -> findTranscriptFile(File(root, "brain/$id")) }
            out += ScannedConversationTarget(
                conversationId = id,
                appSource = resolvedAppSource,
                targetFile = file,
                isDatabase = true,
                lastModified = databaseChangeSignature(file, fallbackTranscript),
                fallbackTranscriptFile = fallbackTranscript
            )
        }
        return true
    }

    private fun scanBrainDirectory(
        brainDir: File,
        appSource: String,
        out: MutableList<ScannedConversationTarget>,
        seenKeys: MutableSet<String>,
        vsCodeSessionMap: Map<String, String> = emptyMap()
    ): Boolean {
        if (!brainDir.exists()) return true
        if (!brainDir.isDirectory) return false
        val children = brainDir.listFiles() ?: return false
        var complete = true

        for (directory in children) {
            if (!directory.isDirectory) continue
            val id = directory.name
            if (!USAGE_UUID_REGEX.matches(id)) continue

            val resolvedAppSource = resolveEffectiveAppSource(appSource, id, brainDir, vsCodeSessionMap)
            val key = sourceKey(resolvedAppSource, id)
            if (seenKeys.contains(key)) continue // .db 是更完整的来源

            val logFile = findTranscriptFile(directory)
            if (logFile == null) {
                val logsDirectory = File(directory, ".system_generated/logs")
                if (logsDirectory.exists() && logsDirectory.isDirectory && logsDirectory.listFiles() == null) {
                    complete = false
                }
                continue
            }
            seenKeys += key
            out += ScannedConversationTarget(
                conversationId = id,
                appSource = resolvedAppSource,
                targetFile = logFile,
                isDatabase = false,
                lastModified = combineFileSignatures(listOf(logFile, directory))
            )
        }
        return complete
    }

    private fun resolveEffectiveAppSource(
        appSource: String,
        conversationId: String,
        directory: File,
        vsCodeSessionMap: Map<String, String>
    ): String {
        if (appSource != "standalone") return appSource
        val cleanId = conversationId.lowercase()
        if (vsCodeSessionMap.containsKey(cleanId)) {
            return "vscode"
        }
        val root = directory.parentFile
        if (root != null) {
            val customMeta = File(root, "brain/$conversationId/custom-meta.json")
            if (customMeta.exists()) {
                try {
                    val text = customMeta.readText()
                    if (text.contains("\"hostClient\": \"VSCODE\"", ignoreCase = true) ||
                        text.contains("\"hostClient\":\"VSCODE\"", ignoreCase = true) ||
                        text.contains("\"hostClient\": \"vscode\"", ignoreCase = true)) {
                        return "vscode"
                    }
                } catch (_: Throwable) {}
            }
        }
        return "standalone"
    }

    private fun readFallbackTranscript(target: ScannedConversationTarget): List<TokenEntry>? {
        val file = target.fallbackTranscriptFile
            ?.takeIf { it.isFile && it.length() > 0L }
            ?: return null
        return file.useLines { lines ->
            UsageExtractor.extractFromTranscript(
                lines = lines,
                conversationId = target.conversationId,
                appSource = target.appSource
            )
        }
    }

    private fun findTranscriptFile(conversationDir: File): File? {
        val logs = listOf(
            File(conversationDir, ".system_generated/logs/transcript.jsonl"),
            File(conversationDir, ".system_generated/logs/transcript_full.jsonl")
        )
        return logs.firstOrNull { it.isFile && it.length() > 0L }
            ?: logs.firstOrNull { it.isFile }
    }

    private fun databaseChangeSignature(database: File, transcript: File?): Long {
        return combineFileSignatures(
            listOfNotNull(
                database,
                File("${database.path}-wal"),
                File("${database.path}-shm"),
                transcript
            )
        )
    }

    private fun combineFileSignatures(files: List<File>): Long {
        return files.fold(17L) { signature, file ->
            val modified = file.takeIf(File::exists)?.lastModified() ?: 0L
            val length = file.takeIf(File::isFile)?.length() ?: 0L
            (signature * 31L + modified) * 31L + length
        }
    }

    private fun sourceKey(source: String, conversationId: String): String = "$source:$conversationId"
}
