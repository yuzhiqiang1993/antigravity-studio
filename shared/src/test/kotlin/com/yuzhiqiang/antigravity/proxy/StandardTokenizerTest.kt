package com.yuzhiqiang.antigravity.proxy

import com.knuddels.jtokkit.Encodings
import com.knuddels.jtokkit.api.EncodingType
import com.yuzhiqiang.antigravity.proxy.tokenizer.PerformanceTextBuffer
import com.yuzhiqiang.antigravity.proxy.tokenizer.StandardPerformanceTokenizer
import kotlin.test.assertNull
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class StandardTokenizerTest {
    @Test
    fun bufferDiscardsOversizedContentAndDoesNotResumeCounting() {
        val buffer = PerformanceTextBuffer(maxChars = 5)
        buffer.append("Hello")
        assertEquals(StandardPerformanceTokenizer.countTokens("Hello"), buffer.countTokens())
        buffer.append("!")
        assertTrue(buffer.exceededLimit)
        assertNull(buffer.countTokens())
        buffer.append("a")
        assertNull(buffer.countTokens())
    }

    @Test
    fun bufferCountsJoinedDeltasRatherThanEachDelta() {
        val buffer = PerformanceTextBuffer()
        buffer.append("Hel")
        buffer.append("lo, world!")
        assertEquals(StandardPerformanceTokenizer.countTokens("Hello, world!"), buffer.countTokens())
    }

    @Test
    fun testO200kBaseInitializationAndTokenCounting() {
        val registry = Encodings.newDefaultEncodingRegistry()
        val encoding = registry.getEncoding(EncodingType.O200K_BASE)

        val countAscii = encoding.countTokens("Hello, world!")
        assertTrue(countAscii > 0)

        val countZh = encoding.countTokens("你好，世界！")
        assertTrue(countZh > 0)

        assertEquals(0, encoding.countTokens(""))
    }
}
