package com.yuzhiqiang.antigravity.host.events

import com.yuzhiqiang.antigravity.domain.model.host.HostEvent
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

/**
 * 宿主进程存活与生命周期异步监听器。
 *
 * 采用单一共享后台协程轮询替代 JVM 的 ProcessHandle.onExit()，
 * 杜绝 JDK 为每个监控 PID 派生常驻 "process reaper" 独立系统的线程泄漏（原本 20 个 PID 产生 20 个线程）。
 */
object HostProcessWatcher {

    private val isRunning = AtomicBoolean(false)
    private val generation = AtomicLong(0L)
    private val trackedProcesses = ConcurrentHashMap<Long, TrackedProcess>()
    private var watcherJob: Job? = null
    private val watcherScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    /**
     * 启动进程监听器
     */
    fun start() {
        if (!isRunning.compareAndSet(false, true)) {
            return
        }
        val currentGen = generation.incrementAndGet()
        watcherJob?.cancel()
        watcherJob = watcherScope.launch {
            while (isActive && isRunning.get()) {
                delay(1500)
                if (trackedProcesses.isEmpty()) continue
                for ((pid, trackedProcess) in trackedProcesses) {
                    if (!isRunning.get() || generation.get() != currentGen) break
                    val isAlive = try {
                        ProcessHandle.of(pid).map { it.isAlive }.orElse(false)
                    } catch (_: Exception) {
                        false
                    }
                    if (!isAlive) {
                        if (trackedProcesses.remove(pid, trackedProcess)) {
                            if (isRunning.get() && generation.get() == trackedProcess.generation) {
                                HostEventHub.emit(
                                    HostEvent.ProcessExited(
                                        label = trackedProcess.label,
                                        pid = pid
                                    )
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    /**
     * 跟踪指定进程 PID 的退出事件
     */
    fun track(label: String, pid: Long) {
        if (!isRunning.get() || pid <= 1L) {
            return
        }

        val currentGeneration = generation.get()
        val trackedProcess = TrackedProcess(label, currentGeneration)
        trackedProcesses.putIfAbsent(pid, trackedProcess)
    }

    /**
     * 批量跟踪进程列表
     */
    fun trackPids(label: String, pids: List<Long>) {
        pids.forEach { track(label, it) }
    }

    /**
     * 停止监听器
     */
    fun stop() {
        if (!isRunning.compareAndSet(true, false)) {
            return
        }
        generation.incrementAndGet()
        watcherJob?.cancel()
        watcherJob = null
        trackedProcesses.clear()
    }

    private data class TrackedProcess(
        val label: String,
        val generation: Long
    )
}
