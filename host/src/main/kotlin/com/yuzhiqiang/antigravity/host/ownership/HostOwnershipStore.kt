package com.yuzhiqiang.antigravity.host.ownership

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.host.macos.MacHostManager
import com.yuzhiqiang.antigravity.host.windows.WindowsHostManager
import java.io.File
import java.net.URI
import java.nio.file.Files
import java.nio.file.LinkOption.NOFOLLOW_LINKS
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.serializer

/**
 * 统一维护宿主接入所有权收据（Ownership Receipt）的核心存储器。
 *
 * ## 架构与并发安全模型
 * 1. **多宿主隔离与解耦**：
 *    - **独立启动端点 (`LaunchReceipt`)**：App、CLI 与 IDE 各自持有专属的本地启动端点，彼此配置互不覆盖，使用 `@Synchronized` 保证状态机竞选的线程安全。
 *    - **多 Owner 共享环境变量 (`EnvironmentReceipt`)**：系统环境变量 (`CLOUD_CODE_URL`) 供多个客户端复用，采用软引用计数模型（`appOwner`, `cliOwner`, `extensionOwner`, `ideOwner`），仅在所有 Owner 全部注销时才还原系统原始环境。
 *    - **IDE 独立配置快照 (`IdeReceipt` / `ExtensionReceipt`)**：针对编辑器 `settings.json` 进行精确注入，写入前全量捕获原始内容快照，确保卸载或退出时能够无损回滚用户手写配置。
 *
 * 2. **原子持久化与防损保障**：
 *    - 所有收据及配置更新均经由 [AtomicFileWriter] 走「同目录写入临时文件 -> fsync 落地 -> 原子重命名 (Atomic Rename)」三步提交，杜绝进程崩溃引发的文件损坏。
 *    - 严格遵循最小权限原则：配置与收据文件强制限制为当前用户私有读取权限（0600, `OWNER_ONLY`），且全程禁用符号链接 (`disallowSymlinks = true`)，防止符号链接越权劫持。
 *
 * 3. **事务性快照备份与失败回滚 (Snapshot & Rollback)**：
 *    - 在向操作系统底层注册环境变量或覆写 IDE 配置文件前，优先将操作收据持久化。若后续系统调用失败，通过 `restoreEnvironmentReceipt` 等机制触发反向原子补偿回滚。
 */
object HostOwnershipStore {
    private const val RECEIPT_SCHEMA_VERSION = 1
    private const val ENVIRONMENT_KEY = "CLOUD_CODE_URL"
    private const val IDE_SETTING_KEY = "jetski.cloudCodeUrl"
    private const val EXTENSION_STUDIO_KEY = "antigravity.studioProxyUrl"
    private const val EXTENSION_PROXY_SUPPORT_KEY = "http.proxySupport"
    private const val EXTENSION_LEGACY_KEY = "antigravity.serverUrl"

    private val json = Json {
        encodeDefaults = true
        ignoreUnknownKeys = false
        prettyPrint = true
    }

    /**
     * 共享环境变量的所有权持有者标识。
     */
    @Serializable
    enum class EnvironmentOwner {
        APP,
        CLI,
        EXTENSION,
        IDE
    }

    /**
     * 客户端启动端点接入收据模型。
     *
     * 分别记录 App、CLI 与 IDE 各自绑定的代理回环地址。
     */
    @Serializable
    private data class LaunchReceipt(
        @SerialName("schema_version") val schemaVersion: Int,
        val appEndpoint: String? = null,
        val cliEndpoint: String? = null,
        val ideEndpoint: String? = null
    ) {
        fun endpoint(owner: EnvironmentOwner): String? = when (owner) {
            EnvironmentOwner.APP -> appEndpoint
            EnvironmentOwner.CLI -> cliEndpoint
            EnvironmentOwner.IDE -> ideEndpoint
            EnvironmentOwner.EXTENSION -> null
        }

        fun withEndpoint(owner: EnvironmentOwner, endpoint: String?): LaunchReceipt = when (owner) {
            EnvironmentOwner.APP -> copy(appEndpoint = endpoint)
            EnvironmentOwner.CLI -> copy(cliEndpoint = endpoint)
            EnvironmentOwner.IDE -> copy(ideEndpoint = endpoint)
            EnvironmentOwner.EXTENSION -> this
        }
    }

    /**
     * 共享环境变量引用计数与接管收据模型。
     *
     * @property managedEndpoint 当前由 Studio 统一接管并向系统注册的本地代理回环端点
     * @property originalEndpoint 首次接管前系统既有的原始环境变量值（非本地回环地址），用于完全释放时的无损还原
     * @property appOwner 桌面端 App 是否正持有接管所有权
     * @property cliOwner 命令行 CLI 是否正持有接管所有权
     * @property extensionOwner VS Code 扩展是否正持有接管所有权
     * @property ideOwner Antigravity IDE 是否正持有接管所有权
     */
    @Serializable
    private data class EnvironmentReceipt(
        @SerialName("schema_version") val schemaVersion: Int,
        val managedEndpoint: String,
        val originalEndpoint: String? = null,
        val appOwner: Boolean = false,
        val cliOwner: Boolean = false,
        val extensionOwner: Boolean = false,
        val ideOwner: Boolean = false
    ) {
        fun hasOwner(owner: EnvironmentOwner): Boolean {
            return when (owner) {
                EnvironmentOwner.APP -> appOwner
                EnvironmentOwner.CLI -> cliOwner
                EnvironmentOwner.EXTENSION -> extensionOwner
                EnvironmentOwner.IDE -> ideOwner
            }
        }

        fun withOwner(owner: EnvironmentOwner, enabled: Boolean): EnvironmentReceipt {
            return when (owner) {
                EnvironmentOwner.APP -> copy(appOwner = enabled)
                EnvironmentOwner.CLI -> copy(cliOwner = enabled)
                EnvironmentOwner.EXTENSION -> copy(extensionOwner = enabled)
                EnvironmentOwner.IDE -> copy(ideOwner = enabled)
            }
        }

        fun hasNoOwner(): Boolean {
            return !appOwner && !cliOwner && !extensionOwner && !ideOwner
        }
    }

