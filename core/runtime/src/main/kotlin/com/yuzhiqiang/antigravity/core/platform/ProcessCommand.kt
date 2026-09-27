package com.yuzhiqiang.antigravity.core.platform

import com.yuzhiqiang.antigravity.logging.AppLog
import java.util.concurrent.TimeUnit

/**
 * 子进程生命周期管理工具。
 *
 * 统一包装 [ProcessBuilder]，确保所有子进程被正确 waitFor / destroy，
 * 杜绝 JDK Process Reaper 守护线程泄漏（每个未回收的子进程会导致一个永驻的 reaper 线程）。
 */
object ProcessCommand {

    private const val TAG = "ProcessCommand"

    /**
     * 同步执行命令并返回标准输出文本。
     *
     * @param command 要执行的命令及参数
     * @param timeoutSeconds 最大等待时长，超时后强制销毁子进程
     * @param mergeStderr 是否将标准错误合并到标准输出
     * @return 命令输出文本，执行失败返回 null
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

            val outputFuture = java.util.concurrent.CompletableFuture.supplyAsync {
                try {
                    p.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
                } catch (_: Exception) {
                    ""
                }
            }

            // 若未合并 stderr，必须异步排空 stderr，防止进程因写满 stderr 管道缓冲区陷入死锁
            val errorFuture = if (!mergeStderr) {
                java.util.concurrent.CompletableFuture.supplyAsync {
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
                outputFuture.cancel(true)
                errorFuture?.cancel(true)
                CommandResult(exitCode = -1, output = "", timedOut = true)
            } else {
                val output = try {
                    outputFuture.get(1, TimeUnit.SECONDS)
                } catch (_: Exception) {
                    ""
                }
                val errorOutput = try {
                    errorFuture?.get(1, TimeUnit.SECONDS) ?: ""
                } catch (_: Exception) {
                    ""
                }
                CommandResult(exitCode = p.exitValue(), output = output, errorOutput = errorOutput)
            }
        } catch (e: Exception) {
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
