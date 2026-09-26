package com.yuzhiqiang.antigravity.domain.model.account

enum class ClaudeScreeningStatus {
    PENDING,
    TESTING,
    SUCCESS,
    FAILED
}

data class ClaudeModelOption(
    val id: String,
    val displayName: String,
    val candidateIds: List<String> = listOf(id)
)

data class AccountClaudeScreeningState(
    val accountId: String,
    val email: String,
    val status: ClaudeScreeningStatus = ClaudeScreeningStatus.PENDING,
    val currentAttempt: Int = 0,
    val totalAttempts: Int = 3,
    val message: String = "",
    val isSelected: Boolean = true,
    val isRateLimited: Boolean = false,
    val assignedStatus: ClaudeStatus = ClaudeStatus.UNTESTED
)

data class ClaudeScreeningProgress(
    val isRunning: Boolean = false,
    val totalCount: Int = 0,
    val finishedCount: Int = 0,
    val successCount: Int = 0,
    val failedCount: Int = 0,
    val states: Map<String, AccountClaudeScreeningState> = emptyMap()
)
