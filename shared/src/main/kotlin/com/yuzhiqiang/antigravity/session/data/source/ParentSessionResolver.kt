package com.yuzhiqiang.antigravity.session.data.source

import com.yuzhiqiang.antigravity.logging.AppLog
import java.io.File
import java.sql.DriverManager
import java.util.concurrent.ConcurrentHashMap

/**
 * 会话父子层级关系解析器：
 * 负责高效识别子代理（Subagent）与其派生宿主主会话（Parent Session）的绑定关系。
 */
object ParentSessionResolver {
    private const val TAG = "ParentSessionResolver"

    /**
     * 内存高速缓存：childSessionId -> parentSessionId
     */
    private val parentCache = ConcurrentHashMap<String, String>()

    /**
     * 显式注册会话父子关系（例如通过运行时调度、单元测试或扫描时调用）
     */
    fun registerParent(childSessionId: String, parentSessionId: String) {
        if (childSessionId.isNotBlank() && parentSessionId.isNotBlank() && childSessionId != parentSessionId) {
            parentCache[childSessionId] = parentSessionId
        }
    }

    /**
     * 解析指定会话的父会话 ID。
     * 若该会话本身是顶级主会话或独立会话，则返回 null。
     */
    fun resolveParentSessionId(sessionId: String?, userHomeDir: File? = null): String? {
        if (sessionId.isNullOrBlank()) return null

        // 1. 优先从内存缓存中获取
        parentCache[sessionId]?.let { return it }

        // 2. 查阅本地 conversation_summaries.db
        val home = userHomeDir ?: File(System.getProperty("user.home") ?: "")
        val dbFile = File(home, ".gemini/antigravity/conversation_summaries.db")
        if (!dbFile.exists() || !dbFile.isFile) return null

        try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 2
                    stmt.execute("PRAGMA busy_timeout = 2000; PRAGMA query_only = true;")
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
            }
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "解析会话父级失败: ${e.message}" }
        }

        return null
    }

    /**
     * 清理缓存（供测试或环境重置时使用）
     */
    fun clearCache() {
        parentCache.clear()
    }
}
