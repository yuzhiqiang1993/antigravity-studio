package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import kotlin.test.*

class ActivityClientSourceTest {
    @Test fun aliasesPreserveSpecificIdentityAndCredentialOwnership() {
        for (alias in listOf("VS Code", "vs code", "vscode", "Visual Studio Code", "visual_studio_code", "Antigravity Extension")) {
            val source = resolveActivityClientSource(alias)
            assertEquals(HostType.EXTENSION, source.hostType, alias)
            assertEquals(true, source.usesAppCliCredentials, alias)
        }
        for (alias in listOf("IntelliJ IDEA", "Android Studio", "JetBrains", "Zed", "Xcode")) {
            val source = resolveActivityClientSource(alias)
            assertNull(source.hostType, alias)
            assertEquals(false, source.usesAppCliCredentials, alias)
            assertEquals(alias, source.displayName)
        }
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromStringOrNull("Cockpit Plugin"))
        assertEquals(HostType.IDE, resolveActivityClientSource("Cockpit Plugin").hostType)
        for ((host, aliases) in mapOf(
            HostType.CLI to listOf("Antigravity CLI", "agy", "terminal"),
            HostType.APP to listOf("Antigravity 2.0", "Antigravity App", "antigravity-hub"),
            HostType.IDE to listOf("Antigravity IDE")
        )) {
            aliases.forEach { assertEquals(host, resolveActivityClientSource(it).hostType, it) }
        }
    }
    @Test fun unknownNamesAreNeverMatchedByBroadClientSubstrings() {
        for (name in listOf("company-client/1.0", "ideal", "zedify", "appetite", "customvscodeclient")) {
            val source = resolveActivityClientSource(name)
            assertNull(source.type, name)
            assertNull(source.hostType, name)
            assertNull(source.usesAppCliCredentials, name)
            assertEquals(name, source.displayName)
        }
        assertEquals("Unknown Client", resolveActivityClientSource(null).displayName)
        assertEquals("Unknown Client", resolveActivityClientSource(" ").displayName)
    }
    @Test fun generationAdmissionRequiresMethodAndEndpointEvidence() {
        val base = ActivityLog("id", method = "POST", path = "/v1/responses")
        assertTrue(base.isTopologyGenerationRequest())
        assertTrue(base.copy(path = "/v1internal:streamGenerateContent?alt=sse").isTopologyGenerationRequest())
        assertFalse(base.copy(method = "GET").isTopologyGenerationRequest())
        assertFalse(base.copy(path = "/v1/models").isTopologyGenerationRequest())
        assertFalse(base.copy(path = "/health").isTopologyGenerationRequest())
        assertFalse(base.copy(compressionState = ContextCompressionState.TITLE_GENERATION).isTopologyGenerationRequest())
    }
}