    /**
     * IDE 配置接管收据，保存接管前的原始内容，用于将 jetski.cloudCodeUrl 回滚到接管前的值。
     */
    @Serializable
    private data class IdeReceipt(
        @SerialName("schema_version") val schemaVersion: Int,
        val settingsPath: String,
        val managedEndpoint: String,
        val originalContent: String
    )

    /**
     * VS Code 扩展配置接管收据。
     */
    @Serializable
    private data class ExtensionReceipt(
        @SerialName("schema_version") val schemaVersion: Int,
        val settingsPath: String,
        val managedEndpoint: String,
        val originalContent: String
    )

    /**
     * 客户端集成状态探测结果。
     */
    data class IntegrationInspectResult(
        val state: com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState,
        val configuredEndpoint: String?,
        val endpointMatches: Boolean,
        val canDisable: Boolean
    )

    /**
     * 探测指定客户端启动配置的集成状态。
     *
     * 仅检查本客户端独立的收据端点，不利用共享环境变量推断状态，保证检查的局部确定性。
     */
    fun inspectLaunchIntegration(owner: EnvironmentOwner, proxyPort: Int): IntegrationInspectResult {
        val endpoint = configuredLaunchEndpoint(owner).getOrElse {
            return IntegrationInspectResult(
                com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.UNAVAILABLE,
                null,
                false,
                false
            )
        }
        val matches = endpoint != null && endpoint == localEndpoint(proxyPort)
        val state = when {
            endpoint == null -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.OFFICIAL
            matches -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MANAGED
            else -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MISMATCH
        }
        return IntegrationInspectResult(state, endpoint, matches, endpoint != null)
    }

    /**
     * 为指定客户端接管并启用启动代理端点。
     *
     * 线程安全并发保证：使用 `@Synchronized` 互斥保护读写流程，仅更新对应 Owner 的启动端点，
     * 保留另一端既有端点及共享环境变量，避免多端并发接管时产生竞态覆盖。
     *
     * @param owner 宿主类型（APP, CLI 或 IDE）
     * @param proxyPort 代理服务监听端口
     */
    @Synchronized
    fun enableLaunchIntegration(owner: EnvironmentOwner, proxyPort: Int): Result<Unit> {
        if (proxyPort !in 1..65535) {
            return Result.failure(IllegalArgumentException("宿主代理端口必须在 1..65535 之间"))
        }
        val receipt = readLaunchReceipt().getOrElse { return Result.failure(it) }
            ?: LaunchReceipt(RECEIPT_SCHEMA_VERSION)
        return writeReceipt(launchReceiptFile(), receipt.withEndpoint(owner, localEndpoint(proxyPort)))
    }

    /**
     * 停用指定客户端的启动代理端点。
     *
     * 互斥安全保证：仅清除对应 Owner 的启动记录；当 App、CLI 与 IDE 均已停用时，原子删除启动收据文件，
     * 避免留下失效的脏收据。
     */
    @Synchronized
    fun disableLaunchIntegration(owner: EnvironmentOwner): Result<Unit> {
        val receipt = readLaunchReceipt().getOrElse { return Result.failure(it) }
            ?: return Result.success(Unit)
        val updated = receipt.withEndpoint(owner, null)
        return if (updated.appEndpoint == null && updated.cliEndpoint == null && updated.ideEndpoint == null) {
            removeReceipt(launchReceiptFile())
        } else {
            writeReceipt(launchReceiptFile(), updated)
        }
    }

    /**
     * 读取指定客户端当前配置的启动端点地址。
     */
    fun configuredLaunchEndpoint(owner: EnvironmentOwner): Result<String?> =
        readLaunchReceipt().map { it?.endpoint(owner) }

    /** 共享环境仅供启动策略判断，不代表任何宿主已启用独立接入。 */
    fun sharedEnvironmentEndpoint(): Result<String?> = readEnvironmentEndpoint()

    /** 仅由显式用户操作调用；不在探测或读取启动配置时自动迁移。 */
    fun migrateLegacyEnvironment(): Result<Unit> {
        val receipt = readReceipt<EnvironmentReceipt>(environmentReceiptFile(), rejectInvalid = true)
            .getOrElse { return Result.failure(it) } ?: return Result.success(Unit)
        val current = readEnvironmentEndpoint().getOrElse { return Result.failure(it) }
        if (current == receipt.managedEndpoint) {
            val restored = receipt.originalEndpoint?.let(::setEnvironmentEndpoint) ?: unsetEnvironmentEndpoint()
            if (!restored) {
                return Result.failure(IllegalStateException("恢复 $ENVIRONMENT_KEY 原始值失败"))
            }
        }
        return removeEnvironmentReceipts()
    }

