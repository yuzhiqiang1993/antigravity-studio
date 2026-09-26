package com.yuzhiqiang.antigravity.session.data.source

import com.yuzhiqiang.antigravity.session.domain.model.WorkspacePathUtils
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.*
import java.io.File

data class CliConversationHistory(
    val id: String,
    val title: String,
    val workspacePath: String,
    val stepCount: Int,
    val timestampMillis: Long
)

/**
 * 读取 ~/.gemini/antigravity-cli/history.jsonl 中的 CLI 交互历史
 */
object CliHistoryReader {

    fun readHistory(historyFile: File): Map<String, CliConversationHistory> {
        if (!historyFile.exists() || !historyFile.isFile || historyFile.length() <= 0L) return emptyMap()
        val result = mutableMapOf<String, CliConversationHistory>()
        val fallbackTs = historyFile.lastModified().takeIf { it > 0L } ?: System.currentTimeMillis()

        try {
            historyFile.useLines { lines ->
                for (line in lines) {
                    val cleanedLine = line.removePrefix("\uFEFF").trim()
                    if (cleanedLine.isBlank()) continue
                    try {
                        val json = (Json.parseToJsonElement(cleanedLine) as? JsonObject) ?: continue
                        val cid = json["conversationId"]?.jsonPrimitive?.contentOrNull
                        if (cid.isNullOrBlank()) continue

                        val display = json["display"]?.jsonPrimitive?.contentOrNull.orEmpty()
                        val workspace = json["workspace"]?.jsonPrimitive?.contentOrNull.orEmpty()
                        val rawTs = json["timestamp"]?.jsonPrimitive?.longOrNull ?: 0L
                        val ts = when {
                            rawTs <= 0L -> fallbackTs
                            rawTs < 10_000_000_000L -> rawTs * 1000L
                            else -> rawTs
                        }

                        val isSlash = display.startsWith("/") || json["type"]?.jsonPrimitive?.contentOrNull == "slash_command"
                        val existing = result[cid]
                        val defaultCliTitle = if (com.yuzhiqiang.antigravity.i18n.I18nManager.currentLanguage == com.yuzhiqiang.antigravity.i18n.AppLanguage.ZH_CN) "CLI 会话" else "CLI Session"

                        if (existing == null) {
                            result[cid] = CliConversationHistory(
                                id = cid,
                                title = if (isSlash) defaultCliTitle else display.ifBlank { defaultCliTitle },
                                workspacePath = WorkspacePathUtils.sanitizeWorkspacePath(workspace),
                                stepCount = if (isSlash) 0 else 1,
                                timestampMillis = ts
                            )
                        } else {
                            val newCount = if (!isSlash) existing.stepCount + 1 else existing.stepCount
                            val newTitle = if (!isSlash && display.isNotBlank()) display else existing.title
                            val cleanWs = WorkspacePathUtils.sanitizeWorkspacePath(workspace)
                            val newWs = if (cleanWs.isNotBlank() && existing.workspacePath.isBlank()) cleanWs else existing.workspacePath
                            val newTs = maxOf(existing.timestampMillis, ts)

                            result[cid] = existing.copy(
                                title = newTitle,
                                workspacePath = newWs,
                                stepCount = newCount,
                                timestampMillis = newTs
                            )
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Throwable) {}
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {}

        return result
    }
}
