package com.yuzhiqiang.antigravity.session.data.sync

import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.host.ipc.LanguageServerRpcNotifier
import com.yuzhiqiang.antigravity.host.ipc.LsProcessCandidate
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import java.io.File

/**
 * 跨宿主客户端（Antigravity App / IDE / CLI）会话标题全量物理同步与运行时热刷新服务协调器。
 * 解决“在 Studio 中修改标题或工作区后，官方 App 和 IDE 无法感知和刷新”的核心断层问题。
 *
 * 架构职责划分：
 * - [TrajectoryMetadataCodec]: Protobuf / Base64 / 轨迹元数据编解码与无损改写
 * - [HostSessionFileStore]: 宿主客户端物理文件读写与原子落盘（App pb/pbtxt、IDE state.vscdb SQLite、CLI history.jsonl）
 * - [LanguageServerRpcNotifier]: 运行时热刷新与删除广播通知（ConnectRPC）
 * - [SessionHostSyncService]: 统一协调入口，负责调度存储写盘与运行时刷新
 */
@Suppress("DEPRECATION")
object SessionHostSyncService {

    val IDE_TRAJECTORY_SUMMARIES_KEYS get() = HostSessionFileStore.IDE_TRAJECTORY_SUMMARIES_KEYS

    private val broadcastScope = CoroutineScope(Dispatchers.IO + SupervisorJob())

    fun close() {
        broadcastScope.cancel()
    }

    /**
     * 统一入口：根据会话所属的来源类型，全量物理同步目标宿主的持久化索引，并尝试触发运行时热刷新
     */
    fun syncRename(
        sourceType: SessionSourceType,
        sessionId: String,
        newTitle: String,
        userHome: File,
        stateDbFile: File? = null
    ): Boolean {
        var overallSuccess = false

        when (sourceType) {
            SessionSourceType.STANDALONE_APP,
            SessionSourceType.VSCODE,
            SessionSourceType.VSCODE_EXTENSION -> {
                val pbOk = HostSessionFileStore.syncAppPbTitle(sessionId, newTitle, userHome)
                val pbtxtOk = HostSessionFileStore.syncAppPbtxtTitle(sessionId, newTitle, userHome)
                overallSuccess = pbOk || pbtxtOk
            }
            SessionSourceType.IDE -> {
                val dbOk = HostSessionFileStore.syncIdeStateDbTitle(sessionId, newTitle, stateDbFile)
                val pbtxtOk = HostSessionFileStore.syncIdePbtxtTitle(sessionId, newTitle, userHome)
                overallSuccess = dbOk || pbtxtOk
            }
            SessionSourceType.CLI -> {
                overallSuccess = HostSessionFileStore.syncCliHistoryTitle(sessionId, newTitle, userHome)
            }
            SessionSourceType.INTELLIJ_IDEA,
            SessionSourceType.ANDROID_STUDIO,
            SessionSourceType.XCODE,
            SessionSourceType.JETBRAINS,
            SessionSourceType.ZED -> {
                overallSuccess = true
            }
        }

        // 物理写盘完成后，异步解耦触发运行时热刷新广播（毫秒级直达宿主，不阻塞调用方主流程）
        broadcastScope.launch {
            runCatchingCancellable {
                broadcastHotReload(sessionId, newTitle)
            }
        }

        return overallSuccess
    }

    /**
     * 统一入口：根据会话所属的来源类型，全量物理同步目标宿主的工作区绑定关系（App pb / IDE state.vscdb / CLI history）
     * 彻底解决在 Studio 迁移工作区后，官方 App / IDE / CLI 依然停留在旧工作区的问题。
     */
    fun syncWorkspace(
        sourceType: SessionSourceType,
        sessionId: String,
        newWorkspacePath: String,
        userHome: File,
        stateDbFile: File? = null
    ): Boolean {
        var overallSuccess = false

        when (sourceType) {
            SessionSourceType.STANDALONE_APP,
            SessionSourceType.VSCODE,
            SessionSourceType.VSCODE_EXTENSION -> {
                overallSuccess = HostSessionFileStore.syncAppPbWorkspace(sessionId, newWorkspacePath, userHome)
            }
            SessionSourceType.IDE -> {
                overallSuccess = HostSessionFileStore.syncIdeStateDbWorkspace(sessionId, newWorkspacePath, stateDbFile)
            }
            SessionSourceType.CLI -> {
                overallSuccess = HostSessionFileStore.syncCliHistoryWorkspace(sessionId, newWorkspacePath, userHome)
            }
            SessionSourceType.INTELLIJ_IDEA,
            SessionSourceType.ANDROID_STUDIO,
            SessionSourceType.XCODE,
            SessionSourceType.JETBRAINS,
            SessionSourceType.ZED -> {
                overallSuccess = true
            }
        }

        return overallSuccess
    }

