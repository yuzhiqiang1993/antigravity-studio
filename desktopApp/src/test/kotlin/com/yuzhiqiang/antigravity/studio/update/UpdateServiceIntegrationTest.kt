package com.yuzhiqiang.antigravity.studio.update

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.services.update.DefaultUpdateService
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.io.path.createTempDirectory
import kotlin.test.*

class UpdateServiceIntegrationTest {

    private lateinit var tempDir: File
    private lateinit var store: ConfigStore
    private val effects = mutableListOf<String>()
    private var remoteResult: Result<ReleaseInfo?> = Result.success(null)
    private var cachedArtifact: DownloadedUpdateArtifact? = null
    private var currentTime = 1000L

    private val asset = ReleaseAsset("test-app.dmg", "https://example.invalid/test-app.dmg")
    private val artifact = DownloadedUpdateArtifact("/mock/path/test-app.dmg", "sha256-mock")

    private lateinit var service: DefaultUpdateService

    @Before
    fun setUp() {
        tempDir = createTempDirectory("update_integration_test_").toFile()
        store = ConfigStore(customRootDir = tempDir)
        effects.clear()
        remoteResult = Result.success(null)
        cachedArtifact = null
        currentTime = 1000L

        service = DefaultUpdateService(
            configStore = store,
            checkRemote = { version ->
                effects += "checkRemote:$version"
                remoteResult
            },
            findCached = { requestedAsset, version ->
                effects += "findCached:${requestedAsset.name}:$version"
                cachedArtifact
            },
            downloadArtifact = { requestedAsset, version ->
                effects += "downloadArtifact:${requestedAsset.name}:$version"
                flow {
                    emit(DownloadProgress.Completed(artifact))
                }
            },
            launchInstaller = { requestedArtifact ->
                effects += "launchInstaller:${requestedArtifact.filePath}"
                Result.success(Unit)
            },
            revealInFolder = { path ->
                effects += "revealInFolder:$path"
                Result.success(Unit)
            },
            clock = { currentTime }
        )
    }

    @After
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testUpdateSettingsAndCheckTimestampPersistAcrossReload() = runBlocking {
        currentTime = 20260926L
        val checkResult = service.checkUpdate("1.0.0")
        assertTrue(checkResult.isSuccess)
        assertNull(checkResult.getOrThrow())

        service.ignoreVersion("2.5.0")
        service.updateAutoCheck(false)
        service.updateIncludePrerelease(true)

        // 重新从磁盘创建新的 ConfigStore 验证真实落盘
        val reloaded = ConfigStore(customRootDir = tempDir).currentConfig
        assertEquals(20260926L, reloaded.lastCheckUpdateTimestamp)
        assertEquals("2.5.0", reloaded.ignoredVersion)
        assertFalse(reloaded.autoCheckUpdate)
        assertTrue(reloaded.includePrerelease)
        assertEquals(reloaded, service.config.value)
    }

    @Test
    fun testOrdinaryCheckFailureStillUpdatesTimestamp() = runBlocking {
        currentTime = 5555L
        remoteResult = Result.failure(IllegalStateException("网络波动"))

        val result = service.checkUpdate("1.0.0")
        assertTrue(result.isFailure)
        assertEquals("网络波动", result.exceptionOrNull()?.message)

        // 普通失败仍然记录最后检查时间并持久化
        val reloaded = ConfigStore(customRootDir = tempDir).currentConfig
        assertEquals(5555L, reloaded.lastCheckUpdateTimestamp)
        assertEquals(5555L, service.config.value.lastCheckUpdateTimestamp)
    }

    @Test
    fun testCancelledCheckDoesNotUpdateTimestamp() = runBlocking<Unit> {
        val initialConfig = store.currentConfig
        currentTime = 9999L
        remoteResult = Result.failure(CancellationException("用户取消检查"))

        assertFailsWith<CancellationException> {
            service.checkUpdate("1.0.0")
        }

        // 取消检查绝不更新时间戳，磁盘配置保持不变
        val reloaded = ConfigStore(customRootDir = tempDir).currentConfig
        assertEquals(initialConfig.lastCheckUpdateTimestamp, reloaded.lastCheckUpdateTimestamp)
        assertEquals(initialConfig.lastCheckUpdateTimestamp, service.config.value.lastCheckUpdateTimestamp)
    }

    @Test
    fun testDiskWriteFailurePropagatesExceptionAndDoesNotPublishToConfigFlow() = runBlocking {
        service.ignoreVersion("1.0.0")
        val goodConfig = ConfigStore(customRootDir = tempDir).currentConfig
        assertEquals("1.0.0", goodConfig.ignoredVersion)
        assertEquals(goodConfig, service.config.value)

        // 将配置文件删除并创建同名文件夹，制造物理写入失败
        val file = store.configFile
        assertTrue(file.delete())
        assertTrue(file.mkdir())

        // 试图更新配置应抛出异常
        assertFailsWith<Exception> {
            service.ignoreVersion("broken-version")
        }
        // 配置流绝不发布未落盘的值
        assertEquals(goodConfig.ignoredVersion, service.config.value.ignoredVersion)

        // 试图检查更新也应因写盘失败而抛出异常
        assertFailsWith<Exception> {
            service.checkUpdate("1.0.0")
        }
        assertEquals(goodConfig.lastCheckUpdateTimestamp, service.config.value.lastCheckUpdateTimestamp)
    }

    @Test
    fun testDownloadInstallAndRevealUseInjectedAdaptersWithoutSideEffects() = runBlocking {
        cachedArtifact = artifact
        val cached = service.findCachedArtifact(asset, "1.0.0")
        assertSame(artifact, cached)

        val downloadFlow = service.download(asset, "1.0.0")
        assertTrue(effects.none { it.startsWith("downloadArtifact") }, "Flow must be cold")
        val progress = downloadFlow.toList()
        assertEquals(1, progress.size)
        assertSame(artifact, (progress.first() as DownloadProgress.Completed).artifact)

        assertTrue(service.install(artifact).isSuccess)
        assertTrue(service.showInFolder(artifact.filePath).isSuccess)

        assertEquals(
            listOf(
                "findCached:test-app.dmg:1.0.0",
                "downloadArtifact:test-app.dmg:1.0.0",
                "launchInstaller:/mock/path/test-app.dmg",
                "revealInFolder:/mock/path/test-app.dmg"
            ),
            effects
        )
    }
}
