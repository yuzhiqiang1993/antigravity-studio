package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService
import com.yuzhiqiang.antigravity.domain.model.account.AccountImportSummary
import kotlinx.coroutines.flow.MutableStateFlow

internal class FakeAccountAuthenticationService : AccountAuthenticationService {
    override val isAuthorizing = MutableStateFlow(false)
    override val authUrl = MutableStateFlow<String?>(null)
    var importedToken: String? = null
    var importResult: Result<Unit> = Result.success(Unit)
    var cancellationCount = 0
    var manualCallback: String? = null
    override suspend fun authorize(openBrowserDirectly: Boolean, onAuthUrlReady: ((String) -> Unit)?) = importResult
    override suspend fun importRefreshToken(token: String): Result<Unit> {
        importedToken = token
        return importResult
    }
    override suspend fun importBatch(rawText: String) = AccountImportSummary(0, 0)
    override fun submitManualCallback(callbackUrl: String): Boolean {
        manualCallback = callbackUrl
        return true
    }
    override fun cancelAuthorization() { cancellationCount++ }
}
