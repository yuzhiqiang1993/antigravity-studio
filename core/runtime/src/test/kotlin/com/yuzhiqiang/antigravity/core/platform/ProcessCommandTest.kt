package com.yuzhiqiang.antigravity.core.platform

import kotlin.system.measureTimeMillis
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ProcessCommandTest {

    @Test
    fun testEchoCommand() {
        val result = ProcessCommand.runCommand("echo", "antigravity_test")
        assertTrue(result.isSuccess)
        assertEquals("antigravity_test", result.outputTrimmed)
        assertEquals(0, result.exitCode)
        assertFalse(result.timedOut)
    }

    @Test
    fun testNonExistentCommand() {
        val result = ProcessCommand.runCommand("non_existent_cmd_xyz_12345")
        assertFalse(result.isSuccess)
        assertEquals(-1, result.exitCode)
    }

    @Test
    fun testCommandWithOutput() {
        val result = ProcessCommand.runCommand("sh", "-c", "echo line1; echo line2")
        assertTrue(result.isSuccess)
        assertEquals("line1\nline2", result.outputTrimmed)
    }

    @Test
    fun testTimeoutOnHangingCommand() {
        val durationMs = measureTimeMillis {
            val result = ProcessCommand.runCommand("sleep", "5", timeoutSeconds = 1)
            assertTrue(result.timedOut, "Expected command to time out")
            assertFalse(result.isSuccess)
        }
        assertTrue(durationMs < 3000, "Command should have timed out within ~1-2 seconds, but took ${durationMs}ms")
    }

    @Test
    fun testStderrOutputCapturedWithoutDeadlock() {
        val result = ProcessCommand.runCommand("sh", "-c", "echo 'err_msg' >&2; echo 'out_msg'", timeoutSeconds = 2)
        assertTrue(result.isSuccess)
        assertEquals("out_msg", result.outputTrimmed)
        assertEquals("err_msg", result.errorOutput.trim())
    }

    @Test
    fun testLargeStderrOutputDoesNotDeadlock() {
        // 输出超过典型 OS 管道缓冲区大小 (16KB/64KB) 的 stderr 数据，验证异步排空不发生管道写阻塞死锁
        val result = ProcessCommand.runCommand(
            "sh", "-c", "python3 -c \"import sys; sys.stderr.write('x' * 80000); sys.stdout.write('done')\"",
            timeoutSeconds = 5,
            mergeStderr = false
        )
        assertTrue(result.isSuccess, "Command should succeed and not deadlock on full stderr pipe")
        assertEquals("done", result.outputTrimmed)
        assertEquals(80000, result.errorOutput.length)
        assertFalse(result.timedOut)
    }

    @Test
    fun testFireAndForgetExecutesCleanly() {
        // fireAndForget 应正常启动并由 onExit 异步回收，不抛出异常
        ProcessCommand.fireAndForget("echo", "test")
    }
}
