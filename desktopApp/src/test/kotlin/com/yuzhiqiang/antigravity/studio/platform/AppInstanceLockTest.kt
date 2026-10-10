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
}
