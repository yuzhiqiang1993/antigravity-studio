package com.yuzhiqiang.antigravity.ui.screens.routing

import com.yuzhiqiang.antigravity.BuildInfo
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material.icons.outlined.StopCircle
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.routing.TargetAccountModelNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.aggregateByAccountAndModel
import com.yuzhiqiang.antigravity.ui.components.PageHeader
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.presentation.RouteTopologyViewModel
import com.yuzhiqiang.antigravity.ui.screens.routing.components.DecisionTracePanel
import com.yuzhiqiang.antigravity.ui.screens.routing.components.HostCompactColumn
import com.yuzhiqiang.antigravity.ui.screens.routing.components.SessionCompactColumn
import com.yuzhiqiang.antigravity.ui.screens.routing.components.StudioGatewayHub
import com.yuzhiqiang.antigravity.ui.screens.routing.components.TopologyCanvas
import com.yuzhiqiang.antigravity.ui.theme.isDark
import org.koin.compose.viewmodel.koinViewModel

/**
 * 路由状态全景与链路流转大屏
 */
@Composable
fun RouteTopologyScreen(
    viewModel: RouteTopologyViewModel = koinViewModel(),
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val state by viewModel.topologyState.collectAsState()
    val isPrivacy by viewModel.isPrivacyMode.collectAsState()
    val traceLogs by viewModel.filteredTraceLogs.collectAsState()
    val selectedHostFilter by viewModel.selectedHostFilter.collectAsState()
    val selectedStatusFilter by viewModel.selectedStatusFilter.collectAsState()
    val hoveredLogId by viewModel.hoveredTraceLogId.collectAsState()

    // 锚点坐标状态
    var boxCoordinates by remember { mutableStateOf<LayoutCoordinates?>(null) }
    val hostAnchors = remember { mutableStateMapOf<HostType, Offset>() }
    var hubBounds by remember { mutableStateOf<Triple<Offset, Float, Float>?>(null) }
    val targetCardAnchors = remember { mutableStateMapOf<String, Offset>() }
    var idleSessionAnchor by remember { mutableStateOf<Offset?>(null) }

    // 宿主节点严格按固定顺序由上而下展示：2.0 -> VS Code -> CLI -> IDE
    val sortedHosts = remember(state.hosts) {
        state.hosts.sortedBy { it.hostType.displayOrder }
    }

    // 索引映射与定向链路计算（精确匹配宿主类型，严禁未匹配时 fallback 到 0 造成张冠李戴）
    val hostTypeToIndex = remember(sortedHosts) {
        sortedHosts.mapIndexed { index, host -> host.hostType to index }.toMap()
    }
    val sessionSourceHostIndices = remember(state.activeSessions, hostTypeToIndex) {
        state.activeSessions.map { session ->
            hostTypeToIndex[session.sourceHost]
        }
    }

    // 稳定卡片槽位保持器：保证同一个客户端的卡片一旦展示，位置绝对稳定，绝不频繁乱跳
    val stableCardKeys = remember { mutableListOf<String>() }

    // 右侧目标节点卡片聚合（同一个账号和模型只聚合展示一张卡片，无论并发多少个会话）
    val targetCards = remember(state.activeSessions, hostTypeToIndex) {
        val rawCards = state.activeSessions.aggregateByAccountAndModel()
        if (rawCards.isEmpty()) {
            stableCardKeys.clear()
            return@remember emptyList()
        }

        val currentKeys = rawCards.map { it.key }.toSet()
        // 1. 清理已完全退场消失的卡片 key
        stableCardKeys.removeAll { it !in currentKeys }

        // 2. 检查是否有新出现的卡片
        val newCards = rawCards.filter { it.key !in stableCardKeys }
        if (newCards.isNotEmpty()) {
            if (stableCardKeys.isEmpty()) {
                // 初次加载：按宿主在左侧的垂直顺序（从上到下）初始定序，彻底避免连线交叉
                val sortedInitial = newCards.sortedWith(
                    compareBy<TargetAccountModelNodeState> { card ->
                        val matching = state.activeSessions.filter { "${it.accountEmailOrProvider}@@${it.modelName}" == card.key }
                        matching.mapNotNull { hostTypeToIndex[it.sourceHost] }.minOrNull() ?: 999
                    }.thenBy { it.key }
                )
                stableCardKeys.addAll(sortedInitial.map { it.key })
            } else {
                // 已有卡片正在稳定展示：根据新卡片关联宿主在左侧的高度，将其平稳插入到对应合理区间，已有卡片绝不随意互换乱跳
                for (newCard in newCards) {
                    val newHostIdx = state.activeSessions
                        .filter { "${it.accountEmailOrProvider}@@${it.modelName}" == newCard.key }
                        .mapNotNull { hostTypeToIndex[it.sourceHost] }
                        .minOrNull() ?: 999

                    var insertPos = stableCardKeys.size
                    for (i in stableCardKeys.indices) {
                        val existingKey = stableCardKeys[i]
                        val existingHostIdx = state.activeSessions
                            .filter { "${it.accountEmailOrProvider}@@${it.modelName}" == existingKey }
                            .mapNotNull { hostTypeToIndex[it.sourceHost] }
                            .minOrNull() ?: 999
                        if (newHostIdx < existingHostIdx) {
                            insertPos = i
                            break
                        }
                    }
                    stableCardKeys.add(insertPos, newCard.key)
                }
            }
        }

        // 3. 按照固定的 stableCardKeys 顺序输出，最新状态实时响应，但位置稳如泰山！
        val rawCardMap = rawCards.associateBy { it.key }
        stableCardKeys.mapNotNull { rawCardMap[it] }
    }

    // 稳定槽位保持器：给每个会话在宿主端点和目标卡片端点分配唯一的固定 slot，生命周期内绝对静止，并发增减绝不跳动
    val sessionHostSlotMap = remember { mutableMapOf<String, Int>() }
    val sessionTargetSlotMap = remember { mutableMapOf<String, Int>() }

    // 计算每个会话专属的宿主引出端点（同一宿主多并发会话槽位固定错开，绝对不重合且生命周期内静止不变）
    val sessionHostAnchors = remember(state.activeSessions, hostAnchors.toMap()) {
        val currentSessionIds = state.activeSessions.map { it.sessionId }.toSet()
        sessionHostSlotMap.keys.retainAll(currentSessionIds)

        val sessionsByHost = state.activeSessions.groupBy { it.sourceHost }
        for ((_, hostSessions) in sessionsByHost) {
            val usedSlots = hostSessions.mapNotNull { sessionHostSlotMap[it.sessionId] }.toMutableSet()
            for (s in hostSessions) {
                if (s.sessionId !in sessionHostSlotMap) {
                    val nextSlot = generateSequence(0) { it + 1 }.first { it !in usedSlots }
                    sessionHostSlotMap[s.sessionId] = nextSlot
                    usedSlots.add(nextSlot)
                }
            }
        }

        state.activeSessions.map { session ->
            val baseAnchor = hostAnchors[session.sourceHost] ?: Offset.Zero
            val slot = sessionHostSlotMap[session.sessionId] ?: 0
            val offsetPx = when {
                slot == 0 -> 0f
                slot % 2 == 1 -> 16f + ((slot - 1) / 2) * 14f
                else -> -(16f + ((slot - 2) / 2) * 14f)
            }
            if (baseAnchor != Offset.Zero) {
                Offset(baseAnchor.x, baseAnchor.y + offsetPx)
            } else Offset.Zero
        }
    }

    // 计算每个会话在目标卡片上的专属接入端点（同一卡片多并发会话槽位固定错开，绝对不重合且生命周期内静止不变）
    val sessionTargetAnchors = remember(state.activeSessions, targetCardAnchors.toMap()) {
        val currentSessionIds = state.activeSessions.map { it.sessionId }.toSet()
        sessionTargetSlotMap.keys.retainAll(currentSessionIds)

        val sessionsByCard = state.activeSessions.groupBy {
            "${it.accountEmailOrProvider}@@${it.modelName}"
        }
        for ((_, cardSessions) in sessionsByCard) {
            val usedSlots = cardSessions.mapNotNull { sessionTargetSlotMap[it.sessionId] }.toMutableSet()
            for (s in cardSessions) {
                if (s.sessionId !in sessionTargetSlotMap) {
                    val nextSlot = generateSequence(0) { it + 1 }.first { it !in usedSlots }
                    sessionTargetSlotMap[s.sessionId] = nextSlot
                    usedSlots.add(nextSlot)
                }
            }
        }

        state.activeSessions.indices.map { sIdx ->
            val sNode = state.activeSessions[sIdx]
            val cardKey = "${sNode.accountEmailOrProvider}@@${sNode.modelName}"
            val baseAnchor = targetCardAnchors[cardKey] ?: Offset.Zero
            val slot = sessionTargetSlotMap[sNode.sessionId] ?: 0
            val offsetPx = when {
                slot == 0 -> 0f
                slot % 2 == 1 -> 16f + ((slot - 1) / 2) * 14f
                else -> -(16f + ((slot - 2) / 2) * 14f)
            }
            if (baseAnchor != Offset.Zero) {
                Offset(baseAnchor.x, baseAnchor.y + offsetPx)
            } else Offset.Zero
        }
    }

    // 响应式单调高度计算：中枢左侧宿主接入点
    val (hubLeftAnchors, sessionHubLeftAnchors) = remember(
        hubBounds,
        sortedHosts.size,
        state.activeSessions,
        sessionSourceHostIndices
    ) {
        val bounds = hubBounds ?: return@remember Pair(emptyList<Offset>(), emptyList<Offset>())
        val (hubCenter, hubW, hubH) = bounds
        val leftX = hubCenter.x - hubW / 2f
        val spanH = hubH * 0.44f

        val hostCount = sortedHosts.size
        val leftPins = when (hostCount) {
            0 -> emptyList()
            1 -> listOf(Offset(leftX, hubCenter.y))
            2 -> listOf(
                Offset(leftX, hubCenter.y - spanH * 0.35f),
                Offset(leftX, hubCenter.y + spanH * 0.35f)
            )
            3 -> listOf(
                Offset(leftX, hubCenter.y - spanH * 0.45f),
                Offset(leftX, hubCenter.y),
                Offset(leftX, hubCenter.y + spanH * 0.45f)
            )
            else -> {
                val step = spanH / (hostCount - 1).coerceAtLeast(1)
                (0 until hostCount).map { i ->
                    Offset(leftX, (hubCenter.y - spanH / 2f) + i * step)
                }
            }
        }

        val sessionLeftPins = state.activeSessions.mapIndexed { sIdx, session ->
            val hIdx = sessionSourceHostIndices.getOrNull(sIdx)
            val baseAnchor = if (hIdx != null && hIdx in leftPins.indices) {
                leftPins[hIdx]
            } else {
                Offset(leftX, hubCenter.y)
            }
            val slot = sessionHostSlotMap[session.sessionId] ?: 0
            val offsetPx = when {
                slot == 0 -> 0f
                slot % 2 == 1 -> 4f + ((slot - 1) / 2) * 4f
                else -> -(4f + ((slot - 2) / 2) * 4f)
            }
            Offset(baseAnchor.x, baseAnchor.y + offsetPx)
        }

        Pair(leftPins, sessionLeftPins)
    }

    // 核心连贯直通拓扑映射：中枢右侧引出通道点与左侧入点 Y 坐标严格贯通对齐，彻底消除中断与错位
    val hubRightAnchors = remember(
        hubBounds,
        state.activeSessions,
        sessionHubLeftAnchors
    ) {
        val bounds = hubBounds ?: return@remember emptyList<Offset>()
        val (hubCenter, hubW, _) = bounds
        val rightX = hubCenter.x + hubW / 2f

        val sessionCount = state.activeSessions.size
        if (sessionCount == 0) {
            listOf(Offset(rightX, hubCenter.y))
        } else {
            // 每个会话右侧引出点的 Y 坐标，严格与该会话在中枢左侧的接入点 Y 坐标水平贯通对齐
            state.activeSessions.indices.map { sIdx ->
                val leftInY = sessionHubLeftAnchors.getOrNull(sIdx)?.y ?: hubCenter.y
                Offset(rightX, leftInY)
            }
        }
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = 24.dp, vertical = 20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp)
    ) {
        // 1. 顶部标题栏与全局操作
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            PageHeader(
                title = s.routingTitle,
                subtitle = s.routingSubtitle
            )

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                // 隐私脱敏开关
                FilledTonalIconButton(
                    onClick = { viewModel.togglePrivacyMode() },
                    colors = IconButtonDefaults.filledTonalIconButtonColors(
                        containerColor = if (isPrivacy) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceContainerHighest
                    )
                ) {
                    Icon(
                        imageVector = if (isPrivacy) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                        contentDescription = "隐私脱敏"
                    )
                }

            }
        }

        // 2. 拓扑大盘区域（饱满科技感 ~310dp，光缆直连中心应用图标）
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(310.dp)
                .onGloballyPositioned { boxCoordinates = it },
            contentAlignment = Alignment.Center
        ) {
            val activeHostIndices = remember(state.activeSessions, sortedHosts) {
                val activeHostTypes = state.activeSessions.map { it.sourceHost }.toSet()
                sortedHosts.mapIndexedNotNull { index, host ->
                    if (host.hostType in activeHostTypes) index else null
                }.toSet()
            }

            // 底层动效画布（端到端多会话独立物理管线 + 独立生命周期时钟）
            TopologyCanvas(
                hostAnchors = sortedHosts.map { hostAnchors[it.hostType] ?: Offset.Zero },
                sessionHostAnchors = sessionHostAnchors,
                hubLeftAnchors = hubLeftAnchors,
                sessionHubLeftAnchors = sessionHubLeftAnchors,
                hubRightAnchors = hubRightAnchors,
                sessionAnchors = sessionTargetAnchors,
                sessions = state.activeSessions,
                idleSessionAnchor = idleSessionAnchor,
                isDark = isDark,
                activeHostIndices = activeHostIndices,
                hostTypes = sortedHosts.map { it.hostType },
                modifier = Modifier.fillMaxSize()
            )

            // 上层三列黄金节点布局（水平居中对齐）
            Row(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(horizontal = 16.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // 左列：常驻宿主微卡（宽度 210dp）
                HostCompactColumn(
                    hosts = sortedHosts,
                    isDark = isDark,
                    onAnchorPositioned = { hostType, coords ->
                        boxCoordinates?.let { box ->
                            if (box.isAttached && coords.isAttached) {
                                val offset = box.localPositionOf(
                                    coords,
                                    Offset(coords.size.width / 2f, coords.size.height / 2f)
                                )
                                hostAnchors[hostType] = offset
                            }
                        }
                    },
                    modifier = Modifier.width(210.dp)
                )

                // 中列：Studio 调度中枢（高长型科技外框：宽 184dp x 高 256dp）
                StudioGatewayHub(
                    state = state,
                    isDark = isDark,
                    onHubPositioned = { hubCoords ->
                        boxCoordinates?.let { box ->
                            if (box.isAttached && hubCoords.isAttached) {
                                val hubW = hubCoords.size.width.toFloat()
                                val hubH = hubCoords.size.height.toFloat()
                                val hubCenter = box.localPositionOf(hubCoords, Offset(hubW / 2f, hubH / 2f))
                                hubBounds = Triple(hubCenter, hubW, hubH)
                            }
                        }
                    }
                )

                // 右列：目标账号与模型卡片（按账号模型聚合，拓宽至 340dp）
                SessionCompactColumn(
                    cards = targetCards,
                    isDark = isDark,
                    isPrivacy = state.isPrivacyMode,
                    onAnchorPositioned = { key, coords ->
                        boxCoordinates?.let { box ->
                            if (box.isAttached && coords.isAttached) {
                                val offset = box.localPositionOf(
                                    coords,
                                    Offset(coords.size.width / 2f, coords.size.height / 2f)
                                )
                                targetCardAnchors[key] = offset
                            }
                        }
                    },
                    onIdleAnchorPositioned = { coords ->
                        boxCoordinates?.let { box ->
                            if (box.isAttached && coords.isAttached) {
                                idleSessionAnchor = box.localPositionOf(
                                    coords,
                                    Offset(coords.size.width / 2f, coords.size.height / 2f)
                                )
                            }
                        }
                    },
                    modifier = Modifier.width(340.dp)
                )
            }
        }

        // 3. 下半部：实时调度决策流水日志
        DecisionTracePanel(
            traceLogs = traceLogs,
            selectedHostFilter = selectedHostFilter,
            selectedStatusFilter = selectedStatusFilter,
            hoveredLogId = hoveredLogId,
            isDark = isDark,
            isPrivacy = isPrivacy,
            onHostFilterSelected = { viewModel.setHostFilter(it) },
            onStatusFilterSelected = { viewModel.setStatusFilter(it) },
            onLogHovered = { viewModel.setHoveredTraceLog(it) },
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
        )
    }
}
