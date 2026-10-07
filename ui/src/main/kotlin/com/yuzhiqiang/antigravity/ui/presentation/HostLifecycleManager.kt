package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostProcessResult
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * 宿主生命周期通用调度器：
 * 统一调度 IDE / App / CLI / Extension 的启用、禁用、重启、杀死与确认弹窗流，
 * 消除多宿主间数百行高重复的异步协程包装、异常捕获与通知提示样板。
 */
class HostLifecycleManager(
    private val scope: CoroutineScope,
    private val isProxyRunning: StateFlow<Boolean>,
    private val operatingHostKeys: MutableStateFlow<Set<String>>,
    private val refreshCallback: (actualPort: Int) -> Unit
) {
    private val s get() = I18nManager.strings

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)
    private fun showConfirmDialog(state: UiEventBus.ConfirmDialogState) = UiEventBus.showConfirmDialog(state)

    /**
     * 执行带 Host 运行中状态锁的异步生命周期动作
     */
    fun launchHostAction(
        hostKey: String,
        actualPort: Int,
        action: suspend () -> Unit
    ): Job = scope.launch {
        while (true) {
            val current = operatingHostKeys.value
            if (hostKey in current) return@launch
            if (operatingHostKeys.compareAndSet(current, current + hostKey)) break
        }
        try {
            withContext(Dispatchers.IO) { action() }
            refreshCallback(actualPort)
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            AppLog.w("HostLifecycleManager", e) { "宿主 $hostKey 操作执行失败: ${e.message}" }
        } finally {
            operatingHostKeys.update { it - hostKey }
        }
    }

    /**
     * 通用进程动作（重启/杀死/启动），统一状态提示与刷新
     */
    fun executeProcessAction(
        hostKey: String,
        hostTitle: String,
        actualPort: Int,
        actionType: ProcessActionType,
        action: suspend () -> HostProcessResult
    ): Job = launchHostAction(hostKey, actualPort) {
        val result = action()
        currentCoroutineContext().ensureActive()
        val ok = result.succeeded
        val noticeMessage = result.error ?: if (result.requiresProxy) s.hostLaunchProxyNotRunning(hostTitle) else when (actionType) {
            ProcessActionType.RESTART -> if (ok) s.hostRestartSuccess(hostTitle) else s.hostRestartFailed(hostTitle)
            ProcessActionType.LAUNCH -> if (ok) s.hostLaunchSuccess(hostTitle) else s.hostLaunchFailed(hostTitle)
            ProcessActionType.KILL -> if (ok) s.hostKillSuccess(hostTitle) else s.hostKillFailed(hostTitle)
        }
        showNotice(noticeMessage, if (ok) NoticeKind.SUCCESS else NoticeKind.ERROR)
    }

    /**
     * 通用宿主接入状态切换确认流（更新/开启/关闭）
     */
    fun requestToggleHost(
        hostKey: String,
        hostTitle: String,
        status: HostDetailedStatus,
        actualPort: Int,
        updateConfirmTitle: String,
        updateConfirmMessage: (endpoint: String, port: Int) -> String,
        enableConfirmTitle: String,
        enableConfirmMessageRunning: String,
        enableConfirmMessageStopped: String,
        disableConfirmTitle: String,
        disableConfirmMessageRunning: String,
        disableConfirmMessageStopped: String,
        onEnable: (wasRunning: Boolean, isUpdate: Boolean) -> Unit,
        onDisable: (wasRunning: Boolean) -> Unit
    ) {
        if (!status.isInstalled) {
            showNotice(
                when (hostKey) {
                    "app" -> s.hostAppNotInstalled
                    "cli" -> s.hostCliNotInstalled
                    "extension" -> s.hostExtensionNotInstalled
                    "ide" -> s.hostIdeNotDetected
                    else -> s.hostStatusNotInstalled
                },
                NoticeKind.ERROR
            )
            return
        }

        val isRunning = status.isRunning
        if (status.needsUpdate) {
            val endpoint = status.configuredEndpoint ?: s.commonUnknown
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = updateConfirmTitle,
                    message = updateConfirmMessage(endpoint, actualPort),
                    confirmLabel = s.hostUpdateAction,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { onEnable(isRunning, true) }
                )
            )
            return
        }

        val shouldBeActive = !status.isProxyActive
        if (shouldBeActive && !isProxyRunning.value) {
            showNotice(s.hostStartProxyFirstNotice(hostTitle), NoticeKind.ERROR)
            return
        }

        if (shouldBeActive) {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = enableConfirmTitle,
                    message = if (isRunning) enableConfirmMessageRunning else enableConfirmMessageStopped,
                    confirmLabel = s.hostEnable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { onEnable(isRunning, false) }
                )
            )
        } else {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = disableConfirmTitle,
                    message = if (isRunning) disableConfirmMessageRunning else disableConfirmMessageStopped,
                    confirmLabel = s.hostDisable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { onDisable(isRunning) }
                )
            )
        }
    }

    /**
     * 统一强制重置宿主弹窗与调度
     */
    fun requestForceReset(
        hostKey: String,
        hostTitle: String,
        actualPort: Int,
        onPerformReset: () -> Unit
    ) {
        showConfirmDialog(
            UiEventBus.ConfirmDialogState(
                title = if (hostKey == "ide") s.hostForceResetConfirmTitle(hostTitle) else s.hostLaunchResetConfirmTitle(hostTitle),
                message = if (hostKey == "ide") s.hostForceResetConfirmMessage(hostTitle) else s.hostLaunchResetConfirmMessage(hostTitle),
                confirmLabel = s.hostForceReset,
                cancelLabel = s.commonCancel,
                isDestructive = true,
                onConfirm = onPerformReset
            )
        )
    }

    enum class ProcessActionType {
        RESTART, LAUNCH, KILL
    }
}
