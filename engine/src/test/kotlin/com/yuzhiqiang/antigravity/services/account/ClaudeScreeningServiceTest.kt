package com.yuzhiqiang.antigravity.services.account

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.*

class ClaudeScreeningServiceTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var service: ClaudeScreeningService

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

        service = ClaudeScreeningService(accountStore)
    }

    @After
    fun tearDown() {
        OfficialCatalogProbe.clearRawOfficialCatalog()
        tempDir.deleteRecursively()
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        val singleModel = listOf(testClaudeModels.first())
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = 1)

        val scope = CoroutineScope(Dispatchers.Default)
        var completedSuccess = 0
        var completedFailed = 0

        val job = customService.startScreening(
            scope = scope,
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        val models = testClaudeModels
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = models.size)

        val scope = CoroutineScope(Dispatchers.Default)
        val job = customService.startScreening(
            scope = scope,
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        val models = testClaudeModels
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = models.size)

        val scope = CoroutineScope(Dispatchers.Default)
        val job = customService.startScreening(
            scope = scope,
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account3), defaultRounds = 3)

        val scope = CoroutineScope(Dispatchers.Default)
        val job = customService.startScreening(
            scope = scope,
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account3), defaultRounds = 3)

        val scope = CoroutineScope(Dispatchers.Default)
        val job = customService.startScreening(
            scope = scope,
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account3), defaultRounds = 3)

        val scope = CoroutineScope(Dispatchers.Default)
        val job = customService.startScreening(
            scope = scope,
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account1, account3), defaultRounds = 3)

        val scope = CoroutineScope(Dispatchers.Default)
        val job = customService.startScreening(
            scope = scope,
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
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account1), defaultRounds = 3)

        val scope = CoroutineScope(Dispatchers.Default)
        customService.startScreening(
            scope = scope,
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
    fun testExtractClaudeModelsFromOfficialCatalog() {
        val officialModels = listOf(
            OfficialCatalogModel(
                catalogModelId = "claude-3-5-sonnet",
                runtimeModelId = "claude-sonnet-4-6",
                displayName = "Claude 3.5 Sonnet",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                agentSortOrder = 2
            ),
            OfficialCatalogModel(
                catalogModelId = "claude-3-7-sonnet",
                runtimeModelId = "claude-sonnet-4-6",
                displayName = "Claude 3.7 Sonnet",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                agentSortOrder = 1
            ),
            // 废弃模型应该被过滤掉
            OfficialCatalogModel(
                catalogModelId = "claude-3-haiku-deprecated",
                displayName = "Claude 3 Haiku (Deprecated)",
                providerVendor = "MODEL_PROVIDER_ANTHROPIC",
                isDeprecated = true
            ),
            // 非 Claude 模型应该被忽略
            OfficialCatalogModel(
                catalogModelId = "gemini-2.5-pro",
                displayName = "Gemini 2.5 Pro",
                providerVendor = "MODEL_PROVIDER_GOOGLE"
            )
        )

        val extracted = ClaudeScreeningService.extractClaudeModels(officialModels)
        assertEquals(2, extracted.size)
        // 验证排序：按 agentSortOrder 升序，3.7 (order 1) 在前，3.5 (order 2) 在后
        assertEquals("claude-3-7-sonnet", extracted[0].id)
        assertEquals("Claude 3.7 Sonnet", extracted[0].displayName)
        assertTrue(extracted[0].candidateIds.contains("claude-3-7-sonnet"))
        assertTrue(extracted[0].candidateIds.contains("claude-sonnet-4-6"))

        assertEquals("claude-3-5-sonnet", extracted[1].id)
        assertEquals("Claude 3.5 Sonnet", extracted[1].displayName)
        assertTrue(extracted[1].candidateIds.contains("claude-3-5-sonnet"))
        assertTrue(extracted[1].candidateIds.contains("claude-sonnet-4-6"))
    }

    @Test
    fun testDynamicOfficialModelsFlowBinding() {
        val flow = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        val dynamicService = ClaudeScreeningService(accountStore, officialModelsFlow = flow)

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
        val customService = ClaudeScreeningService(accountStore, officialModelsFlow = emptyFlow)
        val scope = CoroutineScope(Dispatchers.Default)

        // 未传模型且 flow 为空时拒绝执行
        val job = customService.startScreening(
            scope = scope,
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
    fun testIsClaudeModelRecognizesSubBrandsAndProviders() {
        // 1. 无 claude 关键字，但以 sonnet / opus / haiku 命名的官方 Claude 模型
        val sonnetModel = OfficialCatalogModel(
            catalogModelId = "sonnet-3-7",
            displayName = "Sonnet 3.7",
            providerVendor = "MODEL_PROVIDER_GOOGLE" // 厂商可能是 Vertex / Google 托管
        )
        assertTrue(ClaudeScreeningService.isClaudeModel(sonnetModel))

        val opusModel = OfficialCatalogModel(
            catalogModelId = "opus-4",
            displayName = "Opus 4",
            providerVendor = null
        )
        assertTrue(ClaudeScreeningService.isClaudeModel(opusModel))

        val haikuModel = OfficialCatalogModel(
            catalogModelId = "haiku-3-5",
            displayName = "Haiku 3.5"
        )
        assertTrue(ClaudeScreeningService.isClaudeModel(haikuModel))

        // 2. 厂商明确为 Anthropic
        val anthropicVendorModel = OfficialCatalogModel(
            catalogModelId = "custom-external-m1",
            displayName = "External M1",
            providerVendor = "MODEL_PROVIDER_ANTHROPIC"
        )
        assertTrue(ClaudeScreeningService.isClaudeModel(anthropicVendorModel))

        val anthropicApiProviderModel = OfficialCatalogModel(
            catalogModelId = "custom-external-m2",
            displayName = "External M2",
            catalogApiProvider = "API_PROVIDER_ANTHROPIC"
        )
        assertTrue(ClaudeScreeningService.isClaudeModel(anthropicApiProviderModel))

        // 3. 非 Claude / Anthropic 模型
        val geminiModel = OfficialCatalogModel(
            catalogModelId = "gemini-2.5-pro",
            displayName = "Gemini 2.5 Pro",
            providerVendor = "MODEL_PROVIDER_GOOGLE"
        )
        assertFalse(ClaudeScreeningService.isClaudeModel(geminiModel))

        val gptModel = OfficialCatalogModel(
            catalogModelId = "gpt-4o",
            displayName = "GPT-4o",
            providerVendor = "MODEL_PROVIDER_OPENAI"
        )
        assertFalse(ClaudeScreeningService.isClaudeModel(gptModel))
    }

    @Test
    fun testPrepareScreeningGuardsAgainstRunningReset() = runBlocking {
        val testExecutor = ClaudeTestExecutor { _, _, _, _, _, _ ->
            delay(500)
            Result.success(Unit)
        }
        val customService = ClaudeScreeningService(accountStore, testExecutor = testExecutor)
        customService.prepareScreening(listOf(account1), defaultRounds = 3, modelCount = 1)

        val scope = CoroutineScope(Dispatchers.Default)
        customService.startScreening(
            scope = scope,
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
