package com.yuzhiqiang.antigravity.host.credentials

import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertTrue

class SystemCredentialInjectorTest {

    private val originalRunner = SystemCredentialInjector.commandRunner
    private val originalIsMac = SystemCredentialInjector.isMacForTesting

    @BeforeTest
    fun setUp() {
        SystemCredentialInjector.isMacForTesting = true
    }

    @AfterTest
    fun tearDown() {
        SystemCredentialInjector.commandRunner = originalRunner
        SystemCredentialInjector.isMacForTesting = originalIsMac
    }

    @Test
    fun testCaptureSuccessReturnsPresent() {
        val secretBytes = "my-secret-token\n".toByteArray(Charsets.UTF_8)
        SystemCredentialInjector.commandRunner = { _, _ ->
            SystemCredentialInjector.ProcessExecutionResult(exitCode = 0, output = secretBytes)
        }

        val result = SystemCredentialInjector.capture()
        assertTrue(result.isSuccess)
        val snapshot = result.getOrThrow()
        try {
            assertIs<SystemCredentialSnapshot.Present>(snapshot)
            assertEquals("my-secret-token", String((snapshot as SystemCredentialSnapshot.Present).secret, Charsets.UTF_8))
        } finally {
            snapshot.close()
        }
    }

    @Test
    fun testCaptureNotFoundReturnsAbsent() {
        SystemCredentialInjector.commandRunner = { _, _ ->
            SystemCredentialInjector.ProcessExecutionResult(exitCode = 44, output = byteArrayOf())
        }

        val result = SystemCredentialInjector.capture()
        assertTrue(result.isSuccess)
        val snapshot = result.getOrThrow()
        try {
            assertIs<SystemCredentialSnapshot.Absent>(snapshot)
        } finally {
            snapshot.close()
        }
    }

    @Test
    fun testCaptureUnexpectedExitCodeReturnsFailure() {
        SystemCredentialInjector.commandRunner = { _, _ ->
            SystemCredentialInjector.ProcessExecutionResult(exitCode = 1, output = "access denied".toByteArray())
        }

        val result = SystemCredentialInjector.capture()
        assertTrue(result.isFailure)
        val ex = result.exceptionOrNull()
        assertTrue(ex is IllegalStateException)
        assertTrue(ex.message?.contains("exitCode=1") == true)
    }

    @Test
    fun testCaptureCommandExceptionReturnsFailure() {
        SystemCredentialInjector.commandRunner = { _, _ ->
            throw RuntimeException("Process spawn error")
        }

        val result = SystemCredentialInjector.capture()
        assertTrue(result.isFailure)
        assertEquals("Process spawn error", result.exceptionOrNull()?.message)
    }
}
