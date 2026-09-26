package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountImportSummary
import kotlinx.coroutines.flow.StateFlow

interface AccountAuthenticationService {
    val isAuthorizing: StateFlow<Boolean>
    val authUrl: StateFlow<String?>
    suspend fun authorize(openBrowserDirectly: Boolean = true, onAuthUrlReady: ((String) -> Unit)? = null): Result<Unit>
    suspend fun importRefreshToken(token: String): Result<Unit>
    suspend fun importBatch(rawText: String): AccountImportSummary
    fun submitManualCallback(callbackUrl: String): Boolean
    fun cancelAuthorization()
}
