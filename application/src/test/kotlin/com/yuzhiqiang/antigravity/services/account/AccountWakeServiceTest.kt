package com.yuzhiqiang.antigravity.services.account

import com.yuzhiqiang.antigravity.contracts.app.account.QuotaService
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.contracts.port.AccountWakePort
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import org.junit.After
import org.junit.Test
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.*

class AccountWakeServiceTest {

    private val services = mutableListOf<AccountWakeService>()

    @After
    fun tearDown() = runBlocking {
        services.forEach { it.closeAndJoin() }
        services.clear()
    }

    private fun createAccount(id: String, email: String, refreshToken: String = "valid-refresh"): AccountInfo =
        AccountInfo(
            id = id,
            profile = AccountProfile(email = email),
            tokens = OAuthTokens(
                accessToken = "valid-access",
                refreshToken = refreshToken,
                expiryTimestamp = System.currentTimeMillis() / 1000L + 3600L
            )
        )

    private fun createService(
        wakeHandler: suspend (AccountInfo, AccountWakeTarget, String) -> Result<com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult> = { _, target, _ ->
            Result.success(
                com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult(
                    model = if (target == AccountWakeTarget.GEMINI) "gemini-2.0-flash" else "claude-3-5-sonnet",
                    responseText = "Hello from model"
                )
            )
        },
        onRefreshSingle: suspend (AccountInfo) -> Unit = {}
    ): AccountWakeService {
        val auth = object : AccountTokenRefresher {
            override suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo?): Result<OAuthTokens> =
                Result.success(
                    OAuthTokens(
                        accessToken = "refreshed-token",
                        refreshToken = refreshToken,
                        expiryTimestamp = System.currentTimeMillis() / 1000L + 3600L
                    )
                )
        }

        val port = object : AccountWakePort {
            override suspend fun wakeAccount(
                account: AccountInfo,
                target: AccountWakeTarget,
                model: String,
                token: String,
                projectId: String,
                prompt: String
            ): Result<com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult> = wakeHandler(account, target, prompt)

            override suspend fun resolveProjectId(account: AccountInfo, token: String): String = "test-project"
        }

        val quota = object : QuotaService {
            override val quotaSnapshots: StateFlow<Map<String, AccountQuotaSnapshot>> = MutableStateFlow(emptyMap())
            override val isRefreshing: StateFlow<Boolean> = MutableStateFlow(false)
            override val refreshingAccountIds: StateFlow<Set<String>> = MutableStateFlow(emptySet())
            override fun refreshActiveAccountsNow() = Unit
            override suspend fun refreshAllNow(accounts: List<AccountInfo>, activeAccounts: List<AccountInfo>) = Result.success(Unit)
            override suspend fun refreshSingle(account: AccountInfo, isActive: Boolean): Result<AccountQuotaSnapshot> {
                onRefreshSingle(account)
                return Result.success(AccountQuotaSnapshot(accountId = account.id, email = account.email))
            }
            override fun restart() = Unit
        }

