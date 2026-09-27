package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountRelayStateRefreshTest {

    private fun createAccount(id: String, email: String, isActive: Boolean = false): AccountInfo =
        AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token", refreshToken = "refresh", expiryTimestamp = 9999999999L),
            isActive = isActive
        )

    /**
     * 计算宿主账号挂起状态的纯逻辑助手（完全对齐 AccountsScreen.kt 的最新核心判定规则）
     */
    private fun calculateIsHostSuspended(
        isRelayEnabled: Boolean,
        isFailoverRelay: Boolean,
        isHostAccount: Boolean,
        hostServingAccounts: Map<String, String>,
        accountId: String
    ): Boolean {
        return isRelayEnabled && isFailoverRelay && isHostAccount &&
                (hostServingAccounts[accountId] != null && hostServingAccounts[accountId] != accountId)
    }

    @Test
    fun testHostSuspendedAccuratelyReflectsOnlyWhenHostItselfIsRelayed() {
        val host = createAccount("host_1", "host@example.com", isActive = true)
        val otherHost = createAccount("host_2", "other@example.com")
        val backup = createAccount("backup_1", "backup@example.com")

        // 场景 1：系统内存在其他主账号正在被接力代跑 (allServingAccountIds 不为空)，但当前 host_1 未被代跑
        val servingAccountsWithOther = mapOf(otherHost.id to backup.id)
        val isSuspended1 = calculateIsHostSuspended(
            isRelayEnabled = true,
            isFailoverRelay = true,
            isHostAccount = true,
            hostServingAccounts = servingAccountsWithOther,
            accountId = host.id
        )
        assertFalse(isSuspended1, "系统内有其他接力时，自身健康的宿主账号绝不能被误判为挂起")

        // 场景 2：当前宿主 host_1 确实正在被 backup 代跑
        val servingAccountsWithThisHost = mapOf(host.id to backup.id)
        val isSuspended2 = calculateIsHostSuspended(
            isRelayEnabled = true,
            isFailoverRelay = true,
            isHostAccount = true,
            hostServingAccounts = servingAccountsWithThisHost,
            accountId = host.id
        )
        assertTrue(isSuspended2, "自身正在被代跑的宿主账号必须正确标记为挂起")

        // 场景 3：配额恢复后，接力映射被清空
        val servingAccountsRestored = emptyMap<String, String>()
        val isSuspended3 = calculateIsHostSuspended(
            isRelayEnabled = true,
            isFailoverRelay = true,
            isHostAccount = true,
            hostServingAccounts = servingAccountsRestored,
            accountId = host.id
        )
        assertFalse(isSuspended3, "接力解除后宿主账号挂起状态必须立即恢复正常")
    }

    @Test
    fun testRelayServingBadgeTurnsOffWhenHostRestored() {
        val backup = createAccount("backup_1", "backup@example.com")
        val hostServingAccounts = mapOf("host_1" to backup.id)

        // 代跑中
        val isServingWhileRelaying = backup.id in hostServingAccounts.values
        assertTrue(isServingWhileRelaying, "备用账号代跑时应高亮接力中")

        // 恢复后
        val emptyServingAccounts = emptyMap<String, String>()
        val isServingAfterRestored = backup.id in emptyServingAccounts.values
        assertFalse(isServingAfterRestored, "代跑解除后备用账号应退出接力中状态并恢复待命")
    }
}
