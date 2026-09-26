package com.yuzhiqiang.antigravity.services.update

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.update.model.DownloadProgress
import com.yuzhiqiang.antigravity.update.model.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.update.model.ReleaseAsset
import com.yuzhiqiang.antigravity.update.model.ReleaseInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Test
import java.io.File
import java.nio.file.Files
import kotlin.test.*

class UpdateServiceBoundaryTest {
    private val root = Files.createTempDirectory("update-service-").toFile()
    private val store = ConfigStore(root)
    private val asset = ReleaseAsset("test.dmg", "https://example.invalid/test.dmg")
    private val target = File(root, asset.name)
    private val artifact = DownloadedUpdateArtifact(target.absolutePath, "test-digest")
    private val effects = mutableListOf<String>()
    private var cached: DownloadedUpdateArtifact? = null
    private var cacheFailure: Exception? = null
    private var remoteResult: Result<ReleaseInfo?> = Result.success(null)
    private val service = DefaultUpdateService(
        configStore = store,
        checkRemote = { assertEquals("1.0.0", it); effects += "check"; remoteResult },
        resolveTarget = { assertEquals(asset.name, it); target },
        validateCache = { suppliedAsset, version, file ->
            assertEquals(asset, suppliedAsset)
            assertEquals("2.0.0", version)
            assertEquals(target, file)
            effects += "validate"
            cacheFailure?.let { throw it }
            cached
        },
        transfer = { suppliedAsset, version, file -> flow {
            assertEquals(asset, suppliedAsset)
            assertEquals("2.0.0", version)
            assertEquals(target, file)
            assertFalse(file.exists())
            effects += "transfer"
            emit(DownloadProgress.Completed(artifact))
        } },
        launchInstaller = { assertEquals(artifact, it); effects += "install"; Result.success(Unit) },
        revealFile = { assertEquals(target, it); effects += "reveal"; Result.success(Unit) },
        clock = { 456L }
    )

    @After
    fun cleanup() {
        root.deleteRecursively()
    }

    @Test
    fun sharesConfigWithoutStartingTasksAndPersistsCheckTime() = runBlocking {
        assertSame(store.configState, service.config)
        assertTrue(effects.isEmpty())
        assertNull(service.checkUpdate("1.0.0").getOrThrow())
        assertEquals(456L, ConfigStore(root).currentConfig.lastCheckUpdateTimestamp)
        remoteResult = Result.failure(IllegalStateException("offline"))
        assertEquals("offline", service.checkUpdate("1.0.0").exceptionOrNull()?.message)
        assertEquals(listOf("check", "check"), effects)
    }

    @Test
    fun cancelledChecksDoNotPersistTimestamp() = runBlocking<Unit> {
        remoteResult = Result.failure(CancellationException("cancel"))
        val original = store.currentConfig
        assertFailsWith<CancellationException> { service.checkUpdate("1.0.0") }
        assertEquals(original, store.currentConfig)
    }

    @Test
    fun settingsArePersistedAndFailedWritesAreNotPublished() = runBlocking {
        service.ignoreVersion("2.0.0")
        service.updateAutoCheck(false)
        service.updateIncludePrerelease(true)
        val saved = ConfigStore(root).currentConfig
        assertEquals("2.0.0", saved.ignoredVersion)
        assertFalse(saved.autoCheckUpdate)
        assertTrue(saved.includePrerelease)
        assertEquals(saved, service.config.value)
        assertTrue(store.configFile.delete())
        assertTrue(store.configFile.mkdir())
        assertFailsWith<Exception> { service.ignoreVersion("not-saved") }
        assertFailsWith<Exception> { service.checkUpdate("1.0.0") }
        assertEquals(saved, service.config.value)
    }

    @Test
    fun validatedCacheSkipsTransferAndMarksCachedCompletion() = runBlocking {
        target.writeText("cached")
        cached = artifact
        assertSame(artifact, service.findCachedArtifact(asset, "2.0.0"))
        val result = service.download(asset, "2.0.0").toList().single() as DownloadProgress.Completed
        assertSame(artifact, result.artifact)
        assertTrue(result.fromCache)
        assertEquals(listOf("validate", "validate"), effects)
        assertEquals("cached", target.readText())
    }

    @Test
    fun rejectedCacheIsRemovedBeforeTransfer() = runBlocking {
        target.writeText("stale")
        val result = service.download(asset, "2.0.0").toList().single() as DownloadProgress.Completed
        assertFalse(result.fromCache)
        assertEquals(listOf("validate", "transfer"), effects)
    }

    @Test
    fun validationFailureOrCancellationNeverDeletesCache() = runBlocking {
        target.writeText("original")
        for (failure in listOf(IllegalArgumentException("bad signature"), CancellationException("cancel"))) {
            cacheFailure = failure
            assertFailsWith<Exception> { service.download(asset, "2.0.0").toList() }
            assertEquals("original", target.readText())
        }
        assertEquals(listOf("validate", "validate"), effects)
    }

    @Test
    fun directoryIsNotDeletedToMakeRoomForDownload() = runBlocking {
        target.mkdir()
        assertFailsWith<IllegalArgumentException> { service.download(asset, "2.0.0").toList() }
        assertTrue(target.isDirectory)
        assertEquals(listOf("validate"), effects)
    }

    @Test
    fun downloadFlowIsColdAndInstallAndRevealUseInjectedAdapters() = runBlocking {
        val download = service.download(asset, "2.0.0")
        assertTrue(effects.isEmpty())
        download.toList()
        assertTrue(service.install(artifact).isSuccess)
        assertTrue(service.showInFolder(artifact.filePath).isSuccess)
        assertEquals(listOf("transfer", "install", "reveal"), effects)
    }
}
