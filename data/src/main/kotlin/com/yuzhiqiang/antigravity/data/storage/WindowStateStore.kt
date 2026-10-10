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
 *
 * ## 架构与并发安全模型
 * 1. **状态流与业务隔离**：
 *    - 与全局 [ConfigStore] 完全剥离，窗口拖拽移动、缩放与最大化切换等高频桌面事件仅驱动轻量 [windowState] 流，
 *      不再触发庞大的业务全局重配置与下游响应链刷新。
 * 2. **线程安全与同步边界**：
 *    - 读写方法均使用 `@Synchronized` 修饰，在多线程并发访问与窗口事件驱动时提供强一致性保障；
 *    - 写入前执行前置状态比对（`previousState == newState`），对无状态变化的重复保存进行短路过滤，规避无谓的磁盘 I/O。
 * 3. **原子安全写入**：
 *    - 经由 [AtomicFileWriter] 实现跨文件系统原子替换，严格禁止符号链接穿透（`disallowSymlinks = true`），
 *      确保即使桌面意外强杀，配置文件亦绝无空文件或半写入损坏风险。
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
