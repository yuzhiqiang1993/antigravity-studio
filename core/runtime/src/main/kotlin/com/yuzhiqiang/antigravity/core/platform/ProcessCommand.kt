package com.yuzhiqiang.antigravity.core.platform

import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import java.util.concurrent.TimeUnit

/**
 * 子进程生命周期管理工具。
 *
 * 统一包装 [ProcessBuilder]，确保所有子进程被正确 waitFor / destroy，
 * 杜绝 JDK Process Reaper 守护线程泄漏（每个未回收的子进程会导致一个永驻的 reaper 线程）。
 */
object ProcessCommand {

    private const val TAG = "ProcessCommand"

    // 管道排空使用全局统一的 Kotlin Dispatchers.IO 协程池，不创建任何独立的物理或虚拟载体线程
    private val commandScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /**
     * 同步执行命令并返回标准输出文本。
     *
     * @param command 要执行的命令及参数
     * @param timeoutSeconds 最大等待时长，超时后强制销毁子进程
     * @param mergeStderr 是否将标准错误合并到标准输出
     * @return 包含退出码、标准输出、错误输出、超时标志与错误信息的 [CommandResult] 对象
     */
    fun runCommand(
        vararg command: String,
        timeoutSeconds: Long = 5,
        mergeStderr: Boolean = false
    ): CommandResult {
        var process: Process? = null
        return try {
            val p = ProcessBuilder(*command)
                .apply { if (mergeStderr) redirectErrorStream(true) }
                .start()
            process = p

            // 及时关闭子进程 stdin，避免等待输入导致的死锁
            try {
                p.outputStream.close()
            } catch (_: Exception) {
            }

            val outputDeferred = commandScope.async {
                try {
                    p.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
                } catch (_: Exception) {
                    ""
                }
            }

            // 若未合并 stderr，必须异步排空 stderr，防止进程因写满 stderr 管道缓冲区陷入死锁
            val errorDeferred = if (!mergeStderr) {
                commandScope.async {
                    try {
                        p.errorStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
                    } catch (_: Exception) {
                        ""
                    }
                }
            } else {
                null
            }

            val completed = p.waitFor(timeoutSeconds, TimeUnit.SECONDS)
            if (!completed) {
                p.destroyForcibly()
                outputDeferred.cancel()
                errorDeferred?.cancel()
                CommandResult(exitCode = -1, output = "", timedOut = true)
            } else {
                val output = runBlocking {
                    try {
                        outputDeferred.await()
                    } catch (_: Exception) {
                        ""
                    }
                }
                val errorOutput = runBlocking {
                    try {
                        errorDeferred?.await() ?: ""
                    } catch (_: Exception) {
                        ""
                    }
                }
                CommandResult(exitCode = p.exitValue(), output = output, errorOutput = errorOutput)
            }
        } catch (e: Exception) {
            if (e is InterruptedException) {
                Thread.currentThread().interrupt()
            }
            AppLog.w(TAG) { "命令执行异常: ${command.joinToString(" ")} -> ${e.message}" }
            CommandResult(exitCode = -1, output = "", error = e)
        } finally {
            if (process?.isAlive == true) {
                process.destroyForcibly()
            }
        }
    }

    /**
     * 发射即遗忘模式：启动命令后不等待输出，但确保子进程被正确回收。
     *
     * 适用于 `open`、`xdg-open`、`rundll32` 等打开浏览器/文件的调用。
     * 基于 Java 9+ Process.onExit() 异步机制，杜绝临时线程开销。
     */
    fun fireAndForget(vararg command: String) {
        try {
            val process = ProcessBuilder(*command)
                .redirectOutput(ProcessBuilder.Redirect.DISCARD)
                .redirectError(ProcessBuilder.Redirect.DISCARD)
                .start()
            try {
                process.outputStream.close()
            } catch (_: Exception) {
            }
            process.onExit().orTimeout(30, TimeUnit.SECONDS).whenComplete { _, _ ->
                if (process.isAlive) {
                    process.destroyForcibly()
                }
            }
        } catch (e: Exception) {
            AppLog.w(TAG) { "发射命令失败: ${command.joinToString(" ")} -> ${e.message}" }
        }
    }

