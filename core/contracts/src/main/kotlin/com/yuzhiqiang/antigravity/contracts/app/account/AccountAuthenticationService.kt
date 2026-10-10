package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountImportSummary
import kotlinx.coroutines.flow.StateFlow

/**
 * 账号认证与登录服务契约接口。
 *
 * 负责 Google 账号 OAuth 授权生命周期编排、手动刷新令牌导入以及批量账号解析导入。
 * 支持浏览器自动引导与手动回跳 URL 回填双轨模式，对外暴露实时授权中状态与认证链接。
 *
 * 线程安全：实现类必须保证并发安全，挂起函数支持在任意协程上下文调度。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface AccountAuthenticationService {
    /** 当前是否正在进行 OAuth 网页端授权流程的状态流。 */
    val isAuthorizing: StateFlow<Boolean>

    /** 当前生成的待授权完整 OAuth URL 字符串流；未处于授权流程时为 null。 */
    val authUrl: StateFlow<String?>

    /**
     * 启动 Google OAuth 授权登录流程。
     *
     * @param openBrowserDirectly 是否直接调起系统默认浏览器打开授权页面
     * @param onAuthUrlReady 授权 URL 生成就绪后的回调函数，可用于 UI 复制链接或二维码展示
     * @return 成功返回 [Result.success]，认证失败或异常返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun authorize(openBrowserDirectly: Boolean = true, onAuthUrlReady: ((String) -> Unit)? = null): Result<Unit>

    /**
     * 通过外部传入的 Refresh Token 单个导入或更新账号凭据。
     *
     * @param token 待导入的 Google OAuth Refresh Token 字符串
     * @return 成功返回 [Result.success]，令牌无效或校验失败返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun importRefreshToken(token: String): Result<Unit>

    /**
     * 批量导入账号凭据（支持多行文本或 JSON 格式）。
     *
     * @param rawText 包含多个账号凭据的原始输入文本
     * @return 批量导入汇总结果 [AccountImportSummary]，包含成功数、失败数及跳过数
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun importBatch(rawText: String): AccountImportSummary

    /**
     * 手动提交 OAuth 回跳 URL（用于内置服务器未成功接收重定向时的兜底方案）。
     *
     * @param callbackUrl 包含 authorization code 等回调参数的完整 URL 字符串
     * @return 若该 URL 成功被当前认证会话消费则返回 true，否则返回 false
     */
    fun submitManualCallback(callbackUrl: String): Boolean

    /**
     * 取消当前正在进行的 OAuth 授权流程，并关闭本地临时 HTTP 监听端口。
     */
    fun cancelAuthorization()
}

