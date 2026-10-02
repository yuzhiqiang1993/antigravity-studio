package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.contracts.app.account.*
import com.yuzhiqiang.antigravity.contracts.fixtures.*
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.presentation.*
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import java.nio.file.Files
import kotlin.test.*

class AccountOperationFeedbackContractTest {
    @Test
    fun switchReportsAndManualQuotaResultsDriveFeedbackWithoutRealHosts() = runBlocking {
        val directory = Files.createTempDirectory("studio-motion-feedback").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val account = AccountInfo("test", AccountProfile("test@example.invalid"), OAuthTokens("fixture-access", "fixture-refresh", 9999999999L))
        var status = AccountSwitchTargetStatus.CONFIRMED
        var quotaResult = Result.success(AccountQuotaSnapshot(account.id, account.email))
        val quota = object : QuotaService {
            override val quotaSnapshots = MutableStateFlow(emptyMap<String, AccountQuotaSnapshot>())
            override val isRefreshing = MutableStateFlow(false)
            override val refreshingAccountIds = MutableStateFlow(emptySet<String>())
            override fun refreshActiveAccountsNow() = Unit
            override suspend fun refreshAllNow(accounts: List<AccountInfo>, activeAccounts: List<AccountInfo>) = Result.success(Unit)
            override suspend fun refreshSingle(account: AccountInfo, isActive: Boolean) = quotaResult
            override fun restart() = Unit
        }
        val switch = object : AccountSwitchService {
            override val isSwitching = MutableStateFlow(false)
            override val ideActiveAccount = MutableStateFlow<AccountInfo?>(null)
            override suspend fun switchAccountWithRestart(targetAccount: AccountInfo, applyToIde: Boolean,
                applyToAppCli: Boolean, restartIde: Boolean, restartApp: Boolean, progressCallback: ((String) -> Unit)?
            ) = Result.success(AccountSwitchReport(account.email, account,
                AccountSwitchTargetResult(status), AccountSwitchTargetResult(AccountSwitchTargetStatus.NOT_REQUESTED), false, false))
        }
        try {
            val accounts = AccountStore(directory)
            accounts.upsertAccount(account).getOrThrow()
            val switching = MutableStateFlow(false)
            val delegate = AccountDelegate(scope, FakeDesktopPlatform(), ConfigStore(directory), accounts,
                FakeAccountAuthenticationService(), switch, FakeTokenRenewalService(), quota,
                FakeHostAccountService(), FakeHostObservationService(), switching, {}, { scope.launch {} }, { listOf(account) })
            for ((target, expected) in listOf(
                AccountSwitchTargetStatus.CONFIRMED to NoticeKind.SUCCESS,
                AccountSwitchTargetStatus.CONFIGURED to NoticeKind.WARNING,
                AccountSwitchTargetStatus.PENDING_RESTART to NoticeKind.WARNING,
                AccountSwitchTargetStatus.FAILED to NoticeKind.ERROR
            )) {
                status = target
                delegate.switchAccount(account)
                val result = withTimeout(3.seconds) { delegate.operationFeedback.state.first { it[account.id to AccountOperation.SWITCH]?.running == false } }
                assertEquals(expected, result[account.id to AccountOperation.SWITCH]?.kind)
                withTimeout(3.seconds) { switching.first { !it } }
            }
            // Background polling has no local celebratory feedback.
            val backgroundFinished = CompletableDeferred<Unit>()
            delegate.refreshSingleAccountQuota(account.id, false) { backgroundFinished.complete(Unit) }
            withTimeout(3.seconds) { backgroundFinished.await() }
            assertNull(delegate.operationFeedback.state.value[account.id to AccountOperation.REFRESH])
            for ((result, expected) in listOf(
                Result.success(AccountQuotaSnapshot(account.id, account.email)) to NoticeKind.SUCCESS,
                Result.success(AccountQuotaSnapshot(account.id, account.email, isForbidden = true)) to NoticeKind.WARNING,
                Result.success(AccountQuotaSnapshot(account.id, account.email, isError = true)) to NoticeKind.ERROR,
                Result.failure<AccountQuotaSnapshot>(IllegalStateException("fixture failure")) to NoticeKind.ERROR
            )) {
                quotaResult = result
                val completed = CompletableDeferred<Unit>()
                delegate.refreshSingleAccountQuota(account.id, true) { completed.complete(Unit) }
                withTimeout(3.seconds) { completed.await() }
                assertEquals(expected, delegate.operationFeedback.state.value[account.id to AccountOperation.REFRESH]?.kind)
            }
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
            directory.deleteRecursively()
        }
    }
}
