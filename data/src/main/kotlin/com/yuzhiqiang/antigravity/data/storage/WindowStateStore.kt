package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.domain.model.WindowStateConfig
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.json.Json
import java.io.File
import java.nio.file.Files

/**
 * 桌面窗口几何状态（尺寸、坐标、最大化）的独立持久化存储器。
 * 与全局 ConfigStore 完全剥离，窗口拖拽与尺寸调整不再触发业务配置刷新与模型表重算。
 */
class WindowStateStore(
    private val customRootDir: File? = null,
    private val fallbackInitialState: WindowStateConfig? = null
) {
    companion object {
        private const val TAG = "WindowStateStore"
    }

    private val json = Json {
        prettyPrint = true
        ignoreUnknownKeys = true
        isLenient = true
        encodeDefaults = true
    }

    val stateFile: File
        get() = AppDataPaths.windowStateFile(customRootDir)

    private val _windowState = MutableStateFlow(fallbackInitialState ?: WindowStateConfig())
    val windowState: StateFlow<WindowStateConfig> = _windowState.asStateFlow()

    init {
        loadWindowState()
    }

    val currentWindowState: WindowStateConfig
        get() = _windowState.value

    @Synchronized
    fun loadWindowState(): WindowStateConfig {
        val targetFile = stateFile
        try {
            if (targetFile.exists() && !Files.isSymbolicLink(targetFile.toPath())) {
                val content = targetFile.readText(Charsets.UTF_8)
                val loaded = json.decodeFromString(WindowStateConfig.serializer(), content)
                _windowState.value = loaded
                return loaded
            }
        } catch (e: Exception) {
            AppLog.w(TAG, e) { "窗口状态反序列化或读取失败，使用默认值或回退配置" }
        }
        val fallback = fallbackInitialState ?: WindowStateConfig()
        _windowState.value = fallback
        return fallback
    }

    @Synchronized
    fun saveWindowState(newState: WindowStateConfig) {
        val previousState = _windowState.value
        _windowState.value = newState
        if (previousState == newState && stateFile.exists()) {
            return
        }
        try {
            val content = json.encodeToString(WindowStateConfig.serializer(), newState)
            val parent = stateFile.parentFile
            if (parent != null && !parent.exists()) {
                parent.mkdirs()
            }
            AtomicFileWriter.writeText(
                target = stateFile,
                content = content,
                disallowSymlinks = true
            ).getOrThrow()
        } catch (e: Exception) {
            AppLog.w(TAG, e) { "保存窗口状态失败: ${stateFile.absolutePath}" }
        }
    }
}
