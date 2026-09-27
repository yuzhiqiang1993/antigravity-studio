package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorReport
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorFixAction
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

class DoctorDelegate(
    private val scope: CoroutineScope,
    private val doctorService: DoctorService,
    private val isDoctorRunningFlow: MutableStateFlow<Boolean>,
    private val doctorReportFlow: MutableStateFlow<DoctorReport?>,
    private val showDoctorDialogFlow: MutableStateFlow<Boolean>,
    private val onOpenAddProvider: () -> Unit,
    private val onOpenNetworkSettings: () -> Unit = {},
    private val onRefreshHostStatus: () -> Unit
) {

    private val operationMutex = Mutex()

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    fun openDoctorDialog() {
        showDoctorDialogFlow.value = true
        runDoctor()
    }

    fun closeDoctorDialog() {
        showDoctorDialogFlow.value = false
    }

    fun runDoctor() = scope.launch {
        runOperation { updateReport() }
    }

    private suspend fun updateReport() {
        val report = doctorService.diagnose()
        currentCoroutineContext().ensureActive()
        doctorReportFlow.value = report
    }

    private suspend fun runOperation(action: suspend () -> Unit) = operationMutex.withLock {
        isDoctorRunningFlow.value = true
        try {
            action()
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Exception) {
            showNotice(error.message ?: com.yuzhiqiang.antigravity.i18n.I18nManager.strings.commonError, NoticeKind.ERROR)
        } finally {
            isDoctorRunningFlow.value = false
        }
    }

    suspend fun runDoctorAutoFix(action: DoctorFixAction) {
        if (action is DoctorFixAction.OpenAddProvider) {
            onOpenAddProvider()
            closeDoctorDialog()
            return
        }
        if (action is DoctorFixAction.OpenNetworkSettings) {
            onOpenNetworkSettings()
            closeDoctorDialog()
            return
        }
        runOperation {
            val success = try {
                doctorService.autoFix(action)
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                false
            }
            currentCoroutineContext().ensureActive()
            onRefreshHostStatus()
            val s = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
            if (success) {
                showNotice(s.doctorAutoFixSuccess, NoticeKind.SUCCESS)
            } else {
                showNotice(s.doctorAutoFixFailed, NoticeKind.ERROR)
            }
            updateReport()
        }
    }
}
