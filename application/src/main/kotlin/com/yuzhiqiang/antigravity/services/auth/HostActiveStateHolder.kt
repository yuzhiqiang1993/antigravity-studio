package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 宿主环境活跃账号状态持有者（纯内存状态，彻底切断 UI-Engine 间装配环路）。
 */
class HostActiveStateHolder {
    private val _ideActiveEmail = MutableStateFlow<String?>(null)
    val ideActiveEmail: StateFlow<String?> = _ideActiveEmail.asStateFlow()

    private val _appCliActiveEmail = MutableStateFlow<String?>(null)
    val appCliActiveEmail: StateFlow<String?> = _appCliActiveEmail.asStateFlow()

    fun updateIdeActiveEmail(email: String?) {
        _ideActiveEmail.value = email
    }

    fun updateAppCliActiveEmail(email: String?) {
        _appCliActiveEmail.value = email
    }

    /**
     * 解析当前宿主活跃账号列表。
     * 严格复用现有 AccountDelegate 的业务算法：
     * 1. appCliEmail（Antigravity 2.0 / CLI）大小写无关优先匹配；
     * 2. ideEmail（旧版 Antigravity IDE）降级后置匹配；
     * 3. 若均未命中，回退至 accountStore.currentActiveAccount()；
     * 4. 若仍未命中但当前存在账号，保底回退至首个账号；
     * 5. 按 account.id 进行 distinctBy 去重，保持 Antigravity 2.0/CLI 账号最高优先级。
     */
    fun resolveActiveHostAccounts(accountStore: AccountPersistence): List<AccountInfo> {
        val allAccounts = accountStore.currentAccounts()
        val appCliEmail = _appCliActiveEmail.value
        val ideEmail = _ideActiveEmail.value
        val defaultActive = accountStore.currentActiveAccount()

        val list = mutableListOf<AccountInfo>()
        if (!appCliEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(appCliEmail, ignoreCase = true) }?.let { list.add(it) }
        }
        if (!ideEmail.isNullOrBlank()) {
            allAccounts.firstOrNull { it.email.equals(ideEmail, ignoreCase = true) }?.let { list.add(it) }
        }
        if (list.isEmpty() && defaultActive != null) {
            list.add(defaultActive)
        }
        if (list.isEmpty() && allAccounts.isNotEmpty()) {
            list.add(allAccounts.first())
        }
        return list.distinctBy { it.id }
    }
}
