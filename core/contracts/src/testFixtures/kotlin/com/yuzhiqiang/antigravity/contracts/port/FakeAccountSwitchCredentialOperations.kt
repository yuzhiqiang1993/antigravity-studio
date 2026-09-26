package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.HostAccountObservation

open class FakeAccountSwitchCredentialOperations(
    var ideStateDbAvailable: Boolean = true,
    var appStateDbAvailable: Boolean = true,
    var injectIdeSuccess: Boolean = true,
    var syncSharedSuccess: Boolean = true,
    var injectSystemSuccess: Boolean = true,
    var injectAppCliSuccess: Boolean = true,
    var verifyTokenMatches: Boolean = true,
    var ideObservations: HostAccountObservation = HostAccountObservation(),
    var appCliObservations: HostAccountObservation = HostAccountObservation()
) : AccountSwitchCredentialOperations {

    var capturedState: AutoCloseable? = null
    var lastInjectedIdeAccount: AccountInfo? = null
    var lastSyncedSharedAccount: AccountInfo? = null
    var lastInjectedSystemAccount: AccountInfo? = null
    var lastInjectedAppCliAccount: AccountInfo? = null
    var ideRestored = false
    var appRestored = false
    var systemRestored = false
    var sharedRestored = false

    override fun captureOriginalState(applyToIde: Boolean, applyToAppCli: Boolean): Result<AutoCloseable> {
        val handle = AutoCloseable {}
        capturedState = handle
        return Result.success(handle)
    }

    override fun hasIdeStateDb(): Boolean = ideStateDbAvailable

    override fun hasAppStateDb(): Boolean = appStateDbAvailable

    override fun injectIdeCredentials(account: AccountInfo): Result<Unit> {
        lastInjectedIdeAccount = account
        return if (injectIdeSuccess) Result.success(Unit) else Result.failure(IllegalStateException("Fake IDE inject failed"))
    }

    override fun syncSharedCredentials(account: AccountInfo, snapshot: AutoCloseable?): Result<Unit> {
        lastSyncedSharedAccount = account
        return if (syncSharedSuccess) Result.success(Unit) else Result.failure(IllegalStateException("Fake sync shared failed"))
    }

    override fun injectSystemCredentials(account: AccountInfo): Result<Unit> {
        lastInjectedSystemAccount = account
        return if (injectSystemSuccess) Result.success(Unit) else Result.failure(IllegalStateException("Fake inject system failed"))
    }

    override fun injectAppCliCredentials(account: AccountInfo): Result<Unit> {
        lastInjectedAppCliAccount = account
        return if (injectAppCliSuccess) Result.success(Unit) else Result.failure(IllegalStateException("Fake inject app cli failed"))
    }

    override fun restoreIdeCredentials(snapshot: AutoCloseable): Result<Unit> {
        ideRestored = true
        return Result.success(Unit)
    }

    override fun restoreAppCredentials(
        snapshot: AutoCloseable,
        jetskiAttempted: Boolean,
        appDbAttempted: Boolean
    ): Result<Unit> {
        appRestored = true
        return Result.success(Unit)
    }

    override fun restoreSystemCredentials(snapshot: AutoCloseable): Result<Unit> {
        systemRestored = true
        return Result.success(Unit)
    }

    override fun restoreSharedCredentials(snapshot: AutoCloseable): Result<Unit> {
        sharedRestored = true
        return Result.success(Unit)
    }

    override fun verifyCredentialTokenMatches(targetAccount: AccountInfo): Boolean {
        return verifyTokenMatches
    }

    override suspend fun detectIdeObservations(ideInstallationPath: String?): HostAccountObservation {
        return ideObservations
    }

    override suspend fun detectAppCliObservations(appInstallationPath: String?): HostAccountObservation {
        return appCliObservations
    }
}
