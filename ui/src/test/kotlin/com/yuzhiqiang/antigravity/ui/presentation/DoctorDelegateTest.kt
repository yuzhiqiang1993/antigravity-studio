package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.domain.model.doctor.*
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlin.test.*

class DoctorDelegateTest {
    private class Fixture {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val service = FakeDoctorService()
        val busy = MutableStateFlow(false)
        val report = MutableStateFlow<DoctorReport?>(null)
        val visible = MutableStateFlow(true)
        val events = mutableListOf<String>()
        val delegate = DoctorDelegate(scope, service, busy, report, visible,
            onOpenAddProvider = { events += "provider" },
            onOpenNetworkSettings = { events += "network" },
            onRefreshHostStatus = { events += "refresh" })
    }

    private suspend fun withFixture(test: suspend (Fixture) -> Unit) {
        val fixture = Fixture()
        UiEventBus.dismissNotice()
        try {
            test(fixture)
        } finally {
            fixture.scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun navigationFixesNeverInvokeEngineAndCloseDialog() = runBlocking<Unit> {
        withFixture { f ->
            f.service.fix = { error("Navigation must not invoke a repair") }
            f.service.diagnosis = { error("Navigation must not diagnose") }
            f.delegate.runDoctorAutoFix(DoctorFixAction.OpenAddProvider)
            assertEquals(listOf("provider"), f.events)
            assertFalse(f.visible.value)
            f.visible.value = true
            f.delegate.runDoctorAutoFix(DoctorFixAction.OpenNetworkSettings)
            assertEquals(listOf("provider", "network"), f.events)
            assertFalse(f.visible.value)
            assertFalse(f.busy.value)
        }
    }

    @Test
    fun repairFailureStillRefreshesHostAndReportAndReleasesBusy() = runBlocking<Unit> {
        withFixture { f ->
            val expected = DoctorReport(emptyList(), DoctorCheckStatus.WARNING)
            f.service.fix = { f.events += "fix"; error("repair failed") }
            f.service.diagnosis = { f.events += "diagnose"; expected }
            f.delegate.runDoctorAutoFix(DoctorFixAction.RetestNetwork)
            assertEquals(listOf("fix", "refresh", "diagnose"), f.events)
            assertSame(expected, f.report.value)
            assertFalse(f.busy.value)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun successfulRepairReportsSuccessBeforeRediagnosis() = runBlocking<Unit> {
        withFixture { f ->
            f.service.fix = { true }
            f.service.diagnosis = {
                assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
                DoctorReport(emptyList(), DoctorCheckStatus.PASSED)
            }
            f.delegate.runDoctorAutoFix(DoctorFixAction.StartProxy)
            assertEquals(listOf("refresh"), f.events)
            assertTrue(f.report.value!!.overallPassed)
            assertFalse(f.busy.value)
        }
    }

    @Test
    fun cancelledRepairDoesNotRefreshNotifyOrDiagnose() = runBlocking<Unit> {
        withFixture { f ->
            f.service.fix = { throw CancellationException() }
            f.service.diagnosis = { error("Cancelled repairs must not diagnose") }
            assertFailsWith<CancellationException> { f.delegate.runDoctorAutoFix(DoctorFixAction.StartProxy) }
            assertTrue(f.events.isEmpty())
            assertNull(f.report.value)
            assertNull(UiEventBus.notice.value)
            assertFalse(f.busy.value)
        }
    }

    @Test
    fun failedDiagnosisKeepsPreviousReportAndReleasesBusy() = runBlocking<Unit> {
        withFixture { f ->
            val previous = DoctorReport(emptyList(), DoctorCheckStatus.WARNING)
            f.report.value = previous
            f.service.diagnosis = { error("diagnosis failed") }
            f.delegate.runDoctor().join()
            assertSame(previous, f.report.value)
            assertFalse(f.busy.value)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun cancelledDiagnosisCannotPublishLateReport() = runBlocking<Unit> {
        withFixture { f ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            f.service.diagnosis = {
                withContext(NonCancellable) { entered.complete(Unit); release.await() }
                DoctorReport(emptyList(), DoctorCheckStatus.PASSED)
            }
            val task = f.delegate.runDoctor()
            entered.await()
            task.cancel()
            release.complete(Unit)
            task.join()
            assertNull(f.report.value)
            assertNull(UiEventBus.notice.value)
            assertFalse(f.busy.value)
        }
    }

    @Test
    fun diagnosisAndRepairAreSerializedAndQueuedCancellationDoesNotResetBusy() = runBlocking<Unit> {
        withFixture { f ->
            val release = CompletableDeferred<Unit>()
            f.service.diagnosis = { release.await(); DoctorReport(emptyList(), DoctorCheckStatus.PASSED) }
            f.service.fix = { f.events += "fix"; true }
            val diagnosis = f.delegate.runDoctor()
            val queued = f.scope.launch { f.delegate.runDoctorAutoFix(DoctorFixAction.StartProxy) }
            assertTrue(f.busy.value)
            assertTrue(f.events.isEmpty())
            queued.cancelAndJoin()
            assertTrue(f.busy.value)
            release.complete(Unit)
            diagnosis.join()
            assertFalse(f.busy.value)
            assertTrue(f.events.isEmpty())
        }
    }
}
