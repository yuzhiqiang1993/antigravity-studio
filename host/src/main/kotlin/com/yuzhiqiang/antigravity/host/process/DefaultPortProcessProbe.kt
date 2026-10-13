package com.yuzhiqiang.antigravity.host.process

import com.yuzhiqiang.antigravity.contracts.port.PortProcessProbe
import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import com.yuzhiqiang.antigravity.domain.model.host.PortProcessOwner
import com.yuzhiqiang.antigravity.domain.model.host.ProcessCommandInfo
import com.yuzhiqiang.antigravity.logging.AppLog
import java.io.File

/** 操作系统 TCP 归属及进程命令信息适配器；不参与代理客户端分类。 */
class DefaultPortProcessProbe internal constructor(
    private val osName: String,
    private val commandRunner: (List<String>) -> List<String>,
    private val processInfoReader: (String) -> ProcessCommandInfo?,
    private val fileExists: (String) -> Boolean
) : PortProcessProbe {
    constructor() : this(
        osName = System.getProperty("os.name", "").lowercase(),
        commandRunner = ::runCommand,
        processInfoReader = ::readProcessInfo,
        fileExists = { File(it).exists() }
    )

    override fun connections(proxyPort: Int): Map<Int, PortProcessOwner> = when {
        osName.contains("mac") || osName.contains("linux") -> {
            val lsofBin = listOf("/usr/sbin/lsof", "/usr/bin/lsof", "lsof").firstOrNull(fileExists) ?: "lsof"
            parseLsofOutput(commandRunner(listOf(lsofBin, "-nP", "-iTCP:$proxyPort", "-sTCP:ESTABLISHED")), proxyPort)
        }
        osName.contains("win") -> parseWindowsNetstatOutput(
            commandRunner(listOf("cmd.exe", "/c", "netstat -ano -p tcp | findstr :$proxyPort")), proxyPort
        )
        else -> emptyMap()
    }

    override fun processInfo(pid: String): ProcessCommandInfo? = processInfoReader(pid)

    override fun commandInfo(pids: List<String>): Map<String, ProcessCommandInfo> {
        if (pids.isEmpty()) return emptyMap()
        val result = mutableMapOf<String, ProcessCommandInfo>()
        if (osName.contains("mac") || osName.contains("linux")) {
            val lines = commandRunner(listOf("ps", "-p", pids.joinToString(","), "-o", "pid=,command="))
            for (line in lines) {
                val trimmed = line.trim()
                val splitIdx = trimmed.indexOfFirst { it.isWhitespace() }
                if (splitIdx > 0) {
                    val pid = trimmed.substring(0, splitIdx).trim()
                    val cmdLine = trimmed.substring(splitIdx).trim()
                    result[pid] = ProcessCommandInfo(commandLine = cmdLine)
                }
            }
        } else if (osName.contains("win")) {
            // 权限受限时调用 tasklist 读取映像名称，不把平台返回文本泄漏给消费方。
            val pidSet = pids.toSet()
            val lines = if (pids.size == 1) {
                commandRunner(listOf("tasklist", "/FO", "CSV", "/NH", "/FI", "PID eq ${pids.first()}"))
            } else {
                commandRunner(listOf("tasklist", "/FO", "CSV", "/NH"))
            }
            val processNameByPid = mutableMapOf<String, String>()
            for (line in lines) {
                // 典型输出："Code.exe","96717","Console","1","100,000 K"
                val parts = line.split(",")
                if (parts.size >= 2) {
                    val imageName = parts[0].trim().trim('"')
                    val pid = parts[1].trim().trim('"')
                    processNameByPid[pid] = imageName
                }
            }
            for (pid in pids) {
                val imageName = processNameByPid[pid]
                val parentName = pid.toLongOrNull()?.let { pidLong ->
                    WindowsProcessUtils.getParentPid(pidLong)?.toString()
                }?.let { parentPid ->
                    processNameByPid[parentPid] ?: ProcessHandle.of(parentPid.toLongOrNull() ?: 0)
                        .flatMap { it.info().command() }
                        .map { File(it).name }
                        .orElse(null)
                }
                result[pid] = ProcessCommandInfo(
                    commandLine = imageName,
                    commandName = imageName,
                    parentCommandName = parentName
                )
            }
        }
        return result
    }

    // 静态预编译正则，避免热路径重复编译
    private val LSOF_TCP_ESTABLISHED_REGEX = Regex(
        """^(\S+)\s+(\d+)\s+.*[:.](\d+)->.*[:.](\d+)\s+\(ESTABLISHED\)""",
        RegexOption.IGNORE_CASE
    )
    private val NETSTAT_TCP_ESTABLISHED_REGEX = Regex(
        """^\s*TCP\s+\S+:(\d+)\s+\S+:(\d+)\s+ESTABLISHED\s+(\d+)""",
        RegexOption.IGNORE_CASE
    )

    /**
     * 解析 macOS / Linux lsof 输出，提取 (clientPort -> PortProcessOwner)
     *
     * 典型格式：
     * agy       96717 yuzhiqiang  216u  IPv4  0x...  0t0  TCP 127.0.0.1:63722->127.0.0.1:8331 (ESTABLISHED)
     * language_ 96130 yuzhiqiang  197u  IPv4  0x...  0t0  TCP 127.0.0.1:63679->127.0.0.1:8331 (ESTABLISHED)
     */
    internal fun parseLsofOutput(lines: List<String>, proxyPort: Int): Map<Int, PortProcessOwner> {
        val result = mutableMapOf<Int, PortProcessOwner>()
        for (line in lines) {
            val match = LSOF_TCP_ESTABLISHED_REGEX.find(line.trim())
            if (match != null) {
                val comm = match.groupValues[1]
                val pid = match.groupValues[2]
                val clientPort = match.groupValues[3].toIntOrNull()
                val destPort = match.groupValues[4].toIntOrNull()
                if (destPort == proxyPort && clientPort != null && clientPort != proxyPort) {
                    result[clientPort] = PortProcessOwner(pid, comm)
                }
            }
        }
        return result
    }

    /**
     * 解析 Windows netstat 输出
     *
     * 典型格式：
     * TCP    127.0.0.1:63722        127.0.0.1:8331         ESTABLISHED     96717
     */
    internal fun parseWindowsNetstatOutput(lines: List<String>, proxyPort: Int): Map<Int, PortProcessOwner> {
        val result = mutableMapOf<Int, PortProcessOwner>()
        for (line in lines) {
            val match = NETSTAT_TCP_ESTABLISHED_REGEX.find(line.trim())
            if (match != null) {
                val clientPort = match.groupValues[1].toIntOrNull()
                val destPort = match.groupValues[2].toIntOrNull()
                val pid = match.groupValues[3]
                if (destPort == proxyPort && clientPort != null && clientPort != proxyPort) {
                    result[clientPort] = PortProcessOwner(pid, "netstat")
                }
            }
        }
        return result
    }

    companion object {
        private const val TAG = "Host/PortProcessProbe"

        private fun readProcessInfo(pid: String): ProcessCommandInfo? {
            val pidLong = pid.toLongOrNull() ?: return null
            return try {
                val handle = ProcessHandle.of(pidLong).orElse(null) ?: return null
                val info = handle.info()
                val parentCommandName = if (System.getProperty("os.name", "").lowercase().contains("win")) {
                    WindowsProcessUtils.getParentPid(pidLong)?.let { parentPid ->
                        ProcessHandle.of(parentPid).flatMap { it.info().command() }.map { File(it).name }.orElse(null)
                    }
                } else {
                    handle.parent().map { p ->
                        p.info().command().orElse(null)?.let { File(it).name }
                    }.orElse(null)
                }
                ProcessCommandInfo(
                    commandLine = info.commandLine().orElse(null),
                    commandName = info.command().orElse(null),
                    arguments = info.arguments().orElse(null)?.toList(),
                    parentCommandName = parentCommandName
                )
            } catch (e: Exception) {
                AppLog.d(TAG) { "读取进程信息失败 [$pid]: ${e.message}" }
                null
            }
        }

        private fun runCommand(command: List<String>): List<String> = try {
            val result = ProcessCommand.runCommand(
                *command.toTypedArray(),
                timeoutSeconds = 2L,
                mergeStderr = true
            )
            if (result.isSuccess || result.output.isNotBlank()) {
                result.output.lineSequence().filter { it.isNotBlank() }.toList()
            } else {
                emptyList()
            }
        } catch (e: Exception) {
            AppLog.d(TAG) { "执行系统命令失败 [${command.firstOrNull()}]: ${e.message}" }
            emptyList()
        }
    }
}
