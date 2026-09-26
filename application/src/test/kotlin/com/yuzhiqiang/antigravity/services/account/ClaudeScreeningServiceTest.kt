package com.yuzhiqiang.antigravity.services.account

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.*

class ClaudeScreeningServiceTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var service: ClaudeScreeningService
    private lateinit var auth: GoogleAuthService
    private val services = mutableListOf<ClaudeScreeningService>()

    private fun createService(
        store: AccountStore,
        testExecutor: ClaudeTestExecutor? = null,
        officialModelsFlow: kotlinx.coroutines.flow.StateFlow<List<OfficialCatalogModel>> = OfficialCatalogProbe.officialModelsFlow,
        catalogFetch: suspend (AccountInfo) -> Result<List<OfficialCatalogModel>> =
            { error("Test must not fetch the live official catalog") },
        dispatcher: CoroutineDispatcher = Dispatchers.IO
    ): ClaudeScreeningService = ClaudeScreeningService(
        store, googleAuthService = auth, testExecutor = testExecutor, officialModelsFlow = officialModelsFlow,
        projectIdResolver = { _, _ -> "test-project" },
        fetchCatalog = catalogFetch,
        dispatcher = dispatcher
    ).also { services += it }

    private val testClaudeModels = listOf(
        ClaudeModelOption(
            id = "claude-3-5-sonnet",
            displayName = "Claude 3.5 Sonnet",
            candidateIds = listOf("claude-sonnet-4-6", "claude-3-5-sonnet")
        ),
        ClaudeModelOption(
            id = "claude-3-7-sonnet",
            displayName = "Claude 3.7 Sonnet",
            candidateIds = listOf("claude-sonnet-4-6", "claude-3-7-sonnet")
        )
    )

    private val account1 = AccountInfo(
        id = "acc_1",
        profile = AccountProfile(name = "User 1", email = "user1@example.com"),
        tokens = OAuthTokens(accessToken = "token_1", refreshToken = "refresh_1", expiryTimestamp = 9999999999L)
    )

    private val account2 = AccountInfo(
        id = "acc_2",
        profile = AccountProfile(name = "User 2", email = "user2@example.com"),
        tokens = OAuthTokens(accessToken = "token_2", refreshToken = "refresh_2", expiryTimestamp = 9999999999L)
    )

    private val account3 = AccountInfo(
        id = "acc_3",
        profile = AccountProfile(name = "User 3", email = "user3@example.com"),
        tokens = OAuthTokens(accessToken = "token_3", refreshToken = "refresh_3", expiryTimestamp = 9999999999L)
    )

    @Before
    fun setUp() = runBlocking {
        tempDir = File.createTempFile("claude_screening_test_", "")
        tempDir.delete()
        tempDir.mkdirs()

        auth = GoogleAuthService()
        accountStore = AccountStore(customRootDir = tempDir)
        accountStore.upsertAccount(account1)
        accountStore.upsertAccount(account2)
        accountStore.upsertAccount(account3)

        val catalogJson = """
        {
          "response": {
            "models": {
              "claude-3-5-sonnet": {
                "model": "claude-sonnet-4-6",
                "displayName": "Claude 3.5 Sonnet",
                "modelProvider": "MODEL_PROVIDER_ANTHROPIC"
              },
              "claude-3-7-sonnet": {
                "model": "claude-sonnet-4-6",
                "displayName": "Claude 3.7 Sonnet",
                "modelProvider": "MODEL_PROVIDER_ANTHROPIC"
              }
            }
          }
        }
        """.trimIndent()
        OfficialCatalogProbe.setRawOfficialCatalog(catalogJson)

        service = createService(accountStore)
    }

    @After
    fun tearDown() = runBlocking {
        services.forEach { it.closeAndJoin() }
        auth.close()
        OfficialCatalogProbe.clearRawOfficialCatalog()
        tempDir.deleteRecursively()
        Unit
    }

    @Test
    fun cancellingBeforeDispatchReleasesRunningState() = runBlocking {
        val queued = ArrayDeque<Runnable>()
        val dispatcher = object : CoroutineDispatcher() {
            override fun dispatch(context: kotlin.coroutines.CoroutineContext, block: Runnable) {
                queued.addLast(block)
            }
        }
        val custom = createService(accountStore, dispatcher = dispatcher)
        custom.prepareScreening(listOf(account1))
        val job = custom.startScreening(listOf(account1), testClaudeModels.take(1), rounds = 1)!!
        job.cancel()
        while (queued.isNotEmpty()) queued.removeFirst().run()
        job.join()
        assertFalse(custom.progress.value.isRunning)
        assertTrue(job.isCancelled)
    }

    @Test
    fun closedServiceRejectsNewScreening() = runBlocking {
        service.prepareScreening(listOf(account1))
        service.closeAndJoin()
        assertNull(service.startScreening(listOf(account1), selectedModels = testClaudeModels))
        assertFalse(service.progress.value.isRunning)
    }

    @Test
    fun closeWaitsForLateExecutorWithoutPersistingOrNotifying() = runBlocking {
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val custom = createService(accountStore, testExecutor = ClaudeTestExecutor { _, _, _, _, _, _ ->
            entered.complete(Unit)
            withContext(NonCancellable) { release.await() }
            Result.success(Unit)
        })
        custom.prepareScreening(listOf(account1))
        var completed = false
        val screening = custom.startScreening(listOf(account1), testClaudeModels.take(1), rounds = 1,
            onComplete = { _, _ -> completed = true })!!
        try {
            withTimeout(5_000) { entered.await() }
            val close = launch(start = CoroutineStart.UNDISPATCHED) { custom.closeAndJoin() }
            assertFalse(close.isCompleted)
            release.complete(Unit)
            withTimeout(5_000) { close.join() }
            assertTrue(screening.isCancelled)
            assertFalse(completed)
            assertFalse(custom.progress.value.isRunning)
            assertEquals(ClaudeStatus.UNTESTED, accountStore.currentAccounts().first { it.id == account1.id }.claudeStatus)
        } finally { release.complete(Unit) }
    }

    @Test
    fun oldRunCleanupCannotClearNewRunProgress() = runBlocking {
        val entered = List(2) { CompletableDeferred<Unit>() }
        val release = List(2) { CompletableDeferred<Unit>() }
        val invocation = java.util.concurrent.atomic.AtomicInteger()
        val custom = createService(accountStore, testExecutor = ClaudeTestExecutor { _, _, _, _, _, _ ->
            val index = invocation.getAndIncrement()
            entered[index].complete(Unit)
            withContext(NonCancellable) { release[index].await() }
            Result.success(Unit)
        })
        custom.prepareScreening(listOf(account1))
        val first = custom.startScreening(listOf(account1), testClaudeModels.take(1), rounds = 1)!!
        try {
            withTimeout(5_000) { entered[0].await() }
            assertNull(custom.startScreening(listOf(account1), testClaudeModels.take(1), rounds = 1))
            custom.stopScreening()
            val second = custom.startScreening(listOf(account1), testClaudeModels.take(1), rounds = 1)!!
            withTimeout(5_000) { entered[1].await() }
            release[0].complete(Unit)
            withTimeout(5_000) { first.join() }
            assertTrue(custom.progress.value.isRunning)
            release[1].complete(Unit)
            withTimeout(5_000) { second.join() }
            assertFalse(custom.progress.value.isRunning)
            assertEquals(ClaudeScreeningStatus.SUCCESS, custom.progress.value.states.getValue(account1.id).status)
        } finally { release.forEach { it.complete(Unit) } }
    }

    @Test
    fun executorCancellationDoesNotClassifyAccountOrNotifyCompletion() = runBlocking {
        val custom = createService(accountStore, testExecutor = ClaudeTestExecutor { _, _, _, _, _, _ ->
            Result.failure(CancellationException("test cancellation"))
        })
        custom.prepareScreening(listOf(account1))
        var completed = false
        val screening = custom.startScreening(listOf(account1), testClaudeModels.take(1), rounds = 1,
            onComplete = { _, _ -> completed = true })!!
        withTimeout(5_000) { screening.join() }
        assertTrue(screening.isCancelled)
        assertFalse(completed)
        assertEquals(ClaudeScreeningStatus.PENDING, custom.progress.value.states.getValue(account1.id).status)
        assertEquals(ClaudeStatus.UNTESTED, accountStore.currentAccounts().first { it.id == account1.id }.claudeStatus)
    }

    @Test
    fun catalogCancellationDoesNotTryOtherAccountsOrCachedFallback() = runBlocking {
        var calls = 0
        val custom = createService(accountStore, catalogFetch = {
            calls++
            Result.failure(CancellationException("test cancellation"))
        })
        assertFailsWith<CancellationException> { custom.fetchOfficialClaudeModels() }
        assertEquals(1, calls)
    }

    @Test
    fun catalogDiscoveryTriesNextAccountWhenPrimaryHasNoClaudeModels() = runBlocking {
        val accounts = mutableListOf<String>()
        val custom = createService(accountStore, catalogFetch = {
            accounts += it.id
            Result.success(if (accounts.size == 1) emptyList() else
                listOf(OfficialCatalogModel(catalogModelId = "claude-test", displayName = "Claude Test")))
        })
        assertEquals(listOf("claude-test"), custom.fetchOfficialClaudeModels().getOrThrow().map { it.id })
        assertEquals(2, accounts.size)
        assertEquals(2, accounts.distinct().size)
    }

    @Test
    fun testPrepareScreeningInitializesStatesAndPreservesSelection() {
        service.prepareScreening(listOf(account1, account2), defaultRounds = 3, modelCount = 1)

        val progress = service.progress.value
        assertEquals(2, progress.totalCount)
        assertEquals(2, progress.states.size)
        assertEquals(ClaudeScreeningStatus.PENDING, progress.states[account1.id]?.status)
        assertEquals(3, progress.states[account1.id]?.totalAttempts)
        assertTrue(progress.states[account1.id]?.isSelected == true)

        // 取消勾选账号 1
        service.toggleAccountSelection(account1.id, false)
        assertEquals(1, service.progress.value.totalCount)
        assertFalse(service.progress.value.states[account1.id]?.isSelected == true)

        // 切换测试轮次为 4 轮，应保留账号 1 已取消勾选的状态
        service.prepareScreening(listOf(account1, account2), defaultRounds = 4, modelCount = 1)
        assertEquals(1, service.progress.value.totalCount)
        assertFalse(service.progress.value.states[account1.id]?.isSelected == true)
        assertEquals(4, service.progress.value.states[account1.id]?.totalAttempts)

        // 全部选择
        service.setAllSelected(true)
        assertEquals(2, service.progress.value.totalCount)
    }

    @Test
    fun testStartScreeningSingleModelThreeRoundsAllSuccess() = runBlocking {
        val testExecutor = ClaudeTestExecutor { account, model, round, totalRounds, _, _ ->
            Result.success(Unit)
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        val singleModel = listOf(testClaudeModels.first())
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = 1)

        var completedSuccess = 0
        var completedFailed = 0

        val job = customService.startScreening(
            accounts = listOf(account1),
            selectedModels = singleModel,
            rounds = 3,
            concurrency = 1,
            onComplete = { success, failed ->
                completedSuccess = success
                completedFailed = failed
            }
        )

        job?.join()

        val finalState = customService.progress.value.states[account1.id]
        assertNotNull(finalState)
        assertEquals(ClaudeScreeningStatus.SUCCESS, finalState.status)
        assertEquals(3, finalState.currentAttempt)
        assertEquals(1, completedSuccess)
        assertEquals(0, completedFailed)

        // 校验自动标记为可用 (AVAILABLE)
        val updatedAccounts = accountStore.currentAccounts()
        val updated1 = updatedAccounts.first { it.id == account1.id }
        assertEquals(ClaudeStatus.AVAILABLE, updated1.claudeStatus)
    }

    @Test
    fun testStartScreeningMultipleModelsAllSuccess() = runBlocking {
        val testedModels = mutableListOf<String>()
        val testExecutor = ClaudeTestExecutor { account, model, round, totalRounds, _, _ ->
            testedModels.add("${model.id}:$round")
            Result.success(Unit)
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        val models = testClaudeModels
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = models.size)

        val job = customService.startScreening(
            accounts = listOf(account1),
            selectedModels = models,
            rounds = 3,
            concurrency = 1
        )

        job?.join()

        val finalState = customService.progress.value.states[account1.id]
        assertNotNull(finalState)
        assertEquals(ClaudeScreeningStatus.SUCCESS, finalState.status)
        assertEquals(6, finalState.currentAttempt)
        assertEquals(6, finalState.totalAttempts)
        assertTrue(finalState.message.contains("Claude 3.5 Sonnet"))
        assertTrue(finalState.message.contains("Claude 3.7 Sonnet"))

        // 验证两个模型各测试了 3 轮，共 6 次执行
        assertEquals(6, testedModels.size)
        assertTrue(testedModels.contains("claude-3-5-sonnet:1"))
        assertTrue(testedModels.contains("claude-3-5-sonnet:3"))
        assertTrue(testedModels.contains("claude-3-7-sonnet:1"))
        assertTrue(testedModels.contains("claude-3-7-sonnet:3"))

        val updated1 = accountStore.currentAccounts().first { it.id == account1.id }
        assertEquals(ClaudeStatus.AVAILABLE, updated1.claudeStatus)
    }

    @Test
    fun testStartScreeningFailsIfOneModelFails() = runBlocking {
        // 模拟第 1 个模型通过，但第 2 个模型在第 2 轮失败
        val testExecutor = ClaudeTestExecutor { account, model, round, _, _, _ ->
            if (model.id == "claude-3-5-sonnet") {
                Result.success(Unit)
            } else {
                if (round == 1) Result.success(Unit)
                else Result.failure(IllegalStateException("第 $round 次测试失败 (403 Forbidden: 无 Claude 访问权限)"))
            }
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        val models = testClaudeModels
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = models.size)

        val job = customService.startScreening(
            accounts = listOf(account1),
            selectedModels = models,
            rounds = 3,
            concurrency = 1
        )

        job?.join()

        val finalState = customService.progress.value.states[account1.id]
        assertNotNull(finalState)
        assertEquals(ClaudeScreeningStatus.FAILED, finalState.status)
        assertTrue(finalState.message.contains("403 Forbidden"))

        // 失败账号标记为受限 RESTRICTED
        val updatedAccounts = accountStore.currentAccounts()
        val updated1 = updatedAccounts.first { it.id == account1.id }
        assertEquals(ClaudeStatus.RESTRICTED, updated1.claudeStatus)
    }

    @Test
    fun testStartScreeningFirstRoundRateLimitMarksRestricted() = runBlocking {
        // account3 第一次测试就遭遇限流 429 -> 判定为错误色 (RESTRICTED)
        val testExecutor = ClaudeTestExecutor { _, _, round, _, _, _ ->
            Result.failure(RateLimitedException("第 $round 次测试失败 (429: 触发限流)"))
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account3), defaultRounds = 3)

        val job = customService.startScreening(
            accounts = listOf(account3),
            rounds = 3,
            concurrency = 1
        )

        job?.join()

        val finalState = customService.progress.value.states[account3.id]
        assertEquals(ClaudeScreeningStatus.FAILED, finalState?.status)
        assertEquals(ClaudeStatus.RESTRICTED, finalState?.assignedStatus)

        // 首次发信即限流 -> 状态标记为 RESTRICTED (错误色)
        val updatedAccounts = accountStore.currentAccounts()
        val updated3 = updatedAccounts.first { it.id == account3.id }
        assertEquals(ClaudeStatus.RESTRICTED, updated3.claudeStatus, "第一次发信即限流必须标记为错误色 RESTRICTED")
    }

    @Test
    fun testStartScreeningSubsequentRoundRateLimitMarksRateLimited() = runBlocking {
        // account3 第 1 轮测试成功，第 2 轮测试遭遇限流 429 -> 判定为警告色 (RATE_LIMITED)
        val testExecutor = ClaudeTestExecutor { _, _, round, _, _, _ ->
            if (round == 1) {
                Result.success(Unit)
            } else {
                Result.failure(RateLimitedException("第 $round 次测试失败 (429: 触发限流)"))
            }
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account3), defaultRounds = 3)

        val job = customService.startScreening(
            accounts = listOf(account3),
            rounds = 3,
            concurrency = 1
        )

        job?.join()

        val finalState = customService.progress.value.states[account3.id]
        assertEquals(ClaudeScreeningStatus.FAILED, finalState?.status)
        assertEquals(ClaudeStatus.RATE_LIMITED, finalState?.assignedStatus)

        // 非首次限流 (曾有通过记录) -> 状态标记为 RATE_LIMITED (警告色)
        val updatedAccounts = accountStore.currentAccounts()
        val updated3 = updatedAccounts.first { it.id == account3.id }
        assertEquals(ClaudeStatus.RATE_LIMITED, updated3.claudeStatus, "非首次限流必须标记为警告色 RATE_LIMITED")
    }

    @Test
    fun testStartScreening403MarksRestricted() = runBlocking {
        // 403 表示真正的权限不足，应标记为 RESTRICTED
        val testExecutor = ClaudeTestExecutor { _, _, _, _, _, _ ->
            Result.failure(IllegalStateException("第 1 次测试失败 (403 Forbidden: 无 Claude 访问权限)"))
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account3), defaultRounds = 3)

        val job = customService.startScreening(
            accounts = listOf(account3),
            rounds = 3,
            concurrency = 1
        )

        job?.join()

        val finalState = customService.progress.value.states[account3.id]
        assertEquals(ClaudeScreeningStatus.FAILED, finalState?.status)

        // 403 是真正的权限问题，应标记为 RESTRICTED
        val updatedAccounts = accountStore.currentAccounts()
        val updated3 = updatedAccounts.first { it.id == account3.id }
        assertEquals(ClaudeStatus.RESTRICTED, updated3.claudeStatus, "403 权限不足必须标记为受限")
    }

    @Test
    fun testApplyScreeningResultsDirect() = runBlocking {
        val testExecutor = ClaudeTestExecutor { account, _, _, _, _, _ ->
            if (account.id == account1.id) Result.success(Unit)
            else Result.failure(IllegalStateException("Failed"))
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account1, account3), defaultRounds = 3)

        val job = customService.startScreening(
            accounts = listOf(account1, account3),
            rounds = 3,
            concurrency = 2
        )

        job?.join()

        // 手动调用 applyScreeningResults
        val appliedCount = customService.applyScreeningResults().getOrThrow()
        assertEquals(2, appliedCount)

        // 验证账号 1 为 AVAILABLE，账号 3 为 RESTRICTED
        val updatedAccounts = accountStore.currentAccounts()
        assertEquals(ClaudeStatus.AVAILABLE, updatedAccounts.first { it.id == account1.id }.claudeStatus)
        assertEquals(ClaudeStatus.RESTRICTED, updatedAccounts.first { it.id == account3.id }.claudeStatus)
    }

    @Test
    fun testStopScreening() = runBlocking {
        val testExecutor = ClaudeTestExecutor { _, _, _, _, _, _ ->
            delay(500)
            Result.success(Unit)
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account1), defaultRounds = 3)

        customService.startScreening(
            accounts = listOf(account1),
            rounds = 3,
            concurrency = 1
        )

        delay(50)
        customService.stopScreening()

        assertFalse(customService.progress.value.isRunning)
        val state = customService.progress.value.states[account1.id]
        assertNotEquals(ClaudeScreeningStatus.TESTING, state?.status)
    }

    @Test
    fun testEndpointPriorityPrioritizesDaily() {
        val endpoints = ClaudeScreeningService.getEndpoints()
        assertTrue(endpoints.isNotEmpty())
        assertTrue(endpoints.first().contains("daily-cloudcode-pa.googleapis.com"))
    }

    @Test
    fun testDynamicOfficialModelsFlowBinding() {
        val flow = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        val dynamicService = createService(accountStore, officialModelsFlow = flow)

        // 初始为空
        assertTrue(dynamicService.getAvailableClaudeModels().isEmpty())

        // 发送官方模型列表
        val officialModels = listOf(
            OfficialCatalogModel(
                catalogModelId = "claude-opus-4-6",
                displayName = "Claude Opus 4.6",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC"
            )
        )
        flow.value = officialModels

        val available = dynamicService.getAvailableClaudeModels()
        assertEquals(1, available.size)
        assertEquals("claude-opus-4-6", available[0].id)
        assertEquals("Claude Opus 4.6", available[0].displayName)
    }

    @Test
    fun testStartScreeningFailsGracefullyWhenNoOfficialClaudeModels() = runBlocking {
        val emptyFlow = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        val customService = createService(accountStore, officialModelsFlow = emptyFlow)

        // 未传模型且 flow 为空时拒绝执行
        val job = customService.startScreening(
            accounts = listOf(account1),
            selectedModels = emptyList()
        )
        assertNull(job)
        assertFalse(customService.progress.value.isRunning)

        // 单账号直接测试时也返回失败 Result
        val res = customService.testAccountClaude(
            account = account1,
            selectedModels = emptyList()
        )
        assertTrue(res.isFailure)
        assertTrue(res.exceptionOrNull()?.message?.contains("未从官方模型探针获取到 Claude 族模型") == true)
    }

    @Test
    fun testIsValidClaudeResponse() {
        // 1. 标准 JSON Array
        val validJsonArray = """[{"candidates":[{"content":{"parts":[{"text":"Hello from Claude"}]}}]}]"""
        assertTrue(service.isValidClaudeResponse(validJsonArray))

        // 2. 标准 JSON Object
        val validJsonObject = """{"candidates":[{"content":{"parts":[{"text":"Hi"}]}}]}"""
        assertTrue(service.isValidClaudeResponse(validJsonObject))

        // 3. SSE 流式协议格式
        val validSse = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Stream chunk\"}]}}]}\n\ndata: [DONE]\n"
        assertTrue(service.isValidClaudeResponse(validSse))

        // 4. 空候选集或空内容
        val emptyCandidates = """{"candidates":[]}"""
        assertFalse(service.isValidClaudeResponse(emptyCandidates))

        val emptyParts = """{"candidates":[{"content":{"parts":[{"text":""}]}}]}"""
        assertFalse(service.isValidClaudeResponse(emptyParts))

        // 5. 纯错误响应
        val errorResponse = """{"error":{"code":403,"message":"Permission Denied"}}"""
        assertFalse(service.isValidClaudeResponse(errorResponse))

        // 6. 空白文本
        assertFalse(service.isValidClaudeResponse(""))
        assertFalse(service.isValidClaudeResponse("   "))

        // 7. 官方 CloudCode PA 真实嵌套格式：外层包含 response 容器与 Thinking 模型的空 text 首包
        val officialThinkingResponse = """
            [
              {
                "response": {
                  "candidates": [
                    {
                      "content": {
                        "role": "model",
                        "parts": [
                          {
                            "text": ""
                          }
                        ]
                      }
                    }
                  ],
                  "usageMetadata": {
                    "promptTokenCount": 8,
                    "candidatesTokenCount": 2,
                    "totalTokenCount": 10
                  }
                }
              },
              {
                "response": {
                  "candidates": [
                    {
                      "content": {
                        "role": "model",
                        "parts": [
                          {
                            "text": "Pong!"
                          }
                        ]
                      }
                    }
                  ]
                }
              }
            ]
        """.trimIndent()
        assertTrue(service.isValidClaudeResponse(officialThinkingResponse))

        // 8. 官方流式纯 usageMetadata 或含有 thought 字段
        val officialThoughtResponse = """
            {
              "response": {
                "candidates": [
                  {
                    "content": {
                      "role": "model",
                      "parts": [
                        {
                          "thought": "Thinking about response..."
                        }
                      ]
                    }
                  }
                ]
              }
            }
        """.trimIndent()
        assertTrue(service.isValidClaudeResponse(officialThoughtResponse))
    }

    @Test
    fun testPrepareScreeningGuardsAgainstRunningReset() = runBlocking {
        val testExecutor = ClaudeTestExecutor { _, _, _, _, _, _ ->
            delay(500)
            Result.success(Unit)
        }
        val customService = createService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = 1)

        customService.startScreening(
            accounts = listOf(account1),
            selectedModels = testClaudeModels.take(1),
            rounds = 3,
            concurrency = 1
        )

        delay(50)
        assertTrue(customService.progress.value.isRunning, "筛查应该正在运行中")

        // 模拟外部 Flow 再次发出模型或 UI 重组，调用 prepareScreening
        customService.prepareScreening(listOf(account1, account2), defaultRounds = 5, modelCount = 2)

        // 运行中状态必须受到保护，不可被 prepareScreening 强行重置
        assertTrue(customService.progress.value.isRunning, "运行中调用 prepareScreening 不应重置 isRunning 状态")
        assertEquals(1, customService.progress.value.states.size, "运行中状态表不可被覆盖重置")

        customService.stopScreening()
        assertFalse(customService.progress.value.isRunning)
    }
}
