package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.io.File
import java.nio.file.Files
import java.nio.file.LinkOption.NOFOLLOW_LINKS

/**
 * 应用全局配置仓储与持久化管理器。
 *
 * ## 并发与容灾模型
 * 1. **线程同步安全保障**：
 *    - 读写入口（[loadConfig]、[saveConfig]、[updateConfig]）统一标注 `@Synchronized` 锁，
 *      确保同一进程内多线程修改配置时严格串行化，彻底消除并发覆写丢失更新的问题。
 * 2. **响应式状态派发**：
 *    - 内存中维护只读不可变的 [configState]；配置成功变更后自动触发 [onConfigChanged] 回调并推送新状态。
 * 3. **配置损坏自愈与序号增量备份**：
 *    - 若配置文件损坏、版本不兼容或被篡改为符号链接，[resetInvalidConfig] 会按 `.invalid`、`.invalid.0` 等
 *      递增文件名将损坏原件安全备份，随后将配置重置为规范化默认值，避免应用崩溃卡死。
 * 4. **强制规范化与业务约束校验**：
 *    - 每次保存前均通过 [ConfigStoreNormalizer] 进行字段清洗与边界裁剪，并通过 [ConfigStoreValidator]
 *      进行端口范围、超时时间等强制契约校验。
 */
class ConfigStore(
    private val customRootDir: File? = null,
    private val onConfigChanged: (AppConfig) -> Unit = {},
    private val backupInvalidConfig: (File, File) -> Unit = { source, backup ->
        Files.copy(source.toPath(), backup.toPath(), NOFOLLOW_LINKS)
    }
) : ConfigRepository {
    private val persistence = ConfigStorePersistence()

    private val canonicalConfigFile: File by lazy { AppDataPaths.configFile(customRootDir) }

    private val configuredPathError: String? by lazy {
        AppDataPaths.configPathError().takeUnless { customRootDir != null }
    }


    val configFile: File
        get() = canonicalConfigFile


    private val _configState = MutableStateFlow(AppConfig())
    override val configState: StateFlow<AppConfig> = _configState.asStateFlow()

    private val _loadError = MutableStateFlow<String?>(null)
    private var persistentResetError: String? = null

    /** 配置加载、解码或校验失败时的可诊断信息；成功加载或保存后恢复为空。 */
    val loadError: StateFlow<String?> = _loadError.asStateFlow()

    init {
        _configState.value = loadConfig()
        onConfigChanged(_configState.value)
    }

    override val currentConfig: AppConfig
        get() = _configState.value

    /**
     * 同步加载并校验应用配置。
     *
     * 线程安全：由 `@Synchronized` 互斥保护。若文件不存在则初始化并持久化默认配置；
     * 若文件为符号链接或内容无法反序列化，自动触发安全备份与重置。
     */
    @Synchronized
    fun loadConfig(): AppConfig {
        _loadError.value = null
        persistentResetError = null
        configuredPathError?.let { error ->
            recordLoadFailure(IllegalArgumentException(error))
            return _configState.value
        }
        val configPath = configFile.toPath()
        if (Files.exists(configPath, NOFOLLOW_LINKS)) {
            if (Files.isSymbolicLink(configPath)) {
                return resetInvalidConfig(InvalidConfigException("配置文件不能是符号链接"))
            }
            AtomicFileWriter.setOwnerOnlyPermissions(configFile)
                .getOrElse { error ->
                    recordLoadFailure(error)
                    return _configState.value
                }
            return decodeConfig(configFile, "Studio 配置").getOrElse { error ->
                if (error is InvalidConfigException) {
                    resetInvalidConfig(error)
                } else {
                    recordLoadFailure(error)
                    _configState.value
                }
            }
        }

        val defaultConfig = normalizeConfig(AppConfig())
        writeConfigFile(defaultConfig).onFailure { error -> recordLoadFailure(error) }
        return defaultConfig
    }


    private fun decodeConfig(file: File, label: String): Result<AppConfig> {
        return persistence.decodeConfig(file, label)
    }

    private fun resetInvalidConfig(error: Throwable): AppConfig {
        val defaultConfig = normalizeConfig(AppConfig())
        val backupFile = nextInvalidConfigBackupFile()
        val resetResult = runCatching {
            backupInvalidConfig(configFile, backupFile)
            if (Files.isSymbolicLink(configFile.toPath())) {
                Files.delete(configFile.toPath())
            }
            writeConfigFile(defaultConfig).getOrThrow()
        }
        val message = if (resetResult.isSuccess) {
            "配置无效，已备份至 ${backupFile.name} 并重置：${error.message ?: "未知错误"}"
        } else {
            "配置无效且备份或重置失败，已保留原文件：${resetResult.exceptionOrNull()?.message ?: "未知错误"}"
        }
        val cause = resetResult.exceptionOrNull() ?: error
        AppLog.e("Data/ConfigStore", cause) { message }
        persistentResetError = message
        recordLoadFailure(IllegalStateException(message, cause))
        return defaultConfig
    }

    private fun nextInvalidConfigBackupFile(): File {
        val baseName = "${configFile.name}.invalid"
        return generateSequence(0) { it + 1 }
            .map { index -> File(configFile.parentFile, if (index == 0) baseName else "$baseName.$index") }
            .first { !it.exists() }
    }

    private fun validateConfig(config: AppConfig) {
        ConfigStoreValidator.validate(config)
    }

    private fun writeConfigFile(config: AppConfig): Result<Unit> {
        return persistence.writeConfigFile(configFile, config)
    }

    private fun recordLoadFailure(error: Throwable?) {
        _loadError.value = error?.message ?: "配置加载失败：未知错误"
    }

    /**
     * 原子保存并持久化新配置。
     *
     * 事务步骤：
     * 1. 字段清洗与规范化：调用 [normalizeConfig]；
     * 2. 契约校验：调用 [validateConfig]，若包含不合规参数直接抛出异常阻断保存；
     * 3. 文件原子覆写：通过 [writeConfigFile] 安全写盘；
     * 4. 状态同步：更新内存 StateFlow 并触发监听回调，清除历史加载错误。
     */
    @Synchronized
    fun saveConfig(newConfig: AppConfig) {
        val normalized = normalizeConfig(newConfig)
        validateConfig(normalized)
        writeConfigFile(normalized).getOrElse { error ->
            _loadError.value = error.message ?: "配置保存失败：未知错误"
            throw error
        }
        _configState.value = normalized
        onConfigChanged(normalized)
        if (normalized.providers.isNotEmpty()) {
            persistentResetError = null
        }
        _loadError.value = persistentResetError
    }

    /**
     * 函数式原子转换并更新配置。
     *
     * 保证转换函数基于当前的最新配置执行，并在同步块内串行化保存。
     */
    @Synchronized
    override fun updateConfig(transform: (AppConfig) -> AppConfig) {
        val updated = transform(currentConfig)
        saveConfig(updated)
    }

    private fun normalizeConfig(config: AppConfig): AppConfig {
        return ConfigStoreNormalizer.normalize(config)
    }
}
