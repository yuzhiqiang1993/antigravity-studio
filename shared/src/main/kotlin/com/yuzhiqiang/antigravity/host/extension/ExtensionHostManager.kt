package com.yuzhiqiang.antigravity.host.extension

import com.yuzhiqiang.antigravity.host.model.ClientConfigurationState
import com.yuzhiqiang.antigravity.host.model.ClientIntegrationState
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import com.yuzhiqiang.antigravity.host.model.HostType
import com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore
import com.yuzhiqiang.antigravity.session.data.sync.LanguageServerRpcNotifier
import java.io.File

/**
 * 官方 IDE 扩展插件（VS Code / JetBrains / Zed）统一宿主管理器。
 *
 * 采用无损 settings.json 注入机制管理 VS Code 官方 Antigravity 插件，
 * 配合 HostOwnershipStore 实现零二进制破坏与 100% 可逆还原。
 */
object ExtensionHostManager {

    private val userHome: String get() = System.getProperty("user.home") ?: ""
    private val osName: String get() = System.getProperty("os.name", "").lowercase()
    private val isWindows: Boolean get() = osName.contains("win")
    private val isMac: Boolean get() = osName.contains("mac")

    /**
     * 获取 VS Code 用户级配置 candidate 列表。
     */
    fun getCandidateSettingsFiles(): List<File> {
        return when {
            isMac -> listOf(
                File(userHome, "Library/Application Support/Code/User/settings.json"),
                File(userHome, "Library/Application Support/Code - Insiders/User/settings.json"),
                File(userHome, "Library/Application Support/VSCodium/User/settings.json")
            )
            isWindows -> {
                val appData = System.getenv("APPDATA") ?: "$userHome/AppData/Roaming"
                listOf(
                    File(appData, "Code/User/settings.json"),
                    File(appData, "Code - Insiders/User/settings.json"),
                    File(appData, "VSCodium/User/settings.json")
                )
            }
            else -> listOf(
                File(userHome, ".config/Code/User/settings.json"),
                File(userHome, ".config/Code - Insiders/User/settings.json"),
                File(userHome, ".config/VSCodium/User/settings.json")
            )
        }
    }

    /**
     * 获取优先使用的 VS Code settings.json 文件。
     */
    fun getSettingsFile(): File {
        val candidates = getCandidateSettingsFiles()
        return candidates.firstOrNull { it.exists() || it.parentFile?.exists() == true } ?: candidates.first()
    }

    /**
     * 获取 VS Code 扩展目录 candidate 列表。
     */
    fun getCandidateExtensionDirs(): List<File> {
        return listOf(
            File(userHome, ".vscode/extensions"),
            File(userHome, ".vscode-insiders/extensions"),
            File(userHome, ".vscode-oss/extensions")
        )
    }

    /**
     * 探测是否存在已安装的官方 Antigravity 扩展插件。
     */
    fun isInstalled(): Boolean {
        return findInstalledExtensionDir() != null
    }

    /**
     * 探测已安装插件的所在目录。
     */
    fun findInstalledExtensionDir(): File? {
        for (baseDir in getCandidateExtensionDirs()) {
            if (!baseDir.exists() || !baseDir.isDirectory) continue
            val matched = baseDir.listFiles { file ->
                file.isDirectory && (
                    file.name == "google.google-antigravity" ||
                    file.name.startsWith("google.google-antigravity-")
                )
            }
            if (!matched.isNullOrEmpty()) {
                // 优先返回版本号最新的（按名称排序倒序）
                return matched.sortedByDescending { it.name }.first()
            }
        }
        return null
    }

