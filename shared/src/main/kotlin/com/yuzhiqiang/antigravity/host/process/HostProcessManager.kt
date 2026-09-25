package com.yuzhiqiang.antigravity.host.process

import kotlinx.coroutines.delay
import java.io.File
import java.util.concurrent.TimeUnit

/**
 * 跨平台宿主进程管理工具。
 *
 * 进程终止只作用于已匹配的宿主进程、其子进程，以及能由宿主专属路径证明归属的进程。
 */
object HostProcessManager {

    private const val GRACEFUL_EXIT_TIMEOUT_MILLIS = 2_000L
    private const val FORCE_EXIT_TIMEOUT_MILLIS = 2_500L
    private const val POLL_INTERVAL_MILLIS = 50L
    private const val COMMAND_TIMEOUT_MILLIS = 3_000L
    private const val SNAPSHOT_CACHE_TTL_MILLIS = 2_000L

    private val osName = System.getProperty("os.name", "").lowercase()
    private val isWindows = osName.contains("win")
    private val isMac = osName.contains("mac")

    @Volatile
    private var cachedSnapshots: Pair<Long, List<ProcessSnapshot>>? = null

    /**
     * 主动清除进程快照缓存，确保随后的进程状态查询获取最新结果。
     */
    fun invalidateSnapshotCache() {
        cachedSnapshots = null
    }

    /**
     * 检测指定特征的进程是否在运行。
     */
    fun isProcessRunning(
        matchPatterns: List<String>,
        excludePatterns: List<String> = emptyList(),
        forceRefresh: Boolean = false
    ): Boolean {
        return findProcessPids(matchPatterns, excludePatterns, forceRefresh).isNotEmpty()
    }

    /**
     * 查找符合匹配特征的所有进程 PID。
     */
    fun findProcessPids(
        matchPatterns: List<String>,
        excludePatterns: List<String> = emptyList(),
        forceRefresh: Boolean = false
    ): List<Long> {
        if (matchPatterns.isEmpty()) return emptyList()
        return (readProcessSnapshots(forceRefresh) ?: return emptyList())
            .filter { snapshot -> snapshot.matches(matchPatterns, excludePatterns) }
            .map(ProcessSnapshot::pid)
    }

    /**
     * 优雅终止宿主及能证明归属的子进程。
     *
     * 默认超时后返回 `false`，不会自动强杀。只有调用方明确传入 [force] 时，才会对本次
     * 已确认归属的 PID 集合执行强制终止，不会按进程名扩大终止范围。
     */
   suspend fun terminateApplication(
       bundleId: String?,
       matchPatterns: List<String>,
       excludePatterns: List<String> = emptyList(),
       languageServerPatterns: List<String> = emptyList(),
       label: String,
       force: Boolean = false
   ): Boolean {
        val snapshots = readProcessSnapshots(forceRefresh = true) ?: return false
       val hostPids = snapshots
           .filter { snapshot -> snapshot.matches(matchPatterns, excludePatterns) }
            .mapTo(linkedSetOf(), ProcessSnapshot::pid)
        val descendantPids = collectDescendantPids(hostPids, snapshots)
        val scopedServerPatterns = languageServerPatterns.filter(::isPathScopedPattern)
        val pathOwnedServerPids = snapshots
            .filter { snapshot -> snapshot.matches(scopedServerPatterns, excludePatterns) }
            .mapTo(linkedSetOf(), ProcessSnapshot::pid)
        val ownedPids = linkedSetOf<Long>().apply {
            addAll(hostPids)
            addAll(descendantPids)
            addAll(pathOwnedServerPids)
        }
        if (ownedPids.isEmpty()) return true
        val rootPids = ownedPids.filterTo(linkedSetOf()) { pid ->
            snapshots.firstOrNull { it.pid == pid }?.parentPid !in ownedPids
        }

        if (!force) {
            val gracefulRequestSent = requestGracefulExit(bundleId, rootPids)
            if (gracefulRequestSent && waitUntilStopped(ownedPids, GRACEFUL_EXIT_TIMEOUT_MILLIS)) {
                return areProcessesStopped(matchPatterns + scopedServerPatterns, excludePatterns)
            }
            return false
        }

        // force == true: 在 macOS/Linux 上可尝试极短优雅退出；在 Windows 上，由于 Electron 进程不会响应无 /F 的 taskkill，直接进行强杀，避免白白等待 1 秒
        if (!isWindows) {
            val gracefulRequestSent = requestGracefulExit(bundleId, rootPids)
            if (gracefulRequestSent && waitUntilStopped(ownedPids, 1_000L)) {
                invalidateSnapshotCache()
                if (areProcessesStopped(matchPatterns + scopedServerPatterns, excludePatterns)) {
                    return true
                }
            }
        }

        // 强杀所有归属进程
        forceStopOwnedProcesses(ownedPids, rootPids, snapshots)
        val stopped = waitUntilStopped(ownedPids, FORCE_EXIT_TIMEOUT_MILLIS)
        invalidateSnapshotCache()
        val allStopped = stopped && areProcessesStopped(matchPatterns + scopedServerPatterns, excludePatterns)
        if (!allStopped) {
            // 给系统内核极短时间（200ms）完成僵尸进程回收与文件锁释放，并再次确认
            delay(200)
            invalidateSnapshotCache()
            return areProcessesStopped(matchPatterns + scopedServerPatterns, excludePatterns)
        }
        return true
    }

