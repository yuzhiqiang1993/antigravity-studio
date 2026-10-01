package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget

class FakeAccountWakePort(
    var wakeHandler: (suspend (AccountInfo, AccountWakeTarget, String) -> Result<AccountWakeCallResult>)? = null,
    var defaultProjectId: String = "fake-project"
) : AccountWakePort {
    val wakeCalls = mutableListOf<Triple<AccountInfo, AccountWakeTarget, String>>()

    override suspend fun wakeAccount(
        account: AccountInfo,
        target: AccountWakeTarget,
        model: String,
        token: String,
        projectId: String,
        prompt: String
    ): Result<AccountWakeCallResult> {
        wakeCalls.add(Triple(account, target, prompt))
        return wakeHandler?.invoke(account, target, prompt) ?: Result.success(
            AccountWakeCallResult(
                model = model,
                responseText = "Hello from model"
            )
        )
    }

    override suspend fun resolveProjectId(account: AccountInfo, token: String): String = defaultProjectId
}
