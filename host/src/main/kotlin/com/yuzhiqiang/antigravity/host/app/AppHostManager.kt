package com.yuzhiqiang.antigravity.host.app

import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore
import com.yuzhiqiang.antigravity.host.process.HostProcessManager
import com.yuzhiqiang.antigravity.host.ipc.LanguageServerRpcNotifier
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.delay
import java.io.File

/**
 * Antigravity App 宿主管理器。
 *
 * Studio 专属启动意图与 CLI 独立保存，启动时仅向 App 子进程注入 CLOUD_CODE_URL。
 * 不写用户全局环境，不保证 Dock/Finder 启动受控；外部 shell 配置仍可能影响继承环境。
 * 旧版 Shim 仅保留识别与恢复能力，迁移失败必须报告，不能假装已经恢复官方模式。
 */
object AppHostManager {

    private val osName = System.getProperty("os.name", "").lowercase()
    private val isWindows = osName.contains("win")
    private val isMac = osName.contains("mac")

    /**
     * 宿主配置写入权限不足异常。
     */
    class HostPermissionDeniedException(
        val hostType: HostType,
        val targetPath: String,
        val isMacAppBundle: Boolean = false,
        cause: Throwable? = null
    ) : SecurityException("宿主代理配置写入权限不足：$targetPath", cause)

    fun isInstalled(customInstallation: String? = null): Boolean =
        AppHostLocator.isInstalled(customInstallation)

    fun getCandidateInstallations(customInstallation: String? = null): List<File> =
        AppHostLocator.getCandidateInstallations(customInstallation)

    fun getLanguageServerFile(customInstallation: String? = null): File? =
        AppHostLocator.getLanguageServerFile(customInstallation)

    fun getOriginalLanguageServerFile(customInstallation: String? = null): File? =
        AppHostLocator.getOriginalLanguageServerFile(customInstallation)

    fun detectVersion(customInstallation: String? = null): String? =
        AppHostLocator.detectVersion(customInstallation)

    fun readConfiguredShimEndpoint(customInstallation: String? = null): String? =
        AppHostShimManager.readConfiguredShimEndpoint(customInstallation)

    fun isShimInstalled(customInstallation: String? = null): Boolean =
        AppHostShimManager.isShimInstalled(customInstallation)

    fun installLanguageServerShim(proxyPort: Int, customInstallation: String? = null): Boolean =
        AppHostShimManager.installLanguageServerShim(proxyPort, customInstallation)

    fun installLanguageServerShimDetailed(proxyPort: Int, customInstallation: String? = null): Result<Unit> =
        AppHostShimManager.installLanguageServerShimDetailed(proxyPort, customInstallation)

    fun restoreOriginalLanguageServer(customInstallation: String? = null): Boolean =
        AppHostShimManager.restoreOriginalLanguageServer(customInstallation)

    private val appMatchPatterns = when {
        isWindows -> listOf("Antigravity.exe")
        isMac -> listOf(
            "Antigravity.app/",
            "/Antigravity.app",
            "Antigravity App.app/",
            "/Antigravity App.app",
            "/MacOS/Antigravity"
        )
        else -> listOf("/antigravity", "antigravity")
    }

    private val appExcludePatterns = listOf(
        "Antigravity IDE",
        "Antigravity-IDE",
        "Antigravity IDE.exe",
        "Antigravity Studio",
        "antigravity-studio",
        "Antigravity Studio.app",
        "antigravity-ide-cockpit"
    )

