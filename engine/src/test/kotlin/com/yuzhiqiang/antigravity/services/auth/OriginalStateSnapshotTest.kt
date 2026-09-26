package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import java.io.File
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertTrue

class OriginalStateSnapshotTest {
    @Test
    fun originalStateClosesAllSnapshots() {
        var systemClosed = false
        val sharedBytes = "shared-secret".toByteArray()
        val jetskiBytes = "jetski-secret".toByteArray()
        val state = OriginalState(
            ideSnapshot = null,
            appDbSnapshot = null,
            sharedCredentialsSnapshot = OfficialCredentialsStore.Snapshot(
                listOf(
                    OfficialCredentialsStore.FileSnapshot(
                        file = File("shared.json"),
                        existed = true,
                        originalBytes = sharedBytes
                    )
                )
            ),
            jetskiTokenSnapshot = FileSnapshot(
                file = File("jetski.json"),
                existed = true,
                originalBytes = jetskiBytes
            ),
            systemCredentialSnapshot = AutoCloseable { systemClosed = true }
        )

        state.close()

        assertTrue(systemClosed)
        assertContentEquals(ByteArray(sharedBytes.size), sharedBytes)
        assertContentEquals(ByteArray(jetskiBytes.size), jetskiBytes)
    }
}
