package com.yuzhiqiang.antigravity.contracts.app.settings

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import kotlinx.coroutines.flow.StateFlow

/**
 * 应用全局设置与偏好管理服务契约接口。
 *
 * 负责应用界面首选项（语言、主题、调色板、动效减弱等）、系统行为（更新检测、默认切换目标、AI 标题模型、开发者模式）、
 * 核心网络（代理监听端口动态切换、出站上游代理检测与保存）、以及活动审计与历史数据库持久化策略的统一管理。
 *
 * 线程安全：实现类必须保证并发安全，配置写操作具备原子性与互斥保护。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface SettingsService {
    /** 当前应用全局配置状态流。 */
    val config: StateFlow<AppConfig>

    /** 配置文件加载异常提示流；加载成功或无错误时为 null。 */
    val configLoadError: StateFlow<String?>

    /** 配置文件存储所在的本地物理目录绝对路径。 */
    val configDirectoryPath: String

    /**
     * 更新应用界面显示语言。
     *
     * @param languageCode 语言代码（如 "zh-CN", "en-US" 等）
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateLanguage(languageCode: String)

    /**
     * 更新应用主题外观模式（如系统跟随、深色、浅色）。
     *
     * @param themeMode 主题模式字符串
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateThemeMode(themeMode: String)

    /**
     * 设置是否开启减弱动态效果模式。
     *
     * @param reduceMotion true 表示减弱动效
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateReduceMotion(reduceMotion: Boolean)

    /**
     * 更新应用主题色彩调色板。
     *
     * @param themePalette 调色板标识名
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateThemePalette(themePalette: String)

    /**
     * 设置是否在启动或定时自动检查应用新版本。
     *
     * @param autoCheck true 为开启自动检查
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateAutoCheckUpdate(autoCheck: Boolean)

    /**
     * 更新账号快捷切换时的默认目标环境（如 "app_cli", "ide", "all"）。
     *
     * @param target 默认切换目标标识
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateDefaultSwitchTarget(target: String)

    /**
     * 更新用于自动生成会话 AI 标题的模型标识。
     *
     * @param model 目标模型标识 ID
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateAiTitleModel(model: String)

    /**
     * 更新子代理（Subagent）模型策略。
     *
     * 该策略决定 Antigravity 拉起子代理时使用哪个模型：
     * 保持官方默认、跟随主模型，或全局指定某个模型。
     *
     * 注意：当策略为「指定模型」时，modelId 必须是当前目录 `models` 中存在的
     * catalog id，否则客户端会因 `model not found` 导致子代理无法启动。
     *
     * @param policy 目标策略
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateSubagentModelPolicy(policy: com.yuzhiqiang.antigravity.domain.model.SubagentModelPolicy)

    /**
     * 设置开发者模式开关状态。
     *
     * @param enabled true 为开启开发者模式
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateDeveloperMode(enabled: Boolean)

    /**
     * 切换开发者模式开关状态（反转当前状态）。
     *
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun toggleDeveloperMode()

    /**
     * 更新内置代理服务的监听端口，并自动重启或迁移代理运行时。
     *
     * 先行持久化配置。若代理正在运行且端口发生变更，运行时将平滑重启到新端口。
     *
     * @param port 目标监听端口（0 表示自动选择空闲端口）
     * @return 成功返回实际绑定的生效端口号 [Result.success]，端口占用或启动失败返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateProxyPort(port: Int): Result<Int>

    /**
     * 保存出站上游代理网络配置。
     *
     * @param config 出站代理配置实体 [OutboundProxyConfig]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun saveOutboundProxy(config: OutboundProxyConfig)

    /**
     * 测试指定出站上游代理配置的网络连通性与可用性。
     *
     * @param config 待测出站代理配置
     * @return 出站代理测试结果 [OutboundProxyTestResult]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun testOutboundProxy(config: OutboundProxyConfig): OutboundProxyTestResult

    /**
     * 校验并审查指定出站代理配置的格式合法性及字段有效性。
     *
     * @param config 待审查的出站代理配置
     * @return 校验与诊断结论 [OutboundProxyInspection]
     */
    fun inspectOutboundProxy(config: OutboundProxyConfig): OutboundProxyInspection

    /**
     * 更新用户自定义计费与价格配置文件的绝对路径。
     *
     * @param path 本地定价文件路径；为 null 表示恢复默认定价
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateCustomPricingPath(path: String?)

    /**
     * 设置是否收集非聊天请求（如心跳、探活、遥测等）的活动日志。
     *
     * @param collect true 为开启收集
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateCollectNonChatLogs(collect: Boolean)

    /**
     * 设置是否开启活动历史记录在本地 SQLite 数据库中的持久化存储。
     *
     * @param enabled true 为开启持久化
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateActivityPersistenceEnabled(enabled: Boolean)

    /**
     * 更新活动历史记录的最大保留天数（过期数据将自动清理）。
     *
     * @param days 保留天数（必须大于 0）
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateActivityRetentionDays(days: Int)

    /**
     * 清空本地活动历史记录数据库中的所有历史数据并释放空间。
     *
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun clearActivityHistoryDatabase()

    /**
     * 获取当前活动历史持久化数据库文件的格式化大小字符串（例如 "12.4 MB"）。
     *
     * @return 格式化后的数据库文件大小
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun getDatabaseFileSizeFormatted(): String
}
