package com.yuzhiqiang.antigravity.host.session.sync

import com.yuzhiqiang.antigravity.core.protobuf.ProtobufLite
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CancellationException
import java.io.File
import java.util.Base64

/**
 * 轨迹元数据与 Protobuf / Base64 数据包编解码器。
 * 负责解析、遍历、无损改写与编码各宿主客户端存储中的会话元数据（标题、工作区 URI、Git 元数据等）。
 */
object TrajectoryMetadataCodec {

    private const val TAG = "TrajectoryMetadataCodec"

    sealed interface EntryRewriteAction {
        data class Replace(val newEntryBytes: ByteArray) : EntryRewriteAction {
            override fun equals(other: Any?): Boolean {
                if (this === other) return true
                if (javaClass != other?.javaClass) return false
                other as Replace
                return newEntryBytes.contentEquals(other.newEntryBytes)
            }

            override fun hashCode(): Int = newEntryBytes.contentHashCode()
        }
        data object Delete : EntryRewriteAction
        data object Keep : EntryRewriteAction
    }

    data class GitMetadata(
        val repoName: String,
        val remoteUrl: String,
        val branch: String
    )

    fun decodeBase64Lenient(rawBase64: String): ByteArray {
        val cleaned = rawBase64.trim().removeSurrounding("\"").replace("\r", "").replace("\n", "")
        return try {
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
    }

    inline fun rewriteTopEntries(
        rawBytes: ByteArray,
        targetSessionId: String,
        transform: (entryFields: List<ProtobufLite.Field>) -> EntryRewriteAction
    ): ByteArray? {
        val topFields = ProtobufLite.readFields(rawBytes)
        var changed = false
        val newTopBytes = ArrayList<Byte>()

        for (field in topFields) {
            val fieldBytes = field.bytes
            if (field.number != 1 || field.wireType != 2 || fieldBytes == null) {
                newTopBytes.addAll(field.rawBytes.asIterable())
                continue
            }

            try {
                val entryFields = ProtobufLite.readFields(fieldBytes)
                val id = ProtobufLite.findField(entryFields, 1, 2)?.asString().orEmpty()

                if (id == targetSessionId) {
                    when (val action = transform(entryFields)) {
                        is EntryRewriteAction.Replace -> {
                            val outerEntry = ProtobufLite.encodeLengthDelimited(1, action.newEntryBytes)
                            newTopBytes.addAll(outerEntry.asIterable())
                            changed = true
                            continue
                        }
                        is EntryRewriteAction.Delete -> {
                            changed = true
                            continue
                        }
                        is EntryRewriteAction.Keep -> {
                            // 保持原样
                        }
                    }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Throwable) {}

            newTopBytes.addAll(field.rawBytes.asIterable())
        }

        return if (changed) newTopBytes.toByteArray() else null
    }

    fun replaceField2(entryFields: List<ProtobufLite.Field>, newField2Bytes: ByteArray): ByteArray {
        val newEntryBytes = ArrayList<Byte>()
        for (ef in entryFields) {
            if (ef.number == 2 && ef.wireType == 2) {
                newEntryBytes.addAll(ProtobufLite.encodeLengthDelimited(2, newField2Bytes).asIterable())
                continue
            }
            newEntryBytes.addAll(ef.rawBytes.asIterable())
        }
        return newEntryBytes.toByteArray()
    }

    fun replaceTitleInFields(fields: List<ProtobufLite.Field>, newTitle: String): ByteArray {
        val newBytes = ArrayList<Byte>()
        var titleReplaced = false
        for (f in fields) {
            if (f.number == 1 && f.wireType == 2) {
                if (!titleReplaced) {
                    newBytes.addAll(ProtobufLite.encodeString(1, newTitle).asIterable())
                    titleReplaced = true
                }
                continue
            }
            newBytes.addAll(f.rawBytes.asIterable())
        }
        if (!titleReplaced) {
            val encoded = ProtobufLite.encodeString(1, newTitle)
            newBytes.addAll(0, encoded.toList())
        }
        return newBytes.toByteArray()
    }

    fun replaceWorkspaceInFields(
        fields: List<ProtobufLite.Field>,
        newUri: String,
        dir: File?
    ): ByteArray {
        val newSummaryBytes = ArrayList<Byte>()
        val wsInfoBytes = buildWorkspaceInfoBytes(newUri, dir)
        var f9Replaced = false
        var f17Replaced = false

        for (sf in fields) {
            if (sf.number == 9 && sf.wireType == 2) {
                if (!f9Replaced) {
                    newSummaryBytes.addAll(ProtobufLite.encodeLengthDelimited(9, wsInfoBytes).asIterable())
                    f9Replaced = true
                }
                continue
            }
            val sfBytes = sf.bytes
            if (sf.number == 17 && sf.wireType == 2 && sfBytes != null) {
                if (!f17Replaced) {
                    val updatedF17 = updateTrajectoryMetadataBlob(sfBytes, newUri, dir)
                    newSummaryBytes.addAll(ProtobufLite.encodeLengthDelimited(17, updatedF17).asIterable())
                    f17Replaced = true
                }
                continue
            }
            newSummaryBytes.addAll(sf.rawBytes.asIterable())
        }

        if (!f9Replaced) {
            newSummaryBytes.addAll(ProtobufLite.encodeLengthDelimited(9, wsInfoBytes).asIterable())
        }
        if (!f17Replaced) {
            val updatedF17 = updateTrajectoryMetadataBlob(byteArrayOf(), newUri, dir)
            newSummaryBytes.addAll(ProtobufLite.encodeLengthDelimited(17, updatedF17).asIterable())
        }
        return newSummaryBytes.toByteArray()
    }

    inline fun updateIdeSummaryEntry(
        entryFields: List<ProtobufLite.Field>,
        transformInner: (innerFields: List<ProtobufLite.Field>) -> ByteArray
    ): EntryRewriteAction {
        val rowBlob = ProtobufLite.findField(entryFields, 2, 2)?.bytes ?: return EntryRewriteAction.Keep
        val rowFields = ProtobufLite.readFields(rowBlob)
        val b64Field = ProtobufLite.findField(rowFields, 1, 2) ?: return EntryRewriteAction.Keep
        val innerB64Str = b64Field.asString().trim()
        val innerBytes = Base64.getDecoder().decode(innerB64Str)
        val innerFields = ProtobufLite.readFields(innerBytes)

        val newInnerBytes = transformInner(innerFields)
        val newInnerB64 = Base64.getEncoder().encodeToString(newInnerBytes)
        val newRowBlob = ProtobufLite.encodeString(1, newInnerB64)
        val newEntryBytes = replaceField2(entryFields, newRowBlob)
        return EntryRewriteAction.Replace(newEntryBytes)
    }

    fun resolveGitMetadata(dir: File?): GitMetadata? {
        if (dir == null || !dir.exists() || !dir.isDirectory) return null
        val gitDir = File(dir, ".git")
        if (!gitDir.exists()) return null

        val actualGitDir = if (gitDir.isFile) {
            val text = com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable { gitDir.readText().trim() }.getOrNull() ?: ""
            if (text.startsWith("gitdir:", ignoreCase = true)) {
                val path = text.substring(7).trim()
                val target = File(path)
                if (target.isAbsolute) target else File(dir, path)
            } else null
        } else {
            gitDir
        } ?: return null

        var branch = ""
        val headFile = File(actualGitDir, "HEAD")
        if (headFile.exists()) {
            val headText = com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable { headFile.readText().trim() }.getOrNull().orEmpty()
            branch = if (headText.startsWith("ref: refs/heads/")) {
                headText.removePrefix("ref: refs/heads/")
            } else {
                headText.take(8)
            }
        }

        var remoteUrl = ""
        val configFile = File(actualGitDir, "config")
        if (configFile.exists()) {
            val lines = com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable { configFile.readLines() }.getOrNull().orEmpty()
            var inOrigin = false
            for (line in lines) {
                val trimmed = line.trim()
                if (trimmed.startsWith("[") && trimmed.endsWith("]")) {
                    inOrigin = trimmed.equals("[remote \"origin\"]", ignoreCase = true)
                } else if (inOrigin && trimmed.startsWith("url", ignoreCase = true) && trimmed.contains("=")) {
                    remoteUrl = trimmed.substringAfter("=").trim()
                    break
                }
            }
        }

        var repoName = ""
        if (remoteUrl.isNotBlank()) {
            val cleaned = remoteUrl.removeSuffix(".git")
            repoName = if (cleaned.contains(":")) {
                cleaned.substringAfter(":")
            } else if (cleaned.contains("/")) {
                val parts = cleaned.split("/").filter { it.isNotBlank() }
                if (parts.size >= 2) "${parts[parts.size - 2]}/${parts.last()}" else parts.lastOrNull().orEmpty()
            } else {
                cleaned
            }
        }

        return GitMetadata(
            repoName = repoName,
            remoteUrl = remoteUrl,
            branch = branch
        )
    }

    fun buildWorkspaceInfoBytes(workspaceUri: String, dir: File?): ByteArray {
        val out = ArrayList<Byte>()
        out.addAll(ProtobufLite.encodeString(1, workspaceUri).toList())
        out.addAll(ProtobufLite.encodeString(2, workspaceUri).toList())

        val gitInfo = resolveGitMetadata(dir)
        if (gitInfo != null) {
            val gitBytes = ArrayList<Byte>()
            if (gitInfo.repoName.isNotBlank()) {
                gitBytes.addAll(ProtobufLite.encodeString(1, gitInfo.repoName).toList())
            }
            if (gitInfo.remoteUrl.isNotBlank()) {
                gitBytes.addAll(ProtobufLite.encodeString(2, gitInfo.remoteUrl).toList())
            }
            if (gitBytes.isNotEmpty()) {
                out.addAll(ProtobufLite.encodeLengthDelimited(3, gitBytes.toByteArray()).toList())
            }
            if (gitInfo.branch.isNotBlank()) {
                out.addAll(ProtobufLite.encodeString(4, gitInfo.branch).toList())
            }
        }
        return out.toByteArray()
    }

    fun updateTrajectoryMetadataBlob(data: ByteArray, newWorkspaceUri: String, dir: File?): ByteArray {
        val workspaceInfoBytes = buildWorkspaceInfoBytes(newWorkspaceUri, dir)
        val topFields = ProtobufLite.readFields(data)
        val out = ArrayList<Byte>()
        var field1Replaced = false
        var field7Replaced = false

        for (field in topFields) {
            if (field.number == 1 && field.wireType == 2) {
                if (!field1Replaced) {
                    out.addAll(ProtobufLite.encodeLengthDelimited(1, workspaceInfoBytes).toList())
                    field1Replaced = true
                }
                continue
            }
            if (field.number == 7 && field.wireType == 2) {
                if (!field7Replaced) {
                    out.addAll(ProtobufLite.encodeString(7, newWorkspaceUri).toList())
                    field7Replaced = true
                }
                continue
            }
            out.addAll(field.rawBytes.toList())
        }

        if (!field1Replaced) {
            out.addAll(0, ProtobufLite.encodeLengthDelimited(1, workspaceInfoBytes).toList())
        }
        if (!field7Replaced) {
            out.addAll(ProtobufLite.encodeString(7, newWorkspaceUri).toList())
        }
        return out.toByteArray()
    }

    fun updateTrajectorySummariesBase64(rawBase64: String, sessionId: String, newTitle: String): String? {
        if (rawBase64.isBlank() || sessionId.isBlank()) return null
        return try {
            val decodedBytes = decodeBase64Lenient(rawBase64)
            val rewritten = rewriteTopEntries(decodedBytes, sessionId) { entryFields ->
                updateIdeSummaryEntry(entryFields) { innerFields ->
                    replaceTitleInFields(innerFields, newTitle)
                }
            } ?: return null
            Base64.getEncoder().encodeToString(rewritten)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "从 Base64 更新会话标题失败: ${e.message}" }
            null
        }
    }

    fun deleteTrajectorySummaryFromBase64(rawBase64: String, sessionId: String): String? {
        if (rawBase64.isBlank() || sessionId.isBlank()) return null
        return try {
            val decodedBytes = decodeBase64Lenient(rawBase64)
            val rewritten = rewriteTopEntries(decodedBytes, sessionId) { EntryRewriteAction.Delete }
                ?: return null
            Base64.getEncoder().encodeToString(rewritten)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "从 Base64 剔除会话条目失败: ${e.message}" }
            null
        }
    }

    fun updateTrajectorySummariesWorkspaceBase64(
        rawBase64: String,
        sessionId: String,
        newWorkspaceUri: String,
        dir: File?
    ): String? {
        if (rawBase64.isBlank() || sessionId.isBlank()) return null
        return try {
            val decodedBytes = decodeBase64Lenient(rawBase64)
            val rewritten = rewriteTopEntries(decodedBytes, sessionId) { entryFields ->
                updateIdeSummaryEntry(entryFields) { innerFields ->
                    replaceWorkspaceInFields(innerFields, newWorkspaceUri, dir)
                }
            } ?: return null
            Base64.getEncoder().encodeToString(rewritten)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "从 Base64 更新会话工作区失败: ${e.message}" }
            null
        }
    }
}
