package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.model.NeutralUsage
import com.yuzhiqiang.antigravity.ui.dialogs.activity.toJsonString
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
            speedUnmeasurableReason = "observation_lost"
        )
        val log = ActivityRecorder.logs.value.first()
        assertNull(log.tokensPerSecond)
        assertNull(log.timePerOutputTokenMs)
        assertEquals(100L, log.outputTokens)
        assertEquals("observation_lost", log.speedUnmeasurableReason)
    }

    @Test
    fun nativeAndStandardCountsHaveDifferentVersions() {
        ActivityRecorder.record(method = "POST", path = "/generate", statusCode = 200,
            durationMs = 1000L, usage = NeutralUsage(outputTokens = 100),
            providerName = "test", isOfficialPassthrough = false)
        val native = ActivityRecorder.logs.value.first()
        ActivityRecorder.record(method = "POST", path = "/generate", statusCode = 200,
            durationMs = 1000L, usage = NeutralUsage(outputTokens = 100), performanceOutputTokens = 50L,
            providerName = "test", isOfficialPassthrough = false)
        val standard = ActivityRecorder.logs.value.first()
        assertEquals(4, native.speedMetricsVersion)
        assertEquals(3, standard.speedMetricsVersion)
        assertEquals(listOf(50.0), com.yuzhiqiang.antigravity.domain.model.throughputSamples(listOf(native, standard)))
        assertEquals(listOf(100.0), com.yuzhiqiang.antigravity.domain.model.throughputSamples(listOf(native)))
        val incomplete = standard.copy(speedUnmeasurableReason = "observation_lost")
        assertEquals(listOf(100.0), com.yuzhiqiang.antigravity.domain.model.throughputSamples(listOf(native, incomplete)))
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
        assertEquals(200.0 / 3.5, finishedLog.tokensPerSecond)
        assertEquals(3500.0 / 200.0, finishedLog.timePerOutputTokenMs)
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
    fun testSingleTokenYieldsThroughput() {
        // 单个 token 且总耗时 500ms 时，vLLM 吞吐率为 1 / 0.5 = 2.0 t/s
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
            firstTokenMs = 500L,
            lastTokenMs = 500L
        )

        val log = ActivityRecorder.logs.value.single()
        assertEquals(2.0, log.tokensPerSecond)
        assertEquals(0L, log.generationDurationMs)
        assertNull(log.speedUnmeasurableReason)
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
        // 按照 vLLM 标准，以请求端到端总时长计算真实吞吐率：405 / 19.001 ≈ 21.31 t/s，绝不产生虚假暴涨
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 19001L,
            usage = NeutralUsage(outputTokens = 405),
            firstTokenMs = 19000L,
            lastTokenMs = 19000L
        )

        val log = ActivityRecorder.logs.value.single()
        assertNotNull(log.tokensPerSecond)
        assertEquals(405.0 / 19.001, log.tokensPerSecond)
        assertEquals(0L, log.generationDurationMs)
        assertNull(log.speedUnmeasurableReason)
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
        // 按照 vLLM 标准，以端到端请求耗时计算真实吞吐率：145 / 9.664 ≈ 15.004 t/s，彻底杜绝暴涨！
        ActivityRecorder.finishActivity(
            id = logId,
            statusCode = 200,
            durationMs = 9664L,
            usage = NeutralUsage(outputTokens = 145),
            firstTokenMs = 9299L,
            lastTokenMs = 9299L
        )

        val log = ActivityRecorder.logs.value.single()
        assertNotNull(log.tokensPerSecond)
        assertEquals(145.0 / 9.664, log.tokensPerSecond)
        assertEquals(0L, log.generationDurationMs)
        assertNull(log.speedUnmeasurableReason)
    }

    @Test
    fun testThroughputFollowsTotalDurationRegardlessOfTokenTiming() {
        // 同样 300 tokens / 12s，一个首字来得很晚、一个几乎全程流式，吞吐率完全一致 (300 / 12 = 25.0)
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
            firstTokenMs = 2000L,
            lastTokenMs = 11800L
        )

        val logs = ActivityRecorder.logs.value.associateBy { it.id }
        assertEquals(25.0, logs.getValue(burstId).tokensPerSecond)
        assertEquals(25.0, logs.getValue(streamId).tokensPerSecond)
    }

    @Test
    fun testMissingLastTokenPreservesOverallThroughput() {
        // lastTokenMs 缺失时，解码跨度为 null，但 vLLM 整体输出吞吐率依然根据总时长准确计算 (90 / 8.0 = 11.25)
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
            firstTokenMs = 5000L,
            lastTokenMs = null
        )

        val log = ActivityRecorder.logs.value.single()
        assertEquals(11.25, log.tokensPerSecond)
        assertNull(log.generationDurationMs)
        assertNull(log.speedUnmeasurableReason)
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

        val json = finishedLog.toJsonString()
        assertTrue(json.contains("\"sessionId\":\"sess-1234-abcd\""))
        assertTrue(json.contains("\"hostAccountEmail\":\"primary@example.com\""))
        assertTrue(json.contains("\"routedAccountId\":\"acc-backup\""))
        assertTrue(json.contains("\"routedAccountEmail\":\"backup@example.com\""))
        assertTrue(json.contains("\"isRelayed\":true"))
    }
}
