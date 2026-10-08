package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityExecutionState
import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ActiveServingModelResolutionTest {

    @Test
    fun testSingleGeminiExecutionState() {
        val executions = mapOf(
            "sess-1" to ActivityExecutionState(
                accountId = "acc-1",
                status = SessionTurnStatus.WORKING,
                requestPending = true,
                modelFamily = "gemini-2.5-flash"
            )
        )
        val models = resolveActiveServingAccountModels(executions, emptyMap())
        assertEquals(true to false, models["acc-1"])

        val families = resolveActiveServingAccountFamilies(executions, models)
        assertEquals("gemini", families["acc-1"])
    }

    @Test
    fun testSingleClaudeExecutionState() {
        val executions = mapOf(
            "sess-1" to ActivityExecutionState(
                accountId = "acc-1",
                status = SessionTurnStatus.WORKING,
                requestPending = true,
                modelFamily = "claude-3-7-sonnet"
            )
        )
        val models = resolveActiveServingAccountModels(executions, emptyMap())
        assertEquals(false to true, models["acc-1"])

        val families = resolveActiveServingAccountFamilies(executions, models)
        assertEquals("claude", families["acc-1"])
    }

    @Test
    fun testDualModelConcurrentExecutionStatesWithRealModelNames() {
        val executions = mapOf(
            "sess-1" to ActivityExecutionState(
                accountId = "acc-1",
                status = SessionTurnStatus.WORKING,
                requestPending = true,
                modelFamily = "gemini-2.5-pro"
            ),
            "sess-2" to ActivityExecutionState(
                accountId = "acc-1",
                status = SessionTurnStatus.WORKING,
                requestPending = true,
                modelFamily = "claude-3-7-sonnet"
            )
        )
        val models = resolveActiveServingAccountModels(executions, emptyMap())
        assertEquals(true to true, models["acc-1"])

        val families = resolveActiveServingAccountFamilies(executions, models)
        assertEquals("mixed", families["acc-1"])
    }

    @Test
    fun testMultipleStickySessionBindingsWithNullExecutionModelFamily() {
        val executions = mapOf(
            "sess-1" to ActivityExecutionState(
                accountId = "acc-1",
                status = SessionTurnStatus.WORKING,
                requestPending = true,
                modelFamily = null
            )
        )
        val sessionBindings = mapOf(
            "sess-1:gemini" to "acc-1",
            "sess-2:claude" to "acc-1"
        )
        val models = resolveActiveServingAccountModels(executions, sessionBindings)
        assertEquals(true to true, models["acc-1"])

        val families = resolveActiveServingAccountFamilies(executions, models)
        assertEquals("mixed", families["acc-1"])
    }

    @Test
    fun testNonWorkingExecutionStatesAreIgnored() {
        val executions = mapOf(
            "sess-1" to ActivityExecutionState(
                accountId = "acc-1",
                status = SessionTurnStatus.COMPLETED,
                requestPending = false,
                modelFamily = "gemini-2.5-flash"
            ),
            "sess-2" to ActivityExecutionState(
                accountId = "acc-2",
                status = SessionTurnStatus.UNKNOWN,
                requestPending = false,
                modelFamily = "claude-3-7-sonnet"
            )
        )
        val models = resolveActiveServingAccountModels(executions, emptyMap())
        assertTrue(models.isEmpty())

        val families = resolveActiveServingAccountFamilies(executions, models)
        assertTrue(families.isEmpty())
    }

    @Test
    fun testBlankAccountIdIsIgnored() {
        val executions = mapOf(
            "sess-1" to ActivityExecutionState(
                accountId = "   ",
                status = SessionTurnStatus.WORKING,
                requestPending = true,
                modelFamily = "gemini"
            )
        )
        val models = resolveActiveServingAccountModels(executions, emptyMap())
        assertTrue(models.isEmpty())
    }

    @Test
    fun testFallbackToGeminiWhenNoRecognizedFamily() {
        val executions = mapOf(
            "sess-1" to ActivityExecutionState(
                accountId = "acc-1",
                status = SessionTurnStatus.WORKING,
                requestPending = true,
                modelFamily = "unknown-model"
            )
        )
        val models = resolveActiveServingAccountModels(executions, emptyMap())
        assertEquals(true to false, models["acc-1"])

        val families = resolveActiveServingAccountFamilies(executions, models)
        assertEquals("gemini", families["acc-1"])
    }
}
