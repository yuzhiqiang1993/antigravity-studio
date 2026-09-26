package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo

/**
 * 宿主平台系统级凭据（如 macOS Keychain、Windows Credential Manager）存储与恢复接口。
 * 业务应用层只持有抽象句柄与操作契约，不接触平台敏感细节。
 */
interface SystemCredentialOperations {
    fun capture(): Result<AutoCloseable>
    fun inject(account: AccountInfo): Result<Unit>
    fun restore(snapshot: AutoCloseable): Result<Unit>
}
