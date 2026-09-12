package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Segment
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.domain.model.MessageRole
import com.yuzhiqiang.antigravity.session.domain.model.SessionDetail
import com.yuzhiqiang.antigravity.session.domain.model.SessionMessage
import com.yuzhiqiang.antigravity.session.domain.model.StepType
import com.yuzhiqiang.antigravity.ui.components.StudioMarkdownViewer
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.components.StudioVerticalScrollbar
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import com.yuzhiqiang.antigravity.ui.utils.formatLastRefreshedText

/**
 * 流式时序执行时间线组件 (SessionExecutionTimeline):
 * - 顶部支持分页拉取更早交互记录 ("加载更早历史步骤")
 * - 区分用户提示 (User)、模型回答 (Assistant Markdown)、工具执行日志 (Tool Execution 折叠微终端)
 * - 右侧外挂原生 StudioVerticalScrollbar
 */
@Composable
fun SessionExecutionTimeline(
    detail: SessionDetail,
    hasMoreSteps: Boolean,
    isLoadingMore: Boolean,
    onLoadMore: () -> Unit,
    modifier: Modifier = Modifier,
    listState: LazyListState = rememberLazyListState()
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    if (detail.messages.isEmpty()) {
        Surface(
            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.md),
            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.20f),
            modifier = modifier
                .fillMaxWidth()
                .padding(vertical = 32.dp, horizontal = 16.dp)
        ) {
            Column(
                modifier = Modifier.padding(32.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    Icons.Outlined.Info,
                    contentDescription = null,
                    modifier = Modifier.size(28.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant
                )
                Text(
                    text = s.sessionsNoDetailTitle,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.onSurface
                )
                Text(
                    text = s.sessionsNoDetailDesc,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center
                )
            }
        }
    } else {
        Box(modifier = modifier.fillMaxSize()) {
            LazyColumn(
                state = listState,
                modifier = Modifier
                    .fillMaxSize()
                    .padding(end = 8.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                // 顶部：加载更早历史步骤胶囊
                if (hasMoreSteps) {
                    item(key = "load_more_steps_header") {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(vertical = 6.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            StudioOutlinedButton(
                                text = if (isLoadingMore) s.sessionsLoadingMore else s.sessionsLoadMore,
                                icon = Icons.Outlined.History,
                                isLoading = isLoadingMore,
                                onClick = onLoadMore,
                                height = 30.dp
                            )
                        }
                    }
                }

                // 交互步骤序列
                items(
                    items = detail.messages,
                    key = { it.id.ifBlank { "step_${it.stepIndex}_${it.timestampEpochMillis}" } }
                ) { msg ->
                    TimelineMessageItem(
                        msg = msg,
                        sessionId = detail.summary.id,
                        isDark = isDark
                    )
                }
            }

            // 右边缘原生流畅滚动条
            StudioVerticalScrollbar(
                lazyListState = listState,
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .fillMaxHeight()
            )
        }
    }
}

/**
 * 单条步骤交互气泡呈现
 */
@Composable
private fun TimelineMessageItem(
    msg: SessionMessage,
    sessionId: String,
    isDark: Boolean
) {
    when (msg.role) {
        MessageRole.USER -> UserMessageBubble(msg = msg, sessionId = sessionId, isDark = isDark)
        MessageRole.ASSISTANT -> AssistantMessageBubble(msg = msg, isDark = isDark)
        MessageRole.TOOL_EXECUTION -> ToolExecutionCard(msg = msg, isDark = isDark)
        else -> GenericMessageCard(msg = msg, isDark = isDark)
    }
}

/**
 * 1. 用户指令气泡 (User Bubble)
 */
@Composable
private fun UserMessageBubble(
    msg: SessionMessage,
    sessionId: String,
    isDark: Boolean
) {
    val s = strings()
    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.md),
        color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.50f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.25f)),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(20.dp)
                        .clip(CircleShape)
                        .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.15f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        Icons.Outlined.Person,
                        contentDescription = null,
                        modifier = Modifier.size(13.dp),
                        tint = MaterialTheme.colorScheme.primary
                    )
                }
                Text(
                    text = s.sessionsUserInstruction(msg.stepIndex),
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.primary
                )
                Spacer(Modifier.weight(1f))
                if (msg.timestampEpochMillis > 0L) {
                    Text(
                        text = formatLastRefreshedText(msg.timestampEpochMillis),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f)
                    )
                }
            }

            val cleanedText = cleanDisplayTitle(msg.content, sessionId).ifBlank { msg.content.trim() }
            Text(
                text = cleanedText,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurface
            )
        }
    }
}

/**
 * 2. 智能体响应气泡 (Assistant Markdown Bubble)
 */
