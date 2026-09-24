package com.yuzhiqiang.antigravity.session.domain.repository

import com.yuzhiqiang.antigravity.session.domain.model.SearchMatch
import com.yuzhiqiang.antigravity.session.domain.model.SessionDetail
import com.yuzhiqiang.antigravity.session.domain.model.SessionMessage
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary
import kotlinx.coroutines.flow.Flow

/**
 * 会话统一仓储契约
 */
interface SessionRepository {
    /** 观察会话列表响应式流 */
    val sessionsFlow: Flow<List<SessionSummary>>

    /**
     * 增量同步扫描：比对物理文件 mtime，将新增或修改的会话写入本地仓储
     * @param force 是否强制跳过 mtime 缓存全面重扫
     */
    suspend fun syncSessions(force: Boolean = false): Result<Int>

    /** 获取已发现的全部工作区路径列表 */
    suspend fun getAvailableWorkspaces(): List<String>

    /**
     * 获取指定会话完整详情
     */
    suspend fun getSessionDetail(sessionId: String): Result<SessionDetail>

    /**
     * 分页懒加载指定会话的历史消息步骤（游标分页，按需流式拉取）
     */
    suspend fun loadMessagesPaged(sessionId: String, offset: Int, limit: Int = 50): Result<List<SessionMessage>>

    /**
     * 全文检索历史消息正文
     */
    suspend fun searchContent(query: String, limit: Int = 50): Result<List<SearchMatch>>

    /** 重命名会话标题 */
    suspend fun renameSession(sessionId: String, newTitle: String): Result<Unit>

    /** 迁移会话到新工作区 */
    suspend fun moveSessionWorkspace(sessionId: String, newWorkspacePath: String): Result<Unit>

    /** 生成/建议智能标题 */
    suspend fun suggestAiTitle(
        sessionId: String,
        language: com.yuzhiqiang.antigravity.i18n.AppLanguage = com.yuzhiqiang.antigravity.i18n.I18nManager.currentLanguage,
        allowCloud: Boolean? = null
    ): Result<String>

    /** 切换会话置顶状态 */
    suspend fun togglePin(sessionId: String): Result<Unit>

    /** 删除会话集合 */
    suspend fun deleteSessions(sessionIds: List<String>): Result<List<String>>

    /** 修复异常/丢失索引的会话 */
    suspend fun fixBrokenSessions(): Result<Int>
}
