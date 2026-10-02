package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.domain.model.update.AppUpdateDownloadState
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import com.yuzhiqiang.antigravity.domain.model.update.UpdateState
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOf
import kotlin.test.*

class UpdatePresentationContractTest {
    private val release = ReleaseInfo(
        tagName = "v2.0.0", htmlUrl = "https://example.invalid",
        assets = listOf("macos-arm64.dmg", "macos-x64.dmg", "windows-x64.exe", "linux-x64.deb", "linux-arm64.deb")
            .map { ReleaseAsset("app-$it", "https://example.invalid/app-$it") }
    )
    private val artifact = DownloadedUpdateArtifact("/tmp/update-test.dmg", "test-digest")

    private suspend fun withPage(
        platform: FakeDesktopPlatform = FakeDesktopPlatform(),
        action: suspend (FakeUpdateService, UpdateViewModel) -> Unit
    ) {
        UiEventBus.dismissNotice()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val service = FakeUpdateService()
        val delegate = UpdateDelegate(scope, service, platform, Dispatchers.Unconfined)
        try {
            action(service, UpdateViewModel(delegate))
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun manualCheckSharesDelegateStateAndShowsAvailableRelease() = runBlocking {
        withPage { service, page ->
            service.check = { Result.success(release) }
            service.cached = { artifact }
            page.checkForUpdates()
            assertSame(page.delegate.updateState, page.updateState)
            assertEquals(release, assertIs<UpdateState.Available>(page.updateState.value).release)
            assertEquals(artifact, assertIs<AppUpdateDownloadState.Completed>(page.downloadState.value).artifact)
            assertTrue(page.showUpdateDialog.value)
            assertTrue(page.hasNewVersionBadge.value)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
            page.openUpdateDialog()
            assertFalse(page.hasNewVersionBadge.value)
        }
    }

    @Test
    fun silentIgnoredReleaseDoesNotPreloadOrNotify() = runBlocking {
        withPage { service, page ->
            service.config.value = service.config.value.copy(ignoredVersion = "2.0.0")
            service.check = { Result.success(release) }
            service.cached = { error("Ignored releases must not be preloaded") }
            page.checkForUpdates(isManual = false)
            assertIs<UpdateState.Available>(page.updateState.value)
            assertFalse(page.showUpdateDialog.value)
            assertFalse(page.hasNewVersionBadge.value)
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun preloadAndDownloadUseInjectedEnvironment() = runBlocking {
        val baseEnvironment = FakeDesktopPlatform().environment
        listOf(
            Triple("Mac OS X", "aarch64", "macos-arm64.dmg"),
            Triple("Windows 11", "amd64", "windows-x64.exe"),
            Triple("Linux", "x86_64", "linux-x64.deb")
        ).forEach { (osName, osArch, assetSuffix) ->
            val platform = FakeDesktopPlatform(baseEnvironment.copy(osName = osName, osArch = osArch))
            withPage(platform) { service, page ->
                val platformRelease = release.copy(assets = release.assets.filter { it.name.endsWith(assetSuffix) })
                service.check = { Result.success(platformRelease) }
                service.cached = { artifact }
                page.checkForUpdates()
                assertEquals(artifact, assertIs<AppUpdateDownloadState.Completed>(page.downloadState.value).artifact)

                page.resetDownloadState()
                service.transfer = { flowOf(DownloadProgress.Completed(artifact)) }
                page.startDownloadUpdate(platformRelease)
                assertEquals(artifact, assertIs<AppUpdateDownloadState.Completed>(page.downloadState.value).artifact)
            }
        }
    }

    @Test
    fun upToDateUsesPersistedCheckTime() = runBlocking {
        withPage { service, page ->
            service.check = { Result.success(null) }
            page.checkForUpdates()
            assertEquals(123L, assertIs<UpdateState.UpToDate>(page.updateState.value).lastCheckedTimestamp)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun saveFailureIsReportedInsteadOfLeavingCheckingState() = runBlocking {
        withPage { service, page ->
            service.check = { Result.success(release) }
            service.beforeSave = { error("disk full") }
            page.checkForUpdates()
            assertIs<UpdateState.Error>(page.updateState.value)
            assertEquals("disk full", page.updateRestrictedError.value)
            assertTrue(page.showUpdateRestrictedDialog.value)
            assertFalse(page.showUpdateDialog.value)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun checkCancellationDoesNotBecomeErrorNotice() = runBlocking {
        withPage { service, page ->
            service.check = { throw CancellationException("cancel check") }
            page.checkForUpdates()
            assertEquals(UpdateState.Idle, page.updateState.value)
            assertFalse(page.showUpdateRestrictedDialog.value)
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun cachedAndFreshDownloadsKeepDistinctNotices() = runBlocking {
        withPage { service, page ->
            service.transfer = { flowOf(DownloadProgress.Completed(artifact, fromCache = true)) }
            page.startDownloadUpdate(release)
            assertEquals(I18nManager.strings.updatePackageReady, UiEventBus.notice.value?.message)
            page.resetDownloadState()
            service.transfer = { flowOf(DownloadProgress.Progress(5, 10, 0.5f, 5), DownloadProgress.Completed(artifact)) }
            page.startDownloadUpdate(release)
            assertEquals(artifact, assertIs<AppUpdateDownloadState.Completed>(page.downloadState.value).artifact)
            assertEquals(I18nManager.strings.updateDownloadCompleted, UiEventBus.notice.value?.message)
        }
    }

    @Test
    fun unsupportedPlatformAssetAndDownloadFailureAreVisible() = runBlocking {
        withPage { service, page ->
            page.startDownloadUpdate(release.copy(assets = emptyList()))
            assertIs<AppUpdateDownloadState.Failed>(page.downloadState.value)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            service.transfer = { flow { throw IllegalStateException("transfer failed") } }
            page.startDownloadUpdate(release)
            assertEquals("transfer failed", assertIs<AppUpdateDownloadState.Failed>(page.downloadState.value).error)
        }
    }

    @Test
    fun downloadCancellationResetsStateWithoutNotice() = runBlocking {
        withPage { service, page ->
            service.transfer = { flow { awaitCancellation() } }
            page.startDownloadUpdate(release)
            assertIs<AppUpdateDownloadState.Downloading>(page.downloadState.value)
            page.cancelDownloadUpdate()
            assertEquals(AppUpdateDownloadState.Idle, page.downloadState.value)
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun ignoredVersionIsOnlyAnnouncedAfterSuccessfulSave() = runBlocking {
        withPage { service, page ->
            service.check = { Result.success(release) }
            page.checkForUpdates()
            UiEventBus.dismissNotice()
            service.beforeSave = { error("save failed") }
            page.ignoreUpdateVersion("2.0.0").join()
            assertTrue(page.showUpdateDialog.value)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            service.beforeSave = {}
            page.ignoreUpdateVersion("2.0.0").join()
            assertFalse(page.showUpdateDialog.value)
            assertEquals("2.0.0", service.config.value.ignoredVersion)
            assertEquals(NoticeKind.INFO, UiEventBus.notice.value?.kind)
            page.updateAutoCheckUpdate(false).join()
            page.updateIncludePrerelease(true).join()
            assertFalse(service.config.value.autoCheckUpdate)
            assertTrue(service.config.value.includePrerelease)
        }
    }

    @Test
    fun installAndRevealAreDelegatedWithoutLocalFileOperations() = runBlocking {
        withPage { service, page ->
            service.installer = { assertEquals(artifact, it); Result.failure(IllegalStateException("changed file")) }
            page.installUpdate(artifact)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            var revealed: String? = null
            service.reveal = { revealed = it; Result.success(Unit) }
            page.showDownloadedFileInFolder(artifact.filePath)
            assertEquals(artifact.filePath, revealed)
        }
    }

    @Test
    fun quitAppForInstallationHidesDialogBeforeDelegatingExit() = runBlocking {
        lateinit var pageUnderTest: UpdateViewModel
        val platform = object : FakeDesktopPlatform() {
            override fun quitAfterUpdate() {
                assertFalse(pageUnderTest.showUpdateDialog.value)
                super.quitAfterUpdate()
            }
        }
        withPage(platform) { service, page ->
            pageUnderTest = page
            service.check = { Result.success(release) }
            page.checkForUpdates()
            assertTrue(page.showUpdateDialog.value)

            page.quitAppForInstallation()

            assertFalse(page.showUpdateDialog.value)
            assertEquals(1, platform.quitRequests)
        }
    }
}
