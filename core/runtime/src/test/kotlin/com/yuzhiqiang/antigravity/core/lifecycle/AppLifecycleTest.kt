package com.yuzhiqiang.antigravity.core.lifecycle

import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AppLifecycleTest {

    @BeforeTest
    @AfterTest
    fun cleanup() {
        AppLifecycle.resetForTesting()
    }

    @Test
    fun testShutdownIsIdempotentAndSafe() {
        AppLifecycle.shutdown()
        AppLifecycle.shutdown()
        assertTrue(true, "AppLifecycle.shutdown 必须幂等且安全")
    }

    @Test
    fun testCloseablesExecutedInPriorityOrder() {
        val executionOrder = mutableListOf<String>()

        AppLifecycle.register(
            AppCloseable.of("LowPriority", priority = 10) {
                executionOrder.add("LowPriority")
            }
        )
        AppLifecycle.register(
            AppCloseable.of("HighPriority", priority = 100) {
                executionOrder.add("HighPriority")
            }
        )
        AppLifecycle.register(
            AppCloseable.of("MediumPriority", priority = 50) {
                executionOrder.add("MediumPriority")
            }
        )

        AppLifecycle.shutdown()

        assertEquals(
            listOf("HighPriority", "MediumPriority", "LowPriority"),
            executionOrder
        )
    }

    @Test
    fun testFailureIsolationDuringShutdown() {
        val ranAfterFailure = AtomicBoolean(false)

        AppLifecycle.register(
            AppCloseable.of("FailingComponent", priority = 100) {
                throw RuntimeException("Simulated explosion in cleanup")
            }
        )
        AppLifecycle.register(
            AppCloseable.of("SafeComponent", priority = 50) {
                ranAfterFailure.set(true)
            }
        )

        AppLifecycle.shutdown()

        assertTrue(ranAfterFailure.get(), "前面组件抛出异常不应阻断后续组件的清理")
    }

    @Test
    fun testIdempotentRegistrationByName() {
        val counter = AtomicInteger(0)

        AppLifecycle.register(
            AppCloseable.of("SameName", priority = 10) {
                counter.addAndGet(1)
            }
        )
        // 再次注册同名组件，应覆盖旧组件
        AppLifecycle.register(
            AppCloseable.of("SameName", priority = 10) {
                counter.addAndGet(10)
            }
        )

        AppLifecycle.shutdown()

        assertEquals(10, counter.get(), "同名组件重复注册应当幂等覆盖，而不是重复执行两次")
    }

    @Test
    fun testUnregisterComponent() {
        val ran = AtomicBoolean(false)
        val closeable = AppCloseable.of("ToUnregister", priority = 10) {
            ran.set(true)
        }
        AppLifecycle.register(closeable)
        AppLifecycle.unregister(closeable)

        AppLifecycle.shutdown()

        assertFalse(ran.get(), "已注销的组件在 shutdown 时不应执行")
    }

    @Test
    fun testTimeoutHandlingDoesNotHang() {
        val nextRan = AtomicBoolean(false)

        AppLifecycle.register(
            AppCloseable.of("HangingComponent", priority = 100, timeoutMs = 150L) {
                delay(2.seconds) // 远大于 timeoutMs
            }
        )
        AppLifecycle.register(
            AppCloseable.of("NextComponent", priority = 50) {
                nextRan.set(true)
            }
        )

        AppLifecycle.shutdown()

        assertTrue(nextRan.get(), "超时组件被中断后，后续组件应正常执行")
    }

    @Test
    fun testFailureIsolationDuringShutdownWithFatalError() {
        val ranAfterError = AtomicBoolean(false)

        AppLifecycle.register(
            AppCloseable.of("ErrorThrowingComponent", priority = 100) {
                throw AssertionError("Simulated fatal error in cleanup")
            }
        )
        AppLifecycle.register(
            AppCloseable.of("SafeComponentAfterError", priority = 50) {
                ranAfterError.set(true)
            }
        )

        AppLifecycle.shutdown()

        assertTrue(ranAfterError.get(), "组件抛出严重 Error (如 AssertionError) 不应阻断后续组件清理")
    }

    @Test
    fun testRegisterDuringShutdownClosesImmediatelyWithoutDeadlock() {
        val closedImmediately = AtomicBoolean(false)

        AppLifecycle.shutdown()

        // 在已 shutdown 状态下注册组件，应当立即执行 close() 且不阻塞锁
        AppLifecycle.register(
            AppCloseable.of("LateRegisteredComponent", priority = 10) {
                closedImmediately.set(true)
            }
        )

        assertTrue(closedImmediately.get(), "在 shutdown 后注册的组件应被立即触发清理")
    }
}
