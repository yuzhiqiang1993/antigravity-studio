package com.yuzhiqiang.antigravity.contracts.app.update

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow

/**
 * 应用版本检查与自动更新服务契约接口。
 *
 * 负责远端新版本发布信息检索（GitHub Releases 等）、更新安装包资产下载与进度流推送、
 * 本地缓存安装包探测、静默/引导安装调起、文件管理器定位以及版本忽略规则配置。
 *
 * 线程安全：实现类必须保证并发安全，挂起函数与下载冷流支持多协程调用。
 * 生命周期：应用单例级生命周期，由依赖注入容器管理。
 */
interface UpdateService {
    /** 当前应用全局配置状态流。 */
    val config: StateFlow<AppConfig>

    /**
     * 向远端发行源检查是否存在高于当前版本的新版本。
     *
     * @param currentVersion 当前应用所运行的语义化版本号字符串（如 "1.0.0"）
     * @return 成功返回发行版元信息 [ReleaseInfo]（若当前已是最新则为 null），失败返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?>

    /**
     * 检查本地磁盘缓存中是否已存在指定版本且完整校验匹配的安装包文件。
     *
     * @param asset 目标更新资产定义实体
     * @param version 目标版本号
     * @return 若已存在可用缓存工件则返回 [DownloadedUpdateArtifact]，否则返回 null
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun findCachedArtifact(asset: ReleaseAsset, version: String): DownloadedUpdateArtifact?

    /**
     * 创建并返回更新安装包文件的下载任务进度数据冷流。
     *
     * @param asset 目标下载资产定义
     * @param version 目标版本号
     * @return 发送实时下载进度（字节数、百分比、状态等）的 [Flow]
     */
    fun download(asset: ReleaseAsset, version: String): Flow<DownloadProgress>

    /**
     * 触发已下载安装包工件的本地安装流程（如调起系统安装向导或脚本替换）。
     *
     * @param artifact 已下载就绪的安装包工件描述实体
     * @return 安装启动成功返回 [Result.success]，启动异常返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun install(artifact: DownloadedUpdateArtifact): Result<Unit>

    /**
     * 在操作系统的文件管理器（如 Finder / Explorer）中定位并高亮显示指定文件。
     *
     * @param filePath 目标文件的绝对路径
     * @return 调起成功返回 [Result.success]，失败返回 [Result.failure]
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun showInFolder(filePath: String): Result<Unit>

    /**
     * 将指定版本号加入忽略列表，后续不再对其进行弹窗或提醒。
     *
     * @param version 期望忽略的发行版本号
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun ignoreVersion(version: String)

    /**
     * 设置是否开启后台自动检测应用更新。
     *
     * @param enabled true 为开启自动检查
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateAutoCheck(enabled: Boolean)

    /**
     * 设置是否在检查更新时包含预发布版本（Pre-release / Beta）。
     *
     * @param enabled true 为包含预发布版本
     * @throws kotlinx.coroutines.CancellationException 当协程被外部取消时向外抛出
     */
    suspend fun updateIncludePrerelease(enabled: Boolean)
}
