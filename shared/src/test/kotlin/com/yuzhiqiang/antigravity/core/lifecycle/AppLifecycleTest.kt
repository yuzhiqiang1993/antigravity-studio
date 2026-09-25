package com.yuzhiqiang.antigravity.core.lifecycle

import kotlin.test.Test
import kotlin.test.assertTrue

class AppLifecycleTest {

    @Test
    fun testShutdownIsIdempotentAndSafe() {
        try {
            // 多次调用 shutdown 不会抛出未捕获异常
            AppLifecycle.shutdown()
            AppLifecycle.shutdown()
            assertTrue(true, "AppLifecycle.shutdown 必须幂等且安全")
        } finally {
            AppLifecycle.resetForTesting()
        }
    }
}