@Composable
private fun AssistantMessageBubble(
    msg: SessionMessage,
    isDark: Boolean
) {
    val s = strings()
    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.md),
        color = StudioGlassTokens.cardBackgroundColor(isDark),
        border = BorderStroke(1.dp, StudioGlassTokens.cleanBorderColor(isDark)),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(20.dp)
                        .clip(CircleShape)
                        .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.15f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        Icons.Outlined.AutoAwesome,
                        contentDescription = null,
                        modifier = Modifier.size(13.dp),
                        tint = MaterialTheme.colorScheme.primary
                    )
                }
                Text(
                    text = s.sessionsAgentResponse(msg.stepIndex),
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.primary
                )
                if (!msg.modelName.isNullOrBlank()) {
                    Text(
                        text = "• ${msg.modelName}",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                Spacer(Modifier.weight(1f))
                if (msg.outputTokens > 0L) {
                    Surface(
                        shape = RoundedCornerShape(AppTokens.Radius.pill),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.50f)
                    ) {
                        Text(
                            text = "${msg.outputTokens} tokens",
                            style = MaterialTheme.typography.labelSmall,
                            fontFamily = FontFamily.Monospace,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
                }
            }

            // 渲染完整 Markdown
            StudioMarkdownViewer(markdown = msg.content)
        }
    }
}

/**
 * 3. 工具执行终端微容器 (Tool Execution Collapsible Card)
 */
@Composable
private fun ToolExecutionCard(
    msg: SessionMessage,
    isDark: Boolean
) {
    val s = strings()
    var isExpanded by remember { mutableStateOf(false) }

    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.30f else 0.45f),
        border = BorderStroke(
            0.8.dp,
            if (msg.isError) MaterialTheme.colorScheme.error.copy(alpha = 0.50f)
            else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
        ),
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(StudioDesignTokens.CornerRadius.sm))
            .animateContentSize(spring(stiffness = Spring.StiffnessMediumLow))
    ) {
        Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            // 工具标题行
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { isExpanded = !isExpanded },
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    Icons.Outlined.Terminal,
                    contentDescription = null,
                    modifier = Modifier.size(15.dp),
                    tint = if (msg.isError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary
                )
                Text(
                    text = msg.label.ifBlank { s.sessionsToolExecution(msg.stepIndex) },
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = FontWeight.SemiBold,
                    color = if (msg.isError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface
                )
                if (msg.stepType != StepType.UNKNOWN) {
                    Text(
                        text = "(${msg.stepType.name})",
                        style = MaterialTheme.typography.labelSmall,
                        fontFamily = FontFamily.Monospace,
                        color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f)
                    )
                }

                Spacer(Modifier.weight(1f))

                // 折叠 / 展开指示器
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp)
                ) {
                    Text(
                        text = if (isExpanded) s.sessionsCollapseLogs else s.sessionsExpandLogs,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.primary
                    )
                    Icon(
                        imageVector = if (isExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                        contentDescription = null,
                        modifier = Modifier.size(14.dp),
                        tint = MaterialTheme.colorScheme.primary
                    )
                }
            }

            // 折叠状态下的单行预览
            if (!isExpanded && msg.content.isNotBlank()) {
                val firstLinePreview = remember(msg.content) {
                    val trimmed = msg.content.trim()
                    val newlineIndex = trimmed.indexOf('\n')
                    val line = if (newlineIndex >= 0) trimmed.substring(0, newlineIndex) else trimmed
                    line.trim().take(160)
                }
                Text(
                    text = firstLinePreview,
                    style = MaterialTheme.typography.bodySmall,
                    fontFamily = FontFamily.Monospace,
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            // 展开后的完整终端输出日志
            AnimatedVisibility(visible = isExpanded) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 4.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    // 工具入参 / 附加输出
                    if (!msg.secondaryOutput.isNullOrBlank()) {
                        Surface(
                            shape = RoundedCornerShape(4.dp),
                            color = MaterialTheme.colorScheme.surface.copy(alpha = 0.6f),
                            border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Text(
                                text = msg.secondaryOutput,
                                style = MaterialTheme.typography.bodySmall,
                                fontFamily = FontFamily.Monospace,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(6.dp)
                            )
                        }
                    }

                    // 终端标准输出内容
                    Surface(
                        shape = RoundedCornerShape(6.dp),
                        color = if (isDark) MaterialTheme.colorScheme.surfaceContainerHighest.copy(alpha = 0.60f)
                        else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.85f),
                        border = BorderStroke(0.8.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Column(modifier = Modifier.padding(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = s.sessionsExecutionLogs,
                                    style = MaterialTheme.typography.labelSmall,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.7f)
                                )
                                StudioTooltip(text = s.sessionsCopyLogsTooltip) {
                                    Icon(
                                        Icons.Outlined.ContentCopy,
                                        contentDescription = s.sessionsCopyLogs,
                                        modifier = Modifier
                                            .size(13.dp)
                                            .clickable { copyToClipboard(msg.content) },
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }
                            Text(
                                text = msg.content.ifBlank { s.sessionsNoConsoleOutput },
                                style = MaterialTheme.typography.bodySmall,
                                fontFamily = FontFamily.Monospace,
                                color = if (msg.isError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface
                            )
                        }
                    }
                }
            }
        }
    }
}

/**
 * 4. 通用 / 系统消息气泡
 */
@Composable
private fun GenericMessageCard(
    msg: SessionMessage,
    isDark: Boolean
) {
    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.20f else 0.35f),
        border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier.padding(10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Icon(
                Icons.AutoMirrored.Outlined.Segment,
                contentDescription = null,
                modifier = Modifier.size(14.dp),
                tint = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Text(
                text = msg.content.take(160),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}
