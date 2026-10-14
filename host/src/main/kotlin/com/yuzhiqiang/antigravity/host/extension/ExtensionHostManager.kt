package com.yuzhiqiang.antigravity.host.extension

import com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState
import com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.host.ipc.LanguageServerRpcNotifier
import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import java.io.File
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds

/**
 * 官方 IDE 扩展插件（当前纳管 VS Code 扩展）宿主管理器。
 *
 * 采用 ConnectRPC 运行时热注入机制与独立收据持久化纳管 VS Code 官方 Antigravity 插件，
 * 绝不篡改 settings.json 全局代理配置，配合 HostOwnershipStore 实现零二进制破坏与 100% 可逆还原。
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
    fun isExtensionBackendRunning(): Boolean {
        val servers = LanguageServerRpcNotifier.discoverRunningLanguageServers()
        return servers.any { it.hostType == HostType.EXTENSION }
    }

    /**
     * 探测宿主是否正在运行（在 VS Code 维度下判定编辑器自身或其扩展后台是否在运行）。
     */
    fun isRunning(customInstallation: String? = null): Boolean {
        return isVsCodeRunning(customInstallation) || isExtensionBackendRunning()
    }

    private val CLOUD_CODE_URL_ENV_REGEX = Regex("""(?:^|\s)CLOUD_CODE_URL=([^\s]+)""")
    private val resetOfficialPids = java.util.concurrent.ConcurrentHashMap.newKeySet<Long>()

    /**
     * 探测当前运行中的 VS Code 扩展核心后台 (agy) 环境变量中实际生效的 CLOUD_CODE_URL。
     *
     * 仅聚焦于真正发起 AI 请求的扩展后台进程，若已由 Studio 运行时热切回官方直连，则不再视为存在外部代理。
     */
    fun detectRunningProcessCloudCodeUrl(customInstallation: String? = null): String? {
        val targetPids = mutableListOf<Long>()
        // 检查扩展核心后台 (agy) 进程 PID，它是真正发起 AI 网络请求的 LS 进程
        val lsServers = runCatchingCancellable { LanguageServerRpcNotifier.discoverRunningLanguageServers() }.getOrDefault(emptyList())
        for (server in lsServers) {
            if (server.hostType == HostType.EXTENSION) {
                server.pid.toLongOrNull()?.let { targetPids.add(it) }
            }
        }

        val alivePids = targetPids.distinct().filter { pid ->
            ProcessHandle.of(pid).map(ProcessHandle::isAlive).orElse(false)
        }
        if (alivePids.isEmpty()) {
            resetOfficialPids.clear()
            return null
        }
        // 清理已退出的历史重置 PID
        resetOfficialPids.retainAll(alivePids.toSet())

        // 过滤已被 Studio 运行时热重置为官方的进程（操作系统 ps 静态环境块无法动态清除）
        val unresetPids = alivePids.filter { it !in resetOfficialPids }
        if (unresetPids.isEmpty()) return null

        return when {
            isMac -> {
                val pidArg = unresetPids.joinToString(",")
                val lines = runProcessWithTimeout(listOf("ps", "-ww", "-E", "-p", pidArg, "-o", "command="))
                lines.firstNotNullOfOrNull { line ->
                    CLOUD_CODE_URL_ENV_REGEX.find(line)?.groupValues?.get(1)?.trim()?.trim('"', '\'')
                }
            }
            !isWindows -> {
                // Linux: 读取 /proc/<pid>/environ
                unresetPids.firstNotNullOfOrNull { pid ->
                    val envFile = File("/proc/$pid/environ")
                    if (envFile.exists() && envFile.canRead()) {
                        runCatching {
                            envFile.readBytes().toString(Charsets.UTF_8).split('\u0000')
                                .firstOrNull { it.startsWith("CLOUD_CODE_URL=") }
                                ?.substringAfter("CLOUD_CODE_URL=")
                                ?.trim()
                                ?.trim('"', '\'')
                        }.getOrNull()
                    } else null
                }
            }
            else -> {
                HostOwnershipStore.sharedEnvironmentEndpoint().getOrNull()
            }
        }
    }

    private fun runProcessWithTimeout(
        command: List<String>,
        timeoutMs: Long = 1000L
    ): List<String> {
        return try {
            val timeoutSeconds = ((timeoutMs + 999) / 1000).coerceAtLeast(1L)
            val result = ProcessCommand.runCommand(
                *command.toTypedArray(),
                timeoutSeconds = timeoutSeconds,
                mergeStderr = true
            )
            if (result.isSuccess || result.output.isNotBlank()) {
                result.output.lineSequence().filter { it.isNotBlank() }.toList()
            } else {
                emptyList()
            }
        } catch (_: Throwable) {
            emptyList()
        }
    }

    /**
     * 详细探测 VS Code 宿主的当前集成状态。
     *
     * 综合静态 Receipt、运行中进程环境（包括 VS Code 与 agy 后台的 CLOUD_CODE_URL）
     * 以及系统共享环境变量，确保展示状态与真实网络重定向 100% 吻合。
     */
    fun inspect(
        proxyPort: Int,
        isProxyRunning: Boolean = false,
        customInstallation: String? = null
    ): HostDetailedStatus {
        val vsCodeInstalled = isVsCodeInstalled(customInstallation)
        val installed = vsCodeInstalled || isInstalled()
        val running = isRunning(customInstallation)
        val version = detectVersion()
        val settingsFile = getSettingsFile()
        val staticInspect = HostOwnershipStore.inspectExtensionIntegration(settingsFile, proxyPort)

        // 探测运行中进程或系统共享环境中的实际生效端点
        val runningProcessEndpoint = if (running) detectRunningProcessCloudCodeUrl(customInstallation) else null
        val sharedEnvEndpoint = HostOwnershipStore.sharedEnvironmentEndpoint().getOrNull()
        val effectiveRuntimeEndpoint = runningProcessEndpoint ?: sharedEnvEndpoint
        val target = "http://127.0.0.1:$proxyPort"

        // 判定最终集成状态与生效端点：
        // 1. 若静态持久化已处于 MANAGED（Studio 专属接管），优先采纳
        // 2. 若静态为 OFFICIAL，但运行中进程（或系统环境）实际已注入端点：
        //    - 若端点等于 target -> 判定为 EXTERNAL（运行态已切实用当前代理）
        //    - 若端点不等于 target -> 判定为 MISMATCH（端口不一致，需更新配置）
        val (finalIntegrationState, effectiveConfiguredEndpoint, endpointMatches) = when {
            staticInspect.state == ClientIntegrationState.MANAGED -> {
                Triple(staticInspect.state, staticInspect.configuredEndpoint, staticInspect.endpointMatches)
            }
            effectiveRuntimeEndpoint != null -> {
                val matches = effectiveRuntimeEndpoint == target
                val state = if (matches) ClientIntegrationState.EXTERNAL else ClientIntegrationState.MISMATCH
                Triple(state, effectiveRuntimeEndpoint, matches)
            }
            else -> {
                Triple(staticInspect.state, staticInspect.configuredEndpoint, staticInspect.endpointMatches)
            }
        }

        val configState = when (finalIntegrationState) {
            ClientIntegrationState.OFFICIAL -> ClientConfigurationState.NOT_ENABLED
            ClientIntegrationState.CONFLICT,
            ClientIntegrationState.UNAVAILABLE -> ClientConfigurationState.UNAVAILABLE
            ClientIntegrationState.MISMATCH -> ClientConfigurationState.NEEDS_UPDATE
            else -> when {
                !endpointMatches -> ClientConfigurationState.NEEDS_UPDATE
                !isProxyRunning -> ClientConfigurationState.SERVICE_STOPPED
                !running -> ClientConfigurationState.NOT_RUNNING
                else -> ClientConfigurationState.MATCHED
            }
        }

        return HostDetailedStatus(
            type = HostType.EXTENSION,
            isInstalled = installed,
            isRunning = running,
            integrationState = finalIntegrationState,
            configurationState = configState,
            configuredEndpoint = effectiveConfiguredEndpoint,
            targetEndpoint = target,
            configPath = settingsFile.absolutePath,
            canEnable = installed,
            canDisable = staticInspect.canDisable || effectiveRuntimeEndpoint != null,
            canLaunch = vsCodeInstalled,
            customPath = customInstallation,
            version = version,
            externalEndpoint = sharedEnvEndpoint
        )
    }

    /**
     * 跨平台拉起 VS Code 编辑器。
     */
    fun launch(customInstallation: String? = null, proxyPort: Int? = null): Boolean =
        launchVsCode(customInstallation, proxyPort)

    /**
     * 重启 VS Code 编辑器。
     */
    suspend fun restart(customInstallation: String? = null, proxyPort: Int? = null): Boolean =
        restartVsCode(customInstallation, proxyPort)

    /**
     * 终止 VS Code 编辑器及其扩展进程。
     */
    suspend fun terminate(customInstallation: String? = null, force: Boolean = true): Boolean =
        terminateVsCode(customInstallation, force)

    /**
     * 启用 VS Code 扩展代理接管（ConnectRPC 运行时秒级热注入 + 独立 receipt 持久化）。
     * 绝不篡改 VS Code 全局 http.proxy，确保 Google OAuth 登录认证与编辑器网络完全不受干扰。
     */
    suspend fun enable(proxyPort: Int): Boolean {
        // 清除历史官方重置缓存
        resetOfficialPids.clear()

        // 1. 记录扩展代理接入 receipt，并确保 settings.json 清除历史残留的本地 http.proxy
        val settingsSuccess = HostOwnershipStore.enableExtension(getSettingsFile(), proxyPort).isSuccess
        if (!settingsSuccess) return false

        // 2. 对当前运行中的 Language Server 实例进行 ConnectRPC 热注入（零重启、免白屏、原生认证正常）
        val targetEndpoint = "http://127.0.0.1:$proxyPort"
        val injectedCount = runCatchingCancellable {
            LanguageServerRpcNotifier.broadcastCloudCodeUrl(targetEndpoint, HostType.EXTENSION)
        }.getOrDefault(0)

        // 3. 若已检测到运行中进程但未能通过 RPC 注入，则执行温和重启扩展后台以继承最新端点
        if (injectedCount == 0 && (isVsCodeRunning() || isExtensionBackendRunning())) {
            restartRunningExtensionBackend()
        }

        return true
    }

    /**
     * 停用 VS Code 扩展代理接管。
     */
    suspend fun disable(proxyPort: Int = 0): Boolean = forceReset()

    /**
     * 强制重置所有 VS Code 配置为官方模式。
     */
    suspend fun forceReset(): Boolean {
        // 1. 运行时热重置端点为官方默认（ConnectRPC 秒级直连，不中断扩展会话）
        val resetCount = runCatchingCancellable {
            LanguageServerRpcNotifier.broadcastCloudCodeUrl("", HostType.EXTENSION)
        }.getOrDefault(0)

        // 记录已被热重置为官方直连的运行中进程 PID，避免操作系统静态环境变量快照产生状态误判
        val runningPids = LanguageServerRpcNotifier.discoverRunningLanguageServers()
            .filter { it.hostType == HostType.EXTENSION }
            .mapNotNull { it.pid.toLongOrNull() }
        resetOfficialPids.addAll(runningPids)

        // 2. 清理旧版本可能遗留的共享环境变量 owner
        HostOwnershipStore.disableEnvironment(HostOwnershipStore.EnvironmentOwner.EXTENSION)

        // 3. 彻底清除 VS Code settings.json 中的相关配置与 receipt
        val success = HostOwnershipStore.forceResetExtension(getCandidateSettingsFiles()).isSuccess

        // 注意：切勿在此调用 restartRunningExtensionBackend() 强杀 agy。
        // 因为若父进程 VS Code 启动时带有历史环境变量残留，杀掉后 VS Code 会立即重新拉起新的 agy，
        // 从而再次继承父进程的旧环境变量导致恢复失效。保持已通过 RPC 热切为官方的原进程平稳运行即可。
        com.yuzhiqiang.antigravity.host.process.HostProcessManager.invalidateSnapshotCache()

        return success
    }

    /**
     * 重启当前正在运行的 IDE 扩展后台 agy 进程，促使 VS Code 自动以最新配置拉起新进程。
     */
    suspend fun restartRunningExtensionBackend() {
        val servers = LanguageServerRpcNotifier.discoverRunningLanguageServers()
            .filter { it.hostType == HostType.EXTENSION }
        for (server in servers) {
            val pid = server.pid.toLongOrNull() ?: continue
            runCatchingCancellable {
                if (isWindows) {
                    ProcessCommand.runCommand("taskkill", "/PID", pid.toString(), "/F", timeoutSeconds = 5)
                } else {
                    ProcessCommand.runCommand("kill", "-15", pid.toString(), timeoutSeconds = 3)
                    kotlinx.coroutines.delay(3.seconds)
                    val checkResult = ProcessCommand.runCommand("kill", "-0", pid.toString(), timeoutSeconds = 2)
                    if (checkResult.exitCode == 0) {
                        ProcessCommand.runCommand("kill", "-9", pid.toString(), timeoutSeconds = 3)
                    }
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
            "VSCodium.app/"
        )
        else -> listOf(
            "/usr/share/code/code",
            "/usr/bin/code",
            "/snap/bin/code",
            "/bin/code"
        )
    }

    private val vsCodeExcludePatterns = listOf(
        "Antigravity IDE",
        "Antigravity-IDE",
        "Antigravity IDE.app",
        "Antigravity.app",
        "Antigravity Studio",
        "antigravity-studio",
        "Antigravity Studio.app",
        "antigravity-ide-cockpit"
    )

    /**
     * 获取 VS Code 编辑器候选路径列表。
     */
    fun getCandidateInstallations(customInstallation: String? = null): List<File> {
        val customFile = customInstallation?.trim()?.takeIf { it.isNotEmpty() }?.let(::File)
        val customRoot = if (customFile?.isFile == true) customFile.parentFile else customFile

        return when {
            isMac -> buildList {
                customFile?.let(::add)
                customRoot?.let { add(File(it, "Visual Studio Code.app")) }
                add(File("/Applications/Visual Studio Code.app"))
                add(File(userHome, "Applications/Visual Studio Code.app"))
                add(File("/Applications/Visual Studio Code - Insiders.app"))
                add(File(userHome, "Applications/Visual Studio Code - Insiders.app"))
                add(File("/Applications/VSCodium.app"))
                add(File(userHome, "Applications/VSCodium.app"))
            }.distinct()

            isWindows -> {
                val localAppData = System.getenv("LOCALAPPDATA") ?: "$userHome/AppData/Local"
                val programFiles = System.getenv("ProgramFiles") ?: "C:\\Program Files"
                val programFilesX86 = System.getenv("ProgramFiles(x86)")
                buildList {
                    customFile?.let(::add)
                    customRoot?.let {
                        add(File(it, "Code.exe"))
                        add(File(it, "Code - Insiders.exe"))
                        add(File(it, "VSCodium.exe"))
                    }
                    add(File(localAppData, "Programs/Microsoft VS Code/Code.exe"))
                    add(File(programFiles, "Microsoft VS Code/Code.exe"))
                    programFilesX86?.let { add(File(it, "Microsoft VS Code/Code.exe")) }
                    add(File(localAppData, "Programs/Microsoft VS Code Insiders/Code - Insiders.exe"))
                    add(File(programFiles, "Microsoft VS Code Insiders/Code - Insiders.exe"))
                    programFilesX86?.let { add(File(it, "Microsoft VS Code Insiders/Code - Insiders.exe")) }
                    add(File(localAppData, "Programs/VSCodium/VSCodium.exe"))
                    add(File(programFiles, "VSCodium/VSCodium.exe"))
                    programFilesX86?.let { add(File(it, "VSCodium/VSCodium.exe")) }
                }.distinct()
            }

            else -> buildList {
                customFile?.let(::add)
                customRoot?.let {
                    add(File(it, "code"))
                    add(File(it, "bin/code"))
                }
                add(File("/usr/bin/code"))
                add(File("/usr/share/code/code"))
                add(File("/snap/bin/code"))
                add(File("/usr/bin/codium"))
            }.distinct()
        }
    }

    /**
     * 探测系统是否安装了 VS Code 编辑器。
     */
    fun isVsCodeInstalled(customInstallation: String? = null): Boolean = findInstalledVsCodeApp(customInstallation) != null

    /**
     * 获取已安装的 VS Code 应用路径或执行文件。
     */
    fun findInstalledVsCodeApp(customInstallation: String? = null): File? {
        if (!customInstallation.isNullOrBlank()) {
            val file = File(customInstallation.trim())
            if (!file.exists()) return null
            if (file.isFile) return file
            if (file.isDirectory) {
                if (file.name.endsWith(".app")) return file
                val candidate = listOf(
                    File(file, "Code.exe"),
                    File(file, "Code - Insiders.exe"),
                    File(file, "VSCodium.exe"),
                    File(file, "Visual Studio Code.app"),
                    File(file, "Visual Studio Code - Insiders.app"),
                    File(file, "VSCodium.app"),
                    File(file, "code"),
                    File(file, "bin/code"),
                    File(file, "bin/code.cmd"),
                    File(file, "codium")
                ).firstOrNull { it.exists() }
                if (candidate != null) return candidate
            }
            return null
        }
        return getCandidateInstallations().firstOrNull { candidate ->
            candidate.exists()
        }
    }

    internal fun buildProcessPatterns(customInstallation: String?): List<String> {
        val customPath = customInstallation?.trim()?.takeIf(String::isNotEmpty)
        return if (customPath == null) {
            vsCodeMatchPatterns
        } else {
            listOf(resolveCanonicalPath(File(customPath)))
        }
    }

    private fun resolveCanonicalPath(file: File): String {
        return try {
            file.canonicalPath
        } catch (_: Exception) {
            file.absolutePath
        }
    }

    /**
     * 探测 VS Code 编辑器进程当前是否正在运行。
     */
    fun isVsCodeRunning(customInstallation: String? = null): Boolean {
        return com.yuzhiqiang.antigravity.host.process.HostProcessManager.isProcessRunning(
            buildProcessPatterns(customInstallation),
            vsCodeExcludePatterns,
            forceRefresh = true
        )
    }

    /**
     * 终止 VS Code 编辑器（优先标准 Apple Event 优雅退出以自动保存工作区会话，超时安全清理）。
     * 完全使用标准系统调用，不需要任何辅助功能或隐私权限。
     */
    suspend fun terminateVsCode(customInstallation: String? = null, force: Boolean = true): Boolean {
        return com.yuzhiqiang.antigravity.host.process.HostProcessManager.terminateApplication(
            bundleId = "com.microsoft.VSCode",
            matchPatterns = buildProcessPatterns(customInstallation),
            excludePatterns = vsCodeExcludePatterns,
            languageServerPatterns = emptyList(),
            label = "Visual Studio Code",
            force = force
        )
    }

    /**
     * 跨平台拉起 VS Code 编辑器（自动恢复之前打开的工作区、Tabs，并以最新凭据加载插件）。
     * 若当前处于代理接入状态，以 CLOUD_CODE_URL 注入代理端点，确保 AI 请求走代理且 OAuth 认证完全不受干扰。
     */
    fun launchVsCode(customInstallation: String? = null, proxyPort: Int? = null): Boolean {
        val app = findInstalledVsCodeApp(customInstallation) ?: return false
        val configured = HostOwnershipStore.configuredExtensionEndpoint()
        // 只有在已持久化配置代理接入意图时，才允许注入有效代理端点；官方模式下严禁注入代理
        val effectivePort = if (configured != null) {
            proxyPort ?: configured.substringAfterLast(':').toIntOrNull()
        } else null
        val shouldInjectProxy = effectivePort != null && effectivePort in 1..65535
        val endpoint = if (shouldInjectProxy) "http://127.0.0.1:$effectivePort" else null

        return when {
            isMac -> {
                val target = app.absolutePath
                val cmd = if (endpoint != null) {
                    arrayOf("/usr/bin/open", "-n", "--env", "CLOUD_CODE_URL=$endpoint", "-a", target)
                } else {
                    // 官方直连模式：显式将 CLOUD_CODE_URL 设为空值覆盖历史残留，确保继承干净环境
                    arrayOf("/usr/bin/open", "-n", "--env", "CLOUD_CODE_URL=", "-a", target)
                }
                val success = runCatching {
                    ProcessCommand.runCommand(*cmd, timeoutSeconds = 5).isSuccess
                }.getOrDefault(false)
                if (success) true else {
                    runCatching { Thread.sleep(300L) }
                    runCatching {
                        ProcessCommand.runCommand(*cmd, timeoutSeconds = 5).isSuccess
                    }.getOrDefault(false)
                }
            }
            isWindows -> {
                val exePath = app.absolutePath
                ProcessCommand.launchProcess(
                    command = listOf("cmd.exe", "/c", "start", "", exePath),
                    environment = mapOf("CLOUD_CODE_URL" to endpoint),
                    waitForExit = false
                )
            }
            else -> {
                val binPath = app.absolutePath
                ProcessCommand.launchProcess(
                    command = listOf(binPath),
                    environment = mapOf("CLOUD_CODE_URL" to endpoint),
                    waitForExit = false
                )
            }
        }
    }

    /**
     * 跨平台重启 VS Code 编辑器。
     */
    suspend fun restartVsCode(customInstallation: String? = null, proxyPort: Int? = null): Boolean {
        resetOfficialPids.clear()
        if (!terminateVsCode(customInstallation, force = true)) return false
        com.yuzhiqiang.antigravity.host.process.HostProcessManager.invalidateSnapshotCache()
        kotlinx.coroutines.delay(500.milliseconds)
        val launched = launchVsCode(customInstallation, proxyPort)
        if (launched && proxyPort != null && proxyPort in 1..65535) {
            runCatchingCancellable {
                LanguageServerRpcNotifier.broadcastCloudCodeUrl("http://127.0.0.1:$proxyPort", HostType.EXTENSION)
            }
        }
        return launched
    }

    /**
     * 发现 VS Code 相关的进程 PID 列表。
     */
    fun findPids(customInstallation: String? = null, forceRefresh: Boolean = false): List<Long> {
        return com.yuzhiqiang.antigravity.host.process.HostProcessManager.findProcessPids(
            matchPatterns = buildProcessPatterns(customInstallation),
            excludePatterns = vsCodeExcludePatterns,
            forceRefresh = forceRefresh
        )
    }
}
