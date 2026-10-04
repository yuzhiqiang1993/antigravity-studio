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
    val isDemo by viewModel.isDemoMode.collectAsState()
    val isPrivacy by viewModel.isPrivacyMode.collectAsState()
    val traceLogs by viewModel.filteredTraceLogs.collectAsState()
    val selectedHostFilter by viewModel.selectedHostFilter.collectAsState()
    val selectedStatusFilter by viewModel.selectedStatusFilter.collectAsState()
    val hoveredLogId by viewModel.hoveredTraceLogId.collectAsState()

    // 锚点坐标状态
    var boxCoordinates by remember { mutableStateOf<LayoutCoordinates?>(null) }
    val hostAnchors = remember { mutableStateMapOf<Int, Offset>() }
    var hubBounds by remember { mutableStateOf<Triple<Offset, Float, Float>?>(null) }
    val targetCardAnchors = remember { mutableStateMapOf<String, Offset>() }
    var idleSessionAnchor by remember { mutableStateOf<Offset?>(null) }

    // 右侧目标节点卡片聚合（同一个账号和模型只聚合展示一张卡片，无论并发多少个会话）
    val targetCards = remember(state.activeSessions) {
        state.activeSessions.aggregateByAccountAndModel()
    }

    // 索引映射与定向链路计算（精确匹配宿主类型，严禁未匹配时 fallback 到 0 造成张冠李戴）
    val hostTypeToIndex = remember(state.hosts) {
        state.hosts.mapIndexed { index, host -> host.hostType to index }.toMap()
    }
    val sessionSourceHostIndices = remember(state.activeSessions, hostTypeToIndex) {
        state.activeSessions.map { session ->
            hostTypeToIndex[session.sourceHost]
        }
    }

    // 计算每个会话专属的宿主引出端点（同宿主多并发会话垂直错开引出，绝不重合）
    val sessionHostAnchors = remember(state.activeSessions, hostAnchors.toMap(), sessionSourceHostIndices) {
        val hostSessionGroups = state.activeSessions.indices.groupBy { sessionSourceHostIndices.getOrNull(it) }
        state.activeSessions.indices.map { sIdx ->
            val hIdx = sessionSourceHostIndices.getOrNull(sIdx)
            if (hIdx != null) {
                val baseAnchor = hostAnchors[hIdx] ?: Offset.Zero
                val group = hostSessionGroups[hIdx] ?: listOf(sIdx)
                val indexInGroup = group.indexOf(sIdx)
                val count = group.size
                val offsetPx = when (count) {
                    1 -> 0f
                    2 -> if (indexInGroup == 0) -8f else 8f
                    3 -> when (indexInGroup) {
                        0 -> -10f
                        1 -> 0f
                        else -> 10f
                    }
                    else -> -12f + (24f * indexInGroup / (count - 1).coerceAtLeast(1))
                }
                if (baseAnchor != Offset.Zero) {
                    Offset(baseAnchor.x, baseAnchor.y + offsetPx)
                } else Offset.Zero
            } else {
                Offset.Zero
            }
        }
    }

    // 计算每个会话在目标卡片上的专属接入端点（同一账号模型的多个并发会话连入同一卡片，端点微错开）
    val sessionTargetAnchors = remember(state.activeSessions, targetCardAnchors.toMap()) {
        val cardSessionGroups = state.activeSessions.indices.groupBy { s ->
            val sNode = state.activeSessions[s]
            "${sNode.accountEmailOrProvider}@@${sNode.modelName}"
        }
        state.activeSessions.indices.map { sIdx ->
            val sNode = state.activeSessions[sIdx]
            val cardKey = "${sNode.accountEmailOrProvider}@@${sNode.modelName}"
            val baseAnchor = targetCardAnchors[cardKey] ?: Offset.Zero
            val group = cardSessionGroups[cardKey] ?: listOf(sIdx)
            val groupIndex = group.indexOf(sIdx)
            val count = group.size
            val offsetPx = when (count) {
                1 -> 0f
                2 -> if (groupIndex == 0) -6f else 6f
                3 -> when (groupIndex) {
                    0 -> -8f
                    1 -> 0f
                    else -> 8f
                }
                else -> -10f + (20f * groupIndex / (count - 1).coerceAtLeast(1))
            }
            if (baseAnchor != Offset.Zero) {
                Offset(baseAnchor.x, baseAnchor.y + offsetPx)
            } else Offset.Zero
        }
    }

    // 响应式单调高度计算：中枢左侧宿主接入点
    val (hubLeftAnchors, sessionHubLeftAnchors) = remember(
        hubBounds,
        state.hosts.size,
        state.activeSessions,
        sessionSourceHostIndices
    ) {
        val bounds = hubBounds ?: return@remember Pair(emptyList<Offset>(), emptyList<Offset>())
        val (hubCenter, hubW, hubH) = bounds
        val leftX = hubCenter.x - hubW / 2f
        val spanH = hubH * 0.44f

        val hostCount = state.hosts.size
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

        val hostSessionGroups = state.activeSessions.indices.groupBy { sessionSourceHostIndices.getOrNull(it) }
        val sessionLeftPins = state.activeSessions.mapIndexed { sIdx, _ ->
            val hIdx = sessionSourceHostIndices.getOrNull(sIdx)
            val baseAnchor = if (hIdx != null && hIdx in leftPins.indices) {
                leftPins[hIdx]
            } else {
                Offset(leftX, hubCenter.y)
            }
            val group = hostSessionGroups[hIdx] ?: listOf(sIdx)
            val indexInGroup = group.indexOf(sIdx)
            val count = group.size
            val offsetPx = when (count) {
                1 -> 0f
                2 -> if (indexInGroup == 0) -4f else 4f
                3 -> when (indexInGroup) {
                    0 -> -5f
                    1 -> 0f
                    else -> 5f
                }
                else -> -6f + (12f * indexInGroup / (count - 1).coerceAtLeast(1))
            }
            Offset(baseAnchor.x, baseAnchor.y + offsetPx)
        }

        Pair(leftPins, sessionLeftPins)
    }

    // 核心单调保序拓扑映射：中枢右侧引出通道点（数学级杜绝空中交叉缠绕与打结）
    val hubRightAnchors = remember(
        hubBounds,
        state.activeSessions,
        sessionTargetAnchors
    ) {
        val bounds = hubBounds ?: return@remember emptyList<Offset>()
        val (hubCenter, hubW, hubH) = bounds
        val rightX = hubCenter.x + hubW / 2f
        val spanH = hubH * 0.44f

        val sessionCount = state.activeSessions.size
        if (sessionCount == 0) {
            listOf(Offset(rightX, hubCenter.y))
        } else if (sessionCount == 1) {
            listOf(Offset(rightX, hubCenter.y))
        } else {
            // 1. 生成按 Y 升序排布（从上到下）的标准引出插孔集合
            val orderedPins = if (sessionCount == 2) {
                listOf(
                    Offset(rightX, hubCenter.y - spanH * 0.35f),
                    Offset(rightX, hubCenter.y + spanH * 0.35f)
                )
            } else if (sessionCount == 3) {
                listOf(
                    Offset(rightX, hubCenter.y - spanH * 0.45f),
                    Offset(rightX, hubCenter.y),
                    Offset(rightX, hubCenter.y + spanH * 0.45f)
                )
            } else {
                val step = spanH / (sessionCount - 1).coerceAtLeast(1)
                (0 until sessionCount).map { i ->
                    Offset(rightX, (hubCenter.y - spanH / 2f) + i * step)
                }
            }

            // 2. 依据各会话右侧目标卡片的实际物理 Y 坐标升序排序
            // 目标卡片越靠上，所获中枢引脚必定越靠上，空中交叉概率严格为 0
            val sortedIndices = (0 until sessionCount).sortedWith(
                compareBy(
                    { sessionTargetAnchors.getOrNull(it)?.y ?: 0f },
                    { it }
                )
            )

            val result = MutableList(sessionCount) { Offset(rightX, hubCenter.y) }
            sortedIndices.forEachIndexed { rank, sIdx ->
                result[sIdx] = orderedPins[rank]
            }
            result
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

                // 拟真演练开关（仅 Debug 构建包显示）
                if (BuildInfo.DEBUG) {
                    FilterChip(
                        selected = isDemo,
                        onClick = { viewModel.toggleDemoMode() },
                        leadingIcon = {
                            Icon(
                                imageVector = if (isDemo) Icons.Outlined.StopCircle else Icons.Outlined.PlayCircle,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp)
                            )
                        },
                        label = {
                            Text(
                                text = if (isDemo) "正在演练中" else "演示模式",
                                fontSize = 12.sp
                            )
                        },
                        colors = FilterChipDefaults.filterChipColors(
                            selectedContainerColor = if (isDark) Color(0xFF0C4A6E) else Color(0xFFBAE6FD),
                            selectedLabelColor = if (isDark) Color(0xFF38BDF8) else Color(0xFF0369A1)
                        )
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
            // 底层动效画布（端到端多会话独立物理管线 + 独立生命周期时钟）
            TopologyCanvas(
                hostAnchors = (0 until state.hosts.size).map { hostAnchors[it] ?: Offset.Zero },
                sessionHostAnchors = sessionHostAnchors,
                hubLeftAnchors = hubLeftAnchors,
                sessionHubLeftAnchors = sessionHubLeftAnchors,
                hubRightAnchors = hubRightAnchors,
                sessionAnchors = sessionTargetAnchors,
                sessions = state.activeSessions,
                idleSessionAnchor = idleSessionAnchor,
                isDark = isDark,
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
                    hosts = state.hosts,
                    isDark = isDark,
                    onAnchorPositioned = { idx, coords ->
                        boxCoordinates?.let { box ->
                            if (box.isAttached && coords.isAttached) {
                                val offset = box.localPositionOf(
                                    coords,
                                    Offset(coords.size.width / 2f, coords.size.height / 2f)
                                )
                                hostAnchors[idx] = offset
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
