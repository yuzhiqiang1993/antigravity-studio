package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo

object NoOpSystemCredentialOperations : SystemCredentialOperations {
    override fun capture(): Result<AutoCloseable> = Result.success(AutoCloseable {})
    override fun inject(account: AccountInfo): Result<Unit> = Result.success(Unit)
    override fun restore(snapshot: AutoCloseable): Result<Unit> = Result.success(Unit)
}