   private fun areProcessesStopped(
       matchPatterns: List<String>,
       excludePatterns: List<String>
   ): Boolean {
        val snapshots = readProcessSnapshots(forceRefresh = true) ?: return false
       return snapshots.none { snapshot -> snapshot.matches(matchPatterns, excludePatterns) }
   }

    private fun requestGracefulExit(bundleId: String?, rootPids: Set<Long>): Boolean {
        if (rootPids.isEmpty()) return true
        return when {
            isMac && !bundleId.isNullOrBlank() -> runCommand(
                "/usr/bin/osascript",
                "-e",
                "tell application id \"$bundleId\" to quit"
            )

            isWindows -> rootPids.all { pid ->
                runCommand("taskkill", "/PID", pid.toString())
            }

            else -> rootPids.all { pid ->
                runCommand("kill", "-15", pid.toString())
            }
        }
    }

    private fun forceStopOwnedProcesses(
        ownedPids: Set<Long>,
        rootPids: Set<Long>,
        snapshots: List<ProcessSnapshot>
    ) {
        if (isWindows) {
            // Windows: 批量合并 PID 传给 taskkill，一次性查杀进程树，避免循环中启动多次 taskkill.exe 进程
            val aliveRootPids = rootPids.filter(::isPidAlive)
            if (aliveRootPids.isNotEmpty()) {
                val command = mutableListOf("taskkill", "/F", "/T")
                aliveRootPids.forEach { command.addAll(listOf("/PID", it.toString())) }
                runCommand(*command.toTypedArray())
            }
            // 确保无遗漏的孤立子进程被清理
            val remainingAliveOwned = ownedPids.filter(::isPidAlive)
            if (remainingAliveOwned.isNotEmpty()) {
                val command = mutableListOf("taskkill", "/F")
                remainingAliveOwned.forEach { command.addAll(listOf("/PID", it.toString())) }
                runCommand(*command.toTypedArray())
            }
        } else {
            val depthByPid = buildProcessDepths(ownedPids, snapshots)
            ownedPids.sortedByDescending { depthByPid[it] ?: 0 }.forEach { pid ->
                if (!isPidAlive(pid)) return@forEach
                // 优先使用 JVM 原生强制终止，避免多次 fork 外部 kill 子进程的高昂开销
                ProcessHandle.of(pid).ifPresent { handle ->
                    runCatching { handle.destroyForcibly() }
                }
                if (isPidAlive(pid)) {
                    runCommand("kill", "-9", pid.toString())
                }
            }
        }
    }

    private suspend fun waitUntilStopped(pids: Set<Long>, timeoutMillis: Long): Boolean {
        var waitedMillis = 0L
        while (waitedMillis < timeoutMillis) {
            if (pids.none(::isPidAlive)) return true
            delay(POLL_INTERVAL_MILLIS)
            waitedMillis += POLL_INTERVAL_MILLIS
        }
        return pids.none(::isPidAlive)
    }

