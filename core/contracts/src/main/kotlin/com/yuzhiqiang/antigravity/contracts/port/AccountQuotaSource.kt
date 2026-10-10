package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot

/**
 * 账号额度数据拉取端口（Port）契约接口。
 *
 * 遵循六边形架构，定义了由基础设施层（网络/本地进程 RPC）提供的账号额度数据源查询抽象。
 * 区分针对当前本地已激活账号的快速/本地探测与针对任意池内账号的远端 API 探测。
 *
 * 线程安全：实现类必须保证并发安全，挂起函数支持在任意协程上下文调度。
 * 生命周期：由依赖注入容器管理其实现类的单例生命周期。
 */
interface AccountQuotaSource {
    /**
     * 查询本地当前处于激活状态账号的实时配额快照。
     *
     * @param activeAccount 当前激活的账号信息
     * @return 成功返回额度快照 [AccountQuotaSnapshot]，拉取或解析失败返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun fetchActiveAccountQuota(activeAccount: AccountInfo): Result<AccountQuotaSnapshot>

    /**
     * 向远端服务端拉取指定账号最新的额度使用与配额快照。
     *
     * @param account 目标账号实体信息
     * @return 成功返回额度快照 [AccountQuotaSnapshot]，网络失败或凭据无效返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun fetchRemoteAccountQuota(account: AccountInfo): Result<AccountQuotaSnapshot>
}
