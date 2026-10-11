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
        val hash = Sha256.digest("abc".encodeToByteArray())
            .joinToString("") { (it.toInt() and 0xFF).toString(16).padStart(2, '0') }
        assertEquals("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", hash)
    }
}
