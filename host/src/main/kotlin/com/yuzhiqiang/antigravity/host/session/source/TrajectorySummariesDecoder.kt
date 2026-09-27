package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.core.protobuf.ProtobufLite
import kotlinx.coroutines.CancellationException
import java.util.Base64

data class TrajectorySummaryItem(
    val id: String,
    val title: String,
    val stepCount: Int,
    val workspacePath: String,
    val branch: String = ""
)

/**
 * VS Code state.vscdb 中的 antigravityUnifiedStateSync.trajectorySummaries 解码器
 */
object TrajectorySummariesDecoder {

    fun decode(rawBase64: String): Map<String, TrajectorySummaryItem> {
        if (rawBase64.isBlank()) return emptyMap()
        val result = mutableMapOf<String, TrajectorySummaryItem>()

        try {
            val cleaned = rawBase64.trim().removeSurrounding("\"").replace("\r", "").replace("\n", "")
            val decodedBytes = try {
                Base64.getDecoder().decode(cleaned)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Throwable) {
                try {
                    Base64.getMimeDecoder().decode(cleaned)
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {
                    Base64.getUrlDecoder().decode(cleaned)
                }
            }
            val topFields = ProtobufLite.readFields(decodedBytes)

            for (topField in topFields) {
                val topBytes = topField.bytes
                if (topField.number != 1 || topField.wireType != 2 || topBytes == null) continue
                try {
                    val entryFields = ProtobufLite.readFields(topBytes)
                    val id = ProtobufLite.findField(entryFields, 1, 2)?.asString().orEmpty()
                    val rowBlob = ProtobufLite.findField(entryFields, 2, 2)?.bytes ?: continue
                    if (id.isBlank()) continue

                    val innerBytes = extractInnerBlob(rowBlob) ?: continue
                    val innerFields = ProtobufLite.readFields(innerBytes)

                    val title = ProtobufLite.findField(innerFields, 1, 2)?.asString().orEmpty()
                    val stepCount = ProtobufLite.findField(innerFields, 2, 0)?.varint?.toInt() ?: 0

                    // 1) 优先遍历 field 17 取 field 7 工作区 URI
                    var workspaceUri = ""
                    for (f in innerFields) {
                        val fBytes = f.bytes
                        if (f.number == 17 && f.wireType == 2 && fBytes != null) {
                            val metaFields = ProtobufLite.readFields(fBytes)
                            val uri = ProtobufLite.findField(metaFields, 7, 2)?.asString().orEmpty().trim()
                            if (uri.isNotBlank()) {
                                workspaceUri = uri
                                break
                            }
                        }
                    }

                    // 2) 若无则正则扫描所有 proto 字段匹配 URI
                    if (workspaceUri.isBlank()) {
                        val uriRegex = Regex("""(?:file|vscode-remote|ssh)://[^\x00-\x1F\x7F]+""")
                        for (f in innerFields) {
                            val fBytes = f.bytes
                            if (f.wireType == 2 && fBytes != null) {
                                val match = uriRegex.find(f.asString())
                                if (match != null) {
                                    workspaceUri = match.value
                                    break
                                }
                            }
                        }
                    }

                    val workspacePath = sanitizeWorkspaceUri(workspaceUri)

                    result[id] = TrajectorySummaryItem(
                        id = id,
                        title = title,
                        stepCount = stepCount,
                        workspacePath = workspacePath
                    )
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {
                    // 忽略单条异常条目
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            // 顶层解码异常
        }

        return result
    }

    private fun extractInnerBlob(rowBlob: ByteArray): ByteArray? {
        // 1. 尝试从 wrapper 结构解析: field 1 为 base64 字符串
        try {
            val wrapperFields = ProtobufLite.readFields(rowBlob)
            val wrappedStr = ProtobufLite.findField(wrapperFields, 1, 2)?.asString()
            if (!wrappedStr.isNullOrBlank()) {
                val cleaned = wrappedStr.trim().removeSurrounding("\"").replace("\r", "").replace("\n", "")
                return try {
                    Base64.getDecoder().decode(cleaned)
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {
                    Base64.getMimeDecoder().decode(cleaned)
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {}

        // 2. 尝试直接将 rowBlob 作为 base64 字符串解码
        try {
            val directStr = rowBlob.toString(Charsets.UTF_8).trim().removeSurrounding("\"").replace("\r", "").replace("\n", "")
            if (directStr.length >= 8) {
                return try {
                    Base64.getDecoder().decode(directStr)
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Throwable) {
                    Base64.getMimeDecoder().decode(directStr)
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {}

        return null
    }

    private fun sanitizeWorkspaceUri(rawUri: String): String {
        return WorkspacePathUtils.sanitizeWorkspacePath(rawUri)
    }
}
