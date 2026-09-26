package com.yuzhiqiang.antigravity.update.engine

import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.update.model.DownloadedUpdateArtifact
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

/**
 * 跨平台更新安装器调度工具
 */
object AppUpdateInstaller {

    /** 启动安装器；当前应用保持运行。 */
    suspend fun launchInstaller(
        artifact: DownloadedUpdateArtifact,
        launch: (File) -> Boolean = DesktopPlatformService::launchInstaller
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
