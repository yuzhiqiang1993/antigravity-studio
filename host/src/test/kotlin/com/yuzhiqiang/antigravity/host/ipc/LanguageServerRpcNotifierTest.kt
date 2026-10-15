package com.yuzhiqiang.antigravity.host.ipc

import com.yuzhiqiang.antigravity.domain.model.host.HostType
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class LanguageServerRpcNotifierTest {

    @Test
    fun reinjectionIsThrottledWithinInterval() {
        // 每次重注入都会让客户端重新拉取模型目录，必须节流，否则每轮巡检都产生一次回源请求
        val now = 1_000_000L
        assertTrue(LanguageServerRpcNotifier.isWithinReinjectionThrottle(now - 1_000L, now))
        assertTrue(LanguageServerRpcNotifier.isWithinReinjectionThrottle(now - 59_999L, now))
        assertFalse(LanguageServerRpcNotifier.isWithinReinjectionThrottle(now - 60_000L, now))
        assertFalse(LanguageServerRpcNotifier.isWithinReinjectionThrottle(null, now))
    }

    @Test
    fun throttleRecordsForExitedProcessesArePruned() {
        val cache = mutableMapOf("111" to 1L, "222" to 2L)

        // 只有 111 还活着：残留记录会让复用同一 PID 的新进程被误判为「刚注入过」而跳过
        LanguageServerRpcNotifier.pruneReinjectionTimestamps(cache, listOf("111"))

        assertEquals(setOf("111"), cache.keys.toSet())
    }

    @Test
    fun classifiesKnownLanguageServerProcessLinesByHost() {
        assertEquals(
            HostType.APP,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/Applications/Antigravity.app/Contents/Resources/bin/language_server --subclient_type hub"
            )
        )
        assertEquals(
            HostType.APP,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/Applications/Antigravity.app/Contents/Resources/bin/language_server --add-dir=/tmp/.vscode"
            )
        )
        assertEquals(
            HostType.IDE,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/Applications/Antigravity IDE.app/Contents/Resources/bin/language_server --override_ide_name antigravity"
            )
        )
        assertEquals(
            HostType.IDE,
            LanguageServerRpcNotifier.classifyProcessLine(
                "C:\\Program Files\\Antigravity IDE\\resources\\app\\extensions\\antigravity\\bin\\language_server.exe --override_ide_name antigravity"
            )
        )
        assertEquals(
            HostType.IDE,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/Users/test/custom/extensions/antigravity/bin/language_server_macos_arm64 --override_ide_name antigravity"
            )
        )
        assertEquals(
            HostType.IDE,
            LanguageServerRpcNotifier.classifyProcessLine(
                "C:\\Users\\test\\extensions\\antigravity\\bin\\language_server_windows_x64.exe"
            )
        )
        assertEquals(
            HostType.IDE,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/usr/bin/language_server --app_data_dir=antigravity-ide"
            )
        )
        assertEquals(
            HostType.IDE,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/usr/bin/language_server --subclient_type=ide"
            )
        )
        assertEquals(
            HostType.EXTENSION,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/Users/test/.gemini/bin/agy --hub --hub-port=58085 --app_data_dir=antigravity"
            )
        )
    }
}