    private val appLanguageServerPatterns = when {
        isWindows -> listOf(
            "Programs\\Antigravity\\resources\\bin\\language_server.exe",
            "Programs/Antigravity/resources/bin/language_server.exe",
            "Programs\\antigravity\\resources\\bin\\language_server.exe",
            "Programs/antigravity/resources/bin/language_server.exe",
            "Programs\\Antigravity\\resources\\bin\\language_server.original.exe",
            "Programs/Antigravity/resources/bin/language_server.original.exe",
            "Programs\\antigravity\\resources\\bin\\language_server.original.exe",
            "Programs/antigravity/resources/bin/language_server.original.exe",
            "Program Files\\Antigravity\\resources\\bin\\language_server.exe",
            "Program Files/Antigravity/resources/bin/language_server.exe",
            "Program Files (x86)\\Antigravity\\resources\\bin\\language_server.exe",
            "Program Files (x86)/Antigravity/resources/bin/language_server.exe",
            "Program Files\\Antigravity\\resources\\bin\\language_server.original.exe",
            "Program Files/Antigravity/resources/bin/language_server.original.exe",
            "Program Files (x86)\\Antigravity\\resources\\bin\\language_server.original.exe",
            "Program Files (x86)/Antigravity/resources/bin/language_server.original.exe"
        )
        isMac -> listOf(
            "Antigravity.app/Contents/Resources/bin/language_server",
            "Antigravity.app/Contents/Resources/bin/language_server.original",
            "Antigravity App.app/Contents/Resources/bin/language_server",
            "Antigravity App.app/Contents/Resources/bin/language_server.original"
        )
        else -> listOf(
            "/antigravity/resources/bin/language_server",
            "/antigravity/resources/bin/language_server.original"
        )
    }


    fun isRunning(customInstallation: String? = null, forceRefresh: Boolean = false): Boolean {
        return HostProcessManager.isProcessRunning(
            buildProcessPatterns(customInstallation),
            appExcludePatterns,
            forceRefresh = forceRefresh
        )
    }

    fun findPids(customInstallation: String? = null, forceRefresh: Boolean = false): List<Long> {
        return HostProcessManager.findProcessPids(
            buildProcessPatterns(customInstallation),
            appExcludePatterns,
            forceRefresh = forceRefresh
        )
    }

    /**
     * 检测 App 的 Studio 专属启动端点是否匹配。
     */
    fun isActive(proxyPort: Int, customInstallation: String? = null): Boolean {
        val integration = HostOwnershipStore.inspectLaunchIntegration(
            HostOwnershipStore.EnvironmentOwner.APP,
            proxyPort
        )
        return integration.state == com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MANAGED && integration.endpointMatches
    }


    fun inspect(
        proxyPort: Int,
        isProxyRunning: Boolean = false,
        customInstallation: String? = null
    ): com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus {
        val installed = AppHostLocator.isInstalled(customInstallation)
        val running = installed && isRunning(customInstallation)
        val version = if (installed) runCatching { AppHostLocator.detectVersion(customInstallation) }.getOrNull() else null
        val inspect = HostOwnershipStore.inspectLaunchIntegration(
            HostOwnershipStore.EnvironmentOwner.APP,
            proxyPort
        )
        val shimReady = AppHostShimManager.isShimReady(customInstallation)
        val shimResidue = AppHostShimManager.hasShimResidue(customInstallation)
        val shimEndpoint = if (shimReady) AppHostShimManager.readConfiguredShimEndpoint(customInstallation) else null
        val target = "http://127.0.0.1:$proxyPort"

        val finalState = when {
            !installed -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.OFFICIAL
            // 独立启动前必须恢复历史包装器，不能把旧共享接入误报为新接入已生效。
            shimResidue || shimReady -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MISMATCH
            else -> inspect.state
        }

        val configState = when {
            !installed -> com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState.UNAVAILABLE
            finalState == com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.OFFICIAL ->
                com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState.NOT_ENABLED
            finalState == com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.CONFLICT ||
                    finalState == com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.UNAVAILABLE ->
                com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState.UNAVAILABLE
            finalState == com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MISMATCH ->
                com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState.NEEDS_UPDATE
            !isProxyRunning -> com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState.SERVICE_STOPPED
            !running -> com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState.NOT_RUNNING
            else -> com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState.MATCHED
        }
        val configured = inspect.configuredEndpoint ?: shimEndpoint ?: target.takeIf { shimReady }
        return com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus(
            type = HostType.APP,
            isInstalled = installed,
            isRunning = running,
            integrationState = finalState,
            configurationState = configState,
            configuredEndpoint = configured,
            targetEndpoint = target,
            configPath = "Studio · App launch",
            canEnable = installed,
            canDisable = installed && (inspect.canDisable || shimResidue || shimReady),
            canLaunch = installed && (finalState == com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.OFFICIAL || (finalState.isReady && isProxyRunning)),
            customPath = customInstallation,
            version = version,
            externalEndpoint = HostOwnershipStore.sharedEnvironmentEndpoint().getOrNull()
        )
    }

