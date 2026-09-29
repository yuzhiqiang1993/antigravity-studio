package com.yuzhiqiang.antigravity.core.startup

import kotlinx.coroutines.*
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

/**
 * 启动任务阶段定义
 */
enum class StartupPhase {
    CORE_UI,          // 阻塞首屏展现的必要核心 UI 与窗口上下文
    CRITICAL_CONFIG,  // 核心业务正常运转所必需的关键配置与本地状态
    ASYNC_WARMUP      // 允许异步延迟执行的预热、网络拉取与长效健康检查
}

/**
 * 单个启动任务单元
 */
data class StartupTask(
    val id: String,
    val phase: StartupPhase = StartupPhase.ASYNC_WARMUP,
    val dependencies: Set<String> = emptySet(),
    val isCritical: Boolean = false,
    val timeoutMs: Long = 5000L,
    val action: suspend () -> Unit
)

/**
 * 启动执行结果统计
 */
data class StartupExecutionReport(
    val totalDurationMs: Long,
    val executedTasks: Map<String, Long>, // taskId -> durationMs
    val failedTasks: Map<String, Throwable>
)

/**
 * 循环依赖异常
 */
class CircularStartupDependencyException(message: String) : IllegalStateException(message)

/**
 * 工业级冷启动有向无环图（DAG）调度引擎：
 * 1. 严格静态成环检测（Kahn 算法 + 依赖链追踪）；
 * 2. 入度计数器原子递减，零锁并发触发就绪节点；
 * 3. 错误隔离屏障：非 Critical 任务崩溃优雅记录并放行下游依赖；
 * 4. 结构化协程并发，支持超时防护与细粒度阶段控制。
 */
class AppStartupDAG private constructor(
    private val tasks: Map<String, StartupTask>
) {

    class Builder {
        private val taskMap = mutableMapOf<String, StartupTask>()

        fun addTask(task: StartupTask): Builder {
            taskMap[task.id] = task
            return this
        }

        fun addTask(
            id: String,
            phase: StartupPhase = StartupPhase.ASYNC_WARMUP,
            dependencies: Set<String> = emptySet(),
            isCritical: Boolean = false,
            timeoutMs: Long = 5000L,
            action: suspend () -> Unit
        ): Builder = addTask(
            StartupTask(
                id = id,
                phase = phase,
                dependencies = dependencies,
                isCritical = isCritical,
                timeoutMs = timeoutMs,
                action = action
            )
        )

        fun build(): AppStartupDAG {
            validateGraph(taskMap)
            return AppStartupDAG(taskMap.toMap())
        }

        private fun validateGraph(taskMap: Map<String, StartupTask>) {
            if (taskMap.isEmpty()) return

            // 1. 检查是否存在不存在的依赖
            for ((id, task) in taskMap) {
                for (dep in task.dependencies) {
                    if (!taskMap.containsKey(dep)) {
                        throw IllegalArgumentException("StartupTask [$id] depends on missing task [$dep]")
                    }
                    if (dep == id) {
                        throw CircularStartupDependencyException("StartupTask [$id] has self-dependency loop")
                    }
                }
            }

            // 2. Kahn 拓扑排序成环检测
            val inDegrees = mutableMapOf<String, Int>()
            val adjacency = mutableMapOf<String, MutableList<String>>()

            for (id in taskMap.keys) {
                inDegrees[id] = 0
                adjacency[id] = mutableListOf()
            }

            for ((id, task) in taskMap) {
                inDegrees[id] = task.dependencies.size
                for (dep in task.dependencies) {
                    adjacency[dep]?.add(id)
                }
            }

            val queue = ArrayDeque<String>()
            for ((id, deg) in inDegrees) {
                if (deg == 0) queue.add(id)
            }

            var visitedCount = 0
            while (queue.isNotEmpty()) {
                val curr = queue.removeFirst()
                visitedCount++
                for (neighbor in adjacency[curr].orEmpty()) {
                    val newDeg = inDegrees[neighbor]!! - 1
                    inDegrees[neighbor] = newDeg
                    if (newDeg == 0) queue.add(neighbor)
                }
            }

            if (visitedCount < taskMap.size) {
                val cycleNodes = inDegrees.filter { it.value > 0 }.keys
                throw CircularStartupDependencyException("Circular dependency detected in startup DAG involving nodes: $cycleNodes")
            }
        }
    }

    /**
     * 异步并发执行 DAG 全部或指定 Phase 节点
     */
    suspend fun execute(
        scope: CoroutineScope,
        targetPhases: Set<StartupPhase> = StartupPhase.values().toSet()
    ): StartupExecutionReport {
        if (tasks.isEmpty()) {
            return StartupExecutionReport(0L, emptyMap(), emptyMap())
        }

        val startTime = System.currentTimeMillis()
        val filteredTasks = tasks.filter { it.value.phase in targetPhases }
        if (filteredTasks.isEmpty()) {
            return StartupExecutionReport(0L, emptyMap(), emptyMap())
        }

        val inDegrees = ConcurrentHashMap<String, AtomicInteger>()
        val dependents = ConcurrentHashMap<String, MutableList<String>>()
        val taskDurations = ConcurrentHashMap<String, Long>()
        val taskFailures = ConcurrentHashMap<String, Throwable>()
        val completionSignals = ConcurrentHashMap<String, CompletableDeferred<Unit>>()

        for (id in filteredTasks.keys) {
            dependents[id] = mutableListOf()
            completionSignals[id] = CompletableDeferred()
        }

        for ((id, task) in filteredTasks) {
            // 仅对当前阶段内的依赖建立入度
            val validDeps = task.dependencies.filter { filteredTasks.containsKey(it) }
            inDegrees[id] = AtomicInteger(validDeps.size)
            for (dep in validDeps) {
                dependents[dep]?.add(id)
            }
        }

        val readyTasks = filteredTasks.keys.filter { inDegrees[it]?.get() == 0 }

        suspend fun runTaskNode(taskId: String) {
            val task = filteredTasks[taskId] ?: return
            val nodeStart = System.currentTimeMillis()
            try {
                withTimeout(task.timeoutMs) {
                    task.action()
                }
                taskDurations[taskId] = System.currentTimeMillis() - nodeStart
            } catch (t: Throwable) {
                taskFailures[taskId] = t
                if (task.isCritical) {
                    completionSignals[taskId]?.completeExceptionally(t)
                    throw t
                }
            } finally {
                completionSignals[taskId]?.complete(Unit)
                // 触发下游
                val nextTasks = mutableListOf<String>()
                for (depId in dependents[taskId].orEmpty()) {
                    val remaining = inDegrees[depId]?.decrementAndGet() ?: -1
                    if (remaining == 0) {
                        nextTasks.add(depId)
                    }
                }
                for (nextId in nextTasks) {
                    scope.launch { runTaskNode(nextId) }
                }
            }
        }

        val rootJobs = readyTasks.map { rootId ->
            scope.launch { runTaskNode(rootId) }
        }

        // 等待所有任务完成信号
        for (deferred in completionSignals.values) {
            try {
                deferred.await()
            } catch (t: Throwable) {
                if (filteredTasks.values.any { it.isCritical && taskFailures.containsKey(it.id) }) {
                    throw t
                }
            }
        }

        rootJobs.joinAll()

        return StartupExecutionReport(
            totalDurationMs = System.currentTimeMillis() - startTime,
            executedTasks = taskDurations.toMap(),
            failedTasks = taskFailures.toMap()
        )
    }

    companion object {
        fun builder(): Builder = Builder()
    }
}
