package com.yuzhiqiang.antigravity.studio.update

import com.yuzhiqiang.antigravity.contracts.port.UpdateInstallerPort
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.data.update.UpdateArtifactVerifier
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

/**
 * 跨平台更新安装器调度工具（DesktopApp 宿主层安装执行与系统文件管理器展示）
 */
object AppUpdateInstaller : UpdateInstallerPort {

    /** 启动安装器；当前应用保持运行。 */
    override suspend fun launchInstaller(artifact: DownloadedUpdateArtifact): Result<Unit> =
        launchInstaller(artifact, DesktopPlatformService::launchInstaller)

    suspend fun launchInstaller(
        artifact: DownloadedUpdateArtifact,
        launch: (File) -> Boolean
    ): Result<Unit> = withContext(Dispatchers.IO) {
        try {
            UpdateArtifactVerifier.verifyDownloadedArtifact(artifact)
            val file = File(artifact.filePath)
            val launched = launch(file)
            if (!launched) {
                throw IllegalStateException("Failed to launch installer for file: ${file.absolutePath}")
            }
            Result.success(Unit)
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Exception) {
            Result.failure(error)
        }
    }

    /**
     * 在系统的文件管理器中高亮显示下载的安装包
     */
    override suspend fun revealInFolder(filePath: String): Result<Unit> =
        showInFolder(File(filePath))

    suspend fun showInFolder(file: File): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            if (!file.exists()) return@runCatching Unit
            val revealed = DesktopPlatformService.revealInFileManager(file)
            if (!revealed) {
                throw IllegalStateException("Failed to reveal file in file manager: ${file.absolutePath}")
            }
        }
    }
}