    /** 启用从 Studio 启动的 App 代理，不修改用户共享环境。 */
    suspend fun enable(proxyPort: Int, customInstallation: String? = null): Boolean =
        enableDetailed(proxyPort, customInstallation).isSuccess

    /** 干净安装不写 App 包；历史包装器必须先恢复，否则不能宣告接入成功。运行中实例需重启后读取新配置。 */
    suspend fun enableDetailed(proxyPort: Int, customInstallation: String? = null): Result<Unit> = runCatchingCancellable {
        require(proxyPort in 1..65535) { "代理端口无效" }
        check(AppHostLocator.isInstalled(customInstallation)) { "未找到 Antigravity App" }
        AppHostShimManager.restoreLegacyIntegration(customInstallation).getOrThrow()
        HostOwnershipStore.enableLaunchIntegration(HostOwnershipStore.EnvironmentOwner.APP, proxyPort).getOrThrow()

        // 对运行中的 Antigravity App 实例进行 ConnectRPC 热注入（零重启即时生效）
        val targetEndpoint = "http://127.0.0.1:$proxyPort"
        runCatchingCancellable { LanguageServerRpcNotifier.broadcastCloudCodeUrl(targetEndpoint, HostType.APP) }
    }


    /** 仅停用 App 专属启动设置，外部环境与 CLI 设置保持不变。运行中实例通过 ConnectRPC 热重置恢复直连。 */
    suspend fun disable(customInstallation: String? = null): Boolean {
        // 1. 对运行中的 App 实例进行运行时热重置为空（即时恢复官方直连）
        runCatchingCancellable { LanguageServerRpcNotifier.broadcastCloudCodeUrl("", HostType.APP) }
        if (AppHostShimManager.restoreLegacyIntegration(customInstallation).isFailure) return false
        return HostOwnershipStore.disableLaunchIntegration(HostOwnershipStore.EnvironmentOwner.APP).isSuccess
    }

    /** 重置范围仅为 App；旧共享环境需经单独确认迁移。 */
    suspend fun forceReset(customInstallation: String? = null): Boolean = disable(customInstallation)

    internal fun resolveLaunchEnvironment(configuredEndpoint: String?, proxyPort: Int?): Map<String, String>? {
        if (configuredEndpoint == null) return null
        val configuredPort = configuredEndpoint.substringAfterLast(':').trimEnd('/').toIntOrNull()
        val effectivePort = proxyPort?.takeIf { it in 1..65535 } ?: configuredPort ?: return null
        return mapOf("CLOUD_CODE_URL" to "http://127.0.0.1:$effectivePort")
    }

