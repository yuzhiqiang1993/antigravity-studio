package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityCostEstimate
import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ActivityLogRowUiModelTest {

    private val s = StringsZh

    @Test
    fun testSuccessfulLogTransformsCorrectly() {
        val log = ActivityLog(
            id = "log-1",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 200,
            durationMs = 1200L,
            firstTokenMs = 350L,
            outputTokens = 150L,
            inputTokens = 50L,
            timestamp = 1710000000000L,
            routedAccountEmail = "user@example.com"
        )
        val cost = ActivityCostEstimate(costUsd = 0.0025)

        val uiModel = log.toUiModel(s = s, isPrivacyMode = false, cost = cost)

        assertEquals("log-1", uiModel.id)
        assertEquals(200, uiModel.statusCode)
        assertTrue(uiModel.isSuccess)
        assertFalse(uiModel.isPending)
        assertFalse(uiModel.isCancelled)
        assertEquals(BadgeTone.SUCCESS, uiModel.statusTone)
        assertEquals("200", uiModel.statusText)
        assertEquals("/v1/chat/completions", uiModel.path)
        assertNotNull(uiModel.firstTokenText)
        assertNotNull(uiModel.durationText)
        assertNotNull(uiModel.costText)
        assertNotNull(uiModel.accountBadge)
        assertEquals("user@example.com", uiModel.accountBadge?.displayEmail)
    }

    @Test
    fun testFailedLogTransformsCorrectly() {
        val log = ActivityLog(
            id = "log-err",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 502,
            errorMessage = "Bad Gateway from upstream",
            durationMs = 300L
        )

        val uiModel = log.toUiModel(s = s)

        assertEquals("log-err", uiModel.id)
        assertEquals(502, uiModel.statusCode)
        assertFalse(uiModel.isSuccess)
        assertEquals(BadgeTone.ERROR, uiModel.statusTone)
        assertEquals("502", uiModel.statusText)
        assertEquals("Bad Gateway from upstream", uiModel.errorMessage)
    }

    @Test
    fun testPendingAndCancelledStates() {
        val pendingLog = ActivityLog(
            id = "log-pending",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 0,
            isPending = true
        )
        val pendingUi = pendingLog.toUiModel(s = s)
        assertTrue(pendingUi.isPending)
        assertEquals(BadgeTone.INFO, pendingUi.statusTone)
        assertEquals(s.activityPending, pendingUi.statusText)

        val cancelledLog = ActivityLog(
            id = "log-cancel",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 0,
            errorSource = "REQUEST_CANCELLED"
        )
        val cancelUi = cancelledLog.toUiModel(s = s)
        assertTrue(cancelUi.isCancelled)
        assertEquals(BadgeTone.NEUTRAL, cancelUi.statusTone)
        assertEquals(s.activityRequestCancelled, cancelUi.statusText)
    }

    @Test
    fun testPrivacyModeMasksEmail() {
        val log = ActivityLog(
            id = "log-privacy",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 200,
            routedAccountEmail = "developer@domain.com"
        )
        val publicUi = log.toUiModel(s = s, isPrivacyMode = false)
        assertEquals("developer@domain.com", publicUi.accountBadge?.displayEmail)

        val privateUi = log.toUiModel(s = s, isPrivacyMode = true)
        val masked = privateUi.accountBadge?.displayEmail
        assertNotNull(masked)
        assertTrue(masked.contains("***") || masked != "developer@domain.com")
    }

    @Test
    fun testExecutionWorkingState() {
        val log = ActivityLog(
            id = "log-exec",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 200
        )
        val execution = ActivityExecutionState(
            accountId = "acc-1",
            status = SessionTurnStatus.WORKING
        )
        val uiModel = log.toUiModel(s = s, execution = execution)
        assertTrue(uiModel.isExecutionWorking)
        assertEquals(s.activityExecutionWorking, uiModel.executionWorkingText)
        assertEquals(BadgeTone.INFO, uiModel.executionWorkingTone)
    }

    @Test
    fun testCompressionStateMapsToCorrectVisualCategory() {
        val compLog = ActivityLog(
            id = "log-comp",
            method = "POST",
            path = "/compress",
            compressionState = ContextCompressionState.COMPRESSION_TASK
        )
        val uiModel = compLog.toUiModel(s = s)
        assertEquals(ActivityEndpointVisualCategory.COMPRESSION_TASK, uiModel.endpointBadge.visualCategory)
        assertEquals(s.activityEndpointCompressionTask, uiModel.endpointBadge.displayName)
    }

    @Test
    fun testUpstreamModelExtractedFromResponseModelId() {
        val log = ActivityLog(
            id = "log-upstream-1",
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            statusCode = 200,
            isOfficialPassthrough = true,
            modelIdentity = com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity(
                requestedModelId = "gemini-3.8-flash-high",
                catalogModelId = "gemini-3.8-flash-high",
                responseModelId = "gemini-3.8-flash-n",
                displayName = "Gemini 3.8 Flash"
            )
        )
        val uiModel = log.toUiModel(s = s)
        assertEquals("Gemini 3.8 Flash (High)", uiModel.subtitleText)
        assertEquals("gemini-3.8-flash-n", uiModel.upstreamModel)
        assertTrue(uiModel.isUpstreamModelReported)
    }

    @Test
    fun testUpstreamModelIsNullWhenNoResponseModelReported() {
        val log = ActivityLog(
            id = "log-upstream-2",
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            statusCode = 0,
            modelIdentity = com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity(
                requestedModelId = "MODEL_PLACEHOLDER_M318",
                catalogModelId = "MODEL_PLACEHOLDER_M318",
                displayName = "Gemini 3.8 Flash"
            )
        )
        val uiModel = log.toUiModel(s = s)
        assertNull(uiModel.upstreamModel)
        assertFalse(uiModel.isUpstreamModelReported)
    }

    @Test
    fun testUpstreamModelShownEvenWhenSameAsRuntimeOrRequestedModel() {
        val log = ActivityLog(
            id = "log-upstream-same",
            method = "POST",
            path = "/v1/chat/completions",
            statusCode = 200,
            modelIdentity = com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity(
                requestedModelId = "DeepSeek V4.1 Flash",
                runtimeModelId = "deepseek-chat",
                responseModelId = "deepseek-chat",
                displayName = "DeepSeek V4.1 Flash"
            )
        )
        val uiModel = log.toUiModel(s = s)
        assertEquals("deepseek-chat", uiModel.upstreamModel)
        assertTrue(uiModel.isUpstreamModelReported)
    }
}