        return AccountWakeService(
            googleAuthService = auth,
            wakePort = port,
            quotaService = quota,
            dispatcher = Dispatchers.IO
        ).also { services += it }
    }

    @Test
    fun testWakeSingleTargetGemini() = runBlocking {
        val calledTargets = mutableListOf<AccountWakeTarget>()
        val service = createService(
            wakeHandler = { _, target, _ ->
                calledTargets.add(target)
                Result.success(
                    com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("gemini-2.5-flash", "Gemini ready")
                )
            }
        )

        val account = createAccount("1", "user1@example.com")
        service.prepareWakeup(listOf(account))

        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI),
            concurrency = 1
        )
        job?.join()

        assertEquals(1, calledTargets.size)
        assertEquals(AccountWakeTarget.GEMINI, calledTargets.first())
        val state = service.progress.value.states[account.id]
        assertNotNull(state)
        assertEquals(AccountWakeStatus.SUCCESS, state.status)
        assertEquals(true, state.geminiSuccess)
        assertNull(state.claudeSuccess)
        assertEquals("gemini-2.5-flash", state.geminiModel)
        assertEquals("Gemini ready", state.geminiResponse)
    }

    @Test
    fun testWakeSingleTargetClaude() = runBlocking {
        val calledTargets = mutableListOf<AccountWakeTarget>()
        val service = createService(
            wakeHandler = { _, target, _ ->
                calledTargets.add(target)
                Result.success(
                    com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("claude-3-5-sonnet", "Claude ready")
                )
            }
        )

        val account = createAccount("1", "user1@example.com")
        service.prepareWakeup(listOf(account))

        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.CLAUDE),
            concurrency = 1
        )
        job?.join()

        assertEquals(1, calledTargets.size)
        assertEquals(AccountWakeTarget.CLAUDE, calledTargets.first())
        val state = service.progress.value.states[account.id]
        assertNotNull(state)
        assertEquals(AccountWakeStatus.SUCCESS, state.status)
        assertEquals(true, state.claudeSuccess)
        assertNull(state.geminiSuccess)
        assertEquals("claude-3-5-sonnet", state.claudeModel)
        assertEquals("Claude ready", state.claudeResponse)
    }

    @Test
    fun testWakeBothTargetsAndQuotaRefresh() = runBlocking {
        val refreshedAccounts = mutableListOf<String>()
        val service = createService(
            wakeHandler = { _, target, _ ->
                Result.success(
                    com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("model-$target", "ok")
                )
            },
            onRefreshSingle = { refreshedAccounts.add(it.id) }
        )

        val account = createAccount("1", "user1@example.com")
        service.prepareWakeup(listOf(account))

        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI, AccountWakeTarget.CLAUDE),
            concurrency = 1
        )
        job?.join()

        val state = service.progress.value.states[account.id]
        assertNotNull(state)
        assertEquals(AccountWakeStatus.SUCCESS, state.status)
        assertEquals(true, state.geminiSuccess)
        assertEquals(true, state.claudeSuccess)
        assertEquals(1, refreshedAccounts.size)
        assertEquals("1", refreshedAccounts.first())
    }

    @Test
    fun testConcurrencyLimiting() = runBlocking {
        val currentConcurrent = AtomicInteger(0)
        val maxObservedConcurrent = AtomicInteger(0)

        val service = createService(
            wakeHandler = { _, _, _ ->
                val cur = currentConcurrent.incrementAndGet()
                maxObservedConcurrent.updateAndGet { maxOf(it, cur) }
                delay(50.milliseconds)
                currentConcurrent.decrementAndGet()
                Result.success(
                    com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("model", "ok")
                )
            }
        )

        val accounts = (1..6).map { createAccount("$it", "user$it@example.com") }
        service.prepareWakeup(accounts)

        val job = service.startWakeup(
            accounts = accounts,
            targets = setOf(AccountWakeTarget.GEMINI),
            concurrency = 2
        )
        job?.join()

        assertTrue(maxObservedConcurrent.get() <= 2, "最大并发度不应超过设置的 2，实际为 ${maxObservedConcurrent.get()}")
        assertEquals(6, service.progress.value.finishedCount)
        assertEquals(6, service.progress.value.successCount)
    }

    @Test
    fun testStopWakeupMidway() = runBlocking {
        val startedCount = AtomicInteger(0)
        val firstStarted = CompletableDeferred<Unit>()

        val service = createService(
            wakeHandler = { _, _, _ ->
                startedCount.incrementAndGet()
                firstStarted.complete(Unit)
                delay(300.milliseconds)
                Result.success(
                    com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("model", "ok")
                )
            }
        )

        val accounts = (1..10).map { createAccount("$it", "user$it@example.com") }
        service.prepareWakeup(accounts)

        val job = service.startWakeup(
            accounts = accounts,
            targets = setOf(AccountWakeTarget.GEMINI),
            concurrency = 1
        )

        withTimeout(10000.milliseconds) { firstStarted.await() }
        service.stopWakeup()
        job?.join()

        assertFalse(service.progress.value.isRunning)
        assertTrue(startedCount.get() in 1..9, "停止后不应继续执行剩余账号任务")
    }

    @Test
    fun testStopWakeupCancelsCleanlyWithoutCallingOnCompleteOrStuckRunningState() = runBlocking {
        var onCompleteCalled = false
        val wakeStarted = CompletableDeferred<String>()
        val service = createService(
            wakeHandler = { account, _, _ ->
                wakeStarted.complete(account.id)
                awaitCancellation()
            }
        )

        val accounts = listOf(createAccount("1", "user1@example.com"), createAccount("2", "user2@example.com"))
        service.prepareWakeup(accounts)

        val job = service.startWakeup(
            accounts = accounts,
            targets = setOf(AccountWakeTarget.GEMINI),
            concurrency = 1,
            onComplete = { _, _ -> onCompleteCalled = true }
        )

        // 等待任意首个并发调度的账号进入唤醒挂起点（避免多线程调度下假设特定账号 ID 先到达导致的调度顺序竞态）
        val runningAccountId = withTimeout(10000.milliseconds) { wakeStarted.await() }
        assertEquals(AccountWakeStatus.RUNNING, service.progress.value.states[runningAccountId]?.status)

        // 触发主动停止
        service.stopWakeup()
        job?.join()

        assertFalse(service.progress.value.isRunning, "停止后 isRunning 应为 false")
        assertFalse(onCompleteCalled, "主动停止任务时不应触发 onComplete 回调")
        // 关键防护：正在运行中的账号必须被安全复位至 PENDING，不可永远卡在 RUNNING 导致 UI 转圈
        assertEquals(AccountWakeStatus.PENDING, service.progress.value.states["1"]?.status)
        assertEquals(AccountWakeStatus.PENDING, service.progress.value.states["2"]?.status)
    }

    @Test
    fun testWakeupCoroutinesPropagateCancellationWithoutSwallowing() = runBlocking {
        val cancelledAuth = object : AccountTokenRefresher {
            override suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo?): Result<OAuthTokens> {
                throw CancellationException("Scope cancelled")
            }
        }
        val port = object : AccountWakePort {
            override suspend fun wakeAccount(
                account: AccountInfo,
                target: AccountWakeTarget,
                model: String,
                token: String,
                projectId: String,
                prompt: String
            ): Result<com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult> {
                throw CancellationException("Operation cancelled")
            }
            override suspend fun resolveProjectId(account: AccountInfo, token: String): String = "test-project"
        }

        val service = AccountWakeService(
            googleAuthService = cancelledAuth,
            wakePort = port,
            dispatcher = Dispatchers.IO
        )
        services += service

        val account = createAccount("c1", "cancel@example.com")
        service.prepareWakeup(listOf(account))
        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI),
            concurrency = 1
        )
        job?.join()
        assertFalse(service.progress.value.isRunning)
        assertEquals(AccountWakeStatus.PENDING, service.progress.value.states["c1"]?.status)
    }

    @Test
    fun testPartialSuccessAndRateLimit() = runBlocking {
        val service = createService(
            wakeHandler = { _, target, _ ->
                if (target == AccountWakeTarget.GEMINI) {
                    Result.success(
                        com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("gemini", "ok")
                    )
                } else {
                    Result.failure(IllegalStateException("429 Too Many Requests"))
                }
            }
        )

        val account = createAccount("1", "user1@example.com")
        service.prepareWakeup(listOf(account))

        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI, AccountWakeTarget.CLAUDE),
            concurrency = 1
        )
        job?.join()

        val state = service.progress.value.states[account.id]
        assertNotNull(state)
        assertEquals(AccountWakeStatus.PARTIAL_SUCCESS, state.status)
        assertEquals(true, state.geminiSuccess)
        assertEquals(false, state.claudeSuccess)
        assertEquals(1, service.progress.value.successCount)
    }

    @Test
    fun testSetAccountsSelected() {
        val service = createService()
        val accounts = (1..4).map { createAccount("$it", "user$it@example.com") }
        service.prepareWakeup(accounts)
        assertEquals(4, service.progress.value.totalCount)

        // 取消部分选中
        service.setAccountsSelected(listOf("1", "3"), false)
        assertEquals(2, service.progress.value.totalCount)
        assertEquals(false, service.progress.value.states["1"]?.isSelected)
        assertEquals(true, service.progress.value.states["2"]?.isSelected)
        assertEquals(false, service.progress.value.states["3"]?.isSelected)
        assertEquals(true, service.progress.value.states["4"]?.isSelected)

        // 重新选中
        service.setAccountsSelected(listOf("1"), true)
        assertEquals(3, service.progress.value.totalCount)
        assertEquals(true, service.progress.value.states["1"]?.isSelected)
    }

    @Test
    fun testSelectOnlyInactiveWithScope() {
        val service = createService()
        val accounts = (1..4).map { createAccount("$it", "user$it@example.com") }
        service.prepareWakeup(accounts)
        // 初始全选
        assertEquals(4, service.progress.value.totalCount)

        // 仅在 scope ["1", "2"] 中，未激活账号只有 "2"
        // 期望："1" 变为 false，"2" 保持 true，而不在 scope 内的 "3", "4" 保持原样 (true)
        service.selectOnlyInactive(
            accounts = accounts,
            inactiveAccountIds = setOf("2"),
            scopeAccountIds = listOf("1", "2")
        )

        assertEquals(3, service.progress.value.totalCount)
        assertEquals(false, service.progress.value.states["1"]?.isSelected)
        assertEquals(true, service.progress.value.states["2"]?.isSelected)
        assertEquals(true, service.progress.value.states["3"]?.isSelected)
        assertEquals(true, service.progress.value.states["4"]?.isSelected)
    }

    @Test
    fun testCustomPromptAndCallDetailsRecorded() = runBlocking {
        var recordedPrompt: String? = null
        val service = createService(
            wakeHandler = { _, target, prompt ->
                recordedPrompt = prompt
                Result.success(
                    com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult(
                        model = if (target == AccountWakeTarget.GEMINI) "gemini-2.5-pro" else "claude-3-7-sonnet",
                        responseText = "I am $target"
                    )
                )
            }
        )

        val account = createAccount("1", "user1@example.com")
        service.prepareWakeup(listOf(account))

        val customPrompt = "请问当前是什么模型？"
        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI),
            concurrency = 1,
            prompt = customPrompt
        )
        job?.join()

        assertEquals(customPrompt, recordedPrompt)
        val state = service.progress.value.states[account.id]
        assertNotNull(state)
        assertEquals(customPrompt, state.prompt)
        assertEquals("gemini-2.5-pro", state.geminiModel)
        assertEquals("I am GEMINI", state.geminiResponse)
    }

    @Test
    fun testUserSelectedModelsPassedToPort() = runBlocking {
        val invokedModels = mutableListOf<String>()
        val service = createService(
            wakeHandler = { _, target, _ ->
                val m = if (target == AccountWakeTarget.GEMINI) "custom-gemini-model" else "custom-claude-model"
                invokedModels.add(m)
                Result.success(
                    com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult(
                        model = m,
                        responseText = "OK"
                    )
                )
            }
        )

        val account = createAccount("1", "user1@example.com")
        service.prepareWakeup(listOf(account))

        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI, AccountWakeTarget.CLAUDE),
            concurrency = 1,
            prompt = "hi",
            geminiModel = "custom-gemini-model",
            claudeModel = "custom-claude-model"
        )
        job?.join()

        assertEquals(2, invokedModels.size)
        assertTrue("custom-gemini-model" in invokedModels)
        assertTrue("custom-claude-model" in invokedModels)
        val state = service.progress.value.states[account.id]
        assertNotNull(state)
        assertEquals("custom-gemini-model", state.geminiModel)
        assertEquals("custom-claude-model", state.claudeModel)
    }

    @Test
    fun testUnauthorized401RefreshesTokenAndRetries() = runBlocking {
        var callCount = 0
        var refreshed = false
        val auth = object : AccountTokenRefresher {
            override suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo?): Result<OAuthTokens> {
                refreshed = true
                return Result.success(
                    OAuthTokens(
                        accessToken = "new-fresh-token",
                        refreshToken = refreshToken,
                        expiryTimestamp = System.currentTimeMillis() / 1000L + 3600L
                    )
                )
            }
        }

        val port = object : AccountWakePort {
            override suspend fun wakeAccount(
                account: AccountInfo,
                target: AccountWakeTarget,
                model: String,
                token: String,
                projectId: String,
                prompt: String
            ): Result<com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult> {
                callCount++
                return if (callCount == 1) {
                    assertEquals("valid-access", token)
                    Result.failure(IllegalStateException("401: 凭证已过期"))
                } else {
                    assertEquals("new-fresh-token", token)
                    Result.success(
                        com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult(model, "Recovered with fresh token")
                    )
                }
            }

            override suspend fun resolveProjectId(account: AccountInfo, token: String): String = "test-project"
        }

        val service = AccountWakeService(
            googleAuthService = auth,
            wakePort = port,
            dispatcher = Dispatchers.IO
        ).also { services += it }

        val account = createAccount("1", "user1@example.com")
        service.prepareWakeup(listOf(account))

        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI),
            concurrency = 1
        )
        job?.join()

        assertTrue(refreshed, "遇到 401 应主动触发 token 刷新")
        assertEquals(2, callCount, "刷新 token 后应重试一次唤醒调用")
        val state = service.progress.value.states[account.id]
        assertNotNull(state)
        assertEquals(AccountWakeStatus.SUCCESS, state.status)
        assertEquals(true, state.geminiSuccess)
        assertEquals("Recovered with fresh token", state.geminiResponse)
    }

    @Test
    fun testWakeClaudeSyncsAccountStatus() = runBlocking {
        val account = createAccount("acc-1", "user@example.com")
        val restrictedAccount = createAccount("acc-2", "user2@example.com")
        val fakeStore = com.yuzhiqiang.antigravity.contracts.port.FakeAccountPersistence(listOf(account, restrictedAccount))

        val port = object : AccountWakePort {
            override suspend fun wakeAccount(
                account: AccountInfo,
                target: AccountWakeTarget,
                model: String,
                token: String,
                projectId: String,
                prompt: String
            ): Result<com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult> {
                return if (account.id == "acc-1") {
                    Result.success(com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("claude-3-5-sonnet", "hi back"))
                } else {
                    Result.failure(IllegalStateException("403 Forbidden: No access to Claude"))
                }
            }

            override suspend fun resolveProjectId(account: AccountInfo, token: String): String = "test-project"
        }

        val auth = object : AccountTokenRefresher {
            override suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo?): Result<OAuthTokens> =
                Result.success(OAuthTokens("valid-access", refreshToken, System.currentTimeMillis() / 1000L + 3600L))
        }

        val service = AccountWakeService(
            googleAuthService = auth,
            wakePort = port,
            quotaService = null,
            accountStore = fakeStore,
            dispatcher = Dispatchers.IO
        ).also { services += it }

        service.prepareWakeup(listOf(account, restrictedAccount))
        val job = service.startWakeup(
            accounts = listOf(account, restrictedAccount),
            targets = setOf(AccountWakeTarget.CLAUDE),
            concurrency = 2
        )
        job?.join()

        // 验证成功唤醒同步为 AVAILABLE
        val state1 = service.progress.value.states["acc-1"]
        assertNotNull(state1)
        assertEquals(true, state1.claudeSuccess)
        assertEquals(ModelAvailabilityStatus.AVAILABLE, state1.claudeAssignedStatus)
        assertEquals(ModelAvailabilityStatus.AVAILABLE, fakeStore.currentAccounts().first { it.id == "acc-1" }.claudeStatus)

        // 验证 403 唤醒同步为 RESTRICTED
        val state2 = service.progress.value.states["acc-2"]
        assertNotNull(state2)
        assertEquals(false, state2.claudeSuccess)
        assertEquals(ModelAvailabilityStatus.RESTRICTED, state2.claudeAssignedStatus)
        assertEquals(ModelAvailabilityStatus.RESTRICTED, fakeStore.currentAccounts().first { it.id == "acc-2" }.claudeStatus)
    }

    @Test
    fun testWakeGeminiAndClaudeSyncsAccountStatus() = runBlocking {
        val account = createAccount("acc-g1", "user-g@example.com")
        val fakeStore = com.yuzhiqiang.antigravity.contracts.port.FakeAccountPersistence(listOf(account))

        val port = object : AccountWakePort {
            override suspend fun wakeAccount(
                account: AccountInfo,
                target: AccountWakeTarget,
                model: String,
                token: String,
                projectId: String,
                prompt: String
            ): Result<com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult> {
                return when (target) {
                    AccountWakeTarget.GEMINI -> Result.success(com.yuzhiqiang.antigravity.contracts.port.AccountWakeCallResult("gemini-2.5-flash", "gemini ready"))
                    AccountWakeTarget.CLAUDE -> Result.failure(IllegalStateException("429 TooManyRequests: rate limited"))
                }
            }

            override suspend fun resolveProjectId(account: AccountInfo, token: String): String = "test-project"
        }

        val auth = object : AccountTokenRefresher {
            override suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo?): Result<OAuthTokens> =
                Result.success(OAuthTokens("valid-access", refreshToken, System.currentTimeMillis() / 1000L + 3600L))
        }

        val service = AccountWakeService(
            googleAuthService = auth,
            wakePort = port,
            quotaService = null,
            accountStore = fakeStore,
            dispatcher = Dispatchers.IO
        ).also { services += it }

        service.prepareWakeup(listOf(account))
        val job = service.startWakeup(
            accounts = listOf(account),
            targets = setOf(AccountWakeTarget.GEMINI, AccountWakeTarget.CLAUDE),
            concurrency = 1
        )
        job?.join()

        val state = service.progress.value.states["acc-g1"]
        assertNotNull(state)
        assertEquals(true, state.geminiSuccess)
        assertEquals(ModelAvailabilityStatus.AVAILABLE, state.geminiAssignedStatus)
        assertEquals(false, state.claudeSuccess)
        assertEquals(ModelAvailabilityStatus.RATE_LIMITED, state.claudeAssignedStatus)

        val updatedAcc = fakeStore.currentAccounts().first { it.id == "acc-g1" }
        assertEquals(ModelAvailabilityStatus.AVAILABLE, updatedAcc.geminiStatus)
        assertEquals(ModelAvailabilityStatus.RATE_LIMITED, updatedAcc.claudeStatus)
    }
}
