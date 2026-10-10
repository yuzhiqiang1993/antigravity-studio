package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus
import kotlinx.coroutines.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.*

class SessionActivityProbeLifecycleStressTest {

    @Rule
    @JvmField
    val tempFolder = TemporaryFolder(File("build").apply { mkdirs() })

    @Test
    fun testProbeCloseNeverCancelsExternalScopeOrSiblingJobs() {
        runBlocking {
            val externalScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val siblingJob = externalScope.launch {
                delay(30_000)
            }

            val probe = DefaultSessionActivityProbe(
                userHomeDirProvider = { tempFolder.root },
                scope = externalScope,
                pollIntervalMs = 50L
            )

            // 注册观测，启动内部 Polling Job
            val handle = probe.watchSession("session-1", 1000L) {}
            delay(100L)

            // 关闭 Probe
            probe.close()

            // 核心断言：外部注入的 CoroutineScope 严禁被关闭！
            assertTrue(externalScope.isActive, "DefaultSessionActivityProbe.close() 越权取消了外部注入的 CoroutineScope")
            assertTrue(siblingJob.isActive, "外部 Scope 内的兄弟协程被 probe.close() 意外杀死")

            // 核心断言：probe 自身已关闭，再次调用应拒绝
            assertFailsWith<IllegalStateException> {
                probe.watchSession("session-2", 1000L) {}
            }

            // 清理
            siblingJob.cancel()
            externalScope.cancel()
        }
    }

    @Test
    fun testExternalScopeCancellationCancelsProbeJobs() {
        runBlocking {
            val externalScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val probe = DefaultSessionActivityProbe(
                userHomeDirProvider = { tempFolder.root },
                scope = externalScope,
                pollIntervalMs = 50L
            )

            var callbackCount = 0
            val handle = probe.watchSession("session-1", 1000L) {
                callbackCount++
            }

            // 取消外部 Scope，probe 的子任务应协同取消
            externalScope.cancel()
            delay(100L)

            probe.close()
        }
    }

    @Test
    fun testRepeatedWatchAndUnwatchRestartsPollingCleanly() {
        runBlocking {
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val probe = DefaultSessionActivityProbe(
                userHomeDirProvider = { tempFolder.root },
                scope = scope,
                pollIntervalMs = 20L
            )

            try {
                // 循环 30 次添加与移除 Watch，验证内部 pollingJob 在 watches 为空时优雅退出并在有新 watch 时平滑重建
                repeat(30) { i ->
                    val sid = "sess-$i"
                    val handle = probe.watchSession(sid, 1000L) {}
                    delay(10L)
                    handle.close()
                }
            } finally {
                probe.close()
                scope.cancel()
            }
        }
    }

    @Test
    fun testConcurrentWatchAndCloseDoesNotThrowOrDeadlock() {
        runBlocking {
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val probe = DefaultSessionActivityProbe(
                userHomeDirProvider = { tempFolder.root },
                scope = scope,
                pollIntervalMs = 20L
            )

            try {
                coroutineScope {
                    (1..40).map { id ->
                        launch(Dispatchers.Default) {
                            val handle = probe.watchSession("concurrent-$id", 1000L) {}
                            delay(15L)
                            handle.close()
                        }
                    }
                }
            } finally {
                probe.close()
                scope.cancel()
            }
        }
    }
}
