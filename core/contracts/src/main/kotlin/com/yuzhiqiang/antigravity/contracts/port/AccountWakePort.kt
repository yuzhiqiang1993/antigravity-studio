package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget

data class AccountWakeCallResult(
    val model: String?,
    val responseText: String?,
    val isRateLimited: Boolean = false,
    val errorMessage: String? = null
)

interface AccountWakePort {
    /**
     * 向目标模型族发送问候测试请求以激活配额窗口
     */
    suspend fun wakeAccount(
        account: AccountInfo,
        target: AccountWakeTarget,
        model: String,
        token: String,
        projectId: String,
        prompt: String = "hi，你是什么模型"
    ): Result<AccountWakeCallResult>

    /**
     * 解析指定账号的 Google CloudCode 项目 ID
     */
    suspend fun resolveProjectId(account: AccountInfo, token: String): String
}
