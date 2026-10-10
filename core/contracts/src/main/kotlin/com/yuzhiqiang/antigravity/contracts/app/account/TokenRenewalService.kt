package com.yuzhiqiang.antigravity.contracts.app.account

/**
 * 账号访问令牌自动续期与刷新服务契约接口。
 *
 * 负责后台定时巡检账号 Access Token 的有效期限，并在临近过期时自动利用 Refresh Token 进行静默续期。
 * 同时支持按需针对单个账号或全量账号触发即时强制刷新。
 *
 * 线程安全：实现类必须保证并发安全，挂起函数支持在任意协程上下文调度。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface TokenRenewalService {
    /**
     * 启动令牌后台自动巡检与续期定时任务。
     */
    fun start()

    /**
     * 针对指定邮箱的账号立即执行 Access Token 刷新。
     *
     * @param email 待刷新账号的邮箱地址
     * @return 成功返回 [Result.success]，若刷新失败或网络异常返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun refreshAccount(email: String): Result<Unit>

    /**
     * 立即触发全量账号的访问令牌批量刷新。
     *
     * @return 成功返回成功刷新令牌的账号总数 [Result.success]，若全部失败或发生严重异常返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun refreshAllNow(): Result<Int>
}
