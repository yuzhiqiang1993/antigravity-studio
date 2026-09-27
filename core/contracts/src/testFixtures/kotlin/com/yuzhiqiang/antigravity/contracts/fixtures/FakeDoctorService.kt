package com.yuzhiqiang.antigravity.contracts.fixtures

import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.domain.model.doctor.*

class FakeDoctorService : DoctorService {
    var diagnosis: suspend () -> DoctorReport = { DoctorReport(emptyList(), DoctorCheckStatus.PASSED) }
    var fix: suspend (DoctorFixAction) -> Boolean = { false }
    override suspend fun diagnose() = diagnosis()
    override suspend fun autoFix(action: DoctorFixAction) = fix(action)
}
