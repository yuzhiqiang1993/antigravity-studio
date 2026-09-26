package com.yuzhiqiang.antigravity.contracts.app.doctor

import com.yuzhiqiang.antigravity.doctor.model.DoctorFixAction
import com.yuzhiqiang.antigravity.doctor.model.DoctorReport

/** Diagnostic operations; cancellation must propagate without further repair actions. */
interface DoctorService {
    suspend fun diagnose(): DoctorReport
    suspend fun autoFix(action: DoctorFixAction): Boolean
}
