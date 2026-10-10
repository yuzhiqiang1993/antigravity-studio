package com.yuzhiqiang.antigravity.services.update

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.contracts.port.UpdateDownloaderPort
import com.yuzhiqiang.antigravity.contracts.port.UpdateInstallerPort
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.withContext

/**
 * 应用版本更新管理服务默认实现。
 *
 * 负责与远程版本元数据比对、安装包本地缓存校验、下载流控与进度通知、
 * 以及跨平台安装程序静默或图形化调起与文件管理器定位。
 *
 * 架构规范：
 * - 采用端口适配器模式（Port-Adapter），将底层下载与安装执行分别隔离在 [UpdateDownloaderPort] 与 [UpdateInstallerPort] 之后。
 * - 下载过程通过响应式 [Flow] 实时上报 [DownloadProgress]。
 *
 * @param configStore 配置仓储
 * @param checkRemote 远程版本检测函数
 * @param findCached 本地已缓存安装包探测函数
 * @param downloadArtifact 安装包流式下载函数
 * @param launchInstaller 安装器启动函数
 * @param revealInFolder 文件管理器定位函数
 * @param clock 时钟函数（用于单元测试时间模拟）
 */
class DefaultUpdateService(
    private val configStore: ConfigRepository,
    private val checkRemote: suspend (String) -> Result<ReleaseInfo?>,
    private val findCached: suspend (ReleaseAsset, String) -> DownloadedUpdateArtifact?,
    private val downloadArtifact: (ReleaseAsset, String) -> Flow<DownloadProgress>,
    private val launchInstaller: suspend (DownloadedUpdateArtifact) -> Result<Unit>,
    private val revealInFolder: suspend (String) -> Result<Unit>,
    private val clock: () -> Long = System::currentTimeMillis
) : UpdateService {

    constructor(
        configStore: ConfigRepository,
        downloader: UpdateDownloaderPort,
        installer: UpdateInstallerPort,
        clock: () -> Long = System::currentTimeMillis
    ) : this(
        configStore = configStore,
        checkRemote = downloader::checkUpdate,
        findCached = downloader::findCachedArtifact,
        downloadArtifact = downloader::download,
        launchInstaller = installer::launchInstaller,
        revealInFolder = installer::revealInFolder,
        clock = clock
    )

    override val config get() = configStore.configState

    override suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?> = withContext(Dispatchers.IO) {
        val result = checkRemote(currentVersion)
        currentCoroutineContext().ensureActive()
        (result.exceptionOrNull() as? CancellationException)?.let { throw it }
        configStore.updateConfig { it.copy(lastCheckUpdateTimestamp = clock()) }
        result
    }

    override suspend fun findCachedArtifact(asset: ReleaseAsset, version: String): DownloadedUpdateArtifact? =
        withContext(Dispatchers.IO) {
            findCached(asset, version)
        }

    override fun download(asset: ReleaseAsset, version: String): Flow<DownloadProgress> = flow {
        emitAll(downloadArtifact(asset, version))
    }

    override suspend fun install(artifact: DownloadedUpdateArtifact): Result<Unit> =
        launchInstaller(artifact)

    override suspend fun showInFolder(filePath: String): Result<Unit> =
        revealInFolder(filePath)

    override suspend fun ignoreVersion(version: String) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(ignoredVersion = version) }
    }

    override suspend fun updateAutoCheck(enabled: Boolean) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(autoCheckUpdate = enabled) }
    }

    override suspend fun updateIncludePrerelease(enabled: Boolean) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(includePrerelease = enabled) }
    }
}
