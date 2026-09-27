package com.yuzhiqiang.antigravity.services.models

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotSame
import kotlin.test.assertSame

class ModelIdentityRegistryHolderTest {
    @Test
    fun instancesOwnIndependentSnapshotsAndRevisions() {
        val first = ModelIdentityRegistryHolder()
        val second = ModelIdentityRegistryHolder()
        val firstBefore = first.snapshot()
        val secondBefore = second.snapshot()
        first.updateConfig(AppConfig())
        assertNotSame(firstBefore, first.snapshot())
        assertSame(secondBefore, second.snapshot())
        assertEquals(1L, first.revision)
        assertEquals(0L, second.revision)
        first.reset()
        assertEquals(2L, first.revision)
        assertSame(secondBefore, second.snapshot())
    }
}