    /** 详细探测指定 IDE 的代理集成状态与端点。优先使用独立启动收据，无感兼容旧版 settings.json 残留。 */
    fun inspectIdeIntegration(settingsFile: File, proxyPort: Int): IntegrationInspectResult {
        val launchInspect = inspectLaunchIntegration(EnvironmentOwner.IDE, proxyPort)
        if (launchInspect.state != com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.OFFICIAL) {
            return launchInspect
        }
        val target = localEndpoint(proxyPort)
        val content = readText(settingsFile).getOrNull()
            ?: return launchInspect
        val endpoint = extractIdeEndpoint(content)
            ?: return launchInspect
        val matches = endpoint == target
        val receipt = readIdeReceipt().getOrNull()
        val isManaged = receipt?.managedEndpoint == endpoint &&
                receipt.settingsPath == settingsFile.absoluteFile.normalize().path
        val state = when {
            matches && isManaged -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MANAGED
            matches -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.EXTERNAL
            else -> com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MISMATCH
        }
        return IntegrationInspectResult(
            state = state,
            configuredEndpoint = endpoint,
            endpointMatches = matches,
            canDisable = true
        )
    }

    /** 详细探测指定 VS Code 扩展 settings 的代理集成状态与端点。 */
    fun inspectExtensionIntegration(settingsFile: File?, proxyPort: Int): IntegrationInspectResult {
        val target = localEndpoint(proxyPort)
        val receipt = readExtensionReceipt().getOrNull()
        if (receipt != null) {
            val matches = receipt.managedEndpoint == target
            val state = if (matches) {
                com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MANAGED
            } else {
                com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MISMATCH
            }
            return IntegrationInspectResult(
                state = state,
                configuredEndpoint = receipt.managedEndpoint,
                endpointMatches = matches,
                canDisable = true
            )
        }
        if (settingsFile != null && settingsFile.exists()) {
            val content = readText(settingsFile).getOrNull()
            if (content != null) {
                val legacyEndpoint = extractExtensionEndpoint(content)
                if (legacyEndpoint != null) {
                    val matches = legacyEndpoint == target
                    val state = if (matches) {
                        com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.EXTERNAL
                    } else {
                        com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.MISMATCH
                    }
                    return IntegrationInspectResult(
                        state = state,
                        configuredEndpoint = legacyEndpoint,
                        endpointMatches = matches,
                        canDisable = true
                    )
                }
            }
        }
        return IntegrationInspectResult(
            com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState.OFFICIAL,
            null,
            false,
            false
        )
    }

    /** 强制重置 IDE 代理配置至官方直连（释放启动收据并回滚 settings.json 中的托管端点）。 */
    fun forceResetIde(settingsFile: File): Result<Unit> {
        val launchResult = disableLaunchIntegration(EnvironmentOwner.IDE)
        val receipt = readIdeReceipt().getOrNull()
        val candidateFiles = buildList {
            addAll(com.yuzhiqiang.antigravity.host.ide.IdeHostManager.getCandidateSettingsFiles())
            add(settingsFile)
            receipt?.settingsPath?.let { add(File(it)) }
        }.distinct()
        for (file in candidateFiles) {
            if (!file.exists()) continue
            val content = readText(file).getOrElse { error -> return Result.failure(error) }
            val normPath = file.absoluteFile.normalize().path
            val updated = if (receipt != null && receipt.settingsPath == normPath) {
                restoreManagedIdeEndpoint(content, receipt)
            } else {
                removeManagedIdeEndpoint(content)
            }
            if (updated != null && updated != content) {
                writeTextAtomically(file, updated).getOrElse { error -> return Result.failure(error) }
            }
        }
        removeIdeReceipts()
        return launchResult
    }

    /**
     * 将收据对应文件中的托管端点回滚到接管前的值。
     *
     * 如果端点已被外部改掉，保持文件原样；如果除托管端点外没有其他改动，
     * 直接恢复原始内容，避免重新序列化带来的格式漂移。
     */
    private fun restoreManagedIdeEndpoint(content: String, receipt: IdeReceipt): String? {
        val managedEndpoint = receipt.managedEndpoint
        if (extractIdeEndpoint(content) != managedEndpoint) return content
        val original = receipt.originalContent
        val originalEndpoint = extractIdeEndpoint(original)
        return when {
            content == updateIdeEndpoint(original, managedEndpoint) -> original
            originalEndpoint != null -> updateIdeEndpoint(content, originalEndpoint) ?: removeIdeEndpoint(content)
            else -> removeIdeEndpoint(content)
        }
    }

    /** 非收据文件只清理 Studio 写入的本机回环端点，保留用户配置的外部地址。 */
    private fun removeManagedIdeEndpoint(content: String): String? {
        val endpoint = extractIdeEndpoint(content) ?: return content
        return if (isLocalEndpoint(endpoint)) removeIdeEndpoint(content) else content
    }

    /** 强制重置 VS Code 扩展代理配置至官方直连。 */
    fun forceResetExtension(settingsFiles: List<File>): Result<Unit> {
        return disableExtension(settingsFiles)
    }

