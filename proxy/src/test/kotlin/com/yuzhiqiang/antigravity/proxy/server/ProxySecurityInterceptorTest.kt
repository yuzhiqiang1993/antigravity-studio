package com.yuzhiqiang.antigravity.proxy.server

import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ProxySecurityInterceptorTest {

    @Test
    fun isAllowedHost_allowsLoopbackAndLocalhost() {
        assertTrue(ProxySecurityInterceptor.isAllowedHost("127.0.0.1"))
        assertTrue(ProxySecurityInterceptor.isAllowedHost("127.0.0.1:8321"))
        assertTrue(ProxySecurityInterceptor.isAllowedHost("localhost"))
        assertTrue(ProxySecurityInterceptor.isAllowedHost("localhost:8321"))
        assertTrue(ProxySecurityInterceptor.isAllowedHost("::1"))
        assertTrue(ProxySecurityInterceptor.isAllowedHost("[::1]:8321"))
        assertTrue(ProxySecurityInterceptor.isAllowedHost(null))
        assertTrue(ProxySecurityInterceptor.isAllowedHost(""))

        assertFalse(ProxySecurityInterceptor.isAllowedHost("example.com"))
        assertFalse(ProxySecurityInterceptor.isAllowedHost("192.168.1.100"))
        assertFalse(ProxySecurityInterceptor.isAllowedHost("0.0.0.0"))
        assertFalse(ProxySecurityInterceptor.isAllowedHost("malicious.site:8321"))
    }

    @Test
    fun isTrustedOrigin_allowsLocalAndExtensionOrigins() {
        assertTrue(ProxySecurityInterceptor.isTrustedOrigin(null))
        assertTrue(ProxySecurityInterceptor.isTrustedOrigin(""))
        assertTrue(ProxySecurityInterceptor.isTrustedOrigin("null"))
        assertTrue(ProxySecurityInterceptor.isTrustedOrigin("http://localhost:3000"))
        assertTrue(ProxySecurityInterceptor.isTrustedOrigin("http://127.0.0.1:8080"))
        assertTrue(ProxySecurityInterceptor.isTrustedOrigin("vscode-webview://vscode-app"))
        assertTrue(ProxySecurityInterceptor.isTrustedOrigin("chrome-extension://abcdefg"))

        assertFalse(ProxySecurityInterceptor.isTrustedOrigin("http://evil.com"))
        assertFalse(ProxySecurityInterceptor.isTrustedOrigin("https://evil.com"))
        assertFalse(ProxySecurityInterceptor.isTrustedOrigin("http://192.168.1.5:8080"))
        assertFalse(ProxySecurityInterceptor.isTrustedOrigin("javascript:alert(1)"))
    }

    @Test
    fun isHopExceeded_detectsLoopsOverOneHop() {
        assertFalse(ProxySecurityInterceptor.isHopExceeded(null))
        assertFalse(ProxySecurityInterceptor.isHopExceeded(""))
        assertFalse(ProxySecurityInterceptor.isHopExceeded("0"))
        assertFalse(ProxySecurityInterceptor.isHopExceeded("1"))
        assertTrue(ProxySecurityInterceptor.isHopExceeded("2"))
        assertTrue(ProxySecurityInterceptor.isHopExceeded("3"))
        assertFalse(ProxySecurityInterceptor.isHopExceeded("not-a-number"))
    }
}
