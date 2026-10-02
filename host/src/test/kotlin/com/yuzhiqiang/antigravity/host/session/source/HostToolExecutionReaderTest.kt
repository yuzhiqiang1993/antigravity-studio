package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.HostToolStatus
import com.yuzhiqiang.antigravity.host.credentials.RuntimeAccountProbe
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.*
import java.time.Instant
import kotlin.test.*

class HostToolExecutionReaderTest {
    private val sessionId = "11111111-2222-4333-8444-555555555555"
    private val endpoint = RuntimeAccountProbe.LanguageServerEndpoint(12345, "test-token")
    private val created = "2026-10-02T05:00:00Z"
    private val started = "2026-10-02T05:01:00Z"
    private val ended = "2026-10-02T06:01:00Z"
    private val since = Instant.parse(created).toEpochMilli()

    private fun step(id: String, status: String, withStart: Boolean = true) = buildJsonObject {
        put("status", "CORTEX_STEP_STATUS_$status")
        putJsonObject("metadata") {
            put("createdAt", created)
            put("completedAt", ended)
            putJsonObject("toolCall") { put("id", id); put("name", "run_command") }
            if (withStart) putJsonObject("internalMetadata") {
                putJsonArray("statusTransitions") {
                    add(buildJsonObject { put("updatedStatus", "CORTEX_STEP_STATUS_RUNNING"); put("timestamp", started) })
                }
            }
        }
    }

    private fun response(vararg steps: JsonObject) = buildJsonObject { put("steps", JsonArray(steps.toList())) }.toString()

    @Test
    fun sameNameCallsAreMatchedByIdAndExecutionTimeExcludesQueueTime() = runBlocking {
        val offsets = mutableListOf<Int>()
        val reader = HostToolExecutionReader(discover = { Result.success(listOf(endpoint)) }, request = { _, method, body, _ ->
            assertEquals("GetCascadeTrajectorySteps", method)
            val request = Json.parseToJsonElement(body).jsonObject
            assertEquals(sessionId, request.getValue("cascade_id").jsonPrimitive.content)
            val offset = request.getValue("step_offset").jsonPrimitive.int
            offsets += offset
            when (offset) {
                0 -> response(buildJsonObject {}, step("first", "DONE"))
                1 -> response(step("first", "DONE"), step("second", "RUNNING"))
                2 -> response(step("second", "RUNNING"))
                else -> response()
            }
        })
        repeat(2) {
            val executions = assertNotNull(reader.read(sessionId, setOf("first", "second"), since)).associateBy { it.callId }
            assertEquals(HostToolStatus.COMPLETED, executions.getValue("first").status)
            assertEquals(HostToolStatus.RUNNING, executions.getValue("second").status)
            assertEquals(Instant.parse(started).toEpochMilli(), executions.getValue("first").startedAtMillis)
            assertEquals(3_600_000L, executions.getValue("first").completedAtMillis!! - executions.getValue("first").startedAtMillis!!)
            assertNull(executions.getValue("second").completedAtMillis)
        }
        assertEquals(listOf(0, 2, 1), offsets)
    }

    @Test
    fun missingEvidenceNeverInventsStartOrCompletionForLongRunningTools() {
        val running = assertNotNull(HostToolExecutionReader.parseStep(step("id", "RUNNING", withStart = false), setOf("id"), since))
        assertEquals(HostToolStatus.RUNNING, running.status)
        assertNull(running.startedAtMillis)
        assertNull(running.completedAtMillis)
        val unknown = assertNotNull(HostToolExecutionReader.parseStep(step("id", "NEW_STATUS"), setOf("id"), since))
        assertEquals(HostToolStatus.UNKNOWN, unknown.status)
        assertNull(unknown.completedAtMillis)
        assertNull(HostToolExecutionReader.parseStep(step("unrelated", "DONE"), setOf("id"), since))
        assertNull(HostToolExecutionReader.parseStep(step("id", "DONE"), setOf("id"), since + 1))
    }

    @Test
    fun unavailableHostAndDuplicateIdsReturnUnknownInsteadOfGuessing() = runBlocking {
        val offline = HostToolExecutionReader(discover = { Result.success(listOf(endpoint)) }, request = { _, _, _, _ -> error("offline") })
        assertNull(offline.read(sessionId, setOf("id"), since))
        val ambiguous = HostToolExecutionReader(discover = { Result.success(listOf(endpoint)) }, request = { _, _, _, _ ->
            response(step("id", "DONE"), step("id", "RUNNING"))
        })
        assertNull(ambiguous.read(sessionId, setOf("id"), since))
    }

    @Test
    fun pendingFailedAndCancelledHaveExplicitHostStates() {
        for ((raw, expected) in listOf("PENDING" to HostToolStatus.QUEUED,
            "ERROR" to HostToolStatus.FAILED, "CANCELLED" to HostToolStatus.FAILED)) {
            val execution = assertNotNull(HostToolExecutionReader.parseStep(step("id", raw), setOf("id"), since))
            assertEquals(expected, execution.status)
        }
    }
}
