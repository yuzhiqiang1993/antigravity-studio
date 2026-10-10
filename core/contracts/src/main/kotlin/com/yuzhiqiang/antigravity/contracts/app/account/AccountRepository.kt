package com.yuzhiqiang.antigravity.contracts.app.account

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import kotlinx.coroutines.flow.StateFlow

/**
 * 账号领域仓储契约端口。
 *
 * 专职负责多账号（OAuth 认证凭据、独立标签、自定义代理及活跃状态）的持久化生命周期治理。
 * 遵循严格的单向数据流（UDF）契约，所有公开状态均为只读 [StateFlow]，写操作通过挂起函数执行并在内部保证事务原子性。
 *
 * 线程安全：本契约的所有实现类必须保证并发安全，支持在任意协程上下文并发调用。
 * 生命周期：单例级生命周期，随应用启动加载，随应用销毁关闭。
 */
interface AccountRepository {
    /** 响应式账号列表状态流，已按置顶与排序规则排好序，供 UI 与调度器实时观察。 */
    val accountsState: StateFlow<List<AccountInfo>>

    /** 当前活跃服务账号状态流；未登录或全部账号失效时发射 null。 */
    val activeAccountState: StateFlow<AccountInfo?>

    /** 账号加载或持久化异常消息流，null 表示运行健康。 */
    val loadError: StateFlow<String?>

    /** 系统已注册的自定义标签名称集合状态流。 */
    val customTagsState: StateFlow<List<String>>

    /**
     * 同步获取当前内存中缓存的完整账号列表快照。
     *
     * @return 当前账号快照集合
     */
    fun currentAccounts(): List<AccountInfo>

    /**
     * 同步获取当前内存中已注册的自定义标签列表快照。
     *
     * @return 当前标签集合
     */
    fun currentCustomTags(): List<String>

    /**
     * 移除指定标识或邮箱的账号，并级联清除其凭据与配额缓存。
     *
     * @param idOrEmail 待删除账号的唯一 UUID 或 Google 邮箱地址
     * @return 执行结果 [Result.success] 或包装失败异常的 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外冒泡，不得吞噬
     */
    suspend fun removeAccount(idOrEmail: String): Result<Unit>

    /**
     * 更新指定账号的备注说明信息。
     *
     * @param id 账号唯一标识
     * @param note 备注文本，传 null 或空串表示清除备注
     * @return 执行结果 [Result.success] 或失败 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateAccountNote(id: String, note: String?): Result<Unit>

    /**
     * 批量更新指定账号绑定的标签集合与可选备注。
     *
     * @param id 账号唯一标识
     * @param tags 新的标签名列表
     * @param note 可选更新的备注，传 null 表示保持原备注不变
     * @return 执行结果 [Result.success] 或失败 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateAccountTags(id: String, tags: List<String>, note: String? = null): Result<Unit>

    /**
     * 创建全局自定义标签。
     *
     * @param tag 待创建的标签名称（不可为空或全空格）
     * @return 执行结果 [Result.success]，若标签已存在或无效返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun createCustomTag(tag: String): Result<Unit>

    /**
     * 重命名全局自定义标签，并级联更新所有引用该标签的账号。
     *
     * @param oldTag 原标签名称
     * @param newTag 新标签名称
     * @return 执行结果 [Result.success] 或失败 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun renameCustomTag(oldTag: String, newTag: String): Result<Unit>

    /**
     * 删除全局自定义标签，并从所有关联账号中剥离该标签。
     *
     * @param tag 待删除的标签名称
     * @return 执行结果 [Result.success] 或失败 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun deleteCustomTag(tag: String): Result<Unit>

    /**
     * 切换指定账号的置顶状态（置顶账号优先展示在列表顶部）。
     *
     * @param id 账号唯一标识
     * @return 执行结果 [Result.success] 或失败 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun togglePinAccount(id: String): Result<Unit>

    /**
     * 更新指定账号的专属出站代理配置。
     *
     * @param id 账号唯一标识
     * @param proxyConfig 代理配置模型，传 null 表示使用全局系统默认代理
     * @return 执行结果 [Result.success] 或失败 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateAccountProxyConfig(id: String, proxyConfig: AccountProxyConfig?): Result<Unit>

    /**
     * 清理所有无效或已注销的账号凭据。
     *
     * @return 成功清理的账号数量 [Result.success] 或异常 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun cleanInvalidAccounts(): Result<Int>

    /**
     * 导出当前全部账号配置与安全脱敏凭据的 JSON 格式字符串。
     *
     * @return JSON 格式的脱敏账号配置文本
     */
    fun exportAccountsJson(): String
}

