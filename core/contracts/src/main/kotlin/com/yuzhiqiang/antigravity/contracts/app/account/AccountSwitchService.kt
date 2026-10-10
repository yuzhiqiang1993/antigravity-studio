package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchReport
import kotlinx.coroutines.flow.StateFlow

/**
 * 跨宿主账号热切换与重启协调服务契约。
 *
 * 负责在 IDE、App、CLI 之间原子切换活跃认证身份，协调外部进程凭据落盘、环境刷新与进程安全重启。
 * 具备跨进程互斥锁保护，防止并发切换引发外部配置文件损坏或认证状态竞态。
 *
 * 线程安全：本契约的所有实现类必须保证并发安全，支持在后台协程安全调度。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface AccountSwitchService {
    /** 当前是否正在执行跨宿主账号切换与重启流程的状态流。 */
    val isSwitching: StateFlow<Boolean>

    /** 当前 IDE 宿主正在使用的活跃账号信息流；若未绑定或未检测到则为 null。 */
    val ideActiveAccount: StateFlow<AccountInfo?>

    /**
     * 执行跨宿主账号切换，并根据配置协同重启对应宿主进程。
     *
     * @param targetAccount 待切换为活跃身份的目标账号
     * @param applyToIde 是否将凭据同步应用至 Antigravity IDE 宿主
     * @param applyToAppCli 是否将凭据同步应用至独立桌面端与 CLI 宿主
     * @param restartIde 切换成功后是否自动重启 IDE 宿主以生效新凭据
     * @param restartApp 切换成功后是否自动重启 App 宿主
     * @param progressCallback 切换各阶段（如落锁、写盘、刷新、重启）的进度提示回调
     * @return 切换执行报告 [AccountSwitchReport]，包装于 [Result] 中
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun switchAccountWithRestart(
        targetAccount: AccountInfo,
        applyToIde: Boolean = true,
        applyToAppCli: Boolean = true,
        restartIde: Boolean = true,
        restartApp: Boolean = true,
        progressCallback: ((phase: String) -> Unit)? = null
    ): Result<AccountSwitchReport>
}

