package com.yuzhiqiang.antigravity.session

import com.yuzhiqiang.antigravity.session.data.cache.SafeLruDetailCache
import com.yuzhiqiang.antigravity.session.domain.model.SessionDetail
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import kotlinx.coroutines.*
import kotlin.test.*

class SafeLruDetailCacheTest {

    private fun createDummyDetail(id: String): SessionDetail {
        val summary = SessionSummary(
            id = id,
            title = "Test Session $id",
            sourceType = SessionSourceType.IDE,
            workspacePath = "/test/workspace",
            workspaceName = "workspace",
            stepCount = 5,
            totalTokens = 1000L,
            updatedAtEpochMillis = 1000L,
            createdAtEpochMillis = 1000L
        )
        return SessionDetail(
            summary = summary,
            messages = emptyList(),
            hasMoreSteps = false
        )
    }

    @Test
    fun testLruCapacityBound() {
        runBlocking {
            val cache = SafeLruDetailCache(maxEntries = 5)

            for (i in 1..8) {
                cache.put("s$i", createDummyDetail("s$i"))
            }

            assertEquals(5, cache.size())
            assertNull(cache.get("s1"))
            assertNull(cache.get("s2"))
            assertNull(cache.get("s3"))
            assertNotNull(cache.get("s4"))
            assertNotNull(cache.get("s8"))
        }
    }

    @Test
    fun testLruAccessOrder() {
        runBlocking {
            val cache = SafeLruDetailCache(maxEntries = 3)
            cache.put("s1", createDummyDetail("s1"))
            cache.put("s2", createDummyDetail("s2"))
            cache.put("s3", createDummyDetail("s3"))

            // 访问 s1，使得 s1 变为最近访问，s2 变为最久未访问
            assertNotNull(cache.get("s1"))

            // 放入 s4，应淘汰 s2
            cache.put("s4", createDummyDetail("s4"))

            assertEquals(3, cache.size())
            assertNotNull(cache.get("s1"))
            assertNull(cache.get("s2"))
            assertNotNull(cache.get("s3"))
            assertNotNull(cache.get("s4"))
        }
    }

    @Test
    fun testConcurrentAccess() {
        runBlocking {
            val cache = SafeLruDetailCache(maxEntries = 10)
            val jobs = mutableListOf<Job>()

            repeat(20) { workerId ->
                jobs += launch(Dispatchers.Default) {
                    repeat(50) { idx ->
                        val id = "worker_${workerId}_$idx"
                        cache.put(id, createDummyDetail(id))
                        cache.get(id)
                    }
                }
            }

            jobs.joinAll()
            assertTrue(cache.size() <= 10)
        }
    }

    @Test
    fun testRemoveAndClear() {
        runBlocking {
            val cache = SafeLruDetailCache(maxEntries = 5)
            cache.put("s1", createDummyDetail("s1"))
            cache.put("s2", createDummyDetail("s2"))

            assertEquals(2, cache.size())
            val removed = cache.remove("s1")
            assertNotNull(removed)
            assertEquals("s1", removed.summary.id)
            assertEquals(1, cache.size())

            cache.clear()
            assertEquals(0, cache.size())
        }
    }
}
