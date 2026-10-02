package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.HostToolExecution
import com.yuzhiqiang.antigravity.domain.model.HostToolStatus
import com.yuzhiqiang.antigravity.host.credentials.RuntimeAccountProbe
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.*
import java.time.Instant

/** 仅在活动详情可见时读取；按调用 ID 匹配，不读取或保存工具参数、输出正文。 */
internal class HostToolExecutionReader(
    private val discover: () -> Result<List<RuntimeAccountProbe.LanguageServerEndpoint>> =
        RuntimeAccountProbe::discoverLanguageServerEndpoints,
    private val request: (RuntimeAccountProbe.LanguageServerEndpoint, String, String, Int) -> String =
        RuntimeAccountProbe::requestLanguageServerJson
) {
    private val mutex = Mutex()
    private var endpoints = emptyList<RuntimeAccountProbe.LanguageServerEndpoint>()
    private var discoveredAt = 0L
    // 完整匹配后从最早工具步骤重读，避免每次轮询扫描整段历史。
    private val offsets = linkedMapOf<Triple<String, Set<String>, Long>, Pair<Int, Int>>()

    suspend fun read(sessionId: String, callIds: Set<String>, since: Long): List<HostToolExecution>? =
        withContext(Dispatchers.IO) {
            if (!isValidSessionId(sessionId) || callIds.isEmpty()) return@withContext null
            mutex.withLock {
                val now = System.nanoTime() / 1_000_000L
                if (endpoints.isEmpty() || now - discoveredAt >= 5_000L) {
                    endpoints = discover().getOrNull().orEmpty()
                    discoveredAt = now
                }
                val key = Triple(sessionId, callIds.toSet(), since)
                for (endpoint in endpoints) {
                    var offset = offsets[key]?.takeIf { it.first == endpoint.port }?.second ?: 0
                    val matches = linkedMapOf<String, Pair<Int, HostToolExecution>>()
                    try {
                        for (page in 0 until 30) {
                            currentCoroutineContext().ensureActive()
                            val payload = buildJsonObject { put("cascade_id", sessionId); put("step_offset", offset) }
                            val root = Json.parseToJsonElement(request(endpoint, "GetCascadeTrajectorySteps", payload.toString(), 2_000)).jsonObject
                            currentCoroutineContext().ensureActive()
                            val steps = root["steps"] as? JsonArray ?: break
                            if (steps.isEmpty()) break
                            steps.forEachIndexed { index, element ->
                                val execution = parseStep(element as? JsonObject ?: return@forEachIndexed, callIds, since)
                                    ?: return@forEachIndexed
                                // 重复 ID 无法唯一关联，不能按名称或数组位置猜测。
                                check(execution.callId !in matches) { "Ambiguous tool call ID" }
                                matches[execution.callId] = (offset + index) to execution
                            }
                            if (matches.size == callIds.size) {
                                offsets[key] = endpoint.port to matches.values.minOf { it.first }
                                if (offsets.size > 64) offsets.remove(offsets.keys.first())
                                return@withLock matches.values.map { it.second }
                            }
                            offset += steps.size
                        }
                        if (matches.isNotEmpty()) return@withLock matches.values.map { it.second }
                    } catch (error: Exception) {
                        currentCoroutineContext().ensureActive()
                        offsets.remove(key)
                    }
                }
                null
            }
        }

    internal companion object {
        fun parseStep(step: JsonObject, callIds: Set<String>, since: Long): HostToolExecution? {
            val metadata = step["metadata"] as? JsonObject ?: return null
            val tool = metadata["toolCall"] as? JsonObject ?: return null
            val id = (tool["id"] as? JsonPrimitive)?.contentOrNull?.takeIf { it in callIds } ?: return null
            val createdAt = timestamp(metadata["createdAt"]) ?: return null
            if (createdAt < since) return null
            val status = when ((step["status"] as? JsonPrimitive)?.contentOrNull) {
                "CORTEX_STEP_STATUS_PENDING" -> HostToolStatus.QUEUED
                "CORTEX_STEP_STATUS_RUNNING" -> HostToolStatus.RUNNING
                "CORTEX_STEP_STATUS_DONE" -> HostToolStatus.COMPLETED
                "CORTEX_STEP_STATUS_ERROR", "CORTEX_STEP_STATUS_CANCELLED", "CORTEX_STEP_STATUS_CANCELED" -> HostToolStatus.FAILED
                else -> HostToolStatus.UNKNOWN
            }
            val transitions = (metadata["internalMetadata"] as? JsonObject)?.get("statusTransitions") as? JsonArray
            val startedAt = transitions?.mapNotNull { it as? JsonObject }?.firstOrNull {
                (it["updatedStatus"] as? JsonPrimitive)?.contentOrNull == "CORTEX_STEP_STATUS_RUNNING"
            }?.let { timestamp(it["timestamp"]) }
            val completedAt = if (status == HostToolStatus.COMPLETED || status == HostToolStatus.FAILED)
                timestamp(metadata["completedAt"]) else null
            return HostToolExecution(id, status, startedAt, completedAt)
        }

        private fun timestamp(value: JsonElement?): Long? = (value as? JsonPrimitive)?.contentOrNull?.let {
            runCatching { Instant.parse(it).toEpochMilli() }.getOrNull()
        }
    }
}
