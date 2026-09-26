package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** 按 UI 提交顺序保存配置并执行后续动作，取消不作为保存失败上报。 */
internal class SettingCommandRunner(
    private val scope: CoroutineScope,
    private val onError: (Exception) -> Unit
) {
    private val mutex = Mutex()

    fun submit(action: suspend () -> Unit): Job = scope.launch {
        mutex.withLock {
            try {
                withContext(Dispatchers.IO) { action() }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                AppLog.w("Settings/Save", error) { "保存设置失败" }
                onError(error)
            }
        }
    }
}