    /** 强制重置共享环境变量至官方模式（彻底清除 launchctl/注册表环境变量与 receipt）。 */
    fun forceResetEnvironment(): Result<Unit> {
        if (!unsetEnvironmentEndpoint()) {
            return Result.failure(IllegalStateException("清除 $ENVIRONMENT_KEY 失败"))
        }
        return removeEnvironmentReceipts()
    }

    /** 判断指定代理端口当前是否已经写入宿主环境变量。 */
    fun isEnvironmentConfigured(proxyPort: Int): Boolean {
        val endpoint = readEnvironmentEndpoint().getOrNull()
        return endpoint == localEndpoint(proxyPort)
    }

    /** 只有 receipt 仍记录当前入口 owner 时，才视为 Studio 正在托管接入。 */
    fun isEnvironmentConfigured(owner: EnvironmentOwner, proxyPort: Int): Boolean {
        val endpoint = readEnvironmentEndpoint().getOrNull() ?: return false
        if (endpoint != localEndpoint(proxyPort)) return false
        val receipt = readEnvironmentReceipt().getOrNull() ?: return false
        return receipt.managedEndpoint == endpoint && receipt.hasOwner(owner)
    }

    /** 判断指定 IDE 当前是否已经配置代理（支持独立启动收据与历史 settings 配置）。 */
    fun isIdeConfigured(settingsFile: File, proxyPort: Int): Boolean {
        if (configuredLaunchEndpoint(EnvironmentOwner.IDE).getOrNull() == localEndpoint(proxyPort)) {
            return true
        }
        val content = readText(settingsFile).getOrNull() ?: return false
        val endpoint = extractIdeEndpoint(content) ?: return false
        if (endpoint != localEndpoint(proxyPort)) return false
        val receipt = readIdeReceipt().getOrNull() ?: return false
        return receipt.settingsPath == settingsFile.absoluteFile.normalize().path &&
                receipt.managedEndpoint == endpoint
    }

    /** 读取当前配置给 VS Code 扩展的代理端点。 */
    fun configuredExtensionEndpoint(): String? = readExtensionReceipt().getOrNull()?.managedEndpoint

    /** 以 App owner 身份接管共享环境变量。 */
    fun enableEnvironment(owner: EnvironmentOwner, proxyPort: Int): Result<Unit> {
        return enableEnvironment(owner, localEndpoint(proxyPort))
    }

    /**
     * 以指定 [EnvironmentOwner] 身份接管系统共享环境变量 (`CLOUD_CODE_URL`)。
     *
     * ## 并发竞选与引用计数机制
     * 1. **软引用计数合并**：
     *    - 系统环境变量是系统全局共享资源（macOS `launchctl setenv` 或 Windows 用户注册表）。
     *    - 当多个宿主（如桌面 App、CLI、插件）同时尝试使用代理时，收据以按位/字段累加形式记录各端归属 (`appOwner`, `cliOwner`, `extensionOwner`)。
     * 2. **原始端点快照保护**：
     *    - 首次被接管时，若系统原有环境变量存在且不是本地回环地址（例如公司内网专线代理），将该值作为 `originalEndpoint` 备份至收据中。
     * 3. **两阶段提交与原子回滚**：
     *    - 第一阶段：通过 [writeReceipt] 将更新后的 [EnvironmentReceipt] 原子落盘。
     *    - 第二阶段：调用底层操作系统命令写入全局环境变量。
     *    - 回滚保障：若第二阶段系统调用失败，立即调用 [restoreEnvironmentReceipt] 将本地收据恢复为接管前快照，避免状态不一致。
     *
     * @param owner 发起接管的宿主类型
     * @param endpoint 待注入的本地代理端点（必须为 127.0.0.1/localhost 本机回环地址）
     */
    fun enableEnvironment(owner: EnvironmentOwner, endpoint: String): Result<Unit> {
        if (!isLocalEndpoint(endpoint)) {
            return Result.failure(IllegalArgumentException("宿主代理地址必须是本机回环地址"))
        }
        val currentEndpoint = readEnvironmentEndpoint().getOrElse { error ->
            return Result.failure(error)
        }
        val previousReceipt = readEnvironmentReceipt().getOrElse { error ->
            return Result.failure(error)
        }
        val originalEndpoint = if (currentEndpoint != null && !isLocalEndpoint(currentEndpoint)) {
            currentEndpoint
        } else {
            previousReceipt?.originalEndpoint?.takeIf { !isLocalEndpoint(it) }
        }
        val receipt = EnvironmentReceipt(
            schemaVersion = RECEIPT_SCHEMA_VERSION,
            managedEndpoint = endpoint,
            originalEndpoint = originalEndpoint,
            appOwner = owner == EnvironmentOwner.APP || previousReceipt?.appOwner == true,
            cliOwner = owner == EnvironmentOwner.CLI || previousReceipt?.cliOwner == true,
            extensionOwner = owner == EnvironmentOwner.EXTENSION || previousReceipt?.extensionOwner == true
        )
        val writeReceiptResult = writeReceipt(environmentReceiptFile(), receipt)
        if (writeReceiptResult.isFailure) {
            return writeReceiptResult
        }
        if (setEnvironmentEndpoint(endpoint)) {
            return Result.success(Unit)
        }
        restoreEnvironmentReceipt(previousReceipt)
        return Result.failure(IllegalStateException("写入 $ENVIRONMENT_KEY 失败"))
    }

