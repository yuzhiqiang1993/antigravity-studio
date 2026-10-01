package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.SPEED_METRICS_VERSION_GENERATION
import com.yuzhiqiang.antigravity.domain.model.effectiveRoutingStrategy
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralUsage
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ActivityRecorderTest {
    @Test
    fun incompleteObservationSuppressesSpeedEvenWithUsage() {
        val id = ActivityRecorder.startActivity(method = "POST", path = "/generate",
            providerName = "test", isOfficialPassthrough = false)
        ActivityRecorder.finishActivity(
            id = requireNotNull(id), statusCode = 200, durationMs = 1000L,
            usage = NeutralUsage(outputTokens = 100),
            performanceOutputTokens = 20L,
            firstChunkPerformanceTokens = 5L, firstTokenMs = 200L, lastTokenMs = 800L,
            speedUnmeasurableReason = "observation_lost"
        )
        val log = ActivityRecorder.logs.value.first()
        assertNull(log.tokensPerSecond)
        assertNull(log.timePerOutputTokenMs)
        assertEquals(100L, log.outputTokens)
        assertEquals("observation_lost", log.speedUnmeasurableReason)
    }

    @Test
    fun nonStreamingResponseDoesNotProduceGenerationSpeed() {
        ActivityRecorder.record(method = "POST", path = "/generate", statusCode = 200,
            durationMs = 1000L, usage = NeutralUsage(outputTokens = 100),
            performanceOutputTokens = 50L, firstChunkPerformanceTokens = 10L,
            firstTokenMs = 200L, lastTokenMs = 800L, isStreaming = false,
            providerName = "test", isOfficialPassthrough = false)
        val log = ActivityRecorder.logs.value.single()
        assertEquals(100L, log.outputTokens)
        assertNull(log.tokensPerSecond)
        assertNull(log.timePerOutputTokenMs)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.SpeedUnmeasurableReason.NON_STREAMING,
            log.speedUnmeasurableReason)
    }

    @Test
    fun onlyStandardGenerationCountsContributeToSpeed() {
        ActivityRecorder.record(method = "POST", path = "/generate", statusCode = 200,
            durationMs = 1000L, usage = NeutralUsage(outputTokens = 100),
            providerName = "test", isOfficialPassthrough = false)
        val native = ActivityRecorder.logs.value.first()
        ActivityRecorder.record(method = "POST", path = "/generate", statusCode = 200,
            durationMs = 1000L, usage = NeutralUsage(outputTokens = 100), performanceOutputTokens = 50L,
            firstChunkPerformanceTokens = 10L, firstTokenMs = 200L, lastTokenMs = 1000L,
            providerName = "test", isOfficialPassthrough = false)
        val standard = ActivityRecorder.logs.value.first()
        assertEquals(SPEED_METRICS_VERSION_GENERATION, standard.speedMetricsVersion)
        assertNull(native.tokensPerSecond)
        assertNull(native.timePerOutputTokenMs)
        assertEquals(listOf(50.0), com.yuzhiqiang.antigravity.domain.model.throughputSamples(listOf(native, standard)))
        assertTrue(com.yuzhiqiang.antigravity.domain.model.throughputSamples(listOf(native)).isEmpty())
        val incomplete = standard.copy(speedUnmeasurableReason = "observation_lost")
        assertTrue(com.yuzhiqiang.antigravity.domain.model.throughputSamples(listOf(native, incomplete)).isEmpty())
        ActivityRecorder.record(method = "POST", path = "/generate", statusCode = 200,
            durationMs = 1000L, usage = NeutralUsage(outputTokens = 100),
            speedUnmeasurableReason = "content_limit_exceeded",
            providerName = "test", isOfficialPassthrough = false)
        assertNull(ActivityRecorder.logs.value.first().tokensPerSecond)
        assertNull(ActivityRecorder.logs.value.first().timePerOutputTokenMs)
    }


    @BeforeTest
    fun setup() {
        ActivityRecorder.clear()
    }

    @Test
    fun testStartAndUpdateAndFinishActivityLifecycle() {
        // 1. 请求刚到达时调用 startActivity
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "gpt-5",
                variantId = "custom-gpt-5"
            ),
            clientSource = "Antigravity IDE",
            providerName = "OpenAI",
            isOfficialPassthrough = false,
            timestamp = 1000L
        )
        assertNotNull(logId)
        val initialLogs = ActivityRecorder.logs.value
        assertEquals(1, initialLogs.size)
        val pendingLog = initialLogs.first()
        assertEquals(logId, pendingLog.id)
        assertTrue(pendingLog.isPending)
        assertEquals(0, pendingLog.statusCode)
        assertEquals("OpenAI", pendingLog.providerName)
        assertEquals("Antigravity IDE", pendingLog.clientSource)

        // 2. 流式返回首字时更新 TTFT
        ActivityRecorder.updateFirstToken(logId, 1500L)
        ActivityRecorder.updateRetryCount(logId, 2)
        val intermediateLogs = ActivityRecorder.logs.value
        assertEquals(1, intermediateLogs.size)
        assertEquals(1500L, intermediateLogs.first().firstTokenMs)
        assertEquals(2, intermediateLogs.first().retryCount)
        assertTrue(intermediateLogs.first().isPending)

        // 3. 请求完成时更新 finishActivity
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 3500L,
            lastTokenMs = 3500L,
            performanceOutputTokens = 200L,
            firstChunkPerformanceTokens = 20L,
            maxChunkGapMs = 450L,
            stallCount = 1,
            stallDurationMs = 2_100L,
            errorMessage = "upstream failed",
            errorSource = "UPSTREAM_RESPONSE",
            responseModelId = "gpt-5-2026-08-07",
            usage = NeutralUsage(
                inputTokens = 100,
                outputTokens = 200,
                unattributedTokens = 50,
                totalTokens = 350
            ),
            retryCount = 2,
            responseHeaders = mapOf("content-type" to "application/json"),
            responseBody = "{\"status\":\"ok\"}"
        )
        val finishedLogs = ActivityRecorder.logs.value
        assertEquals(1, finishedLogs.size)
        val finishedLog = finishedLogs.first()
        assertFalse(finishedLog.isPending)
        assertEquals(200, finishedLog.statusCode)
        assertEquals(3500L, finishedLog.durationMs)
        assertEquals(1500L, finishedLog.firstTokenMs)
        assertEquals(3500L, finishedLog.lastTokenMs)
        assertEquals(2000L, finishedLog.generationDurationMs)
        assertEquals(90.0, finishedLog.tokensPerSecond)
        assertEquals(2000.0 / 180.0, finishedLog.timePerOutputTokenMs)
        assertEquals(450L, finishedLog.maxChunkGapMs)
        assertEquals(1, finishedLog.stallCount)
        assertEquals(2_100L, finishedLog.stallDurationMs)
        assertEquals(50L, finishedLog.unattributedTokens)
        assertEquals(350L, finishedLog.totalTokens)
        assertEquals("UPSTREAM_RESPONSE", finishedLog.errorSource)
        assertEquals("custom-gpt-5", finishedLog.modelIdentity?.variantId)
        assertEquals("gpt-5-2026-08-07", finishedLog.modelIdentity?.responseModelId)
        assertEquals(2, finishedLog.retryCount)
        assertEquals("{\"status\":\"ok\"}", finishedLog.responseBody)
        assertEquals("application/json", finishedLog.responseHeaders?.get("content-type"))
    }

    @Test
    fun testRecordDirectlyWithDebugPayloads() {
        ActivityRecorder.record(
            method = "GET",
            path = "/v1beta/models",
            modelIdentity = null,
            providerName = "Studio Local Catalog",
            statusCode = 200,
            durationMs = 50L,
            isOfficialPassthrough = false,
            requestHeaders = mapOf("accept" to "application/json"),
            requestBody = null,
            responseHeaders = mapOf("server" to "antigravity-studio"),
            responseBody = "{\"models\":[]}"
        )
        val logs = ActivityRecorder.logs.value
        assertEquals(1, logs.size)
        assertFalse(logs.first().isPending)
        assertEquals(200, logs.first().statusCode)
        assertEquals("application/json", logs.first().requestHeaders?.get("accept"))
        assertEquals("antigravity-studio", logs.first().responseHeaders?.get("server"))
        assertEquals("{\"models\":[]}", logs.first().responseBody)
    }

    @Test
    fun testSingleTokenYieldsNoGenerationSpeed() {
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1/chat",
            modelIdentity = ActivityModelIdentity(variantId = "single-response"),
            providerName = "Test",
            isOfficialPassthrough = false
        )

        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 500L,
            usage = NeutralUsage(outputTokens = 1),
            performanceOutputTokens = 1L,
            firstChunkPerformanceTokens = 1L,
            firstTokenMs = 500L,
            lastTokenMs = 500L
        )

        val log = ActivityRecorder.logs.value.single()
        assertNull(log.tokensPerSecond)
        assertNull(log.timePerOutputTokenMs)
        assertNotNull(log.speedUnmeasurableReason)
    }

    @Test
    fun testBurstOrSingleChunkResponseDoesNotExplodeTps() {
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            modelIdentity = ActivityModelIdentity(variantId = "custom-gpt-5-6-sol-x-high"),
            providerName = "OpenAI",
            isOfficialPassthrough = false
        )

        // 模拟 19s 长思考后突发返回 405 tokens（首字 19000ms，尾字 19000ms，总耗时 19001ms）
        // 单批突发没有可观测生成速率。
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 19001L,
            usage = NeutralUsage(outputTokens = 405),
            performanceOutputTokens = 405L,
            firstChunkPerformanceTokens = 405L,
            firstTokenMs = 19000L,
            lastTokenMs = 19000L
        )

        val log = ActivityRecorder.logs.value.single()
        assertNull(log.tokensPerSecond)
        assertNull(log.timePerOutputTokenMs)
        assertNotNull(log.speedUnmeasurableReason)
    }

    @Test
    fun testBurstWithNetworkDisconnectDelayDoesNotExplodeTps() {
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            modelIdentity = ActivityModelIdentity(variantId = "byok-gpt-6-astra"),
            providerName = "OpenAI",
            isOfficialPassthrough = false
        )

        // 首字与尾字在 9299ms 到达（单包突发 145 tokens），随后 365ms 断开（总耗时 9664ms）。
        // 连接关闭等待不能补出生成跨度。
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 9664L,
            usage = NeutralUsage(outputTokens = 145),
            performanceOutputTokens = 145L,
            firstChunkPerformanceTokens = 10L,
            firstTokenMs = 9299L,
            lastTokenMs = 9299L
        )

        val log = ActivityRecorder.logs.value.single()
        assertNull(log.tokensPerSecond)
        assertNull(log.timePerOutputTokenMs)
        assertNotNull(log.speedUnmeasurableReason)
    }

    @Test
    fun testGenerationSpeedFollowsDeliverySpanInsteadOfTotalDuration() {
        val burstId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            modelIdentity = ActivityModelIdentity(variantId = "gemini-2.5-pro"),
            providerName = "Google",
            isOfficialPassthrough = true
        )
        ActivityRecorder.finishActivity(
            id = burstId,
            statusCode = 200,
            durationMs = 12000L,
            usage = NeutralUsage(outputTokens = 300),
            performanceOutputTokens = 300L,
            firstChunkPerformanceTokens = 50L,
            firstTokenMs = 11000L,
            lastTokenMs = 11500L
        )

        val streamId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            modelIdentity = ActivityModelIdentity(variantId = "gemini-2.5-pro"),
            providerName = "Google",
            isOfficialPassthrough = true
        )
        ActivityRecorder.finishActivity(
            id = streamId,
            statusCode = 200,
            durationMs = 12000L,
            usage = NeutralUsage(outputTokens = 300),
            performanceOutputTokens = 300L,
            firstChunkPerformanceTokens = 50L,
            firstTokenMs = 2000L,
            lastTokenMs = 11800L
        )

        val logs = ActivityRecorder.logs.value.associateBy { it.id }
        assertEquals(500.0, logs.getValue(burstId).tokensPerSecond)
        assertEquals(250_000.0 / 9800.0, logs.getValue(streamId).tokensPerSecond)
    }

    @Test
    fun testMissingLastTokenDoesNotUseTotalDurationFallback() {
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            modelIdentity = ActivityModelIdentity(variantId = "gemini-2.5-pro"),
            providerName = "Google",
            isOfficialPassthrough = true
        )
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 8000L,
            usage = NeutralUsage(outputTokens = 90),
            performanceOutputTokens = 90L,
            firstChunkPerformanceTokens = 10L,
            firstTokenMs = 5000L,
            lastTokenMs = null
        )

        val log = ActivityRecorder.logs.value.single()
        assertNull(log.tokensPerSecond)
        assertNull(log.generationDurationMs)
        assertNotNull(log.speedUnmeasurableReason)
    }

    @Test
    fun testZeroDurationYieldsNoThroughput() {
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            modelIdentity = ActivityModelIdentity(variantId = "gemini-2.5-pro"),
            providerName = "Google",
            isOfficialPassthrough = true
        )
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 0L,
            usage = NeutralUsage(outputTokens = 100)
        )

        val log = ActivityRecorder.logs.value.single()
        assertEquals(null, log.generationDurationMs)
        assertEquals(null, log.tokensPerSecond)
        assertEquals(null, log.timePerOutputTokenMs)
    }

    @Test
    fun testLargePayloadSanitization() {
        val hugeBody = "A".repeat(1_200_000)
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1/chat",
            modelIdentity = ActivityModelIdentity(variantId = "gpt-4"),
            providerName = "OpenAI",
            isOfficialPassthrough = false,
            requestBody = hugeBody
        )
        val log = ActivityRecorder.logs.value.first()
        assertNotNull(log.requestBody)
        assertTrue(log.requestBody!!.contains("... [Truncated:"))
        assertTrue(log.requestBody!!.length < 1_100_000)
    }

    @Test
    fun testAppConfigCollectNonChatLogsDefaultsToFalse() {
        val config = com.yuzhiqiang.antigravity.domain.model.AppConfig()
        assertFalse(config.collectNonChatLogs, "默认情况下 collectNonChatLogs 应当为 false，仅记录核心会话请求")
    }

    @Test
    fun testAiChatPathsAreRecognizedCorrectly() {
        fun isAiChatOrCompletion(path: String, modelId: String?): Boolean {
            if (!modelId.isNullOrBlank()) return true
            val lower = path.lowercase()
            return lower.contains("generatecontent") ||
                    lower.contains("streamgeneratecontent") ||
                    lower.contains("completecode") ||
                    lower.contains("inlinecompletion") ||
                    lower.contains("getcompletions") ||
                    lower.contains("chat")
        }

        // 核心会话和生成类路径
        assertTrue(isAiChatOrCompletion("/v1internal:streamGenerateContent", null))
        assertTrue(isAiChatOrCompletion("/v1beta/models/gemini-2.5-pro:generateContent", null))
        assertTrue(isAiChatOrCompletion("/v1internal:completeCode", null))
        assertTrue(isAiChatOrCompletion("/v1/chat/completions", null))
        assertTrue(isAiChatOrCompletion("/any/path", "custom-model-id"))

        // 系统控制面和遥测类路径
        assertFalse(isAiChatOrCompletion("/v1/models", null))
        assertFalse(isAiChatOrCompletion("/v1internal:recordCodeAssistMetrics", null))
        assertFalse(isAiChatOrCompletion("/v1internal:retrieveUserQuotasSummary", null))
        assertFalse(isAiChatOrCompletion("/v1internal:fetchUserInfo", null))
        assertFalse(isAiChatOrCompletion("/v1internal:listExperiments", null))
        assertFalse(isAiChatOrCompletion("/v1internal:cascadeNuxes", null))
        assertFalse(isAiChatOrCompletion("/v1internal:loadCodeAssist", null))
        assertFalse(isAiChatOrCompletion("/health", null))
    }

    @Test
    fun testProbeRequestsAreSilentlyIgnored() {
        // GET /
        val id1 = ActivityRecorder.startActivity(method = "GET", path = "/", providerName = null, isOfficialPassthrough = true)
        ActivityRecorder.finishActivity(id = id1, statusCode = 200, durationMs = 1L)

        // HEAD /
        val id2 = ActivityRecorder.startActivity(method = "HEAD", path = "/", providerName = null, isOfficialPassthrough = true)
        ActivityRecorder.finishActivity(id = id2, statusCode = 200, durationMs = 1L)

        // GET /health
        val id3 = ActivityRecorder.startActivity(method = "GET", path = "/health", providerName = null, isOfficialPassthrough = true)
        ActivityRecorder.finishActivity(id = id3, statusCode = 200, durationMs = 1L)

        // Direct record()
        ActivityRecorder.record(method = "GET", path = "/healthz", providerName = null, statusCode = 200, durationMs = 1L, isOfficialPassthrough = false)

        // Zero logs should be recorded
        assertTrue(ActivityRecorder.logs.value.isEmpty(), "Probe requests must not be added to activity logs")
    }

    @Test
    fun testSessionIdAndAccountRelayRecording() {
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "sess-1234-abcd",
            hostAccountEmail = "primary@example.com",
            routedAccountId = "acc-primary",
            routedAccountEmail = "primary@example.com"
        )
        val initialLog = ActivityRecorder.logs.value.first()
        assertEquals("sess-1234-abcd", initialLog.sessionId)
        assertEquals("primary@example.com", initialLog.hostAccountEmail)
        assertEquals("acc-primary", initialLog.routedAccountId)
        assertEquals("primary@example.com", initialLog.routedAccountEmail)
        assertFalse(initialLog.isRelayed)

        // 模拟 429 触发接力到备用号
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 500L,
            sessionId = "sess-1234-abcd",
            hostAccountEmail = "primary@example.com",
            routedAccountId = "acc-backup",
            routedAccountEmail = "backup@example.com",
            isRelayed = true
        )
        val finishedLog = ActivityRecorder.logs.value.first()
        assertEquals("sess-1234-abcd", finishedLog.sessionId)
        assertEquals("primary@example.com", finishedLog.hostAccountEmail)
        assertEquals("acc-backup", finishedLog.routedAccountId)
        assertEquals("backup@example.com", finishedLog.routedAccountEmail)
        assertTrue(finishedLog.isRelayed)
    }

    @Test
    fun testMultiStrategyRoutingRecordsStrategyCorrectly() {
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1/chat/completions",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "sess-round-robin",
            hostAccountEmail = "primary@example.com",
            routedAccountId = "acc-rr-2",
            routedAccountEmail = "pool2@example.com",
            routingStrategy = com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN,
            isRelayed = false
        )
        val log = ActivityRecorder.logs.value.first()
        assertEquals(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN, log.routingStrategy)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN, log.effectiveRoutingStrategy)
        assertFalse(log.isRelayed)

        // 验证向后兼容性：老数据若无 routingStrategy 但 isRelayed=true，则推断为 FAILOVER_RELAY
        val legacyLog = log.copy(routingStrategy = null, isRelayed = true)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY, legacyLog.effectiveRoutingStrategy)
    }

    @Test
    fun testGracePeriodHysteresisKeepsAccountAndSessionActive() {
        ActivityRecorder.activeGracePeriodMs = 150L
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "sess-grace-1",
            routedAccountId = "acc-grace-1"
        )

        // 请求进行中：账号和会话处于活跃集合
        assertTrue("acc-grace-1" in ActivityRecorder.activeServingAccountIds.value)
        assertTrue("sess-grace-1" in ActivityRecorder.activeSessionIds.value)
        assertTrue("acc-grace-1" in ActivityRecorder.activeAccountStartTimes.value)

        // 物理请求结束触发 finishActivity
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 500L,
            sessionId = "sess-grace-1",
            routedAccountId = "acc-grace-1"
        )

        // 核心验证：虽然物理请求已结束，但在 Grace Period 窗口内，卡片不闪退，依然保持活跃态！
        assertTrue("acc-grace-1" in ActivityRecorder.activeServingAccountIds.value, "在冷却期内账号必须保持在 activeServingAccountIds")
        assertTrue("sess-grace-1" in ActivityRecorder.activeSessionIds.value, "在冷却期内会话必须保持在 activeSessionIds")
        assertTrue("acc-grace-1" in ActivityRecorder.activeAccountStartTimes.value, "在冷却期内账号起始资历必须保留")
        val physicalFinishTime = ActivityRecorder.accountLastActiveTime.value["acc-grace-1"]
        assertNotNull(physicalFinishTime, "物理完成时刻必须客观记录到 accountLastActiveTime")

        // 等待冷却期到期 (150ms 窗口，等待 250ms)
        Thread.sleep(250L)

        // 到期后优雅退出活跃集合
        assertFalse("acc-grace-1" in ActivityRecorder.activeServingAccountIds.value, "冷却期到期后账号退出活跃集合")
        assertFalse("sess-grace-1" in ActivityRecorder.activeSessionIds.value, "冷却期到期后会话退出活跃集合")
        assertFalse("acc-grace-1" in ActivityRecorder.activeAccountStartTimes.value, "冷却期到期后起始资历移除")
        assertEquals(physicalFinishTime, ActivityRecorder.accountLastActiveTime.value["acc-grace-1"], "到期退出时绝对不要更新 accountLastActiveTime，保持真实物理完成时刻")
    }

    @Test
    fun testGracePeriodCancellationAndSeniorityRetention() {
        ActivityRecorder.activeGracePeriodMs = 300L
        val t1 = 1000L
        val logId1 = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            timestamp = t1,
            sessionId = "sess-seniority",
            routedAccountId = "acc-seniority"
        )
        assertEquals(t1, ActivityRecorder.activeAccountStartTimes.value["acc-seniority"])

        // 物理请求 1 结束
        ActivityRecorder.finishActivity(
            id = logId1,
            statusCode = 200,
            durationMs = 200L,
            sessionId = "sess-seniority",
            routedAccountId = "acc-seniority"
        )

        // 模拟本地 Tool Call 执行 50ms 后发起请求 2 (命中了处于冷却期的同一账号)
        Thread.sleep(50L)
        val t2 = 2000L
        val logId2 = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            timestamp = t2,
            sessionId = "sess-seniority",
            routedAccountId = "acc-seniority"
        )

        // 核心验证：原子取消冷却 Job，无缝延续活跃态，并保留首个请求的起始资历（t1），不被 t2 覆盖！
        assertTrue("acc-seniority" in ActivityRecorder.activeServingAccountIds.value)
        assertEquals(t1, ActivityRecorder.activeAccountStartTimes.value["acc-seniority"], "多次连续请求必须保留首个请求的资历戳，绝不被覆盖")

        ActivityRecorder.finishActivity(
            id = logId2,
            statusCode = 200,
            durationMs = 200L,
            sessionId = "sess-seniority",
            routedAccountId = "acc-seniority"
        )

        // 等待到期
        Thread.sleep(400L)
        assertFalse("acc-seniority" in ActivityRecorder.activeServingAccountIds.value)
    }

    @Test
    fun testZeroGracePeriodExpiresImmediately() {
        ActivityRecorder.activeGracePeriodMs = 0L
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "sess-zero",
            routedAccountId = "acc-zero"
        )
        assertTrue("acc-zero" in ActivityRecorder.activeServingAccountIds.value)

        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 100L,
            sessionId = "sess-zero",
            routedAccountId = "acc-zero"
        )

        // activeGracePeriodMs = 0L 时同步立即移除，不开启协程延迟
        assertFalse("acc-zero" in ActivityRecorder.activeServingAccountIds.value)
        assertFalse("sess-zero" in ActivityRecorder.activeSessionIds.value)
        assertFalse("acc-zero" in ActivityRecorder.activeAccountStartTimes.value)
    }

    @Test
    fun testFailoverInUpdateRoutedAccountEntersGracePeriod() {
        ActivityRecorder.activeGracePeriodMs = 150L
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "sess-failover",
            routedAccountId = "acc-old"
        )

        // 触发故障转移换号重试
        ActivityRecorder.updateRoutedAccount(
            id = logId,
            accountId = "acc-new",
            accountEmail = "new@example.com",
            isRelayed = true
        )

        // 旧账号优雅进入冷却，新账号进入活跃，两者在冷却期内均在 activeServingAccountIds 中
        val currentActives = ActivityRecorder.activeServingAccountIds.value
        assertTrue("acc-old" in currentActives, "换号后旧账号必须进入冷却保活，杜绝界面瞬间闪烁")
        assertTrue("acc-new" in currentActives, "新账号必须进入活跃状态")

        // 等待旧账号冷却到期
        Thread.sleep(250L)
        assertFalse("acc-old" in ActivityRecorder.activeServingAccountIds.value, "旧账号冷却到期后退出活跃集合")
        assertTrue("acc-new" in ActivityRecorder.activeServingAccountIds.value, "新账号依然在途活跃")

        // 完成新账号请求
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 500L,
            sessionId = "sess-failover",
            routedAccountId = "acc-new"
        )
    }

    @Test
    fun testClearCancelsGraceJobsAndResetsAllState() {
        ActivityRecorder.activeGracePeriodMs = 1000L
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "sess-clear",
            routedAccountId = "acc-clear"
        )
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 100L,
            sessionId = "sess-clear",
            routedAccountId = "acc-clear"
        )
        // 此时处于 1000ms 冷却中
        assertTrue("acc-clear" in ActivityRecorder.activeServingAccountIds.value)

        // 调用 clear()
        ActivityRecorder.clear()

        // 彻底清空
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())
        assertTrue(ActivityRecorder.activeSessionIds.value.isEmpty())
        assertTrue(ActivityRecorder.activeAccountStartTimes.value.isEmpty())
        assertTrue(ActivityRecorder.accountLastActiveTime.value.isEmpty())
        assertTrue(ActivityRecorder.logs.value.isEmpty())
    }

    @Test
    fun testDoubleFinishActivityIsIdempotent() {
        ActivityRecorder.activeGracePeriodMs = 200L
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = "sess-dup",
            routedAccountId = "acc-dup"
        )
        // 第一次 finishActivity
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 100L,
            sessionId = "sess-dup",
            routedAccountId = "acc-dup"
        )
        val firstFinishTime = ActivityRecorder.accountLastActiveTime.value["acc-dup"]
        assertNotNull(firstFinishTime)

        Thread.sleep(50L)

        // 重复第二次调用 finishActivity（模拟某些异常重试或竞态）
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 150L,
            sessionId = "sess-dup",
            routedAccountId = "acc-dup"
        )
        val secondFinishTime = ActivityRecorder.accountLastActiveTime.value["acc-dup"]
        // 原子门禁拦截，第二次调用绝不更新 accountLastActiveTime
        assertEquals(firstFinishTime, secondFinishTime)
    }

    @Test
    fun testSessionOnlyTrackingWhenRoutedAccountIsNull() {
        ActivityRecorder.activeGracePeriodMs = 150L
        val logId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1/chat/completions",
            providerName = "BYOK Provider",
            isOfficialPassthrough = false,
            sessionId = "sess-byok-1",
            routedAccountId = null
        )

        // 仅有 sessionId 时也必须准确追踪活跃会话
        assertTrue("sess-byok-1" in ActivityRecorder.activeSessionIds.value)
        assertTrue(ActivityRecorder.activeServingAccountIds.value.isEmpty())

        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 80L,
            sessionId = "sess-byok-1"
        )

        // 冷却期内会话依旧保活
        assertTrue("sess-byok-1" in ActivityRecorder.activeSessionIds.value)

        // 冷却到期后退出
        Thread.sleep(250L)
        assertFalse("sess-byok-1" in ActivityRecorder.activeSessionIds.value)
    }

    @Test
    fun testRapidMultiTurnAgentToolCallsNeverDropActiveServing() {
        ActivityRecorder.activeGracePeriodMs = 300L
        val initialTime = 10_000L
        val accountId = "acc-multiturn-agent"
        val sessionId = "sess-multiturn-agent"

        // 模拟 5 轮高频工具调用，每轮间隔 60ms
        var currentLogId = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            timestamp = initialTime,
            sessionId = sessionId,
            routedAccountId = accountId
        )

        for (i in 1..5) {
            assertTrue(accountId in ActivityRecorder.activeServingAccountIds.value, "第 $i 轮请求进行中必须处于活跃状态")
            assertEquals(initialTime, ActivityRecorder.activeAccountStartTimes.value[accountId], "第 $i 轮请求起始资历戳必须牢牢锁定在 initialTime")

            ActivityRecorder.finishActivity(
                id = currentLogId,
                statusCode = 200,
                durationMs = 120L,
                sessionId = sessionId,
                routedAccountId = accountId
            )

            // 物理请求结束后，进入本地 Tool Call 执行微小间隔 (60ms)
            assertTrue(accountId in ActivityRecorder.activeServingAccountIds.value, "第 $i 轮物理完成后冷却期内卡片绝不闪烁")
            Thread.sleep(60L)
            assertTrue(accountId in ActivityRecorder.activeServingAccountIds.value, "本地工具执行 60ms 后下一轮发起前依然保活")

            if (i < 5) {
                currentLogId = ActivityRecorder.startActivity(
                    method = "POST",
                    path = "/v1internal:streamGenerateContent",
                    providerName = "Official Cloud Code",
                    isOfficialPassthrough = true,
                    timestamp = initialTime + (i * 200L),
                    sessionId = sessionId,
                    routedAccountId = accountId
                )
            }
        }

        // 第 5 轮结束，等待 400ms 超过 Grace Period (300ms)
        Thread.sleep(400L)
        assertFalse(accountId in ActivityRecorder.activeServingAccountIds.value, "AI 交互彻底停止后平滑优雅退出活跃状态")
        assertNull(ActivityRecorder.activeAccountStartTimes.value[accountId])
    }

    @Test
    fun testGraceJobRaceConditionDoesNotCancelNewJob() {
        // 测试当旧 Job 到期唤醒执行时，若已被新 Job 接替，绝不误删新 Job 或新活跃状态
        ActivityRecorder.activeGracePeriodMs = 100L
        val accountId = "acc-race-safe"
        val sessionId = "sess-race-safe"

        // 请求 1 启动并完成 -> 触发 100ms 延迟 Job 1
        val logId1 = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = sessionId,
            routedAccountId = accountId
        )
        ActivityRecorder.finishActivity(
            id = logId1,
            statusCode = 200,
            durationMs = 50L,
            sessionId = sessionId,
            routedAccountId = accountId
        )

        // 在 80ms 时（Job 1 即将到期但未到期）发起请求 2 并立即完成 -> 启动 Job 2
        Thread.sleep(80L)
        val logId2 = ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            providerName = "Official Cloud Code",
            isOfficialPassthrough = true,
            sessionId = sessionId,
            routedAccountId = accountId
        )
        ActivityRecorder.finishActivity(
            id = logId2,
            statusCode = 200,
            durationMs = 50L,
            sessionId = sessionId,
            routedAccountId = accountId
        )

        // 再等待 50ms (此时自请求 1 结束已有 130ms，Job 1 必定已到期；但距离请求 2 结束仅 50ms < 100ms)
        Thread.sleep(50L)

        // 核心验证：Job 1 的到期唤醒绝不能错误移除 Job 2 保护的活跃态！
        assertTrue(accountId in ActivityRecorder.activeServingAccountIds.value, "新 Job 冷却期内账号必须持续处于活跃中")
        assertTrue(sessionId in ActivityRecorder.activeSessionIds.value, "新 Job 冷却期内会话必须持续处于活跃中")

        // 再等待 80ms (距离请求 2 结束 130ms > 100ms)，此时 Job 2 正常到期退出
        Thread.sleep(80L)
        assertFalse(accountId in ActivityRecorder.activeServingAccountIds.value, "新 Job 冷却到期后正常退出")
        assertFalse(sessionId in ActivityRecorder.activeSessionIds.value, "新 Job 冷却到期后会话正常退出")
    }

    @Test
    fun testSubagentSessionExecutionKeepsParentSessionActive() {
        ActivityRecorder.activeGracePeriodMs = 200L
        val mainSessionId = "parent-main-session-001"
        val subagentSessionId = "subagent-child-session-002"
        val accountId = "acc-relay-worker"

        val oldQuery = ActivityRecorder.parentSessionQuery
        ActivityRecorder.parentSessionQuery = com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery {
            if (it == subagentSessionId) mainSessionId else null
        }

        try {
            // 1. 只有子会话发起了请求
            val logId = ActivityRecorder.startActivity(
                method = "POST",
                path = "/v1internal:streamGenerateContent",
                providerName = "Official Cloud Code",
                isOfficialPassthrough = true,
                sessionId = subagentSessionId,
                routedAccountId = accountId
            )

            // 验证：主会话与子会话同时被识别为活跃！
            val activeSessions = ActivityRecorder.activeSessionIds.value
            assertTrue(subagentSessionId in activeSessions, "子会话自身必须处于活跃会话列表中")
            assertTrue(mainSessionId in activeSessions, "主会话必须因为子会话在执行而同步处于活跃会话列表中")
            assertTrue(accountId in ActivityRecorder.activeServingAccountIds.value, "服务账号处于活跃中")

            // 2. 子会话物理请求完成，进入请求间隙（Tool Call 间隙，60ms）
            ActivityRecorder.finishActivity(
                id = logId,
                statusCode = 200,
                durationMs = 100L,
                sessionId = subagentSessionId,
                routedAccountId = accountId
            )

            Thread.sleep(60L)
            // 验证：在 200ms 的 Grace Period 内，主会话和子会话依然被妥善保活，绝不会掉出活跃态
            val activeDuringGrace = ActivityRecorder.activeSessionIds.value
            assertTrue(mainSessionId in activeDuringGrace, "在请求间隙冷却期内，主会话状态保持活跃，避免状态栏和卡片闪烁")
            assertTrue(subagentSessionId in activeDuringGrace, "在请求间隙冷却期内，子会话状态保持活跃")

            // 3. 超过 200ms Grace Period（等待 250ms）
            Thread.sleep(250L)
            val activeAfterGrace = ActivityRecorder.activeSessionIds.value
            assertFalse(mainSessionId in activeAfterGrace, "冷却到期后主会话平滑退出活跃")
            assertFalse(subagentSessionId in activeAfterGrace, "冷却到期后子会话平滑退出活跃")
            assertFalse(accountId in ActivityRecorder.activeServingAccountIds.value, "服务账号平滑退出活跃")
        } finally {
            ActivityRecorder.parentSessionQuery = oldQuery
        }
    }

    @Test
    fun testTranscriptWorkingStateKeepsAccountActiveBeyondGracePeriod() {
        ActivityRecorder.activeGracePeriodMs = 100L
        val sessionId = "sess-tool-working"
        val accountId = "acc-tool-working"

        var turnDoneCallback: (() -> Unit)? = null
        val fakeProbe = object : com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe {
            override fun probeSessionStatus(sessionId: String): com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus =
                com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.WORKING

            override fun watchSession(sessionId: String, onTurnDone: () -> Unit): AutoCloseable {
                turnDoneCallback = onTurnDone
                return AutoCloseable { turnDoneCallback = null }
            }
        }

        val oldProbe = ActivityRecorder.sessionActivityProbe
        ActivityRecorder.sessionActivityProbe = fakeProbe

        try {
            val logId = ActivityRecorder.startActivity(
                method = "POST",
                path = "/v1internal:streamGenerateContent",
                providerName = "Official Cloud Code",
                isOfficialPassthrough = true,
                sessionId = sessionId,
                routedAccountId = accountId
            )

            // 物理请求结束，但响应中包含了工具调用 toolCallName = "take_snapshot"
            ActivityRecorder.finishActivity(
                id = logId,
                statusCode = 200,
                durationMs = 300L,
                sessionId = sessionId,
                routedAccountId = accountId,
                toolCallName = "take_snapshot"
            )

            // 核心验证 1: 等待 250ms（已经远超 100ms 的 activeGracePeriodMs）
            Thread.sleep(250L)

            // 因为转录状态依然处于 Working / 监听中，账号和会话绝不会熄灭！跑马灯平稳持续点亮！
            assertTrue(accountId in ActivityRecorder.activeServingAccountIds.value, "在工具执行 Working 期间，账号必须持续保持活跃！")
            assertTrue(sessionId in ActivityRecorder.activeSessionIds.value, "在工具执行 Working 期间，会话必须持续保持活跃！")

            // 核心验证 2: 智能体完成最终文本输出，触发 onTurnDone 回调
            turnDoneCallback?.invoke()

            // 触发后在短 Grace 周期后平滑淡出
            Thread.sleep(200L)
            assertFalse(accountId in ActivityRecorder.activeServingAccountIds.value, "收到 Turn 结束信号后，账号平滑淡出活跃态")
            assertFalse(sessionId in ActivityRecorder.activeSessionIds.value, "收到 Turn 结束信号后，会话平滑淡出活跃态")
        } finally {
            ActivityRecorder.sessionActivityProbe = oldProbe
        }
    }

    @Test
    fun testInFlightActivityPersistsEvenWhenEvictedFromDisplayLogs() {
        val persistedLogs = mutableListOf<com.yuzhiqiang.antigravity.domain.model.ActivityLog>()
        ActivityRecorder.setPersistenceSink { persistedLogs.add(it) }
        try {
            // 1. 启动一个耗时很长的长请求
            val slowLogId = ActivityRecorder.startActivity(
                method = "POST",
                path = "/v1internal:streamLongThinking",
                providerName = "BYOK",
                isOfficialPassthrough = false
            )
            ActivityRecorder.updateFirstToken(slowLogId, 500L)
            ActivityRecorder.updateToolCallName(slowLogId, "query_db")

            // 2. 连续到来并完成 55 个新请求（超过 MAX_LOGS = 50 缓冲上限）
            for (i in 1..55) {
                val id = ActivityRecorder.startActivity(
                    method = "POST",
                    path = "/v1internal:stream$i",
                    providerName = "Quick",
                    isOfficialPassthrough = true
                )
                ActivityRecorder.finishActivity(
                    id = id,
                    statusCode = 200,
                    durationMs = 50L,
                    persistToDatabase = true
                )
            }

            // 3. 验证 slowLogId 已经被挤出了展示缓冲 _logs
            assertEquals(50, ActivityRecorder.logs.value.size)
            assertTrue(ActivityRecorder.logs.value.none { it.id == slowLogId }, "长请求必须已被挤出 50 条展示缓冲")

            // 4. 长请求终于完成，触发 finishActivity
            ActivityRecorder.finishActivity(
                id = slowLogId,
                statusCode = 200,
                durationMs = 90_000L,
                usage = NeutralUsage(inputTokens = 100, outputTokens = 2000),
                persistToDatabase = true
            )

            // 5. 核心验证：即使已被挤出展示层，其最终完成记录必须 100% 被持久化到 Sink！
            val slowPersisted = persistedLogs.firstOrNull { it.id == slowLogId }
            assertNotNull(slowPersisted, "长请求记录必须成功持久化到数据库/Sink")
            assertEquals(200, slowPersisted.statusCode)
            assertEquals(90_000L, slowPersisted.durationMs)
            assertEquals(2000L, slowPersisted.outputTokens)
            assertEquals(100L, slowPersisted.inputTokens)
            assertEquals("query_db", slowPersisted.toolCallName)
            assertEquals(500L, slowPersisted.firstTokenMs)
            assertFalse(slowPersisted.isPending)
        } finally {
            ActivityRecorder.clear()
        }
    }
}