    /**
     * 探测官方插件版本号。
     */
    fun detectVersion(): String? {
        val extDir = findInstalledExtensionDir() ?: return null
        val pkgFile = File(extDir, "package.json")
        if (pkgFile.exists()) {
            runCatching {
                val content = pkgFile.readText()
                val match = Regex(""""version"\s*:\s*"([^"]+)"""").find(content)
                if (match != null) {
                    return match.groupValues[1].trim()
                }
            }
        }
        // 回退到从目录名中提取
        val nameMatch = Regex("""google\.google-antigravity-(\d+\.\d+\.\d+.*)""").find(extDir.name)
        return nameMatch?.groupValues?.getOrNull(1)
    }

    /**
     * 探测插件核心进程 agy 是否正在运行。
     */
    fun isRunning(): Boolean {
        val servers = LanguageServerRpcNotifier.discoverRunningLanguageServers()
        return servers.isNotEmpty()
    }

    /**
     * 详细探测 IDE 扩展宿主的当前集成状态。
     */
    fun inspect(
        proxyPort: Int,
        isProxyRunning: Boolean = false
    ): HostDetailedStatus {
        val installed = isInstalled()
        val running = isRunning()
        val version = if (installed) detectVersion() else null
        val settingsFile = getSettingsFile()
        val inspect = HostOwnershipStore.inspectExtensionIntegration(settingsFile, proxyPort)

        val configState = when (inspect.state) {
            ClientIntegrationState.OFFICIAL -> ClientConfigurationState.NOT_ENABLED
            ClientIntegrationState.CONFLICT,
            ClientIntegrationState.UNAVAILABLE -> ClientConfigurationState.UNAVAILABLE
            else -> when {
                !inspect.endpointMatches -> ClientConfigurationState.NEEDS_UPDATE
                !isProxyRunning -> ClientConfigurationState.SERVICE_STOPPED
                !running -> ClientConfigurationState.NOT_RUNNING
                else -> ClientConfigurationState.MATCHED
            }
        }
        val target = "http://127.0.0.1:$proxyPort"

        return HostDetailedStatus(
            type = HostType.EXTENSION,
            isInstalled = installed,
            isRunning = running,
            integrationState = inspect.state,
            configurationState = configState,
            configuredEndpoint = inspect.configuredEndpoint,
            targetEndpoint = target,
            configPath = settingsFile.absolutePath,
            canEnable = installed,
            canDisable = inspect.canDisable,
            canLaunch = false, // 扩展由 IDE 调起，不可直接单独 launch
            customPath = null,
            version = version
        )
    }

    /**
     * 启用 IDE 扩展代理接管（双轨生效：系统环境持久化 + ConnectRPC 运行时秒级热注入）。
     */
    fun enable(proxyPort: Int): Boolean {
        // 1. 更新 VS Code settings.json 标识与 receipt
        val settingsSuccess = HostOwnershipStore.enableExtension(getSettingsFile(), proxyPort).isSuccess
        if (!settingsSuccess) return false

        // 2. 写入系统会话级环境变量，保障 VS Code 冷重启后自动继承
        HostOwnershipStore.enableEnvironment(HostOwnershipStore.EnvironmentOwner.EXTENSION, proxyPort)

        // 3. 对当前运行中的 Language Server 实例进行 ConnectRPC 热注入（零重启、免白屏）
        val targetEndpoint = "http://127.0.0.1:$proxyPort"
        val injectedCount = kotlinx.coroutines.runBlocking {
            runCatching { LanguageServerRpcNotifier.broadcastCloudCodeUrl(targetEndpoint) }.getOrDefault(0)
        }

        // 4. 若已检测到运行中进程但未能通过 RPC 注入，则执行温和重启以继承最新环境变量
        if (injectedCount == 0 && isRunning()) {
            restartRunningExtensionBackend()
        }

        return true
    }

    /**
     * 停用 IDE 扩展代理接管。
     */
    fun disable(proxyPort: Int = 0): Boolean = forceReset()

    /**
     * 强制重置所有 VS Code 配置为官方模式。
     */
    fun forceReset(): Boolean {
        // 1. 运行时热重置端点为空（恢复官方）
        kotlinx.coroutines.runBlocking {
            runCatching { LanguageServerRpcNotifier.broadcastCloudCodeUrl("") }
        }

        // 2. 释放环境变量所有权（若无其他 owner 则彻底清理）
        HostOwnershipStore.disableEnvironment(HostOwnershipStore.EnvironmentOwner.EXTENSION)

        // 3. 彻底清除 VS Code settings.json 中的相关配置与 receipt
        val success = HostOwnershipStore.forceResetExtension(getCandidateSettingsFiles()).isSuccess

        // 4. 重置运行态进程缓存
        com.yuzhiqiang.antigravity.host.process.HostProcessManager.invalidateSnapshotCache()

        return success
    }

    /**
     * 重启当前正在运行的 IDE 扩展后台 agy 进程，促使 VS Code 自动以最新配置拉起新进程。
     */
    fun restartRunningExtensionBackend() {
        val servers = LanguageServerRpcNotifier.discoverRunningLanguageServers()
        for (server in servers) {
            val pid = server.pid.toLongOrNull() ?: continue
            runCatching {
                if (isWindows) {
                    Runtime.getRuntime().exec(arrayOf("taskkill", "/PID", pid.toString(), "/F")).waitFor()
                } else {
                    Runtime.getRuntime().exec(arrayOf("kill", "-15", pid.toString())).waitFor()
                }
            }
        }
        com.yuzhiqiang.antigravity.host.process.HostProcessManager.invalidateSnapshotCache()
    }

    private val vsCodeMatchPatterns = when {
        isWindows -> listOf("Code.exe")
        isMac -> listOf(
            "Visual Studio Code.app/",
            "Visual Studio Code - Insiders.app/",
            "VSCodium.app/",
            "/Contents/MacOS/Code"
        )
        else -> listOf("/usr/share/code/code", "/usr/bin/code", "code")
    }

    private val vsCodeExcludePatterns = listOf(
        "Antigravity",
        "antigravity",
        "Antigravity IDE",
        "Antigravity Studio"
    )

    /**
     * 探测系统是否安装了 VS Code 编辑器。
     */
    fun isVsCodeInstalled(): Boolean = findInstalledVsCodeApp() != null

    /**
     * 获取已安装的 VS Code 应用路径或执行文件。
     */
    fun findInstalledVsCodeApp(): File? {
        return when {
            isMac -> {
                listOf(
                    File("/Applications/Visual Studio Code.app"),
                    File(userHome, "Applications/Visual Studio Code.app"),
                    File("/Applications/Visual Studio Code - Insiders.app"),
                    File(userHome, "Applications/Visual Studio Code - Insiders.app"),
                    File("/Applications/VSCodium.app"),
                    File(userHome, "Applications/VSCodium.app")
                ).firstOrNull { it.isDirectory }
            }
            isWindows -> {
                val localAppData = System.getenv("LOCALAPPDATA") ?: "$userHome/AppData/Local"
                val programFiles = System.getenv("ProgramFiles") ?: "C:\\Program Files"
                listOf(
                    File(localAppData, "Programs/Microsoft VS Code/Code.exe"),
                    File(programFiles, "Microsoft VS Code/Code.exe")
                ).firstOrNull { it.isFile }
            }
            else -> {
                listOf(
                    File("/usr/bin/code"),
                    File("/usr/share/code/code"),
                    File("/snap/bin/code")
                ).firstOrNull { it.isFile && it.canExecute() }
            }
        }
    }

    /**
     * 探测 VS Code 编辑器进程当前是否正在运行。
     */
    fun isVsCodeRunning(): Boolean {
        return com.yuzhiqiang.antigravity.host.process.HostProcessManager.isProcessRunning(
            vsCodeMatchPatterns,
            vsCodeExcludePatterns,
            forceRefresh = true
        )
    }

    /**
     * 终止 VS Code 编辑器（优先标准 Apple Event 优雅退出以自动保存工作区会话，超时安全清理）。
     * 完全使用标准系统调用，不需要任何辅助功能或隐私权限。
     */
    suspend fun terminateVsCode(force: Boolean = true): Boolean {
        return com.yuzhiqiang.antigravity.host.process.HostProcessManager.terminateApplication(
            bundleId = "com.microsoft.VSCode",
            matchPatterns = vsCodeMatchPatterns,
            excludePatterns = vsCodeExcludePatterns,
            languageServerPatterns = emptyList(),
            label = "Visual Studio Code",
            force = force
        )
    }

    /**
     * 跨平台拉起 VS Code 编辑器（自动恢复之前打开的工作区、Tabs，并以最新凭据加载插件）。
     */
    fun launchVsCode(): Boolean {
        val app = findInstalledVsCodeApp()
        return when {
            isMac -> {
                val target = app?.absolutePath ?: "Visual Studio Code"
                val cmd = if (app != null) {
                    arrayOf("/usr/bin/open", "-a", target)
                } else {
                    arrayOf("/usr/bin/open", "-a", "Visual Studio Code")
                }
                runCatching {
                    Runtime.getRuntime().exec(cmd).waitFor() == 0
                }.getOrDefault(false)
            }
            isWindows -> {
                val exePath = app?.absolutePath ?: "code"
                runCatching {
                    Runtime.getRuntime().exec(arrayOf("cmd.exe", "/c", "start", "", exePath))
                    true
                }.getOrDefault(false)
            }
            else -> {
                val binPath = app?.absolutePath ?: "code"
                runCatching {
                    Runtime.getRuntime().exec(arrayOf(binPath))
                    true
                }.getOrDefault(false)
            }
        }
    }

    /**
     * 跨平台重启 VS Code 编辑器。
     */
    suspend fun restartVsCode(): Boolean {
        if (!terminateVsCode(force = true)) return false
        com.yuzhiqiang.antigravity.host.process.HostProcessManager.invalidateSnapshotCache()
        kotlinx.coroutines.delay(500)
        return launchVsCode()
    }
}
