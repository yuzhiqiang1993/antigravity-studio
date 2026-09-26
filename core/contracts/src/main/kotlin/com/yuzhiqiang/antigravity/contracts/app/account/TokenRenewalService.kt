package com.yuzhiqiang.antigravity.contracts.app.account

interface TokenRenewalService {
    fun start()
    suspend fun refreshAccount(email: String): Result<Unit>
    suspend fun refreshAllNow(): Result<Int>
}
