package com.yuzhiqiang.antigravity.host.credentials

import kotlin.test.Test
import kotlin.test.assertContentEquals
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import kotlin.test.assertFalse

class SystemCredentialSnapshotTest {

    @Test
    fun presentSnapshotRedactsAndClearsSecret() {
        val original = "sensitive-secret".toByteArray()
        val snapshot = SystemCredentialSnapshot.Present(
            backend = SystemCredentialBackend.MACOS_KEYCHAIN,
            secret = original.copyOf()
        )

        assertFalse(snapshot.toString().contains("sensitive-secret"))
        snapshot.close()
        assertContentEquals(ByteArray(original.size), snapshot.secret)
    }

    @Test
    fun compositeClearsAllSensitiveByteSnapshots() {
        val sharedBytes = "shared-secret".toByteArray()
        val systemBytes = "system-secret".toByteArray()
        val s1 = SystemCredentialSnapshot.Present(
            backend = SystemCredentialBackend.MACOS_KEYCHAIN,
            secret = sharedBytes
        )
        val s2 = SystemCredentialSnapshot.Present(
            backend = SystemCredentialBackend.MACOS_KEYCHAIN,
            secret = systemBytes
        )
        val composite = SystemCredentialSnapshot.Composite(listOf(s1, s2))

        composite.close()

        assertContentEquals(ByteArray(sharedBytes.size), sharedBytes)
        assertContentEquals(ByteArray(systemBytes.size), systemBytes)
    }
}