    /**
     * 跨平台启动 Antigravity App。
     */
    fun launch(customInstallation: String? = null, proxyPort: Int? = null): Boolean {
        val configured = HostOwnershipStore.configuredLaunchEndpoint(HostOwnershipStore.EnvironmentOwner.APP)
            .getOrElse { return false }
        val env = resolveLaunchEnvironment(configured, proxyPort)
        if (configured != null) {
            val portToUse = env?.get("CLOUD_CODE_URL")?.substringAfterLast(':')?.toIntOrNull() ?: return false
            if (HostOwnershipStore.enableLaunchIntegration(HostOwnershipStore.EnvironmentOwner.APP, portToUse).isFailure) return false
        }
        val installationPath = customInstallation?.trim()?.takeIf(String::isNotEmpty)
            ?: AppHostLocator.getCandidateInstallations().firstOrNull(AppHostLocator::isInstallationComplete)?.absolutePath
        val targetPath = if (isMac && installationPath != null) {
            val root = AppHostLocator.normalizeCustomInstallation(installationPath)
            if (root.isDirectory) {
                root.absolutePath
            } else {
                listOf("Contents/MacOS/Antigravity", "Contents/MacOS/Antigravity App", "Contents/MacOS/Electron", "antigravity")
                    .map { File(root, it) }.firstOrNull { it.isFile && it.canExecute() }?.absolutePath ?: installationPath
            }
        } else installationPath
        return HostProcessManager.launch(
            installationPath = targetPath,
            defaultMacApp = "Antigravity",
            defaultWinExe = "Antigravity.exe",
            environment = env
        )
    }

    /**
     * 终止 Antigravity App 及其 language_server 子进程。
     */
    suspend fun terminate(customInstallation: String? = null, force: Boolean = true): Boolean {
        return HostProcessManager.terminateApplication(
            bundleId = "com.google.antigravity",
            matchPatterns = buildProcessPatterns(customInstallation),
            excludePatterns = appExcludePatterns,
            languageServerPatterns = buildLanguageServerPatterns(customInstallation),
            label = "Antigravity App",
            force = force
        )
    }

    /**
     * 跨平台重启 Antigravity App（仅终止与重启 App 自身，绝不干扰 IDE）。
     */
    suspend fun restart(customInstallation: String? = null, proxyPort: Int? = null): Boolean {
        val configured = HostOwnershipStore.configuredLaunchEndpoint(HostOwnershipStore.EnvironmentOwner.APP)
            .getOrElse { return false }
        val configuredPort = configured?.substringAfterLast(':')?.trimEnd('/')?.toIntOrNull()
        val effectivePort = proxyPort?.takeIf { it in 1..65535 } ?: configuredPort
        if (configured != null && effectivePort == null) return false
        if (!terminate(customInstallation, force = true)) return false
        HostProcessManager.invalidateSnapshotCache()
        // 等待单例锁（SingletonLock）与本地 socket/端口释放
        delay(400.milliseconds)
        if (!launch(customInstallation, effectivePort)) return false
        val running = waitUntilRunning(customInstallation)
        if (running && effectivePort != null && effectivePort in 1..65535) {
            runCatchingCancellable {
                LanguageServerRpcNotifier.broadcastCloudCodeUrl("http://127.0.0.1:$effectivePort", HostType.APP)
            }
        }
        return running
    }


    private fun buildProcessPatterns(customInstallation: String?): List<String> {
        val customPath = customInstallation?.trim()?.takeIf(String::isNotEmpty)
        return if (customPath == null) {
            appMatchPatterns
        } else {
            listOf(AppHostLocator.resolveCanonicalPath(AppHostLocator.normalizeCustomInstallation(customPath)))
        }
    }

    private fun buildLanguageServerPatterns(customInstallation: String?): List<String> {
        val customRoot = AppHostLocator.findApplicationRoot(customInstallation)
        if (customRoot == null) return appLanguageServerPatterns
        val relativePath = if (isWindows) {
            "resources/bin/language_server"
        } else {
            "Contents/Resources/bin/language_server"
        }
        return listOf(File(customRoot, relativePath).absolutePath)
    }

    private suspend fun waitUntilRunning(customInstallation: String?): Boolean {
        HostProcessManager.invalidateSnapshotCache()
        repeat(30) {
            if (isRunning(customInstallation, forceRefresh = true)) return true
            delay(200.milliseconds)
        }
        return false
    }


}
