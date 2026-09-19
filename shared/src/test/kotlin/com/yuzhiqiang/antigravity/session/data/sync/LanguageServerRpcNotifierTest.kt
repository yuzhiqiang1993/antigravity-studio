package com.yuzhiqiang.antigravity.session.data.sync

import com.yuzhiqiang.antigravity.host.model.HostType
import kotlin.test.Test
import kotlin.test.assertEquals

class LanguageServerRpcNotifierTest {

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
            HostType.EXTENSION,
            LanguageServerRpcNotifier.classifyProcessLine(
                "/Users/test/.gemini/bin/agy --hub --hub-port=58085 --app_data_dir=antigravity"
            )
        )
    }
}
