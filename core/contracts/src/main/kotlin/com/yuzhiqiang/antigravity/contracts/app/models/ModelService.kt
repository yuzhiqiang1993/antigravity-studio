package com.yuzhiqiang.antigravity.contracts.app.models

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.flow.StateFlow

/**
 * 模型管理与服务商配置契约接口。
 *
 * 负责官方与自定义（第三方）模型目录的管理、连通性探测、启用/禁用状态切换、
 * 服务商 Provider 及其模型绑定的增删改查、以及上下文压缩策略配置。
 *
 * 线程安全：实现类必须保证并发安全，涉及持久化配置修改的操作应具备并发互斥保护。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface ModelService {
    /** 当前应用全局配置状态流。 */
    val config: StateFlow<AppConfig>

    /** 当前系统已配置账号列表状态流。 */
    val accounts: StateFlow<List<AccountInfo>>

    /** 官方模型目录动态更新流。 */
    val catalogUpdates: StateFlow<List<OfficialCatalogModel>>

    /**
     * 远端获取最新的官方模型目录列表。
     *
     * @return 成功返回模型列表 [Result.success]，请求失败返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun fetchOfficialModels(): Result<List<OfficialCatalogModel>>

    /**
     * 探测并拉取指定第三方提供商 (Provider) 提供的可用模型目录。
     *
     * @param provider 目标提供商配置实体
     * @return 包含可用模型列表或错误信息的拉取结果 [ProviderCatalogResult]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun fetchProviderCatalog(provider: Provider): ProviderCatalogResult

    /**
     * 对指定模型发起连通性探测测试请求。
     *
     * @param provider 模型所属提供商配置
     * @param modelId 待测模型唯一标识
     * @param imageOnly 是否仅进行轻量级图像/元数据连通性探测
     * @return 包含耗时与连通状态的测试结果 [ModelConnectionResult]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun testModel(provider: Provider, modelId: String, imageOnly: Boolean): ModelConnectionResult

    /**
     * 切换指定官方模型的启用/禁用状态。
     *
     * @param modelId 官方模型标识 ID
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun toggleOfficialModel(modelId: String)

    /**
     * 批量切换一组官方模型的启用/禁用状态。
     *
     * @param modelIds 目标官方模型标识集合
     * @param enable true 为启用，false 为禁用
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun toggleOfficialModelGroup(modelIds: Set<String>, enable: Boolean)

    /**
     * 切换指定自定义模型绑定的启用/禁用状态。
     *
     * @param bindingId 模型绑定唯一标识 ID
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun toggleCustomModel(bindingId: String)

    /**
     * 保存或更新第三方提供商配置及其挂载的模型绑定列表。
     *
     * @param provider 提供商配置实体
     * @param bindings 该提供商关联的模型绑定规则列表
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>)

    /**
     * 删除指定第三方提供商及其所有级联绑定的模型。
     *
     * @param providerId 待删除提供商 ID
     * @return 若操作触发了引用重定向或产生了提示信息则返回描述字符串，否则返回 null
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun deleteProvider(providerId: String): String?

    /**
     * 删除单个自定义模型绑定。
     *
     * @param bindingId 待删除的模型绑定 ID
     * @return 若产生级联影响或提示信息则返回描述字符串，否则返回 null
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun deleteSingleModel(bindingId: String): String?

    /**
     * 更新单个自定义模型绑定的具体配置。
     *
     * @param binding 更新后的模型绑定实体
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateSingleModel(binding: ProviderModelBinding)

    /**
     * 配置或清除特定模型或类型的上下文压缩策略。
     *
     * @param targetType 压缩策略作用目标类型 [CompressionPolicyTargetType]
     * @param targetId 作用目标 ID
     * @param policy 压缩策略配置实体 [ModelCompressionPolicy]；为 null 表示移除自定义策略
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun saveCompressionPolicy(targetType: CompressionPolicyTargetType, targetId: String, policy: ModelCompressionPolicy?)

    /**
     * 获取原始未篡改的官方模型目录格式化 JSON 字符串。
     *
     * @return JSON 文本内容
     */
    fun getFormattedRawJson(): String = ""

    /**
     * 获取经本地映射、过滤及增强后对外暴露的模型目录格式化 JSON 字符串。
     *
     * @param config 当前应用配置
     * @param proxyPort 代理端口号
     * @return JSON 文本内容
     */
    fun getFormattedModifiedJson(config: AppConfig, proxyPort: Int): String = ""
}
