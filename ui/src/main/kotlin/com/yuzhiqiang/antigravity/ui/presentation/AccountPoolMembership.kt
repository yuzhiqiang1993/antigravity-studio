package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired

/**
 * 账号池成员判定：被显式排除或凭据已失效的账号都不参与调度，不计入池内候选。
 *
 * 该判定只影响运行时展示与统计，不写入 [AccountInfo] 的排除配置；
 * 账号重新登录、失效标记消除后会自动恢复池成员资格。
 */
object AccountPoolMembership {

    fun isMember(
        account: AccountInfo,
        snapshot: AccountQuotaSnapshot?,
        excludedAccountIds: Set<String>
    ): Boolean = account.id !in excludedAccountIds && !account.isCredentialExpired(snapshot)
}
