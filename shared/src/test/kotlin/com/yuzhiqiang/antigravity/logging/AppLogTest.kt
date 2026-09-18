package com.yuzhiqiang.antigravity.logging

import co.touchlab.kermit.Severity
import com.yuzhiqiang.antigravity.BuildInfo
import java.io.ByteArrayOutputStream
import java.io.PrintStream
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse

class AppLogTest {

    @Test
    fun testMaskEmail() {
        assertEquals("<empty>", AppLog.maskEmail(null))
        assertEquals("<empty>", AppLog.maskEmail(""))
        assertEquals("dem***@lab.test", AppLog.maskEmail("demo031@lab.test"))
        assertEquals("a***@domain.com", AppLog.maskEmail("ab@domain.com"))
        assertEquals("***", AppLog.maskEmail("invalid-email"))
    }

    @Test
    fun testMaskToken() {
        assertEquals("<empty>", AppLog.maskToken(null))
        assertEquals("<empty>", AppLog.maskToken(""))
        assertEquals("***", AppLog.maskToken("12345"))
        assertEquals("***abcdef", AppLog.maskToken("ya29.a0AfH6SMB_someLongSecretKey_abcdef"))
    }

    @Test
    fun testDebugModeToggleAndSilence() {
        val originalDebug = AppLog.isDebug
        val originalSeverity = AppLog.minSeverity
        try {
            // 1. 关闭 Debug 模式 (生产打包默认状态) -> 应当完全静默，零求值
            AppLog.isDebug = false
            assertFalse(AppLog.isEnabled)

            var evaluatedInSilent = false
            AppLog.d("Test/Silent") {
                evaluatedInSilent = true
                "This should not be evaluated"
            }
            assertFalse(evaluatedInSilent, "静默模式下 Debug Lambda 不应被求值计算")

            // 2. 开启 Debug 模式 -> 应当正常求值
            AppLog.isDebug = true
            assertEquals(BuildInfo.DEBUG, AppLog.isEnabled)
            AppLog.minSeverity = Severity.Debug

            var evaluatedInDebug = false
            AppLog.d("Test/Debug") {
                evaluatedInDebug = true
                "This should be evaluated"
            }
            assertEquals(BuildInfo.DEBUG, evaluatedInDebug, "只有 Debug 构建允许开启日志")
        } finally {
            AppLog.isDebug = originalDebug
            AppLog.minSeverity = originalSeverity
        }
    }

    @Test
    fun releaseCannotEnableAnyLogLevelOrEvaluateMessages() {
        if (BuildInfo.DEBUG) return
        val originalEnabled = AppLog.isEnabled
        val originalSeverity = AppLog.minSeverity
        val properties = listOf("antigravity.debug", "debug", "app.debug")
        val originalProperties = properties.associateWith(System::getProperty)
        val originalOut = System.out
        val originalErr = System.err
        val captured = ByteArrayOutputStream()
        val sink = PrintStream(captured)
        try {
            properties.forEach { System.setProperty(it, "true") }
            AppLog.isEnabled = true
            AppLog.isDebug = true
            AppLog.minSeverity = Severity.Verbose
            assertFalse(AppLog.isEnabled)
            assertFalse(AppLog.detectIsDebugEnvironment())
            System.setOut(sink)
            System.setErr(sink)
            var evaluated = 0
            AppLog.v { evaluated++; "release-v-marker" }
            AppLog.d { evaluated++; "release-d-marker" }
            AppLog.i { evaluated++; "release-i-marker" }
            AppLog.w(throwable = IllegalStateException("warn")) { evaluated++; "release-w-marker" }
            AppLog.e(throwable = IllegalStateException("error")) { evaluated++; "release-e-marker" }
            val named = AppLog.withTag("Release/Named")
            named.v { evaluated++; "named-v-marker" }
            named.d { evaluated++; "named-d-marker" }
            named.i { evaluated++; "named-i-marker" }
            named.w(IllegalStateException("warn")) { evaluated++; "named-w-marker" }
            named.e(IllegalStateException("error")) { evaluated++; "named-e-marker" }
            assertEquals(0, evaluated)
            assertEquals("", captured.toString())
        } finally {
            System.setOut(originalOut)
            System.setErr(originalErr)
            sink.close()
            originalProperties.forEach { (key, value) ->
                if (value == null) System.clearProperty(key) else System.setProperty(key, value)
            }
            AppLog.isEnabled = originalEnabled
            AppLog.minSeverity = originalSeverity
        }
    }

    @Test
    fun testLoggingExecutionDoesNotThrow() {
        val originalDebug = AppLog.isDebug
        val originalSeverity = AppLog.minSeverity
        try {
            AppLog.isDebug = true
            AppLog.minSeverity = Severity.Debug

            var evaluated = false
            AppLog.d("Test/Tag") {
                evaluated = true
                "Debug message"
            }
            assertEquals(BuildInfo.DEBUG, evaluated, "Release 的日志 Lambda 必须被移除")

            AppLog.i("Test/Tag") { "Info message" }
            AppLog.w("Test/Tag") { "Warn message" }
            AppLog.e("Test/Tag", RuntimeException("Test exception")) { "Error message" }

            val named = AppLog.withTag("Named/Tag")
            named.d { "Named debug" }
            named.i { "Named info" }
            named.w { "Named warn" }
            named.e(RuntimeException("Named error")) { "Named error" }
        } finally {
            AppLog.isDebug = originalDebug
            AppLog.minSeverity = originalSeverity
        }
    }
}
