package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.domain.model.host.*
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import kotlin.test.*

class HostPresentationContractTest {
    private class Fixture {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val service = FakeHostService()
        val platform = FakeDesktopPlatform()
        val delegate = HostLifecycleDelegate(scope, service, platform)
    }

    private fun withFixture(test: suspend (Fixture) -> Unit) = runBlocking {
        val f = Fixture()
        UiEventBus.dismissNotice()
        UiEventBus.dismissConfirmDialog()
        try { withTimeout(5.seconds) { test(f) } }
        finally {
            f.scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
            UiEventBus.dismissConfirmDialog()
        }
    }

    @Test
    fun refreshPublishesContractStatusAndChecksVersionsSeparately() = withFixture { f ->
        val versionCheck = CompletableDeferred<Map<String, String?>>()
        val status = FakeHostService.status("ide", active = true, running = true).copy(version = "1.2")
        f.service.inspectAllHosts = { port ->
            assertEquals(9000, port)
            HostInspectionResult(status, FakeHostService.status("app"), FakeHostService.status("cli"), FakeHostService.status("extension"))
        }
        f.service.versions = { versions, force -> assertTrue(force); versionCheck.complete(versions) }
        assertSame(f.service.versionUpdates, f.delegate.hostVersionUpdates)
        assertTrue(f.delegate.isInitialDetecting.value)
        f.delegate.refreshHostStatus(9000, true).join()
        assertSame(status, f.delegate.ideDetailedStatus.value)
        assertFalse(f.delegate.isInitialDetecting.value)
        assertTrue(f.delegate.isIdeHostActive.first { it })
        assertEquals("1.2", versionCheck.await()["ide"])
    }

    @Test
    fun failedInitialInspectionReleasesProgressAndKeepsPreviousStatus() = withFixture { f ->
        val previous = f.delegate.ideDetailedStatus.value
        f.service.inspectAllHosts = { error("probe failed") }
        f.delegate.refreshHostStatus(8321).join()
        assertFalse(f.delegate.isInitialDetecting.value)
        assertSame(previous, f.delegate.ideDetailedStatus.value)
    }

    @Test
    fun cancelledInspectionCannotPublishLateStatusOrStartVersionCheck() = withFixture { f ->
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val previous = f.delegate.ideDetailedStatus.value
        f.service.inspect = { _, _ ->
            withContext(NonCancellable) { entered.complete(Unit); release.await() }
            FakeHostService.status("ide", active = true)
        }
        f.service.versions = { _, _ -> fail("Cancelled inspection checked versions") }
        val job = f.delegate.refreshHost("ide", 8321)
        entered.await()
        job.cancel()
        release.complete(Unit)
        job.join()
        assertSame(previous, f.delegate.ideDetailedStatus.value)
        assertTrue(f.delegate.refreshingHostKeys.value.isEmpty())
    }

    @Test
    fun duplicateRefreshDoesNotClearTheActiveHostsProgress() = withFixture { f ->
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        var calls = 0
        f.service.inspect = { key, _ -> calls++; entered.complete(Unit); release.await(); FakeHostService.status(key) }
        val first = f.delegate.refreshHost("app", 8321, false)
        entered.await()
        f.delegate.refreshHost("app", 9000, false).join()
        assertEquals(1, calls)
        assertEquals(setOf("app"), f.delegate.refreshingHostKeys.value)
        release.complete(Unit)
        first.join()
        assertTrue(f.delegate.refreshingHostKeys.value.isEmpty())
    }

    @Test
    fun pathSaveWaitsBeforeSuccessRefreshAndDialogClose() = withFixture { f ->
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val refreshed = CompletableDeferred<Unit>()
        f.service.config.value = f.service.config.value.copy(customHostPaths = mapOf("app" to "/old"))
        f.service.savePath = { key, path ->
            assertEquals("app", key); assertEquals("/new", path)
            entered.complete(Unit); release.await()
        }
        val originalInspect = f.service.inspectAllHosts
        f.service.inspectAllHosts = { refreshed.complete(Unit); originalInspect(it) }
        f.delegate.openHostPathDialog("app", "App")
        assertEquals("/old", f.delegate.hostPathDialogState.value?.currentPath)
        val job = f.delegate.saveCustomHostPath("app", " /new ")
        entered.await()
        assertNotNull(f.delegate.hostPathDialogState.value)
        assertNull(UiEventBus.notice.value)
        assertFalse(refreshed.isCompleted)
        release.complete(Unit)
        job.join()
        refreshed.await()
        assertNull(f.delegate.hostPathDialogState.value)
        assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
    }

