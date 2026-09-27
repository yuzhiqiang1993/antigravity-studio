package com.yuzhiqiang.antigravity.host.session

import com.yuzhiqiang.antigravity.host.session.cache.SafeLruDetailCache
import com.yuzhiqiang.antigravity.domain.model.session.*
import kotlinx.coroutines.*
import kotlin.test.*

class SafeLruDetailCacheTest {

    private fun createDetail(id: String): SessionDetail {
        val summary = SessionSummary(
            id = id,
            title = "Session $id",
            createdAtEpochMillis = 1000L,
            updatedAtEpochMillis = 2000L,
            workspacePath = "/test/workspace",
            workspaceName = "workspace",
            sourceType = SessionSourceType.IDE,
            stepCount = 1
        )
        return SessionDetail(
            summary = summary,
            messages = emptyList()
        )
    }

    @Test
    fun testEvictionWhenExceedingCapacity() {
        runBlocking {
        val cache = SafeLruDetailCache(maxEntries = 2)
        cache.put("1", createDetail("1"))
        cache.put("2", createDetail("2"))
        cache.put("3", createDetail("3"))

        assertEquals(2, cache.size())
        assertNull(cache.get("1"))
        assertNotNull(cache.get("2"))
        assertNotNull(cache.get("3"))
        }
    }
}
