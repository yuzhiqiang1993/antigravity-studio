package com.yuzhiqiang.antigravity.services.auth

import kotlin.test.Test
import kotlin.test.assertTrue

class OriginalStateSnapshotTest {
    @Test
    fun originalStateClosesAllSnapshots() {
        var closed = false
        val state = OriginalState(
            snapshot = AutoCloseable { closed = true }
        )

        state.close()

        assertTrue(closed)
    }
}
