package com.yuzhiqiang.antigravity.proxy.server

import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer

/** 后台按完整 SSE 字节帧解码，跨网络块的 UTF-8 不会被替换字符污染。 */
internal class OfficialSseByteObserver(
    private val maxEventBytes: Int = 5_000_000,
    private val onRawEvent: (String) -> Unit = {}
) {
    private val event = ByteArrayOutputStream()
    private var previous = 0
    private var beforePrevious = 0
    private var thirdPrevious = 0
    private var lastDeliveryAt = 0L
    private var lastDeliveryId = 0L

    fun accept(bytes: ByteArray, deliveredAt: Long, deliveryId: Long,
        onEvent: (OfficialSseObservation, Long, Long) -> Unit) {
        lastDeliveryAt = deliveredAt
        lastDeliveryId = deliveryId
        var chunkStart = 0
        for (idx in bytes.indices) {
            val value = bytes[idx].toInt() and 255
            val boundary = value == 10 && (previous == 10 ||
                previous == 13 && beforePrevious == 10 && thirdPrevious == 13)
            thirdPrevious = beforePrevious
            beforePrevious = previous
            previous = value
            if (boundary) {
                val writeLen = idx - chunkStart + 1
                check(event.size() + writeLen <= maxEventBytes) { "SSE observation event exceeds size limit" }
                event.write(bytes, chunkStart, writeLen)
                chunkStart = idx + 1
                emit(deliveredAt, deliveryId, onEvent)
            }
        }
        if (chunkStart < bytes.size) {
            val remaining = bytes.size - chunkStart
            check(event.size() + remaining <= maxEventBytes) { "SSE observation event exceeds size limit" }
            event.write(bytes, chunkStart, remaining)
        }
    }

    fun finish(onEvent: (OfficialSseObservation, Long, Long) -> Unit) {
        if (event.size() > 0) emit(lastDeliveryAt, lastDeliveryId, onEvent)
    }

    private fun emit(deliveredAt: Long, deliveryId: Long, onEvent: (OfficialSseObservation, Long, Long) -> Unit) {
        val text = Charsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(event.toByteArray())).toString()
        event.reset()
        previous = 0
        beforePrevious = 0
        thirdPrevious = 0
        onRawEvent(text)
        onEvent(OfficialPassthroughUsage.processSingleSseEvent(text), deliveredAt, deliveryId)
    }
}
