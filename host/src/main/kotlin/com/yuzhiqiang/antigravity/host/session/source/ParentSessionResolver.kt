package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CancellationException
import java.io.File
import java.sql.DriverManager

/**
 * 会话父子层级关系解析器：
 * 负责高效识别子代理（Subagent）与其派生宿主主会话（Parent Session）的绑定关系。
 */
object ParentSessionResolver : ParentSessionQuery {
    private const val TAG = "ParentSessionResolver"
    private const val NO_PARENT_SENTINEL = ""
    private const val MAX_CACHE_SIZE = 5000

    /**
     * 负结果（无父会话）的缓存有效期。
     *
     * 宿主写入 conversation_summaries.db 的时机可能晚于子代理首个请求到达代理的时机，
     * 若把当时的「查不到父会话」长期缓存，该会话会被一直误判为主会话。因此负结果只保留
     * 极短时间（2.5 秒），使子代理时序差消除后能迅速重新查盘；正结果不受影响，长期有效。
     */
    private const val NEGATIVE_CACHE_TTL_MS = 10_000L

    private val SQLITE_PROPS = java.util.Properties().apply {
        setProperty("open_mode", "1") // SQLITE_OPEN_READONLY
        setProperty("busy_timeout", "2000")
        setProperty("query_only", "true")
    }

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

    /** 负缓存的写入时间戳，与 [parentCache] 中的 NO_PARENT_SENTINEL 条目一一对应。 */
    private val negativeCacheStamps = java.util.Collections.synchronizedMap(HashMap<String, Long>())

    /**
     * 宿主 brain 目录候选根（与 [DefaultSessionActivityProbe] 保持一致的来源集合）。
     * IDE / App / CLI 三种宿主各自使用独立根目录，需逐个探测。
     */
    private val BRAIN_ROOTS = listOf(
        ".gemini/antigravity/brain",
        ".gemini/antigravity-ide/brain",
        ".gemini/antigravity-cli/brain",
        ".antigravity/brain"
    )

    /**
     * 子代理启动瞬间由宿主写入的首条消息标记。
     *
     * 该消息由父会话通过 invoke_subagent 投递，落盘时机与子代理首个请求同毫秒，
     * 比 conversation_summaries.db 的父记录写入（实测滞后 8–33 秒）早得多，
     * 因此作为判定子代理身份的第一优先级信号。
     */
    private const val PARENT_AGENT_MARKER = "Message from Parent Agent"

    /** 从消息文件中提取父会话 ID（sender 字段）。 */
    private val SENDER_REGEX = Regex("\"sender\"\\s*:\\s*\"([^\"]+)\"")

    /** 单次扫描的消息文件上限，避免主会话文件过多时拖慢热路径。 */
    private const val MAX_MESSAGE_FILES_SCANNED = 12

    /**
     * 纯内存非阻塞查询（Hot Path 专用，零磁盘与数据库 I/O）
     *
     * 负结果超过 [NEGATIVE_CACHE_TTL_MS] 后视为未命中，调用方应重新查库。
     */
    fun resolveCached(sessionId: String?): String? {
        if (sessionId.isNullOrBlank()) return null
        val cached = parentCache[sessionId] ?: return null
        if (cached == NO_PARENT_SENTINEL) {
            isNegativeCacheAlive(sessionId)
            return null
        }
        return cached
    }

    /**
     * 判断该会话的负缓存是否仍在有效期内。
     * 超期时清除缓存条目，使后续查询回落到真实数据源。
     */
    private fun isNegativeCacheAlive(sessionId: String): Boolean {
        val stamp = negativeCacheStamps[sessionId] ?: return false
        if (System.currentTimeMillis() - stamp <= NEGATIVE_CACHE_TTL_MS) return true
        negativeCacheStamps.remove(sessionId)
        parentCache.remove(sessionId)
        return false
    }

    /**
     * 显式注册会话父子关系（例如通过运行时调度、单元测试或扫描时调用）
     */
    fun registerParent(childSessionId: String, parentSessionId: String) {
        if (childSessionId.isNotBlank() && parentSessionId.isNotBlank() && childSessionId != parentSessionId) {
            parentCache[childSessionId] = parentSessionId
            negativeCacheStamps.remove(childSessionId)
        }
    }

    /**
     * 标记会话无父会话（缓存负样本，受 [NEGATIVE_CACHE_TTL_MS] 限时约束）
     */
    fun markNoParent(sessionId: String) {
        if (sessionId.isNotBlank()) {
            val previous = parentCache.putIfAbsent(sessionId, NO_PARENT_SENTINEL)
            if (previous == null || previous == NO_PARENT_SENTINEL) {
                if (negativeCacheStamps.size >= MAX_CACHE_SIZE) negativeCacheStamps.clear()
                negativeCacheStamps[sessionId] = System.currentTimeMillis()
            }
        }
    }

