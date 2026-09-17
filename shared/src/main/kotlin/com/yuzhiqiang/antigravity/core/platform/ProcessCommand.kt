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
        val process = ProcessBuilder(*command)
            .apply { if (mergeStderr) redirectErrorStream(true) }
            .start()
        return try {
            val output = process.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
            val completed = process.waitFor(timeoutSeconds, TimeUnit.SECONDS)
            if (!completed) {
                process.destroyForcibly()
                CommandResult(exitCode = -1, output = output, timedOut = true)
            } else {
                CommandResult(exitCode = process.exitValue(), output = output)
            }
        } catch (e: Exception) {
            AppLog.w(TAG) { "命令执行异常: ${command.joinToString(" ")} -> ${e.message}" }
            CommandResult(exitCode = -1, output = "", error = e)
        } finally {
            process.destroyForcibly()
        }
    }

    /**
     * 发射即遗忘模式：启动命令后不等待输出，但确保子进程被正确回收。
     *
     * 适用于 `open`、`xdg-open`、`rundll32` 等打开浏览器/文件的调用。
     */
    fun fireAndForget(vararg command: String) {
        try {
            val process = ProcessBuilder(*command)
                .redirectOutput(ProcessBuilder.Redirect.DISCARD)
                .redirectError(ProcessBuilder.Redirect.DISCARD)
                .start()
            // 在后台线程等待子进程退出，确保 reaper 线程及时回收
            Thread({
                try {
                    if (!process.waitFor(30, TimeUnit.SECONDS)) {
                        process.destroyForcibly()
                    }
                } catch (_: InterruptedException) {
                    process.destroyForcibly()
                }
            }, "process-reaper-cleanup").apply {
                isDaemon = true
                start()
            }
        } catch (e: Exception) {
            AppLog.w(TAG) { "发射命令失败: ${command.joinToString(" ")} -> ${e.message}" }
        }
    }

    data class CommandResult(
        val exitCode: Int,
        val output: String = "",
        val timedOut: Boolean = false,
        val error: Exception? = null
    ) {
        val isSuccess: Boolean get() = exitCode == 0 && !timedOut && error == null
        val outputTrimmed: String get() = output.trim()
    }
}
