package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File

/**
 * 读写 canonical config.v2.json。
 *
 * Json 保持默认的未知字段拒绝行为；所有解析、校验失败都以无效配置返回，
 * 而文件读取和写入失败保持为 I/O 错误，由 ConfigStore 决定是否重置。
 */
internal class ConfigStorePersistence {
    private val json = Json {
        prettyPrint = true
        encodeDefaults = true
    }

    /**
     * 安全读取并反序列化配置文件。
     *
     * ## 容灾反序列化策略
     * 1. 严格检查 `schema_version` 是否等于 [AppConfig.CURRENT_SCHEMA_VERSION]，版本不匹配或缺失直接判定为无效配置；
     * 2. 兼容并剥离历史遗留的 `smart_switch_config` 废弃字段，避免反序列化崩溃；
     * 3. 解码完成后立即执行 [ConfigStoreNormalizer.normalize] 与 [ConfigStoreValidator.validate]；
     * 4. 严格区分错误类型：物理 I/O 读取失败返回 [IllegalStateException]，语法/内容破坏返回 [InvalidConfigException]
     *    以触发上层的自动安全备份与重置流程。
     */
    fun decodeConfig(file: File, label: String): Result<AppConfig> {
        val content = try {
            file.readText(Charsets.UTF_8)
        } catch (error: Exception) {
            return Result.failure(IllegalStateException("$label 读取失败：${error.message ?: "未知错误"}", error))
        }
        return try {
            require(content.contains("\"schema_version\"")) {
                "不支持的配置 schema_version：缺失"
            }
            val decoded = if (content.contains("smart_switch_config")) {
                val raw = json.parseToJsonElement(content).jsonObject
                val schemaVersion = raw["schema_version"]?.jsonPrimitive?.intOrNull
                require(schemaVersion == AppConfig.CURRENT_SCHEMA_VERSION) {
                    "不支持的配置 schema_version：${schemaVersion ?: "缺失"}"
                }
                val sanitizedRaw = JsonObject(raw.filterKeys { it != "smart_switch_config" })
                json.decodeFromJsonElement(AppConfig.serializer(), sanitizedRaw)
            } else {
                val config = json.decodeFromString(AppConfig.serializer(), content)
                require(config.schemaVersion == AppConfig.CURRENT_SCHEMA_VERSION) {
                    "不支持的配置 schema_version：${config.schemaVersion}"
                }
                config
            }
            val normalized = ConfigStoreNormalizer.normalize(decoded)
            ConfigStoreValidator.validate(normalized)
            Result.success(normalized)
        } catch (error: Exception) {
            Result.failure(InvalidConfigException("$label 内容无效：${error.message ?: "未知错误"}", error))
        }
    }

    /**
     * 将应用配置经由 [AtomicFileWriter] 原子写盘。
     *
     * 写入前规范化处理，强制 [AtomicFileWriter.PermissionPolicy.OWNER_ONLY] 私有权限并禁止符号链接，
     * 写入完成后通过二次校验检查目标文件存在性。
     */
    fun writeConfigFile(file: File, config: AppConfig): Result<Unit> {
        return try {
            val content = json.encodeToString(
                AppConfig.serializer(),
                ConfigStoreNormalizer.normalize(config)
            )
            AtomicFileWriter.writeText(
                target = file,
                content = content,
                permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY,
                disallowSymlinks = true
            ).getOrThrow()
            if (!file.exists()) {
                return Result.failure(IllegalStateException("配置文件原子替换后未找到：${file.absolutePath}"))
            }
            Result.success(Unit)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("配置文件写入失败：${error.message ?: "未知错误"}", error))
        }
    }
}

internal class InvalidConfigException(
    message: String,
    cause: Throwable? = null
) : IllegalStateException(message, cause)