    /**
     * 基于宿主 brain 目录的快速通道：毫秒级判定子代理身份并直接取得父会话 ID。
     *
     * 原理：父会话调用 invoke_subagent 时，宿主会在子代理 brain 目录下写入首条消息
     * （messageTitle 为 [PARENT_AGENT_MARKER]，sender 即父会话 ID），落盘时机与子代理
     * 首个请求同毫秒，比数据库父记录早 8–33 秒。因此这里先扫本地文件，命中即返回，
     * 无需等待数据库落库，也避免把「暂时查不到」误记为无父会话。
     *
     * 返回 null 表示未命中该通道（可能是主会话，或消息文件尚未落盘），调用方应回落到数据库查询。
     */
    private fun resolveParentFromMessages(sessionId: String, home: File): String? {
        for (root in BRAIN_ROOTS) {
            val messagesDir = File(home, "$root/$sessionId/.system_generated/messages")
            if (!messagesDir.isDirectory) continue
            val files = messagesDir.listFiles() ?: continue
            var scanned = 0
            for (file in files) {
                if (scanned >= MAX_MESSAGE_FILES_SCANNED) break
                if (!file.isFile || !file.name.endsWith(".json") || file.name == "read.json") continue
                scanned++
                val text = runCatching { file.readText() }.getOrNull() ?: continue
                if (!text.contains(PARENT_AGENT_MARKER)) continue
                val sender = SENDER_REGEX.find(text)?.groupValues?.get(1)?.trim()
                if (!sender.isNullOrBlank() && sender != sessionId) {
                    registerParent(sessionId, sender)
                    AppLog.d(TAG) { "从子代理首条消息解析到父子映射: $sessionId -> $sender" }
                    return sender
                }
            }
        }
        return null
    }

    /**
     * 基于父会话 subagents 目录的快速通道：
     * 父会话拉起子代理时，宿主会在父会话脑目录的 .system_generated/subagents/ 目录下写入
     * 以子会话 ID 命名的 JSON 元数据（包含 conversationId 与 role/typeName 描述）。
     * 该文件与子代理创建严格原子同步，优先探测此目录可彻底规避子代理 messages 目录写入时差。
     */
    private fun resolveParentFromSubagents(childSessionId: String, home: File): String? {
        for (root in BRAIN_ROOTS) {
            val brainDir = File(home, root)
            if (!brainDir.isDirectory) continue

            // 1. 优先探测当前已知父会话目录下的 subagents 映射（O(1) 绝对路径直读）
            val knownParents = parentCache.values.filter { it.isNotBlank() && it != childSessionId }.distinct()
            for (parentId in knownParents) {
                val subagentFile = File(brainDir, "$parentId/.system_generated/subagents/$childSessionId.json")
                if (subagentFile.isFile && subagentFile.exists()) {
                    registerParent(childSessionId, parentId)
                    AppLog.d(TAG) { "从已知父会话 subagents 目录解析到父子映射: $childSessionId -> $parentId" }
                    return parentId
                }
            }

            // 2. 扫描脑目录下的会话，检查是否存在该子代理的元数据映射文件
            val candidateDirs = brainDir.listFiles { f -> f.isDirectory } ?: continue
            for (dir in candidateDirs) {
                if (dir.name == childSessionId) continue
                val subagentFile = File(dir, ".system_generated/subagents/$childSessionId.json")
                if (subagentFile.isFile && subagentFile.exists()) {
                    val parentId = dir.name
                    registerParent(childSessionId, parentId)
                    AppLog.d(TAG) { "从会话 subagents 目录解析到父子映射: $childSessionId -> $parentId" }
                    return parentId
                }
            }
        }
        return null
    }

    override fun resolveParentSessionId(sessionId: String?): String? = resolveParentSessionId(sessionId, null)

    /**
     * 解析指定会话的父会话 ID（优先查缓存，未命中时查 SQLite 并缓存正负样本）。
     * 若该会话本身是顶级主会话或独立会话，则返回 null。
     */
    fun resolveParentSessionId(sessionId: String?, userHomeDir: File?): String? {
        if (sessionId.isNullOrBlank()) return null

        // 1. 优先从内存缓存中获取（正样本长期有效；负样本受 TTL 约束，过期后重新解析）
        val cached = parentCache[sessionId]
        if (cached != null) {
            if (cached != NO_PARENT_SENTINEL) return cached
            if (isNegativeCacheAlive(sessionId)) return null
        }

        val home = userHomeDir ?: File(System.getProperty("user.home") ?: "")

        // 2. 快速通道 1：扫描父会话 subagents 元数据（原子同步，无时序延迟）
        resolveParentFromSubagents(sessionId, home)?.let { return it }

        // 2.1 快速通道 2：扫描子代理首条消息，毫秒级取得父会话 ID
        //    该信号与子代理首个请求同毫秒落盘，早于数据库父记录 8–33 秒，
        //    因此必须排在数据库查询之前，避免首请求被误判为主会话。
        resolveParentFromMessages(sessionId, home)?.let { return it }

        // 3. 查阅本地 conversation_summaries.db
        val dbFile = File(home, ".gemini/antigravity/conversation_summaries.db")
        if (!dbFile.exists() || !dbFile.isFile) {
            markNoParent(sessionId)
            return null
        }

        try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}", SQLITE_PROPS).use { conn ->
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
                                registerParent(sessionId, parent)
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

        markNoParent(sessionId)
        return null
    }

    /**
     * 清理缓存（供测试或环境重置时使用）
     */
    fun clearCache() {
        parentCache.clear()
        negativeCacheStamps.clear()
    }

    /**
     * 仅供测试：把指定会话的负缓存判定为已过期，用于验证 TTL 过期后的重新查库行为，
     * 避免单元测试真实等待 [NEGATIVE_CACHE_TTL_MS]。
     */
    internal fun expireNegativeCacheForTest(sessionId: String) {
        if (negativeCacheStamps.containsKey(sessionId)) {
            negativeCacheStamps[sessionId] = System.currentTimeMillis() - NEGATIVE_CACHE_TTL_MS - 1_000L
        }
    }
}
