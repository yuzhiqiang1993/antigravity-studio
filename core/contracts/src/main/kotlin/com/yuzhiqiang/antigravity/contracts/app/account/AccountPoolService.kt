package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.flow.StateFlow

/**
 * 账号池与接力调度服务契约。
 * 供 UI 表现层观察账号池状态、活跃承载映射与备用账号预览。
 */
interface AccountPoolService {
    /** 宿主主账号独立的接力服务映射 (hostAccountId -> servingAccountId) */
    val hostServingAccounts: StateFlow<Map<String, String>>

    /** 所有当前正在承载接力服务的账号 ID 集合 */
    val allServingAccountIds: StateFlow<Set<String>>

    /** 记录所有各宿主及模型族的活跃接力分配列表 (hostAccountId, servingAccountId, family) */
    val activeRelayAssignments: StateFlow<List<RelayServingAssignment>>

    /** 会话隔离模式下各会话绑定的账号 (sessionKey -> servingAccountId) */
    val sessionServingAccounts: StateFlow<Map<String, String>>

    /** 获取指定模型族或主账号的候选备用账号列表 */
    fun getTopRelayBackupAccounts(hostAccountId: String? = null, modelId: String? = null): List<AccountInfo>

    /** 重置代理层出口，恢复由主账号原生服务 */
    fun resetToHostActive()

    /** 检查各账号配额与冷却健康状态，并自动恢复已健康账号的接力映射 */
    fun checkAndRestoreHostRelay()

    /** 检查账号在指定模型族下是否处于限流冷却中 */
    fun isAccountRateLimited(accountId: String, family: String? = null): Boolean

    /** 解析会话的父级会话 ID（供 UI 层接力关联展示） */
    fun resolveParentSessionId(sessionId: String?): String? = null
}

/**
 * 宿主与模型族维度的活跃接力承载记录。
 */
data class RelayServingAssignment(
    val hostAccountId: String,
    val servingAccountId: String,
    val family: String
)