    /**
     * 释放指定 [EnvironmentOwner] 对系统共享环境变量的持有权。
     *
     * ## 协调释放与环境还原策略
     * 1. **多端协同保留**：
     *    - 将指定 Owner 的持有状态置为 false。若检查发现仍有其他活跃 Owner（例如桌面 App 关闭但 CLI 后台仍托管），
     *      则仅将剔除后的收据原子落盘，继续保留当前的全局环境变量，不中断其他客户端代理。
     * 2. **完全注销与无损还原**：
     *    - 当所有 Owner 均已释放时（`hasNoOwner() == true`）：
     *      - 若收据中记录有合法的外部 `originalEndpoint`（且非本地回环地址），则将系统环境变量恢复为该原始值；
     *      - 若原本无环境变量或为本地回环残留，则直接从系统中删除 `CLOUD_CODE_URL` 变量。
     *    - 最后原子销毁环境变量收据文件，完成彻底注销。
     *
     * @param owner 发起释放的宿主类型
     */
    fun disableEnvironment(owner: EnvironmentOwner): Result<Unit> {
        val previousReceipt = readEnvironmentReceipt().getOrElse { error -> return Result.failure(error) }
        if (previousReceipt != null) {
            val updatedReceipt = previousReceipt.withOwner(owner, enabled = false)
            if (!updatedReceipt.hasNoOwner()) {
                // 仍有其他 owner 处于开启状态，保存更新后的 receipt 并保留当前环境
                return writeReceipt(environmentReceiptFile(), updatedReceipt)
            }
        }
        val original = previousReceipt?.originalEndpoint?.trim()
        val shouldRestoreOriginal = !original.isNullOrBlank() &&
                !isLocalEndpoint(original) &&
                !original.contains("127.0.0.1") &&
                !original.contains("localhost")
        val restoreResult = if (shouldRestoreOriginal) {
            original.let(::setEnvironmentEndpoint)
        } else {
            unsetEnvironmentEndpoint()
        }
        if (!restoreResult) {
            return Result.failure(IllegalStateException("恢复 $ENVIRONMENT_KEY 原始值失败"))
        }
        return removeEnvironmentReceipts()
    }

    /**
     * 为 Antigravity IDE 启用 Studio 专属接管。
     *
     * 精确接管 settings.json 中的 jetski.cloudCodeUrl 配置并持久化原始快照（IdeReceipt），
     * 同时登记启动端点收据（LaunchReceipt），确保 IDE 自身请求及拉起后台 language_server 时均精确路由至本地代理。
     */
    fun enableIde(settingsFile: File, proxyPort: Int): Result<Unit> {
        val endpoint = localEndpoint(proxyPort)
        val launchResult = enableLaunchIntegration(EnvironmentOwner.IDE, proxyPort)
        if (launchResult.isFailure) return launchResult

        val currentContent = readText(settingsFile).getOrElse { error ->
            if (error is java.io.FileNotFoundException) {
                "{}\n"
            } else {
                return Result.failure(error)
            }
        }
        val settingsPath = settingsFile.absoluteFile.normalize().path
        val previousReceipt = readIdeReceipt().getOrElse { error ->
            return Result.failure(error)
        }
        val originalContent = if (previousReceipt?.settingsPath == settingsPath) {
            previousReceipt.originalContent
        } else {
            currentContent
        }
        val receipt = IdeReceipt(
            schemaVersion = RECEIPT_SCHEMA_VERSION,
            settingsPath = settingsPath,
            managedEndpoint = endpoint,
            originalContent = originalContent
        )
        val writeReceiptResult = writeReceipt(ideReceiptFile(), receipt)
        if (writeReceiptResult.isFailure) {
            return writeReceiptResult
        }

        val updated = updateIdeEndpoint(currentContent, endpoint)
        if (updated != null && updated != currentContent) {
            writeTextAtomically(settingsFile, updated).getOrElse { error ->
                restoreIdeReceipt(previousReceipt)
                return Result.failure(error)
            }
        }
        return Result.success(Unit)
    }

    /**
     * 停用 Antigravity IDE 启动接管并恢复官方模式。
     */
    fun disableIde(settingsFile: File, proxyPort: Int = 0): Result<Unit> = forceResetIde(settingsFile)

    /** 接管 VS Code 扩展端点；保存 receipt 并彻底清理 settings.json 中的遗留 http.proxy，保持纯净。 */
    fun enableExtension(settingsFile: File, proxyPort: Int): Result<Unit> {
        val endpoint = localEndpoint(proxyPort)
        val currentContent = readText(settingsFile).getOrElse { error ->
            if (error is java.io.FileNotFoundException) {
                "{}\n"
            } else {
                return Result.failure(error)
            }
        }
        val settingsPath = settingsFile.absoluteFile.normalize().path
        val previousReceipt = readExtensionReceipt().getOrElse { error ->
            return Result.failure(error)
        }
        val originalContent = if (
            previousReceipt?.settingsPath == settingsPath
        ) {
            previousReceipt.originalContent
        } else {
            currentContent
        }
        val receipt = ExtensionReceipt(
            schemaVersion = RECEIPT_SCHEMA_VERSION,
            settingsPath = settingsPath,
            managedEndpoint = endpoint,
            originalContent = originalContent
        )
        val writeReceiptResult = writeReceipt(extensionReceiptFile(), receipt)
        if (writeReceiptResult.isFailure) {
            return writeReceiptResult
        }
        // 仅定向清理针对当前 Studio 端口的 http.proxy，绝对保留用户的上游科学上网代理（如 17890、7890 等）
        val cleaned = removeExtensionEndpoint(currentContent, studioPortToClean = proxyPort)
        if (cleaned != currentContent) {
            writeTextAtomically(settingsFile, cleaned).getOrElse { error ->
                restoreExtensionReceipt(previousReceipt)
                return Result.failure(error)
            }
        }
        return Result.success(Unit)
    }