    /**
     * 启动外部宿主或命令进程（默认丢弃标准输出与错误流，避免管道阻塞）。
     *
     * @param command 命令及参数列表
     * @param environment 环境变量覆盖（值为 null 表示从子进程环境中移除该键）
     * @param workingDir 工作目录
     * @param waitForExit true 表示等待进程退出并校验 exitCode == 0；false 表示等待 300ms 校验进程未异常秒退
     * @param timeoutMillis 当 waitForExit 为 true 时的最大等待毫秒数
     */
    fun launchProcess(
        command: List<String>,
        environment: Map<String, String?> = emptyMap(),
        workingDir: java.io.File? = null,
        waitForExit: Boolean = false,
        timeoutMillis: Long = 5_000L
    ): Boolean {
        var process: Process? = null
        return try {
            val processBuilder = ProcessBuilder(command)
                .redirectOutput(ProcessBuilder.Redirect.DISCARD)
                .redirectError(ProcessBuilder.Redirect.DISCARD)
            if (workingDir != null && workingDir.isDirectory) {
                processBuilder.directory(workingDir)
            }
            val env = processBuilder.environment()
            environment.forEach { (key, value) ->
                if (value == null) {
                    env.remove(key)
                } else {
                    env[key] = value
                }
            }
            val p = processBuilder.start()
            process = p
            try {
                p.outputStream.close()
            } catch (_: Exception) {
            }
            if (waitForExit) {
                val exited = p.waitFor(timeoutMillis, TimeUnit.MILLISECONDS)
                if (!exited) {
                    p.destroy()
                    if (p.isAlive) {
                        p.destroyForcibly()
                    }
                    false
                } else {
                    p.exitValue() == 0
                }
            } else {
                val exited = p.waitFor(300L, TimeUnit.MILLISECONDS)
                !exited || p.exitValue() == 0
            }
        } catch (e: Exception) {
            if (e is InterruptedException) {
                Thread.currentThread().interrupt()
            }
            if ((waitForExit || e is InterruptedException) && process?.isAlive == true) {
                process.destroyForcibly()
            }
            AppLog.w(TAG) { "启动进程失败: ${command.joinToString(" ")} -> ${e.message}" }
            false
        }
    }

    /**
     * 执行需要标准输入字节流并采集原始字节输出的命令（合并 stderr，带异步排空与超时强杀）。
     */
    fun runWithInput(
        command: List<String>,
        standardInput: ByteArray? = null,
        timeoutMillis: Long = 5_000L
    ): BinaryCommandResult {
        val process = ProcessBuilder(command).redirectErrorStream(true).start()
        val output = java.io.ByteArrayOutputStream()
        var outputError: Throwable? = null
        val reader = kotlin.concurrent.thread(name = "process-command-output", isDaemon = true) {
            try {
                process.inputStream.use { input -> input.copyTo(output) }
            } catch (error: Throwable) {
                outputError = error
            }
        }

        try {
            process.outputStream.use { stream ->
                if (standardInput != null) {
                    stream.write(standardInput)
                    stream.flush()
                }
            }
            val exited = process.waitFor(timeoutMillis, TimeUnit.MILLISECONDS)
            if (!exited) {
                process.destroy()
                if (!process.waitFor(250L, TimeUnit.MILLISECONDS)) {
                    process.destroyForcibly()
                    process.waitFor(1_000L, TimeUnit.MILLISECONDS)
                }
                error("外部命令执行超时")
            }
            reader.join(1_000L)
            check(!reader.isAlive) { "外部命令输出读取超时" }
            outputError?.let { throw IllegalStateException("外部命令输出读取失败", it) }
            return BinaryCommandResult(process.exitValue(), output.toByteArray())
        } finally {
            if (process.isAlive) {
                process.destroyForcibly()
            }
        }
    }

    data class BinaryCommandResult(
        val exitCode: Int,
        val output: ByteArray
    )

    data class CommandResult(
        val exitCode: Int,
        val output: String = "",
        val timedOut: Boolean = false,
        val error: Exception? = null,
        val errorOutput: String = ""
    ) {
        val isSuccess: Boolean get() = exitCode == 0 && !timedOut && error == null
        val outputTrimmed: String get() = output.trim()
    }
}
