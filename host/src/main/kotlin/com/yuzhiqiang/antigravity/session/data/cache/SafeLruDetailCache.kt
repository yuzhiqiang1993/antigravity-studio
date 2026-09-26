package com.yuzhiqiang.antigravity.session.data.cache

import com.yuzhiqiang.antigravity.session.domain.model.SessionDetail
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * 协程线程安全且带硬性上限的重量级详情 LRU 缓存容器。
 *
 * 1. 采用 Mutex 保护双向链表，杜绝多协程调度并发读写破坏指针拓扑；
 * 2. 上限限制为 [maxEntries]（默认 10），配合首屏 50 步截断，将总体堆内存锚定在 < 4.5MB。
 */
class SafeLruDetailCache(private val maxEntries: Int = 10) {
    private val mutex = Mutex()
    private val cache = object : LinkedHashMap<String, SessionDetail>(maxEntries, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, SessionDetail>?): Boolean {
            return size > maxEntries
        }
    }

    suspend fun get(sessionId: String): SessionDetail? = mutex.withLock {
        cache[sessionId]
    }

    suspend fun put(sessionId: String, detail: SessionDetail) = mutex.withLock {
        cache[sessionId] = detail
    }

    suspend fun remove(sessionId: String): SessionDetail? = mutex.withLock {
        cache.remove(sessionId)
    }

    suspend fun clear() = mutex.withLock {
        cache.clear()
    }

    suspend fun size(): Int = mutex.withLock {
        cache.size
    }
}

