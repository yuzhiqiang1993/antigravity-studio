package com.yuzhiqiang.antigravity.proxy.server

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFails
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class OfficialSseByteObserverTest {
    @Test
    fun thoughtToolAndSplitAnswerAreTimedByCompletedDelivery() {
        val observer = OfficialSseByteObserver()
        val tracker = StreamTimingTracker(1000L)
        val observe: (OfficialSseObservation, Long, Long) -> Unit = { observation, at, _ ->
            if (observation.hasMeaningfulContent) {
                tracker.recordMeaningfulContent(at)
                tracker.recordDelivery(at, deliversText = observation.hasTextContent)
            }
        }
        observer.accept(("""data: {"candidates":[{"content":{"parts":[{"text":"thinking","thought":true},{"functionCall":{"name":"run","args":{}}}]}}]}""" + "\n\n").toByteArray(), 1100L, 0L, observe)
        assertEquals(100L, tracker.deliveredSnapshot().firstTokenMs)
        assertEquals(null, tracker.deliveredSnapshot().firstTextMs)
        val answer = event("你好").toByteArray()
        observer.accept(answer.copyOfRange(0, answer.size - 1), 1200L, 1L, observe)
        assertEquals(null, tracker.deliveredSnapshot().firstTextMs)
        observer.accept(answer.copyOfRange(answer.size - 1, answer.size), 1500L, 2L, observe)
        assertEquals(500L, tracker.deliveredSnapshot().firstTextMs)
        observer.accept(event("later").toByteArray(), 1900L, 3L, observe)
        assertEquals(500L, tracker.deliveredSnapshot().firstTextMs)
    }

    private fun event(text: String, delimiter: String = "\n\n") =
        """data: {"candidates":[{"content":{"parts":[{"text":"$text"}]}}]}""" + delimiter

    @Test
    fun splitUtf8AndDelimiterUseCompletingDeliveryNotParsingTime() {
        val bytes = event("你好", "\r\n\r\n").toByteArray()
        val observations = mutableListOf<Triple<String, Long, Long>>()
        val observer = OfficialSseByteObserver()
        bytes.forEachIndexed { index, byte ->
            observer.accept(byteArrayOf(byte), 100L + index, index.toLong()) { observation, at, id ->
                if (observation.hasMeaningfulContent) observations += Triple(observation.textParts.joinToString(""), at, id)
            }
        }
        observer.finish { _, _, _ -> error("Completed frame must not repeat") }
        assertEquals(listOf(Triple("你好", 100L + bytes.lastIndex, bytes.lastIndex.toLong())), observations)
    }

    @Test
    fun sameMillisecondDeliveriesStillHaveDistinctBatchIds() {
        val batches = mutableListOf<Long>()
        val observer = OfficialSseByteObserver()
        observer.accept((event("a") + event("b")).toByteArray(), 100L, 1L) { _, _, id -> batches += id }
        observer.accept(event("c").toByteArray(), 100L, 2L) { _, _, id -> batches += id }
        assertEquals(listOf(1L, 1L, 2L), batches)
    }

    @Test
    fun sseMetadataBeforeDataDoesNotHideFirstContent() {
        val observer = OfficialSseByteObserver()
        val text = ": comment\r\nevent: message\r\nid: 1\r\n" + event("content", "\r\n\r\n")
        var content: String? = null
        observer.accept(text.toByteArray(), 123L, 1L) { observation, _, _ -> content = observation.textParts.single() }
        assertEquals("content", content)
    }

    @Test
    fun malformedJsonAndOversizedEventFailWhileLenientUtf8DecodesSafely() {
        assertFails {
            OfficialSseByteObserver().accept("data: {invalid\n\n".toByteArray(), 10L, 1L) { _, _, _ -> }
        }
        assertFails {
            OfficialSseByteObserver(maxEventBytes = 10).accept("data: unfinished".toByteArray(), 10L, 1L) { _, _, _ -> }
        }
        // 宽容 UTF-8 解码：畸形字节序列自动安全替换为 \uFFFD，不抛异常崩溃
        var rawText: String? = null
        val observer = OfficialSseByteObserver(onRawEvent = { rawText = it })
        observer.accept(byteArrayOf(0xc3.toByte(), 0x28, 10, 10), 10L, 1L) { _, _, _ -> }
        assertTrue(rawText != null)
    }

    @Test
    fun finalUndelimitedEventUsesLastDeliveryAndDebugRetainsRawText() {
        val raw = event("tail").trimEnd('\n')
        val debug = StringBuilder()
        val observer = OfficialSseByteObserver(onRawEvent = { debug.append(it) })
        observer.accept(raw.toByteArray(), 250L, 3L) { _, _, _ -> error("Incomplete frame") }
        val observations = mutableListOf<Triple<String, Long, Long>>()
        observer.finish { observation, at, id -> observations += Triple(observation.textParts.single(), at, id) }
        assertEquals(listOf(Triple("tail", 250L, 3L)), observations)
        assertEquals(raw, debug.toString())
    }

    @Test
    fun uncountedMediaCannotBeReportedAsTextGenerationSpeed() {
        val observer = OfficialSseByteObserver()
        val payload = """data: {"candidates":[{"content":{"parts":[{"text":"hello"},{"inlineData":{"data":"YWJj","mimeType":"image/png"}}]}}]}""" + "\n\n"
        observer.accept(payload.toByteArray(), 100L, 1L) { observation, _, _ ->
            assertTrue(observation.hasUnsupportedContent)
            assertEquals(listOf("hello"), observation.textParts)
        }
        val tool = """data: {"candidates":[{"content":{"parts":[{"functionCall":{"name":"test","args":{"inlineData":{"data":"not-media"}}}}]}}]}""" + "\n\n"
        observer.accept(tool.toByteArray(), 200L, 2L) { observation, _, _ ->
            assertFalse(observation.hasUnsupportedContent)
        }
    }
}