    /** 释放 VS Code 扩展接入；移除 receipt 并定向清理 settings.json 中的残留 studio 代理。 */
    fun disableExtension(candidateSettingsFiles: List<File>, proxyPort: Int? = null): Result<Unit> {
        val studioPort = proxyPort ?: readExtensionReceipt().getOrNull()?.managedEndpoint
            ?.substringAfterLast(':')?.toIntOrNull()
        for (file in candidateSettingsFiles) {
            if (!file.exists()) continue
            val content = readText(file).getOrElse { error -> return Result.failure(error) }
            val updated = removeExtensionEndpoint(content, studioPortToClean = studioPort)
            if (updated != content) {
                writeTextAtomically(file, updated).getOrElse { error -> return Result.failure(error) }
            }
        }
        return removeExtensionReceipts()
    }

    private fun localEndpoint(proxyPort: Int): String {
        return "http://127.0.0.1:$proxyPort"
    }

    private fun isLocalEndpoint(endpoint: String?): Boolean {
        if (endpoint.isNullOrBlank()) {
            return false
        }
        return try {
            val uri = URI(endpoint)
            val host = uri.host?.lowercase()
            uri.scheme.equals("http", ignoreCase = true) &&
                    host in setOf("127.0.0.1", "localhost", "::1") &&
                    uri.port in 1..65535
        } catch (_: Exception) {
            false
        }
    }

    internal var environmentReader: () -> Result<String?> = {
        runCatching {
            if (isWindows()) WindowsHostManager.getEnvironmentUrl() else MacHostManager.getEnvironmentUrl()
        }
    }

    internal var environmentWriter: (String) -> Boolean = { endpoint ->
        if (isWindows()) WindowsHostManager.setEnvironmentUrl(endpoint) else MacHostManager.setEnvironmentUrl(endpoint)
    }

    internal var environmentClearer: () -> Boolean = {
        if (isWindows()) WindowsHostManager.unsetEnvironmentUrl() else MacHostManager.unsetEnvironmentUrl()
    }

    private fun readEnvironmentEndpoint(): Result<String?> =
        runCatching { environmentReader().getOrThrow() }

    private fun setEnvironmentEndpoint(endpoint: String): Boolean =
        runCatching { environmentWriter(endpoint) }.getOrDefault(false)

    private fun unsetEnvironmentEndpoint(): Boolean =
        runCatching { environmentClearer() }.getOrDefault(false)

    private fun isWindows(): Boolean {
        return System.getProperty("os.name", "").lowercase().contains("win")
    }

    private fun extractIdeEndpoint(content: String): String? {
        return IDE_ENDPOINT_REGEX.find(content)?.groupValues?.getOrNull(1)
    }

    private fun updateIdeEndpoint(content: String, endpoint: String): String? {
        val existing = IDE_ENDPOINT_REGEX.find(content)
        if (existing != null) {
            val valueGroup = existing.groups[1] ?: return null
            return content.replaceRange(valueGroup.range, endpoint)
        }
        val closingBrace = content.lastIndexOf('}')
        if (closingBrace < 0) {
            return null
        }
        val prefix = content.substring(0, closingBrace)
        val suffix = content.substring(closingBrace)
        val trimmedPrefix = prefix.trimEnd()
        val separator = if (trimmedPrefix.endsWith('{') || trimmedPrefix.endsWith(',')) {
            "\n"
        } else {
            ",\n"
        }
        return prefix + separator + "  \"$IDE_SETTING_KEY\": \"$endpoint\"\n" + suffix
    }

    private fun removeIdeEndpoint(content: String): String? {
        val lineMatch = IDE_LINE_REGEX.find(content)
        var updated = if (lineMatch != null) {
            content.removeRange(lineMatch.range)
        } else {
            val inlineMatch = IDE_ENDPOINT_REGEX.find(content)
            if (inlineMatch != null) {
                val next = (inlineMatch.range.last + 1 until content.length)
                    .firstOrNull { !content[it].isWhitespace() }
                val end = if (next != null && content[next] == ',') next + 1 else inlineMatch.range.last + 1
                content.removeRange(inlineMatch.range.first, end)
            } else {
                content
            }
        }
        val trailingCommaRegex = Regex(""",(\s*\})""")
        updated = trailingCommaRegex.replace(updated, "$1")
        val leadingCommaRegex = Regex("""(\{\s*),""")
        updated = leadingCommaRegex.replace(updated, "$1")
        return updated
    }

    internal var receiptRootOverride: File? = null