    private fun isPidAlive(pid: Long): Boolean {
        return ProcessHandle.of(pid).map(ProcessHandle::isAlive).orElse(false)
    }

    private fun collectDescendantPids(
        parentPids: Set<Long>,
        snapshots: List<ProcessSnapshot>
    ): Set<Long> {
        val descendants = linkedSetOf<Long>()
        var frontier = parentPids.toSet()
        while (frontier.isNotEmpty()) {
            val children = snapshots
                .filter { snapshot -> snapshot.parentPid in frontier }
                .mapTo(linkedSetOf(), ProcessSnapshot::pid)
                .filterNotTo(linkedSetOf()) { it in parentPids || it in descendants }
            descendants.addAll(children)
            frontier = children
        }
        return descendants
    }

    private fun buildProcessDepths(
        ownedPids: Set<Long>,
        snapshots: List<ProcessSnapshot>
    ): Map<Long, Int> {
        val parentByPid = snapshots.associate { it.pid to it.parentPid }
        return ownedPids.associateWith { pid ->
            var depth = 0
            var parentPid = parentByPid[pid]
            val visited = mutableSetOf<Long>()
            while (parentPid != null && parentPid in ownedPids && visited.add(parentPid)) {
                depth++
                parentPid = parentByPid[parentPid]
            }
            depth
        }
    }

   private fun isPathScopedPattern(pattern: String): Boolean {
       return pattern.contains('/') || pattern.contains('\\')
   }

    private fun readProcessSnapshots(forceRefresh: Boolean = false): List<ProcessSnapshot>? {
        val now = System.currentTimeMillis()
        val current = cachedSnapshots
        if (!forceRefresh && current != null && (now - current.first) < SNAPSHOT_CACHE_TTL_MILLIS) {
            return current.second
        }
        val fresh = readProcessSnapshotsInternal()
        if (fresh != null) {
            cachedSnapshots = now to fresh
        }
        return fresh ?: current?.second
    }

    private fun readProcessSnapshotsInternal(): List<ProcessSnapshot>? {
       val studioPid = ProcessHandle.current().pid()
       return try {
            ProcessHandle.allProcesses().use { processes ->
                processes.map { handle ->
                    val info = handle.info()
                    val command = info.command().orElse("")
                    // 仅对 Antigravity / LanguageServer / Electron 或 command 为空的候选进程深入读取完整命令行，避免扫描数百个无关系统进程的内存
                    val isCandidate = command.isBlank() ||
                        command.contains("antigravity", ignoreCase = true) ||
                        command.contains("language_server", ignoreCase = true) ||
                        command.contains("electron", ignoreCase = true)

                    val commandLine = if (isCandidate) {
                        info.commandLine().orElse("").ifBlank {
                            val arguments = info.arguments().orElse(emptyArray()).joinToString(" ")
                            listOf(command, arguments).filter(String::isNotBlank).joinToString(" ")
                        }
                    } else {
                        command
                    }
                    ProcessSnapshot(
                        pid = handle.pid(),
                        parentPid = handle.parent().map(ProcessHandle::pid).orElse(null),
                        executablePath = command,
                        commandLine = commandLine
                    )
                }.filter { snapshot ->
                    snapshot.pid != studioPid &&
                        (snapshot.commandLine.isNotBlank() || snapshot.executablePath.isNotBlank()) &&
                        !snapshot.isStudioProcess()
                }.toList()
            }
        } catch (_: Exception) {
            null
        }
    }

    /**
     * 跨平台启动应用，并支持自定义安装路径与环境隔离。
     */
    fun launch(
        installationPath: String?,
        defaultMacApp: String,
        defaultWinExe: String,
        environment: Map<String, String>? = null
    ): Boolean {
        return when {
            isWindows -> launchWindows(installationPath, defaultMacApp, defaultWinExe, environment)
            isMac -> launchMac(installationPath, defaultMacApp, environment)
            else -> launchLinux(installationPath, defaultMacApp, defaultWinExe, environment)
        }
    }

