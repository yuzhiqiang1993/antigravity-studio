package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens

interface AccountTokenRefresher {
    suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo? = null): Result<OAuthTokens>
}
