package com.yuzhiqiang.antigravity.host.process

import com.yuzhiqiang.antigravity.domain.model.host.PortProcessOwner
import com.yuzhiqiang.antigravity.domain.model.host.ProcessCommandInfo
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class DefaultPortProcessProbeTest {
    private val probe = DefaultPortProcessProbe(
        osName = "mac os x",
        commandRunner = { error("解析测试不应执行系统命令") },
        processInfoReader = { error("解析测试不应读取真实进程") },
        fileExists = { false }
    )

    @Test
    fun parsesLsofOutputCorrectly() {
        val lsofLines = listOf(
            "COMMAND     PID       USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME",
            "language_ 96130 yuzhiqiang  197u  IPv4 0x1a86e5a332bea49d      0t0  TCP 127.0.0.1:63679->127.0.0.1:8331 (ESTABLISHED)",
            "agy       96717 yuzhiqiang  216u  IPv4  0x69f6f539f54ead7      0t0  TCP 127.0.0.1:63722->127.0.0.1:8331 (ESTABLISHED)",
            "java      98817 yuzhiqiang  140u  IPv6 0x9a965e2039de13e9      0t0  TCP 127.0.0.1:8331->127.0.0.1:63679 (ESTABLISHED)"
        )

        val parsed = probe.parseLsofOutput(lsofLines, proxyPort = 8331)
        assertEquals(2, parsed.size)
        assertEquals(PortProcessOwner("96130", "language_"), parsed[63679])
        assertEquals(PortProcessOwner("96717", "agy"), parsed[63722])
    }

    @Test
    fun parsesWindowsNetstatOutputCorrectly() {
        val netstatLines = listOf(
            "Active Connections",
            "  Proto  Local Address          Foreign Address        State           PID",
            "  TCP    127.0.0.1:63722        127.0.0.1:8331         ESTABLISHED     96717",
            "  TCP    127.0.0.1:63679        127.0.0.1:8331         ESTABLISHED     96130",
            "  TCP    127.0.0.1:8331         127.0.0.1:63722        ESTABLISHED     8888"
        )
        val parsed = probe.parseWindowsNetstatOutput(netstatLines, proxyPort = 8331)
        assertEquals(2, parsed.size)
        assertEquals(PortProcessOwner("96717", "netstat"), parsed[63722])
        assertEquals(PortProcessOwner("96130", "netstat"), parsed[63679])
    }

    @Test
    fun macConnectionsSelectAvailableBinaryAndFilterReverseConnections() {
        val commands = mutableListOf<List<String>>()
        val adapter = DefaultPortProcessProbe(
            osName = "mac os x",
            commandRunner = {
                commands += it
                listOf(
                    "agy 96717 user 216u IPv4 0x1 0t0 TCP 127.0.0.1:63722->127.0.0.1:24321 (ESTABLISHED)",
                    "java 98817 user 140u IPv4 0x2 0t0 TCP 127.0.0.1:24321->127.0.0.1:63722 (ESTABLISHED)"
                )
            },
            processInfoReader = { null },
            fileExists = { it == "/usr/bin/lsof" }
        )
        assertEquals(mapOf(63722 to PortProcessOwner("96717", "agy")), adapter.connections(24321))
        assertEquals(listOf(listOf("/usr/bin/lsof", "-nP", "-iTCP:24321", "-sTCP:ESTABLISHED")), commands)
    }

    @Test
    fun linuxFallbackParsesBatchCommandsAndPreservesPathsWithSpaces() {
        val commands = mutableListOf<List<String>>()
        val adapter = DefaultPortProcessProbe(
            osName = "linux",
            commandRunner = {
                commands += it
                listOf(" 123 /opt/Visual Studio Code/bin/code --arg", " 456 /usr/bin/agy --hub", "invalid")
            },
            processInfoReader = { null },
            fileExists = { false }
        )
        assertEquals(
            mapOf(
                "123" to ProcessCommandInfo(commandLine = "/opt/Visual Studio Code/bin/code --arg"),
                "456" to ProcessCommandInfo(commandLine = "/usr/bin/agy --hub")
            ), adapter.commandInfo(listOf("123", "456"))
        )
        assertEquals(listOf(listOf("ps", "-p", "123,456", "-o", "pid=,command=")), commands)
    }

    @Test
    fun windowsConnectionsAndFallbackReturnValuesForRequestedPidsOnly() {
        val commands = mutableListOf<List<String>>()
        val adapter = DefaultPortProcessProbe(
            osName = "windows 11",
            commandRunner = {
                commands += it
                if (it.first() == "cmd.exe") {
                    listOf(" TCP 127.0.0.1:63722 127.0.0.1:8331 ESTABLISHED 123")
                } else {
                    listOf("\"Code.exe\",\"123\",\"Console\",\"1\",\"100,000 K\"", "\"unrelated.exe\",\"999\",\"Console\",\"1\",\"100 K\"")
                }
            },
            processInfoReader = { null },
            fileExists = { error("Windows 无需查找 lsof") }
        )
        assertEquals(mapOf(63722 to PortProcessOwner("123", "netstat")), adapter.connections(8331))
        assertEquals(
            mapOf("123" to ProcessCommandInfo("Code.exe", "Code.exe"), "456" to ProcessCommandInfo()),
            adapter.commandInfo(listOf("123", "456"))
        )
        adapter.commandInfo(listOf("123"))
        assertEquals(listOf("cmd.exe", "/c", "netstat -ano -p tcp | findstr :8331"), commands[0])
        assertEquals(listOf("tasklist", "/FO", "CSV", "/NH"), commands[1])
        assertEquals(listOf("tasklist", "/FO", "CSV", "/NH", "/FI", "PID eq 123"), commands[2])
    }

    @Test
    fun unsupportedSystemAndEmptyBatchDoNotRunCommands() {
        val adapter = DefaultPortProcessProbe(
            osName = "unsupported",
            commandRunner = { error("当前查询无需命令") },
            processInfoReader = { null },
            fileExists = { error("当前查询无需文件访问") }
        )
        assertEquals(emptyMap(), adapter.connections(8331))
        assertEquals(emptyMap(), adapter.commandInfo(listOf("123")))
        assertEquals(emptyMap(), adapter.commandInfo(emptyList()))
        assertNull(adapter.processInfo("123"))
    }

    @Test
    fun processSnapshotIsReadThroughInjectedReaderWithoutCommands() {
        val expected = ProcessCommandInfo(commandName = "/usr/bin/agy", arguments = listOf("--hub"))
        val adapter = DefaultPortProcessProbe(
            osName = "linux",
            commandRunner = { error("快照查询不应执行命令") },
            processInfoReader = { if (it == "123") expected else null },
            fileExists = { false }
        )
        assertEquals(expected, adapter.processInfo("123"))
        assertNull(adapter.processInfo("456"))
    }
}