    @Test
    fun pathSaveFailureRetainsDialogAndDoesNotRefresh() = withFixture { f ->
        f.service.savePath = { _, _ -> error("write failed") }
        f.service.inspectAllHosts = { fail("Failed save must not refresh") }
        f.delegate.openHostPathDialog("ide", "IDE")
        f.delegate.saveCustomHostPath("ide", "/new").join()
        assertNotNull(f.delegate.hostPathDialogState.value)
        assertEquals("write failed", UiEventBus.notice.value?.message)
    }

    @Test
    fun pathSaveCancellationDoesNotCloseOrNotify() = withFixture { f ->
        f.service.savePath = { _, _ -> throw CancellationException() }
        f.delegate.openHostPathDialog("ide", "IDE")
        val job = f.delegate.saveCustomHostPath("ide", "/new")
        job.join()
        assertTrue(job.isCancelled)
        assertNotNull(f.delegate.hostPathDialogState.value)
        assertNull(UiEventBus.notice.value)
    }

    @Test
    fun ideIntegrationUsesReturnedStatusAndFailureFlag() = withFixture { f ->
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val status = FakeHostService.status("ide")
        f.service.integration = { key, enabled, running, port ->
            assertEquals("ide", key); assertTrue(enabled); assertTrue(running); assertEquals(9000, port)
            entered.complete(Unit); release.await()
            HostIntegrationResult(false, true, status)
        }
        val report = HostInspectionResult(status, FakeHostService.status("app"), FakeHostService.status("cli"), FakeHostService.status("extension"))
        f.service.inspectAllHosts = { report }
        f.delegate.enableIdeHostInternal(true, 9000, true)
        entered.await()
        assertEquals(setOf("ide"), f.delegate.operatingHostKeys.value)
        release.complete(Unit)
        f.delegate.operatingHostKeys.first { it.isEmpty() }
        assertEquals("host_update_failed", f.delegate.ideHostError.value)
        assertEquals(status, f.delegate.ideDetailedStatus.value)
        assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
    }

    @Test
    fun cliOnlyMarksIntegrationAfterSuccessfulClipboardCopy() = withFixture { f ->
        f.service.isProxyRunning.value = true
        var marks = 0
        f.service.markCopied = { port -> assertEquals(9000, port); marks++; true }
        f.platform.clipboardSucceeds = false
        f.delegate.copyCliLaunchCommand(9000)!!.join()
        assertEquals("launch-test", f.platform.copiedTexts.lastOrNull())
        assertEquals(0, marks)
        f.platform.clipboardSucceeds = true
        f.delegate.copyCliLaunchCommand(9000)!!.join()
        assertEquals(1, marks)
        assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
    }

    @Test
    fun cliWithoutProxyNeverBuildsOrCopiesCommand() = withFixture { f ->
        f.service.command = { fail("Proxy is stopped") }
        assertNull(f.delegate.copyCliLaunchCommand(9000))
        assertNull(f.platform.copiedTexts.lastOrNull())
        assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
    }

    @Test
    fun failedForceResetIsNotReportedAsSuccess() = withFixture { f ->
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        f.service.process = { key, action, port ->
            assertEquals("ide", key); assertEquals(HostProcessAction.RESET, action); assertEquals(9000, port)
            entered.complete(Unit); release.await()
            HostProcessResult(false)
        }
        f.delegate.requestForceResetHost("ide", 9000)
        assertNotNull(UiEventBus.confirmDialog.value).onConfirm()
        entered.await()
        release.complete(Unit)
        f.delegate.operatingHostKeys.first { it.isEmpty() }
        assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        val strings = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
        assertEquals(strings.hostForceResetFailed(strings.hostIdeTitle), UiEventBus.notice.value?.message)
    }
}
