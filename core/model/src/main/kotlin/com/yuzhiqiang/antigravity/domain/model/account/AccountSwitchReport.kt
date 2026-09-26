package com.yuzhiqiang.antigravity.domain.model.account

enum class AccountSwitchTargetStatus {
    NOT_REQUESTED,
    NOT_AVAILABLE,
    CONFIGURED,
    CONFIRMED,
    PENDING_RESTART,
    FAILED
}

enum class AccountSwitchOverallStatus {
    SUCCESS,
    WARNING,
    ERROR
}

data class AccountSwitchTargetResult(
    val status: AccountSwitchTargetStatus,
    val actualEmail: String? = null,
    val message: String? = null
) {
    val isConfirmed: Boolean
        get() = status == AccountSwitchTargetStatus.CONFIRMED
    val isApplied: Boolean
        get() = status == AccountSwitchTargetStatus.CONFIRMED || status == AccountSwitchTargetStatus.CONFIGURED
}

data class AccountSwitchReport(
    val targetEmail: String,
    val appliedAccount: AccountInfo,
    val ide: AccountSwitchTargetResult,
    val appCli: AccountSwitchTargetResult,
    val ideWasRunning: Boolean,
    val appWasRunning: Boolean
) {
    val overallStatus: AccountSwitchOverallStatus
        get() {
            val statuses = listOf(ide.status, appCli.status)
                .filter { it != AccountSwitchTargetStatus.NOT_REQUESTED }
            return when {
                statuses.any { it == AccountSwitchTargetStatus.FAILED } -> AccountSwitchOverallStatus.ERROR
                statuses.any {
                    it == AccountSwitchTargetStatus.CONFIGURED ||
                            it == AccountSwitchTargetStatus.PENDING_RESTART ||
                            it == AccountSwitchTargetStatus.NOT_AVAILABLE
                } -> AccountSwitchOverallStatus.WARNING

                else -> AccountSwitchOverallStatus.SUCCESS
            }
        }

    val ideConfirmed: Boolean get() = ide.isConfirmed
    val appCliConfirmed: Boolean get() = appCli.isConfirmed
    val actualIdeEmail: String? get() = ide.actualEmail
    val actualAppCliEmail: String? get() = appCli.actualEmail
}
