package com.yuzhiqiang.antigravity.data.quota

import com.yuzhiqiang.antigravity.contracts.port.QuotaSnapshotStore
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.File

/** 保留配额缓存的 v1 格式、目录约定及原子写入权限策略。 */
class FileQuotaSnapshotStore(customRootDir: File? = null) : QuotaSnapshotStore {
    private val quotasFile: File by lazy {
        customRootDir?.let { File(it, AppDataPaths.QUOTAS_FILE_NAME) }
            ?: AppDataPaths.resolve(AppDataPaths.QUOTAS_FILE_NAME)
    }
    private val json = Json {
        prettyPrint = false
        ignoreUnknownKeys = true
        encodeDefaults = true
        isLenient = true
    }

    override fun load(): Result<Map<String, AccountQuotaSnapshot>> = runCatching {
        if (!quotasFile.exists()) return@runCatching emptyMap()
        val text = quotasFile.readText(Charsets.UTF_8)
        if (text.isBlank()) emptyMap() else json.decodeFromString(QuotaStoreData.serializer(), text).snapshots
    }

    override fun save(snapshots: Map<String, AccountQuotaSnapshot>): Result<Unit> = runCatching {
        val content = json.encodeToString(QuotaStoreData.serializer(), QuotaStoreData(snapshots = snapshots))
        AtomicFileWriter.writeText(
            target = quotasFile,
            content = content,
            permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY,
            disallowSymlinks = true
        ).getOrThrow()
    }

    @Serializable
    private data class QuotaStoreData(
        val version: Int = 1,
        val snapshots: Map<String, AccountQuotaSnapshot> = emptyMap()
    )
}
