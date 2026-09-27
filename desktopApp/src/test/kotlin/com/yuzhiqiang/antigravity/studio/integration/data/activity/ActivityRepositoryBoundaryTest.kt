package com.yuzhiqiang.antigravity.studio.integration.data.activity

import com.yuzhiqiang.antigravity.data.activity.*

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository

import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ActivityRepositoryBoundaryTest {
    @Test
    fun pageContractDoesNotExposeEngineLifecycleOrDirectWrites() {
        val names = ActivityRepository::class.java.methods.map { it.name }.toSet()
        assertFalse("initialize" in names)
        assertFalse("recordLog" in names)
        assertFalse("close" in names)
        assertTrue("getLogsPage" in names)
        assertTrue("configurePersistence" in names)
        assertTrue(ActivityRepository::class.java.isAssignableFrom(ManagedActivityRepository::class.java))
    }
}

