package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountPoolMembershipTest {

    private fun createAccount(
        id: String,
        status: AccountStatus = AccountStatus.STANDBY
    ): AccountInfo = AccountInfo(
        id = id,
        profile = AccountProfile(email = "$id@example.com", name = id, tier = AccountTier.PRO),
        tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
        status = status
    )

    @Test
    fun testHealthyAccountIsPoolMember() {
        val account = createAccount("healthy")

        assertTrue(
            AccountPoolMembership.isMember(account, null, emptySet()),
            "无异常的健康账号应在账号池内"
        )
    }

    @Test
    fun testCredentialExpiredAccountIsNotPoolMember() {
        val account = createAccount("expired", AccountStatus.EXPIRED)

        assertFalse(
            AccountPoolMembership.isMember(account, null, emptySet()),
            "凭据失效账号必须自动退出账号池"
        )
    }

    @Test
    fun testSnapshotUnauthorizedAccountIsNotPoolMember() {
        val account = createAccount("unauthorized")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isError = true,
            errorMessage = "HTTP 401 Unauthorized: Access Token 已失效"
        )

        assertFalse(
            AccountPoolMembership.isMember(account, snapshot, emptySet()),
            "快照呈现 401 的账号必须自动退出账号池"
        )
    }

    @Test
    fun testExplicitlyExcludedAccountIsNotPoolMember() {
        val account = createAccount("excluded")

        assertFalse(
            AccountPoolMembership.isMember(account, null, setOf(account.id)),
            "被显式排除的账号不属于账号池"
        )
    }

    @Test
    fun testNetworkErrorSnapshotStillCountsAsPoolMember() {
        val account = createAccount("network")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isError = true,
            errorMessage = "Connect to googleapis.com failed: timed out"
        )

        assertTrue(
            AccountPoolMembership.isMember(account, snapshot, emptySet()),
            "瞬时网络异常不代表凭据失效，账号应保留池成员资格"
        )
    }
}
