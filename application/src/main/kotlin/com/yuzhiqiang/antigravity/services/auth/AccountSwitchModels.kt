package com.yuzhiqiang.antigravity.services.auth

/**
 * 账号切换前捕获的各宿主及存储的原始状态快照。
 */
internal data class OriginalState(
    val snapshot: AutoCloseable? = null
) : AutoCloseable {
    override fun close() {
        snapshot?.close()
    }
}

/**
 * 账号切换过程中已应用的变更状态追踪。
 */
internal data class AppliedChanges(
    var ideDbWritten: Boolean = false,
    var appDbWritten: Boolean = false,
    var jetskiTokenWriteAttempted: Boolean = false,
    var jetskiTokenWritten: Boolean = false,
    var sharedCredentialsWriteAttempted: Boolean = false,
    var sharedCredentialsWritten: Boolean = false,
    var systemCredentialWriteAttempted: Boolean = false,
    var ideTerminated: Boolean = false,
    var appTerminated: Boolean = false,
    var ideLaunchAttempted: Boolean = false,
    var appLaunchAttempted: Boolean = false,
    var ideUnavailable: Boolean = false,
    var appUnavailable: Boolean = false,
    var extensionRestarted: Boolean = false,
    var vsCodeTerminated: Boolean = false,
    var vsCodeLaunchAttempted: Boolean = false
)