    private fun launchWindows(
        installationPath: String?,
        defaultAppName: String,
        defaultExecutableName: String,
        environment: Map<String, String>?
    ): Boolean {
        val customPath = installationPath?.trim()?.takeIf(String::isNotEmpty)
        val target = if (customPath != null) {
            resolveExecutable(File(customPath), defaultExecutableName) ?: return false
        } else {
            val userHome = System.getProperty("user.home").orEmpty()
            val localAppData = System.getenv("LOCALAPPDATA") ?: "$userHome/AppData/Local"
            val programFiles = System.getenv("ProgramFiles") ?: "C:\\Program Files"
            val programFilesX86 = System.getenv("ProgramFiles(x86)")
            val candidateDirs = buildList {
                add(File(localAppData, "Programs/$defaultAppName"))
                add(File(localAppData, "Programs/${defaultAppName.lowercase()}"))
                add(File(programFiles, defaultAppName))
                add(File(programFiles, defaultAppName.lowercase()))
                if (programFilesX86 != null) {
                    add(File(programFilesX86, defaultAppName))
                    add(File(programFilesX86, defaultAppName.lowercase()))
                }
            }
            candidateDirs.firstNotNullOfOrNull { resolveExecutable(it, defaultExecutableName) }
                ?: findExecutableOnPath(defaultExecutableName) ?: return false
        }
        return runLaunchCommand(listOf(target.absolutePath), environment, waitForExit = false, workingDir = target.parentFile)
    }

    private fun launchMac(
        installationPath: String?,
        defaultAppName: String,
        environment: Map<String, String>?
    ): Boolean {
        val customPath = installationPath?.trim()?.takeIf(String::isNotEmpty)
        if (customPath != null && File(customPath).isFile) {
            val file = File(customPath)
            return runLaunchCommand(listOf(file.absolutePath), environment, waitForExit = false, workingDir = file.parentFile)
        }
        val targetApp = if (customPath != null) {
            File(customPath).takeIf(File::isDirectory) ?: return false
        } else {
            val systemApp = File("/Applications/$defaultAppName.app")
            val userApp = File(System.getProperty("user.home"), "Applications/$defaultAppName.app")
            listOf(systemApp, userApp).firstOrNull(File::isDirectory)
        }

        if (targetApp != null) {
            val openCommand = buildList {
                add("/usr/bin/open")
                add("-n")
                environment?.forEach { (key, value) ->
                    add("--env")
                    add("$key=$value")
                }
                add(targetApp.absolutePath)
            }
            val ok = runLaunchCommand(openCommand, environment, waitForExit = true)
            if (ok) return true
            // 若 open --env 遭遇旧系统或参数异常，降级尝试无 --env 的标准 open 命令
            if (!environment.isNullOrEmpty()) {
                val fallbackOpen = listOf("/usr/bin/open", "-n", targetApp.absolutePath)
                if (runLaunchCommand(fallbackOpen, environment, waitForExit = true)) return true
            }
            return false
        } else {
            val openCommand = buildList {
                add("/usr/bin/open")
                add("-n")
                environment?.forEach { (key, value) ->
                    add("--env")
                    add("$key=$value")
                }
                add("-a")
                add(defaultAppName)
            }
            return runLaunchCommand(openCommand, environment, waitForExit = true)
        }
    }

    private fun launchLinux(
        installationPath: String?,
        defaultAppName: String,
        defaultWinExe: String,
        environment: Map<String, String>?
    ): Boolean {
        val executableName = defaultWinExe.removeSuffix(".exe")
        val customPath = installationPath?.trim()?.takeIf(String::isNotEmpty)
        val command = if (customPath != null) {
            val target = resolveExecutable(File(customPath), executableName)
                ?: resolveExecutable(File(customPath), defaultAppName)
                ?: return false
            listOf(target.absolutePath)
        } else {
            listOf(defaultAppName.lowercase().replace(' ', '-'))
        }
        return runLaunchCommand(command, environment, waitForExit = false)
    }

    private fun resolveExecutable(path: File, executableName: String): File? {
        return when {
            path.isFile -> path
            path.isDirectory -> File(path, executableName).takeIf(File::isFile)
                ?: File(path, "_/$executableName").takeIf(File::isFile)
            else -> null
        }
    }

