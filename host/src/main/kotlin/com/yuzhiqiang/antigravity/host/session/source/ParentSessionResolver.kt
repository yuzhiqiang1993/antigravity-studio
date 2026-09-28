package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CancellationException
import java.io.File
import java.sql.DriverManager
import java.util.concurrent.ConcurrentHashMap

/**
 * 会话父子层级关系解析器：
 * 负责高效识别子代理（Subagent）与其派生宿主主会话（Parent Session）的绑定关系。
 */
object ParentSessionResolver : ParentSessionQuery {
    private const val TAG = "ParentSessionResolver"
    private const val NO_PARENT_SENTINEL = ""
    private const val MAX_CACHE_SIZE = 5000

    /**
     * 内存高速缓存：childSessionId -> parentSessionId (或 NO_PARENT_SENTINEL 表示确认为顶级无父会话)
     * 设置 5000 容量上限并按 LRU 顺序自动淘汰，防止长期运行内存无限增长。
     */
    private val parentCache = java.util.Collections.synchronizedMap(
        object : java.util.LinkedHashMap<String, String>(256, 0.75f, true) {
            override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean {
                return size > MAX_CACHE_SIZE
            }
        }
    )

    /**
     * 纯内存非阻塞查询（Hot Path 专用，零磁盘与数据库 I/O）
     */
    fun resolveCached(sessionId: String?): String? {
        if (sessionId.isNullOrBlank()) return null
        val cached = parentCache[sessionId] ?: return null
        return if (cached == NO_PARENT_SENTINEL) null else cached
    }

    /**
     * 显式注册会话父子关系（例如通过运行时调度、单元测试或扫描时调用）
     */
    fun registerParent(childSessionId: String, parentSessionId: String) {
        if (childSessionId.isNotBlank() && parentSessionId.isNotBlank() && childSessionId != parentSessionId) {
            parentCache[childSessionId] = parentSessionId
        }
    }

    /**
     * 标记会话无父会话（缓存负样本）
     */
    fun markNoParent(sessionId: String) {
        if (sessionId.isNotBlank()) {
            parentCache.putIfAbsent(sessionId, NO_PARENT_SENTINEL)
        }
    }

    override fun resolveParentSessionId(sessionId: String?): String? = resolveParentSessionId(sessionId, null)

    /**
     * 解析指定会话的父会话 ID（优先查缓存，未命中时查 SQLite 并缓存正负样本）。
     * 若该会话本身是顶级主会话或独立会话，则返回 null。
     */
    fun resolveParentSessionId(sessionId: String?, userHomeDir: File?): String? {
        if (sessionId.isNullOrBlank()) return null

        // 1. 优先从内存缓存中获取 (命中正向或负向标记)
        val cached = parentCache[sessionId]
        if (cached != null) {
            return if (cached == NO_PARENT_SENTINEL) null else cached
        }

        // 2. 查阅本地 conversation_summaries.db
        val home = userHomeDir ?: File(System.getProperty("user.home") ?: "")
        val dbFile = File(home, ".gemini/antigravity/conversation_summaries.db")
        if (!dbFile.exists() || !dbFile.isFile) {
            parentCache[sessionId] = NO_PARENT_SENTINEL
            return null
        }

        try {
            val props = java.util.Properties().apply {
                setProperty("open_mode", "1") // SQLITE_OPEN_READONLY
                setProperty("busy_timeout", "2000")
                setProperty("query_only", "true")
            }
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}", props).use { conn ->
                runCatching {
                    conn.createStatement().use { stmt ->
                        stmt.queryTimeout = 2
                        stmt.execute("PRAGMA busy_timeout = 2000; PRAGMA query_only = true;")
                    }
                }
                val sql = "SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = ? LIMIT 1"
                conn.prepareStatement(sql).use { pstmt ->
                    pstmt.setString(1, sessionId)
                    pstmt.executeQuery().use { rs ->
                        if (rs.next()) {
                            val parent = rs.getString("parent_conversation_id")?.trim()
                            if (!parent.isNullOrBlank() && parent != sessionId) {
                                parentCache[sessionId] = parent
                                AppLog.d(TAG) { "从索引库解析到会话父子映射: $sessionId -> $parent" }
                                return parent
                            }
                        }
                    }
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "解析会话父级失败: ${e.message}" }
        }

        parentCache[sessionId] = NO_PARENT_SENTINEL
        return null
    }

    /**
     * 清理缓存（供测试或环境重置时使用）
     */
    fun clearCache() {
        parentCache.clear()
    }
}
