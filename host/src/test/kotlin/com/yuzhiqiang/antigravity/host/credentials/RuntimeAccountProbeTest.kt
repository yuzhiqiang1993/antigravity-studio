package com.yuzhiqiang.antigravity.host.credentials

import org.junit.After
import org.junit.Before
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class RuntimeAccountProbeTest {

    @Before
    fun setUp() {
        RuntimeAccountProbe.clearPortCache()
    }

    @After
    fun tearDown() {
        RuntimeAccountProbe.clearPortCache()
    }

    @Test
    fun testPortCacheStoresAndClearsCorrectly() {
        val testPid = 99999L
        val testPort = 54321

        assertNull(RuntimeAccountProbe.cachedPortsByPid[testPid])

        RuntimeAccountProbe.cachedPortsByPid[testPid] = testPort
        assertEquals(testPort, RuntimeAccountProbe.cachedPortsByPid[testPid])

        RuntimeAccountProbe.clearPortCache()
        assertNull(RuntimeAccountProbe.cachedPortsByPid[testPid])
    }

    @Test
    fun testExtractFlagValueSupportsEqualsAndSpace() {
        val cmd = "language_server --https_server_port 51234 --csrf_token=test-csrf-token --app_data_dir antigravity"
        assertEquals("51234", RuntimeAccountProbe.extractFlagValue(cmd, "--https_server_port"))
        assertEquals("test-csrf-token", RuntimeAccountProbe.extractFlagValue(cmd, "--csrf_token"))
        assertEquals("antigravity", RuntimeAccountProbe.extractFlagValue(cmd, "--app_data_dir"))
        assertNull(RuntimeAccountProbe.extractFlagValue(cmd, "--non_existent"))
    }
}
