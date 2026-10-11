package com.yuzhiqiang.antigravity.domain.model.account

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals

class AccountIdTest {

    @Test
    fun `newAccountId produces expected deterministic prefix and length`() {
        val id = newAccountId("user@example.com")
        assertEquals(true, id.startsWith("acc_"))
        // "acc_" (4) + 16 hex chars = 20 chars
        assertEquals(20, id.length)
    }

    @Test
    fun `newAccountId trims and lowercases email`() {
        val id1 = newAccountId("User@Example.com")
        val id2 = newAccountId("  user@example.com  ")
        val id3 = newAccountId("user@example.com")
        assertEquals(id1, id2)
        assertEquals(id2, id3)
    }

    @Test
    fun `newAccountId produces distinct IDs for distinct emails`() {
        val id1 = newAccountId("alice@example.com")
        val id2 = newAccountId("bob@example.com")
        assertNotEquals(id1, id2)
    }

    @Test
    fun `Sha256 digest produces exact standard hash`() {
        // Standard test vector: SHA-256("abc") = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
        val hashAbc = Sha256.digest("abc".encodeToByteArray())
            .joinToString("") { (it.toInt() and 0xFF).toString(16).padStart(2, '0') }
        assertEquals("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", hashAbc)

        // Standard test vector: SHA-256("")
        val hashEmpty = Sha256.digest(ByteArray(0))
            .joinToString("") { (it.toInt() and 0xFF).toString(16).padStart(2, '0') }
        assertEquals("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", hashEmpty)

        // Standard test vector: 56 bytes (crosses boundary where len % 64 == 56)
        val input56 = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"
        val hash56 = Sha256.digest(input56.encodeToByteArray())
            .joinToString("") { (it.toInt() and 0xFF).toString(16).padStart(2, '0') }
        assertEquals("248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1", hash56)
    }

    @Test
    fun `Sha256 matches Java MessageDigest across various buffer lengths and boundaries`() {
        val testSizes = listOf(0, 1, 10, 54, 55, 56, 63, 64, 65, 119, 120, 127, 128, 129, 256, 1000, 4096)
        val jvmDigest = java.security.MessageDigest.getInstance("SHA-256")

        for (size in testSizes) {
            val bytes = ByteArray(size) { (it * 31 + 17).toByte() }
            val pureKotlinHash = Sha256.digest(bytes)
            val expectedHash = jvmDigest.digest(bytes)
            kotlin.test.assertContentEquals(
                expectedHash,
                pureKotlinHash,
                "Hash mismatch for payload size $size bytes"
            )
        }
    }
}
