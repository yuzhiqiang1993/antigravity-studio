package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import kotlinx.coroutines.runBlocking
import java.io.File
import java.net.Socket
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class LocalProxySecurityTest {

    @Test
    fun testHostValidationUnitRules() {
        assertTrue(LocalProxyServer.isAllowedHost(null))
        assertTrue(LocalProxyServer.isAllowedHost(""))
        assertTrue(LocalProxyServer.isAllowedHost("127.0.0.1"))
        assertTrue(LocalProxyServer.isAllowedHost("127.0.0.1:8080"))
        assertTrue(LocalProxyServer.isAllowedHost("localhost"))
        assertTrue(LocalProxyServer.isAllowedHost("localhost:3000"))
        assertTrue(LocalProxyServer.isAllowedHost("[::1]:9090"))
        assertTrue(LocalProxyServer.isAllowedHost("::1"))

        // DNS Rebinding 恶意域名攻击
        assertFalse(LocalProxyServer.isAllowedHost("rebind.evil.com"))
        assertFalse(LocalProxyServer.isAllowedHost("rebind.evil.com:8080"))
        assertFalse(LocalProxyServer.isAllowedHost("attacker.org"))
        assertFalse(LocalProxyServer.isAllowedHost("192.168.1.100:8080"))
    }

    @Test
    fun testOriginValidationUnitRules() {
        assertTrue(LocalProxyServer.isTrustedOrigin(null))
        assertTrue(LocalProxyServer.isTrustedOrigin(""))
        assertTrue(LocalProxyServer.isTrustedOrigin("null"))
        assertTrue(LocalProxyServer.isTrustedOrigin("http://localhost:3000"))
        assertTrue(LocalProxyServer.isTrustedOrigin("http://127.0.0.1:5173"))
        assertTrue(LocalProxyServer.isTrustedOrigin("https://localhost:8443"))
        assertTrue(LocalProxyServer.isTrustedOrigin("vscode-webview://abc123"))
        assertTrue(LocalProxyServer.isTrustedOrigin("chrome-extension://extension-id"))

        // 公网恶意跨域来源
        assertFalse(LocalProxyServer.isTrustedOrigin("https://evil.com"))
        assertFalse(LocalProxyServer.isTrustedOrigin("http://malicious.org:8080"))
        assertFalse(LocalProxyServer.isTrustedOrigin("http://attacker.com/csrf"))
    }

    @Test
    fun originRequiresExactLoopbackHostAndValidAuthority() {
        listOf("http://localhost.evil.example", "http://127.0.0.1.evil.example",
            "https://localhost@evil.example", "http://user@localhost", "http://localhost/path",
            "http://localhost?x=1", "http://localhost#x", "http://localhost:abc",
            "http://localhost:", "http://localhost:65536", "http://localhost:0", "http://[::1").forEach {
            assertFalse(LocalProxyServer.isTrustedOrigin(it), it)
        }
        listOf("http://localhost", "https://127.0.0.1:443", "http://[::1]:8080", "HTTP://LOCALHOST:1234").forEach {
            assertTrue(LocalProxyServer.isTrustedOrigin(it), it)
        }
    }

    @Test
    fun testLocalProxyBlocksUntrustedHostAndOrigin() {
        val root = File.createTempFile("security-test-", ".dir").apply {
            delete()
            mkdirs()
        }
        try {
            val store = ConfigStore(root)
            val server = LocalProxyServer(store)
            val port = runBlocking { server.start(24_899).getOrThrow() }
            try {
                // 1. 正常本地调用，无 Origin -> 200 OK，且绝不返回通配 '*' CORS
                val (normalCode, normalHeaders) = sendRawRequest(port, "GET", "/health", emptyMap())
                assertEquals(200, normalCode)
                assertNull(normalHeaders["access-control-allow-origin"], "无 Origin 请求不应随意抛出通配 CORS 头")

                // 2. 受信任本地 Origin -> 200 OK，精准回显 Origin
                val (trustedCode, trustedHeaders) = sendRawRequest(
                    port, "GET", "/health",
                    mapOf("Origin" to "http://localhost:3000")
                )
                assertEquals(200, trustedCode)
                assertEquals("http://localhost:3000", trustedHeaders["access-control-allow-origin"])

                // 3. 恶意跨域 Origin 访问 -> 403 Forbidden
                val (evilOriginCode, _) = sendRawRequest(
                    port, "GET", "/health",
                    mapOf("Origin" to "https://malicious.com")
                )
                assertEquals(403, evilOriginCode)

                val (suffixOriginCode, suffixHeaders) = sendRawRequest(
                    port, "OPTIONS", "/v1/chat/completions",
                    mapOf("Origin" to "http://localhost.evil.example")
                )
                assertEquals(403, suffixOriginCode)
                assertNull(suffixHeaders["access-control-allow-origin"])

                // 4. DNS Rebinding 恶意 Host 头 -> 403 Forbidden
                val (rebindCode, _) = sendRawRequest(
                    port, "GET", "/health",
                    mapOf("Host" to "rebind.evil.attacker.com")
                )
                assertEquals(403, rebindCode)

                // 5. OPTIONS 预检请求对受信任来源 -> 200 OK
                val (optionsCode, optionsHeaders) = sendRawRequest(
                    port, "OPTIONS", "/v1/chat/completions",
                    mapOf("Origin" to "http://127.0.0.1:5173")
                )
                assertEquals(200, optionsCode)
                assertEquals("http://127.0.0.1:5173", optionsHeaders["access-control-allow-origin"])

                // 6. OPTIONS 预检请求对恶意来源 -> 403 Forbidden
                val (evilOptionsCode, _) = sendRawRequest(
                    port, "OPTIONS", "/v1/chat/completions",
                    mapOf("Origin" to "https://evil.attacker.org")
                )
                assertEquals(403, evilOptionsCode)
            } finally {
                runBlocking { server.stop() }
            }
        } finally {
            root.deleteRecursively()
        }
    }

    private fun sendRawRequest(
        port: Int,
        method: String,
        path: String,
        headers: Map<String, String>
    ): Pair<Int, Map<String, String>> {
        Socket("127.0.0.1", port).use { socket ->
            val writer = socket.getOutputStream().bufferedWriter(Charsets.UTF_8)
            writer.write("$method $path HTTP/1.1\r\n")
            if ("Host" !in headers && "host" !in headers) {
                writer.write("Host: 127.0.0.1:$port\r\n")
            }
            for ((k, v) in headers) {
                writer.write("$k: $v\r\n")
            }
            writer.write("Connection: close\r\n\r\n")
            writer.flush()

            val reader = socket.getInputStream().bufferedReader(Charsets.UTF_8)
            val statusLine = reader.readLine() ?: error("No status line received")
            val parts = statusLine.split(" ")
            val code = parts.getOrNull(1)?.toIntOrNull() ?: error("Invalid status line: $statusLine")
            val respHeaders = mutableMapOf<String, String>()
            while (true) {
                val line = reader.readLine() ?: break
                if (line.isEmpty()) break
                val colon = line.indexOf(':')
                if (colon != -1) {
                    respHeaders[line.substring(0, colon).trim().lowercase()] = line.substring(colon + 1).trim()
                }
            }
            return code to respHeaders
        }
    }
}