    private fun findExecutableOnPath(executableName: String): File? {
        val pathValue = System.getenv("PATH").orEmpty()
        return pathValue.split(File.pathSeparatorChar)
            .asSequence()
            .map { directory -> File(directory, executableName) }
            .firstOrNull(File::isFile)
    }

    private fun runLaunchCommand(
        command: List<String>,
        environment: Map<String, String>?,
        waitForExit: Boolean,
        workingDir: File? = null
    ): Boolean {
        return try {
            val processBuilder = ProcessBuilder(command)
            processBuilder.redirectOutput(ProcessBuilder.Redirect.DISCARD)
            processBuilder.redirectError(ProcessBuilder.Redirect.DISCARD)
            if (workingDir != null && workingDir.isDirectory) {
                processBuilder.directory(workingDir)
            }
            processBuilder.environment().remove("CLOUD_CODE_URL")
            environment?.forEach { (key, value) -> processBuilder.environment()[key] = value }
            val process = processBuilder.start()
            val success = if (waitForExit) {
                val exited = process.waitFor(COMMAND_TIMEOUT_MILLIS, TimeUnit.MILLISECONDS)
                if (!exited) {
                    process.destroy()
                    if (process.isAlive) {
                        process.destroyForcibly()
                    }
                    false
                } else {
                    process.exitValue() == 0
                }
            } else {
                val exited = process.waitFor(300, TimeUnit.MILLISECONDS)
                !exited || process.exitValue() == 0
            }
            if (success) {
                invalidateSnapshotCache()
            }
            success
        } catch (_: Exception) {
            false
        }
    }

    private fun runCommand(vararg command: String): Boolean {
        var process: Process? = null
        return try {
            val processBuilder = ProcessBuilder(*command)
            processBuilder.redirectOutput(ProcessBuilder.Redirect.DISCARD)
            processBuilder.redirectError(ProcessBuilder.Redirect.DISCARD)
            process = processBuilder.start()
            val completed = process.waitFor(COMMAND_TIMEOUT_MILLIS, TimeUnit.MILLISECONDS)
            if (!completed) {
                process.destroy()
                if (process.isAlive) {
                    process.destroyForcibly()
                }
                false
            } else {
                process.exitValue() == 0
            }
        } catch (_: Exception) {
            process?.destroyForcibly()
            false
        }
    }

    private data class ProcessSnapshot(
        val pid: Long,
        val parentPid: Long?,
        val executablePath: String,
        val commandLine: String
    ) {
        fun matches(matchPatterns: List<String>, excludePatterns: List<String>): Boolean {
            if (matchPatterns.isEmpty()) return false
            val normalizedCommand = commandLine.replace('\\', '/').lowercase()
            val normalizedExe = executablePath.replace('\\', '/').lowercase()
            val exeName = File(executablePath).name.lowercase()

            val excluded = excludePatterns.any { pattern ->
                val normPat = pattern.replace('\\', '/').lowercase()
                normalizedCommand.contains(normPat) || normalizedExe.contains(normPat)
            }
            if (excluded) return false

            return matchPatterns.any { pattern ->
                val normalizedPattern = pattern.replace('\\', '/').lowercase()
                if (normalizedPattern.endsWith(".exe") && !normalizedPattern.contains('/')) {
                    exeName.equals(normalizedPattern, ignoreCase = true) ||
                            File(commandLine.substringBefore(' ').trim('"', '\'')).name.equals(normalizedPattern, ignoreCase = true) ||
                            normalizedCommand.contains("/$normalizedPattern") ||
                            normalizedCommand.startsWith(normalizedPattern) ||
                            normalizedCommand.contains(" $normalizedPattern")
                } else {
                    normalizedCommand.contains(normalizedPattern) || normalizedExe.contains(normalizedPattern)
                }
            }
        }

        fun isStudioProcess(): Boolean {
            return commandLine.contains("antigravity-studio", ignoreCase = true) ||
                commandLine.contains("Antigravity Studio", ignoreCase = true) ||
                commandLine.contains("AntigravityStudio", ignoreCase = true) ||
                executablePath.contains("antigravity-studio", ignoreCase = true) ||
                executablePath.contains("Antigravity Studio", ignoreCase = true) ||
                executablePath.contains("AntigravityStudio", ignoreCase = true)
        }
    }
}
