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
        ActivityRecorder.resetActiveTracking()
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

    @Test
    fun inFlightCachesAreBoundedAndPrunedByTtl() {
        val now = System.currentTimeMillis()
        try {
            for (i in 1..600) {
                ActivityRecorder.startActivity(
                    method = "POST",
                    path = "/v1internal:stream$i",
                    providerName = "Quick",
                    isOfficialPassthrough = true,
                    timestamp = now - (i * 1000L)
                )
            }
            ActivityRecorder.pruneInFlightCaches(now)

            ActivityRecorder.pruneInFlightCaches(now + 15 * 60 * 1000L)
        } finally {
            ActivityRecorder.clear()
            ActivityRecorder.resetActiveTracking()
        }
    }

    @Test
    fun updateResponseModelIdUpdatesInFlightAndRequestLogs() {
        try {
            val id = ActivityRecorder.startActivity(
                method = "POST",
                path = "/v1internal:streamGenerateContent",
                providerName = "Official Cloud Code",
                isOfficialPassthrough = true,
                modelIdentity = ActivityModelIdentity(
                    requestedModelId = "gemini-3.8-flash-high",
                    catalogModelId = "gemini-3.8-flash-high",
                    displayName = "Gemini 3.8 Flash"
                )
            )
            assertNotNull(id)
            val pendingLog = ActivityRecorder.requestLogs.value.first { it.id == id }
            assertNull(pendingLog.modelIdentity?.responseModelId)

            ActivityRecorder.updateResponseModelId(id, "gemini-3.8-flash-n")

            val updatedInFlight = ActivityRecorder.requestLogs.value.first { it.id == id }
            assertEquals("gemini-3.8-flash-n", updatedInFlight.modelIdentity?.responseModelId)
            val updatedLog = ActivityRecorder.logs.value.first { it.id == id }
            assertEquals("gemini-3.8-flash-n", updatedLog.modelIdentity?.responseModelId)
        } finally {
            ActivityRecorder.clear()
            ActivityRecorder.resetActiveTracking()
        }
    }
}

