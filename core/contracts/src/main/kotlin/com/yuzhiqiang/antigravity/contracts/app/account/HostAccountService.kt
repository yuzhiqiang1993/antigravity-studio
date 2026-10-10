package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

/**
 * 宿主激活账号管理服务契约接口。
 *
 * 负责追踪和同步宿主环境（桌面端 App/CLI 与 IDE 插件）中当前处于活跃登录态的 Google 账号。
 * 提供宿主账号状态流监听、前置切换准备以及宿主活跃账号快照获取。
 *
 * 线程安全：实现类必须保证并发安全，支持多线程或协程安全访问。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface HostAccountService {
    /** 宿主 App / CLI 环境中当前激活的账号邮箱状态流；未检测到或未激活时为 null。 */
    val appCliActiveEmail: StateFlow<String?>

    /** 宿主 IDE 插件环境中当前激活的账号邮箱状态流；未检测到或未激活时为 null。 */
    val ideActiveEmail: StateFlow<String?>

    /**
     * 触发异步同步宿主环境账号激活状态的任务。
     *
     * @return 负责执行同步生命周期的协程 [Job]
     */
    fun syncHostAccounts(): Job

    /**
     * 为即将执行的账号切换操作准备宿主环境。
     *
     * @param appCli 是否针对 App / CLI 环境进行切换前置准备
     * @param ide 是否针对 IDE 插件环境进行切换前置准备
     */
    fun prepareForSwitch(appCli: Boolean, ide: Boolean)

    /**
     * 获取当前各宿主环境中已激活的账号完整实体列表快照。
     *
     * @return 宿主中活跃账号的 [AccountInfo] 列表
     */
    fun currentHostActiveAccounts(): List<AccountInfo>
}
