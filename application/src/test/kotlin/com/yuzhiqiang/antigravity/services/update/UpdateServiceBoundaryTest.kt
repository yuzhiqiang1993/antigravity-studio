package com.yuzhiqiang.antigravity.services.update

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.UpdateDownloaderPort
import com.yuzhiqiang.antigravity.contracts.port.UpdateInstallerPort
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import org.junit.Test
import kotlin.test.*

class UpdateServiceBoundaryTest {
    private class FakeConfigRepository(initial: AppConfig = AppConfig()) : ConfigRepository {
        private val _state = MutableStateFlow(initial)
        override val configState: StateFlow<AppConfig> = _state
        override val currentConfig: AppConfig get() = _state.value
        var failUpdate = false

        override fun updateConfig(transform: (AppConfig) -> AppConfig) {
            if (failUpdate) throw IllegalStateException("Failed to update config")
            _state.value = transform(_state.value)
        }
    }

    private val store = FakeConfigRepository()
    private val asset = ReleaseAsset("test.dmg", "https://example.invalid/test.dmg")
    private val artifact = DownloadedUpdateArtifact("/downloads/test.dmg", "test-digest")
    private val effects = mutableListOf<String>()
    private var cached: DownloadedUpdateArtifact? = null
    private var remoteResult: Result<ReleaseInfo?> = Result.success(null)

    private val service = DefaultUpdateService(
        configStore = store,
        checkRemote = { assertEquals("1.0.0", it); effects += "check"; remoteResult },
        findCached = { suppliedAsset, version ->
            assertEquals(asset, suppliedAsset)
            assertEquals("2.0.0", version)
            effects += "findCached"
            cached
        },
        downloadArtifact = { suppliedAsset, version ->
            flow {
                assertEquals(asset, suppliedAsset)
                assertEquals("2.0.0", version)
                effects += "downloadArtifact"
                emit(DownloadProgress.Completed(artifact))
            }
        },
        launchInstaller = { assertEquals(artifact, it); effects += "install"; Result.success(Unit) },
        revealInFolder = { assertEquals(artifact.filePath, it); effects += "reveal"; Result.success(Unit) },
        clock = { 456L }
    )

    @Test
    fun sharesConfigWithoutStartingTasksAndPersistsCheckTime() = runBlocking {
        assertSame(store.configState, service.config)
        assertTrue(effects.isEmpty())
        assertNull(service.checkUpdate("1.0.0").getOrThrow())
        assertEquals(456L, store.currentConfig.lastCheckUpdateTimestamp)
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
        val saved = store.currentConfig
        assertEquals("2.0.0", saved.ignoredVersion)
        assertFalse(saved.autoCheckUpdate)
        assertTrue(saved.includePrerelease)
        assertEquals(saved, service.config.value)
        store.failUpdate = true
        assertFailsWith<Exception> { service.ignoreVersion("not-saved") }
        assertFailsWith<Exception> { service.checkUpdate("1.0.0") }
        assertEquals(saved, service.config.value)
    }

    @Test
    fun findCachedArtifactDelegatesToInjectedPort() = runBlocking {
        cached = artifact
        val found = service.findCachedArtifact(asset, "2.0.0")
        assertSame(artifact, found)
        assertEquals(listOf("findCached"), effects)
    }

    @Test
    fun downloadFlowIsColdAndDelegatesToInjectedPort() = runBlocking {
        val downloadFlow = service.download(asset, "2.0.0")
        assertTrue(effects.isEmpty(), "Download flow must be cold")
        val results = downloadFlow.toList()
        assertEquals(listOf("downloadArtifact"), effects)
        val completed = results.single() as DownloadProgress.Completed
        assertSame(artifact, completed.artifact)
    }

    @Test
    fun installAndRevealUseInjectedAdapters() = runBlocking {
        assertTrue(service.install(artifact).isSuccess)
        assertTrue(service.showInFolder(artifact.filePath).isSuccess)
        assertEquals(listOf("install", "reveal"), effects)
    }

    @Test
    fun secondaryConstructorWiresPortsDirectly() = runBlocking {
        val downloader = object : UpdateDownloaderPort {
            override suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?> = Result.success(null)
            override suspend fun findCachedArtifact(asset: ReleaseAsset, version: String): DownloadedUpdateArtifact? = artifact
            override fun download(asset: ReleaseAsset, version: String) = flow { emit(DownloadProgress.Completed(artifact)) }
        }
        val installer = object : UpdateInstallerPort {
            override suspend fun launchInstaller(artifact: DownloadedUpdateArtifact): Result<Unit> = Result.success(Unit)
            override suspend fun revealInFolder(filePath: String): Result<Unit> = Result.success(Unit)
        }
        val portService = DefaultUpdateService(store, downloader, installer)
        assertSame(artifact, portService.findCachedArtifact(asset, "1.0.0"))
        assertTrue(portService.install(artifact).isSuccess)
        assertTrue(portService.showInFolder(artifact.filePath).isSuccess)
    }
}
