package com.yuzhiqiang.antigravity.core.protobuf

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull

class ProtobufLiteTest {

    @Test
    fun testVarintEncodeDecode() {
        val numbers = listOf(0L, 1L, 127L, 128L, 300L, 16384L, Long.MAX_VALUE)
        for (num in numbers) {
            val encoded = ProtobufLite.encodeVarint(num)
            val decoded = ProtobufLite.decodeVarint(encoded, 0)
            assertNotNull(decoded)
            assertEquals(num, decoded.first)
            assertEquals(encoded.size, decoded.second)
        }
    }

    @Test
    fun testStringAndLengthDelimited() {
        val text = "Hello ProtobufLite in core.util"
        val encoded = ProtobufLite.encodeString(1, text)
        val fields = ProtobufLite.readFields(encoded)
        assertEquals(1, fields.size)
        val field = ProtobufLite.findField(fields, 1, 2)
        assertNotNull(field)
        assertEquals(text, field.asString())
    }

    @Test
    fun testStrictReading() {
        val encoded = ProtobufLite.encodeVarintField(2, 42L)
        val fields = ProtobufLite.readFieldsStrict(encoded)
        assertNotNull(fields)
        assertEquals(1, fields.size)
        assertEquals(42L, fields[0].varint)
    }
}
