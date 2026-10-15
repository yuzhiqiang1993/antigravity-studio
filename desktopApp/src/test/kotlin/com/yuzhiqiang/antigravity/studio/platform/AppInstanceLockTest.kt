package com.yuzhiqiang.antigravity.studio.platform

import org.junit.After
import org.junit.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AppInstanceLockTest {

    @After
    fun tearDown() {
        AppInstanceLock.release()
    }

    @Test
    fun testTryAcquireAndReleaseLifecycle() {
        val tempFile = java.io.File.createTempFile("app-instance-test-", ".lock")
        tempFile.deleteOnExit()

        // 第一次获取锁应成功
        assertTrue(AppInstanceLock.tryAcquire(tempFile), "首次获取单实例锁必须成功")
        assertTrue(AppInstanceLock.isLockHeld, "持有锁状态必须为 true")

        // 释放锁
        AppInstanceLock.release()
        assertFalse(AppInstanceLock.isLockHeld, "释放后状态必须为 false")

        // 释放后再次获取应再次成功
        assertTrue(AppInstanceLock.tryAcquire(tempFile), "释放锁后再次获取必须成功")
        AppInstanceLock.release()
    }

    @Test
    fun testWaitWindowReturnsImmediatelyWhenUncontended() {
        val tempFile = java.io.File.createTempFile("app-instance-wait-", ".lock")
        tempFile.deleteOnExit()

        val startedAt = System.currentTimeMillis()
        assertTrue(AppInstanceLock.tryAcquire(tempFile, waitMs = 3_000L), "无竞争时应立即拿到锁")
        val elapsed = System.currentTimeMillis() - startedAt

        assertTrue(elapsed < 1_000L, "无竞争时不应消耗完整等待窗口，实际耗时 ${elapsed}ms")
        AppInstanceLock.release()
    }

    @Test
    fun lockFailureIsRejectedInsteadOfFallingOpen() {
        // 锁文件所在路径不可写时，获取锁必然抛异常。
        // 此处必须返回 false 而不是放行：放行会让多实例并存，进而争抢同一代理端口与配置。
        val unwritable = java.io.File("/proc/definitely-not-writable/app.lock")
        assertFalse(
            AppInstanceLock.tryAcquire(unwritable),
            "锁机制失效时必须拒绝启动，不能放行"
        )
    }
}