    /**
     * 统一入口：全宿主深度擦除（Deep Purge）。
     * 无论该会话来自何处，彻底从 App (agyhub_summaries_proto.pb)、IDE (state.vscdb)、CLI (history.jsonl)
     * 以及各端 annotations 注解中彻底剔除该会话索引，并向运行中的宿主广播删除事件。
     * 杜绝出现“Studio 或插件删除了会话，宿主侧边栏仍留有标题，点击加载不出内容”的幽灵会话。
     */
    fun purgeHostSession(
        sessionId: String,
        userHome: File,
        stateDbFile: File? = null
    ): Boolean {
        val appPbOk = HostSessionFileStore.deleteAppPbSummary(sessionId, userHome)
        val ideDbOk = HostSessionFileStore.deleteIdeStateDbSummary(sessionId, stateDbFile)
        val cliOk = HostSessionFileStore.deleteCliHistoryEntry(sessionId, userHome)
        val annoOk = HostSessionFileStore.deleteHostAnnotations(sessionId, userHome)

        // 异步向运行中的宿主发送运行时删除事件，促使宿主释放内存会话，不阻塞主流程
        broadcastScope.launch {
            runCatchingCancellable {
                broadcastDeleteEvent(sessionId)
            }
        }

        return appPbOk || ideDbOk || cliOk || annoOk
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 兼容层委托方法（保持公共 API 与单元测试的 100% 向后兼容）
    // ──────────────────────────────────────────────────────────────────────────

    fun syncAppPbTitle(sessionId: String, newTitle: String, userHome: File): Boolean =
        HostSessionFileStore.syncAppPbTitle(sessionId, newTitle, userHome)

    fun syncAppPbtxtTitle(sessionId: String, newTitle: String, userHome: File): Boolean =
        HostSessionFileStore.syncAppPbtxtTitle(sessionId, newTitle, userHome)

    fun deleteAppPbSummary(sessionId: String, userHome: File): Boolean =
        HostSessionFileStore.deleteAppPbSummary(sessionId, userHome)

    fun syncAppPbWorkspace(sessionId: String, newWorkspacePath: String, userHome: File): Boolean =
        HostSessionFileStore.syncAppPbWorkspace(sessionId, newWorkspacePath, userHome)

    fun resolveGitMetadata(dir: File?): TrajectoryMetadataCodec.GitMetadata? =
        TrajectoryMetadataCodec.resolveGitMetadata(dir)

    fun buildWorkspaceInfoBytes(workspaceUri: String, dir: File?): ByteArray =
        TrajectoryMetadataCodec.buildWorkspaceInfoBytes(workspaceUri, dir)

    fun updateTrajectoryMetadataBlob(data: ByteArray, newWorkspaceUri: String, dir: File?): ByteArray =
        TrajectoryMetadataCodec.updateTrajectoryMetadataBlob(data, newWorkspaceUri, dir)

    fun syncIdeStateDbTitle(sessionId: String, newTitle: String, stateDbFile: File?): Boolean =
        HostSessionFileStore.syncIdeStateDbTitle(sessionId, newTitle, stateDbFile)

    fun syncIdePbtxtTitle(sessionId: String, newTitle: String, userHome: File): Boolean =
        HostSessionFileStore.syncIdePbtxtTitle(sessionId, newTitle, userHome)

    fun updateTrajectorySummariesBase64(rawBase64: String, sessionId: String, newTitle: String): String? =
        TrajectoryMetadataCodec.updateTrajectorySummariesBase64(rawBase64, sessionId, newTitle)

    fun deleteIdeStateDbSummary(sessionId: String, stateDbFile: File?): Boolean =
        HostSessionFileStore.deleteIdeStateDbSummary(sessionId, stateDbFile)

    fun deleteTrajectorySummaryFromBase64(rawBase64: String, sessionId: String): String? =
        TrajectoryMetadataCodec.deleteTrajectorySummaryFromBase64(rawBase64, sessionId)

    fun syncIdeStateDbWorkspace(sessionId: String, newWorkspacePath: String, stateDbFile: File?): Boolean =
        HostSessionFileStore.syncIdeStateDbWorkspace(sessionId, newWorkspacePath, stateDbFile)

    fun updateTrajectorySummariesWorkspaceBase64(
        rawBase64: String,
        sessionId: String,
        newWorkspaceUri: String,
        dir: File?
    ): String? =
        TrajectoryMetadataCodec.updateTrajectorySummariesWorkspaceBase64(rawBase64, sessionId, newWorkspaceUri, dir)

    fun syncCliHistoryTitle(sessionId: String, newTitle: String, userHome: File): Boolean =
        HostSessionFileStore.syncCliHistoryTitle(sessionId, newTitle, userHome)

    fun deleteCliHistoryEntry(sessionId: String, userHome: File): Boolean =
        HostSessionFileStore.deleteCliHistoryEntry(sessionId, userHome)

    fun syncCliHistoryWorkspace(sessionId: String, newWorkspacePath: String, userHome: File): Boolean =
        HostSessionFileStore.syncCliHistoryWorkspace(sessionId, newWorkspacePath, userHome)

    fun deleteHostAnnotations(sessionId: String, userHome: File): Boolean =
        HostSessionFileStore.deleteHostAnnotations(sessionId, userHome)

    fun discoverRunningLanguageServers(): List<LsProcessCandidate> =
        LanguageServerRpcNotifier.discoverRunningLanguageServers()

    fun getListeningPortsForPid(pid: String): List<Int> =
        LanguageServerRpcNotifier.getListeningPortsForPid(pid)

    suspend fun broadcastHotReload(sessionId: String, newTitle: String) =
        LanguageServerRpcNotifier.broadcastHotReload(sessionId, newTitle)

    suspend fun broadcastDeleteEvent(sessionId: String) =
        LanguageServerRpcNotifier.broadcastDeleteEvent(sessionId)
}