    private fun receiptFile(name: String): File =
        receiptRootOverride?.let { File(it, name) } ?: AppDataPaths.resolve(name)

    internal fun launchReceiptFile(): File = receiptFile("host-launch-ownership.json")

    private fun environmentReceiptFile(): File = receiptFile(AppDataPaths.ENVIRONMENT_RECEIPT_FILE_NAME)

    private fun ideReceiptFile(): File = receiptFile(AppDataPaths.IDE_RECEIPT_FILE_NAME)

    private fun extensionReceiptFile(): File = receiptFile(AppDataPaths.EXTENSION_RECEIPT_FILE_NAME)

    private fun readLaunchReceipt(): Result<LaunchReceipt?> = runCatching {
        readReceipt<LaunchReceipt>(launchReceiptFile(), rejectInvalid = true).getOrThrow()?.also { receipt ->
            require(listOfNotNull(receipt.appEndpoint, receipt.cliEndpoint).all(::isLocalEndpoint)) {
                "启动 receipt 端点必须是本机回环地址"
            }
        }
    }

    private fun readEnvironmentReceipt(): Result<EnvironmentReceipt?> {
        return readReceipt(environmentReceiptFile())
    }

    private fun readIdeReceipt(): Result<IdeReceipt?> {
        return readReceipt(ideReceiptFile())
    }

    private fun readExtensionReceipt(): Result<ExtensionReceipt?> {
        return readReceipt(extensionReceiptFile())
    }

    /**
     * 安全读取并反序列化收据文件。
     *
     * ## 安全校验防线
     * 1. **符号链接拒绝 (Anti-Symlink Attack)**：若文件为符号链接，视为潜在提权攻击风险，直接拒绝或原子剔除；
     * 2. **权限加固 (Permission Enforcement)**：读取前调用 [AtomicFileWriter.setOwnerOnlyPermissions]
     *    强行收紧至仅所有者读写（POSIX 0600 / Windows ACL），避免多租户环境权限泄露；
     * 3. **Schema 版本严格匹配**：解析 `schema_version` 必须与 [RECEIPT_SCHEMA_VERSION] 严格一致。
     */
    private inline fun <reified T> readReceipt(file: File, rejectInvalid: Boolean = false): Result<T?> {
        val path = file.toPath()
        if (!Files.exists(path, NOFOLLOW_LINKS)) {
            return if (rejectInvalid && !Files.notExists(path, NOFOLLOW_LINKS)) {
                Result.failure(IllegalStateException("无法访问接入 receipt"))
            } else {
                Result.success(null)
            }
        }
        if (Files.isSymbolicLink(path)) {
            return if (rejectInvalid) {
                Result.failure(IllegalStateException("接入 receipt 不允许使用符号链接"))
            } else {
                removeReceipt(file).map { null }
            }
        }
        AtomicFileWriter.setOwnerOnlyPermissions(file).getOrElse { error ->
            return Result.failure(error)
        }
        val content = try {
            file.readText(Charsets.UTF_8)
        } catch (error: Exception) {
            return Result.failure(IllegalStateException("接入 receipt 读取失败：${error.message ?: "未知错误"}", error))
        }
        return try {
            val raw = json.parseToJsonElement(content).jsonObject
            val schemaVersion = raw["schema_version"]?.jsonPrimitive?.intOrNull
            require(schemaVersion == RECEIPT_SCHEMA_VERSION) {
                "不支持的 receipt schema_version：${schemaVersion ?: "缺失"}"
            }
            Result.success(json.decodeFromJsonElement(serializer<T>(), raw))
        } catch (error: Exception) {
            if (rejectInvalid) {
                Result.failure(IllegalStateException("接入 receipt 解析失败：${error.message ?: "未知错误"}", error))
            } else {
                removeReceipt(file).map { null }
            }
        }
    }

    /**
     * 使用 [AtomicFileWriter] 原子写入收据文件。
     *
     * 采用同目录临时文件写入并在落盘后通过原子文件重命名（Atomic Rename）覆盖目标，
     * 强制施加 [AtomicFileWriter.PermissionPolicy.OWNER_ONLY] 权限并禁止符号链接跟随。
     */
    private inline fun <reified T> writeReceipt(file: File, receipt: T): Result<Unit> {
        return AtomicFileWriter.writeText(
            target = file,
            content = json.encodeToString(receipt),
            permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY,
            disallowSymlinks = true
        ).fold(
            onSuccess = { Result.success(Unit) },
            onFailure = { error ->
                Result.failure(IllegalStateException("接入 receipt 写入失败：${error.message ?: "未知错误"}", error))
            }
        )
    }

    /**
     * 环境变量接入异常补偿：逆向原子回滚至上一版收据快照（若无前序快照则清理文件）。
     */
    private fun restoreEnvironmentReceipt(previousReceipt: EnvironmentReceipt?): Result<Unit> {
        return if (previousReceipt == null) {
            removeReceipt(environmentReceiptFile())
        } else {
            writeReceipt(environmentReceiptFile(), previousReceipt)
        }
    }

    /**
     * IDE 配置接入异常补偿：逆向原子回滚至上一版 IDE 快照。
     */
    private fun restoreIdeReceipt(previousReceipt: IdeReceipt?): Result<Unit> {
        return if (previousReceipt == null) {
            removeReceipt(ideReceiptFile())
        } else {
            writeReceipt(ideReceiptFile(), previousReceipt)
        }
    }

