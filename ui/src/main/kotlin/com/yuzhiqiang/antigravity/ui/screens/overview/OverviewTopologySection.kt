package com.yuzhiqiang.antigravity.ui.screens.overview

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationSpec
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.VectorConverter
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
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
import com.yuzhiqiang.antigravity.domain.model.routing.RouteTopologyState
import com.yuzhiqiang.antigravity.domain.model.routing.TargetAccountModelNodeState
import com.yuzhiqiang.antigravity.domain.model.routing.aggregateByAccountAndModel
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.screens.routing.components.HostCompactColumn
import com.yuzhiqiang.antigravity.ui.screens.routing.components.SessionCompactColumn
import com.yuzhiqiang.antigravity.ui.screens.routing.components.StudioGatewayHub
import com.yuzhiqiang.antigravity.ui.screens.routing.components.TopologyCanvas
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 概览页顶部核心调度拓扑驾驶舱
 *
 * 融合实时三阶贝塞尔光纤管线流向动效、常驻客户端状态与中枢核心监控，
 * 右上角内嵌集成操作控制组（零外部高度占用）。
 */
@Composable
fun OverviewTopologySection(
    state: RouteTopologyState,
    isRunning: Boolean,
    isDemo: Boolean,
    isPrivacy: Boolean,
    onToggleDemo: () -> Unit,
    onTogglePrivacy: () -> Unit,
    onStartProxy: () -> Unit,
    onStopProxy: () -> Unit,
    onDiagnostics: () -> Unit,
    onCopyAddress: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val interactionSource = remember { MutableInteractionSource() }
    val isHovered by interactionSource.collectIsHoveredAsState()

    val borderColor by animateColorAsState(
        targetValue = StudioGlassTokens.cleanBorderColor(isDark, isHovered),
        animationSpec = tween(AppTokens.Motion.hover)
    )
    val cardBg = StudioGlassTokens.cardBackgroundColor(isDark)

    // 锚点与流向坐标管理
    var boxCoordinates by remember { mutableStateOf<LayoutCoordinates?>(null) }
    val hostAnchors = remember { mutableStateMapOf<Int, Offset>() }
    var hubBounds by remember { mutableStateOf<Triple<Offset, Float, Float>?>(null) }
    val targetCardAnchors = remember { mutableStateMapOf<String, Offset>() }
    var idleSessionAnchor by remember { mutableStateOf<Offset?>(null) }

    // 索引映射与定向链路计算（精确匹配宿主类型，严禁未匹配时 fallback 到 0 造成张冠李戴）
    val hostTypeToIndex = remember(state.hosts) {
        state.hosts.mapIndexed { index, host -> host.hostType to index }.toMap()
    }
    val sessionSourceHostIndices = remember(state.activeSessions, hostTypeToIndex) {
        state.activeSessions.map { session ->
            hostTypeToIndex[session.sourceHost]
        }
    }

    // 稳定卡片槽位保持器：保证同一个客户端的卡片一旦展示，位置绝对稳定，绝不频繁乱跳
    val stableCardKeys = remember { mutableListOf<String>() }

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

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .height(310.dp),
        shape = RoundedCornerShape(16.dp),
        color = cardBg,
        border = BorderStroke(StudioGlassTokens.borderWidth, borderColor)
    ) {
        BoxWithConstraints(
            modifier = Modifier
                .fillMaxSize()
                .onGloballyPositioned { boxCoordinates = it },
            contentAlignment = Alignment.Center
        ) {
            val totalWidth = maxWidth
            // 视空间动态分配右侧卡片宽度：
            // 基础预留：横向 padding (36dp) + 左列 (210dp) + 中列 (192dp) = 438dp
            // 右列卡片在 340dp 到 480dp 之间自适应弹性拉长，大屏下充分舒展展开长邮箱，空间窄时自动收敛
            val rightColumnWidth = remember(totalWidth) {
                when {
                    totalWidth >= 1180.dp -> 480.dp
                    totalWidth >= 1020.dp -> 440.dp
                    totalWidth >= 940.dp -> 400.dp
                    totalWidth >= 850.dp -> 360.dp
                    else -> 340.dp
                }
            }

            // 1. 底层全链路动效画布（端到端多会话独立物理管线 + 独立生命周期时钟）
            // 当卡片因对齐排序产生换位动画时，连线端点严格绑定 sessionId，400ms 同频丝滑平滑过渡，杜绝突兀跳变与飘线
            val animatedSessionAnchors = state.activeSessions.mapIndexed { sIdx, session ->
                key(session.sessionId) {
                    val rawOffset = sessionTargetAnchors.getOrElse(sIdx) { Offset.Zero }
                    rememberAnimatedOffset(rawOffset)
                }
            }

            TopologyCanvas(
                hostAnchors = (0 until state.hosts.size).map { hostAnchors[it] ?: Offset.Zero },
                sessionHostAnchors = sessionHostAnchors,
                hubLeftAnchors = hubLeftAnchors,
                sessionHubLeftAnchors = sessionHubLeftAnchors,
                hubRightAnchors = hubRightAnchors,
                sessionAnchors = animatedSessionAnchors,
                sessions = state.activeSessions,
                idleSessionAnchor = idleSessionAnchor,
                isDark = isDark,
                modifier = Modifier.fillMaxSize()
            )

            // 2. 上层三列黄金节点布局
            Row(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(horizontal = 18.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                // 左列：仅展示已开启代理的宿主微卡（宽度 210dp）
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

                // 中列：Studio 调度动力中枢（高长型科技外框：宽 192dp x 高 268dp）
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
                    },
                    onCopyAddress = onCopyAddress
                )

                // 右列：目标账号与模型卡片（视空间自适应拉宽 340dp ~ 480dp）
                SessionCompactColumn(
                    cards = targetCards,
                    isDark = isDark,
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
                    modifier = Modifier.width(rightColumnWidth)
                )
            }

            // 3. 右上角内嵌全局操作组（零外部垂直空间占用）
            Row(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 10.dp, end = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                // 隐私脱敏开关
                IconButton(
                    onClick = onTogglePrivacy,
                    modifier = Modifier.size(28.dp)
                ) {
                    Icon(
                        imageVector = if (isPrivacy) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                        contentDescription = "隐私脱敏",
                        tint = if (isPrivacy) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f),
                        modifier = Modifier.size(16.dp)
                    )
                }

                // 演练模式小胶囊
                FilterChip(
                    selected = isDemo,
                    onClick = onToggleDemo,
                    leadingIcon = {
                        Icon(
                            imageVector = if (isDemo) Icons.Outlined.StopCircle else Icons.Outlined.PlayCircle,
                            contentDescription = null,
                            modifier = Modifier.size(13.dp)
                        )
                    },
                    label = {
                        Text(
                            text = if (isDemo) "正在演练" else "演练模式",
                            fontSize = 11.sp
                        )
                    },
                    modifier = Modifier.height(28.dp),
                    colors = FilterChipDefaults.filterChipColors(
                        selectedContainerColor = if (isDark) Color(0xFF0C4A6E) else Color(0xFFBAE6FD),
                        selectedLabelColor = if (isDark) Color(0xFF38BDF8) else Color(0xFF0369A1)
                    )
                )

                // 健康诊断按钮
                StudioTonalButton(
                    text = s.overviewDiagnostics,
                    onClick = onDiagnostics,
                    icon = Icons.Outlined.HealthAndSafety,
                    height = 28.dp,
                    contentPadding = PaddingValues(horizontal = 8.dp)
                )

                // 启动 / 停止代理按钮
                if (isRunning) {
                    StudioButton(
                        text = s.overviewStopProxy,
                        onClick = onStopProxy,
                        icon = Icons.Outlined.PowerSettingsNew,
                        isDestructive = true,
                        height = 28.dp,
                        contentPadding = PaddingValues(horizontal = 8.dp)
                    )
                } else {
                    StudioButton(
                        text = s.overviewStartProxy,
                        onClick = onStartProxy,
                        icon = Icons.Outlined.PlayArrow,
                        height = 28.dp,
                        contentPadding = PaddingValues(horizontal = 8.dp)
                    )
                }
            }
        }
    }
}

/**
 * 物理端点平滑位移记忆器：
 * 1. 首次测量获得有效物理坐标时瞬间 snapTo，避免从屏幕左上角 (0, 0) 产生飞线；
 * 2. 目标卡片因对齐排序或列表换序发生位移时，端点坐标以 400ms FastOutSlowInEasing 平滑滑动，连线跟随卡片丝滑变形。
 */
@Composable
private fun rememberAnimatedOffset(
    target: Offset,
    animationSpec: AnimationSpec<Offset> = tween(400, easing = FastOutSlowInEasing)
): Offset {
    if (target == Offset.Zero) return Offset.Zero

    var previousTarget by remember { mutableStateOf<Offset?>(null) }
    val animatable = remember { Animatable(target, Offset.VectorConverter) }

    LaunchedEffect(target) {
        val prev = previousTarget
        previousTarget = target
        if (prev != null && prev != Offset.Zero && prev != target) {
            animatable.animateTo(target, animationSpec)
        } else {
            animatable.snapTo(target)
        }
    }

    return if (previousTarget == null || previousTarget == Offset.Zero) target else animatable.value
}
