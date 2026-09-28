package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.core.protobuf.ProtobufLite
import kotlinx.coroutines.CancellationException
import java.io.File

data class AgyHubSummaryItem(
    val id: String,
    val title: String,
    val stepCount: Int,
    val workspacePath: String,
    val workspacePaths: List<String> = emptyList(),
    val timestampMillis: Long = 0L,
    val isSubagent: Boolean = false
)

private val URI_REGEX = Regex("""(?:file|vscode-remote|ssh)://[^\x00-\x1F\x7F]+""")
private val TIME_FIELD_NUMBERS = intArrayOf(3, 10, 7)

/**
 * 独立 App 端 agyhub_summaries_proto.pb 解码器
 */
object AgyHubSummariesDecoder {

    fun decodeFile(file: File): Map<String, AgyHubSummaryItem> {
        if (!file.exists() || !file.isFile || file.length() <= 0L) return emptyMap()
        if (file.length() > 30 * 1024 * 1024L) return emptyMap() // 超大文件安全防护
        return try {
            decodeBytes(file.readBytes(), fallbackMtime = file.lastModified())
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            emptyMap()
        }
    }

    fun decodeBytes(bytes: ByteArray, fallbackMtime: Long = 0L): Map<String, AgyHubSummaryItem> {
        val result = mutableMapOf<String, AgyHubSummaryItem>()
        val fields = ProtobufLite.readFields(bytes)

        for (field in fields) {
            val fBytes = field.bytes
            if (field.wireType != 2 || fBytes == null) continue
            try {
                val entryFields = ProtobufLite.readFields(fBytes)
                val id = ProtobufLite.findField(entryFields, 1, 2)?.asString().orEmpty()
                val summaryBytes = ProtobufLite.findField(entryFields, 2, 2)?.bytes ?: continue
                if (id.isBlank()) continue

                val sumFields = ProtobufLite.readFields(summaryBytes)
                val title = ProtobufLite.findField(sumFields, 1, 2)?.asString().orEmpty()
                val stepCount = ProtobufLite.findField(sumFields, 2, 0)?.varint?.toInt() ?: 0
                // 官方真源准则：凡是存在 Field 23（不管是 0 还是 1），均为 Subagent / Subtrajectory 子任务
                val isSubagent = ProtobufLite.findField(sumFields, 23, 0) != null

                val allWorkspaces = mutableListOf<String>()
                for (sf in sumFields) {
                    val sfBytes = sf.bytes
                    if (sf.wireType == 2 && sfBytes != null) {
                        val text = sf.asString().trim()
                        val match = URI_REGEX.find(text)
                        if (match != null) {
                            allWorkspaces.add(WorkspacePathUtils.sanitizeWorkspacePath(match.value))
                        } else if (text.startsWith("file://") || text.startsWith("/")) {
                            allWorkspaces.add(WorkspacePathUtils.sanitizeWorkspacePath(text))
                        }
                    }
                }
                val workspacePath = allWorkspaces.firstOrNull().orEmpty()

                var timestamp = 0L
                for (timeFieldNum in TIME_FIELD_NUMBERS) {
                    val timeField = ProtobufLite.findField(sumFields, timeFieldNum, 2)
                    val tfBytes = timeField?.bytes
                    if (tfBytes != null) {
                        val tfFields = ProtobufLite.readFields(tfBytes)
                        val sec = ProtobufLite.findField(tfFields, 1, 0)?.varint ?: 0L
                        val nano = ProtobufLite.findField(tfFields, 2, 0)?.varint ?: 0L
                        if (sec > 0L) {
                            timestamp = sec * 1000L + nano / 1_000_000L
                            break
                        }
                    }
                }
                if (timestamp <= 0L && fallbackMtime > 0L) {
                    timestamp = fallbackMtime
                }

                result[id] = AgyHubSummaryItem(
                    id = id,
                    title = title,
                    stepCount = stepCount,
                    workspacePath = workspacePath,
                    workspacePaths = allWorkspaces.distinct(),
                    timestampMillis = timestamp,
                    isSubagent = isSubagent
                )
            } catch (e: CancellationException) {
                throw e
            } catch (_: Throwable) {}
        }
        return result
    }
}