    private fun removeIdeReceipts(): Result<Unit> = removeReceipts(listOf(ideReceiptFile()))

    private fun restoreExtensionReceipt(previousReceipt: ExtensionReceipt?): Result<Unit> {
        return if (previousReceipt == null) {
            removeReceipt(extensionReceiptFile())
        } else {
            writeReceipt(extensionReceiptFile(), previousReceipt)
        }
    }

    private fun removeExtensionReceipts(): Result<Unit> = removeReceipts(listOf(extensionReceiptFile()))

    private fun removeEnvironmentReceipts(): Result<Unit> =
        removeReceipts(listOf(environmentReceiptFile()))

    private fun removeReceipts(files: List<File>): Result<Unit> {
        files.forEach { file ->
            removeReceipt(file).getOrElse { error -> return Result.failure(error) }
        }
        return Result.success(Unit)
    }

    private fun removeReceipt(file: File): Result<Unit> {
        return try {
            Files.deleteIfExists(file.toPath())
            Result.success(Unit)
        } catch (error: Exception) {
            Result.failure(IllegalStateException("接入 receipt 删除失败：${error.message ?: "未知错误"}", error))
        }
    }

    private fun readText(file: File): Result<String> {
        return try {
            if (!file.exists()) {
                Result.failure(java.io.FileNotFoundException(file.absolutePath))
            } else {
                Result.success(file.readText(Charsets.UTF_8))
            }
        } catch (error: Exception) {
            Result.failure(IllegalStateException("读取宿主配置失败：${error.message ?: "未知错误"}", error))
        }
    }

    private fun writeTextAtomically(file: File, content: String): Result<Unit> {
        return AtomicFileWriter.writeText(
            target = file,
            content = content,
            permissionPolicy = AtomicFileWriter.PermissionPolicy.PRESERVE_EXISTING,
            disallowSymlinks = true
        ).fold(
            onSuccess = { Result.success(Unit) },
            onFailure = { error ->
                Result.failure(IllegalStateException("写入宿主配置失败：${error.message ?: "未知错误"}", error))
            }
        )
    }

    private val IDE_ENDPOINT_REGEX = Regex(
        "\\\"$IDE_SETTING_KEY\\\"\\s*:\\s*\\\"([^\\\"]*)\\\""
    )
    private val IDE_LINE_REGEX = Regex(
        "(?m)^[ \\t]*\\\"$IDE_SETTING_KEY\\\"\\s*:\\s*\\\"[^\\\"]*\\\"\\s*,?[ \\t]*\\r?\\n?"
    )

    private val EXTENSION_STUDIO_REGEX = Regex(
        "\\\"$EXTENSION_STUDIO_KEY\\\"\\s*:\\s*\\\"([^\\\"]*)\\\""
    )
    private val EXTENSION_STUDIO_LINE_REGEX = Regex(
        "(?m)^[ \\t]*\\\"$EXTENSION_STUDIO_KEY\\\"\\s*:\\s*\\\"[^\\\"]*\\\"\\s*,?[ \\t]*\\r?\\n?"
    )
    private val EXTENSION_PROXY_SUPPORT_LINE_REGEX = Regex(
        "(?m)^[ \\t]*\\\"$EXTENSION_PROXY_SUPPORT_KEY\\\"\\s*:\\s*\\\"[^\\\"]*\\\"\\s*,?[ \\t]*\\r?\\n?"
    )
    private val EXTENSION_LEGACY_LINE_REGEX = Regex(
        "(?m)^[ \\t]*\\\"$EXTENSION_LEGACY_KEY\\\"\\s*:\\s*\\\"[^\\\"]*\\\"\\s*,?[ \\t]*\\r?\\n?"
    )
    private fun extractExtensionEndpoint(content: String): String? {
        return EXTENSION_STUDIO_REGEX.find(content)?.groupValues?.getOrNull(1)
    }

    internal fun removeExtensionEndpoint(content: String, studioPortToClean: Int? = null): String {
        var updated = content
        val legacyStudioPort = EXTENSION_STUDIO_REGEX.find(content)?.groupValues?.getOrNull(1)
            ?.substringAfterLast(':')?.toIntOrNull()
        val portsToClean = setOfNotNull(studioPortToClean, legacyStudioPort).filter { it in 1..65535 }
        for (port in portsToClean) {
            val studioHttpProxyRegex = Regex(
                "(?m)^[ \\t]*\"http\\.proxy\"\\s*:\\s*\"http://(?:127\\.0\\.0\\.1|localhost):$port\"\\s*,?[ \\t]*\\r?\\n?"
            )
            updated = studioHttpProxyRegex.replace(updated, "")
        }
        updated = EXTENSION_STUDIO_LINE_REGEX.replace(updated, "")
        updated = EXTENSION_PROXY_SUPPORT_LINE_REGEX.replace(updated, "")
        updated = EXTENSION_LEGACY_LINE_REGEX.replace(updated, "")
        val trailingCommaRegex = Regex(""",(\s*\})""")
        updated = trailingCommaRegex.replace(updated, "$1")
        val leadingCommaRegex = Regex("""(\{\s*),""")
        updated = leadingCommaRegex.replace(updated, "$1")
        return updated
    }
}
