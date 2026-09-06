package com.yuzhiqiang.antigravity.session.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.layout.*
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.session.domain.model.SessionDetail
import com.yuzhiqiang.antigravity.session.domain.model.SessionSummary

/**
 * 右侧主舞台容器组件 (SessionDetailStage):
 * - 完全废除原有的模态居中弹窗 (SessionDetailDialog)，常驻大屏沉浸式呈现
 * - 当未选中会话时展示优雅的空闲占位与快捷键指引 (SessionDetailEmptyPlaceholder)
 * - 当选中会话时：
 *   1. 顶部 Header 零延迟 (0ms) 立即基于本地 activeSession 渲染，杜绝任何白屏/跳动
 *   2. 中部展示关键指标仪表盘 (SessionMetricsDashboard)
 *   3. 异步拉取详情期间保留非破坏性进度条 (Zero-Flicker Architecture)
 *   4. 下方流式时间线展现完整交互时序 (SessionExecutionTimeline)
 */
@Composable
fun SessionDetailStage(
    activeSession: SessionSummary?,
    activeDetail: SessionDetail?,
    isDetailLoading: Boolean,
    hasMoreMessages: Boolean,
    isLoadingMoreMessages: Boolean,
    onLoadMoreMessages: () -> Unit,
    onSuggestAiTitle: () -> Unit,
    onRename: () -> Unit,
    onMoveWorkspace: () -> Unit,
    onDelete: () -> Unit,
    currentTimeEpochMillis: Long = 0L,
    modifier: Modifier = Modifier
) {
    val s = strings()
    if (activeSession == null) {
        SessionDetailEmptyPlaceholder(modifier = modifier)
    } else {
        Column(
            modifier = modifier
                .fillMaxSize()
                .padding(start = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            // 1. 顶部常驻 Header (0ms 零延迟内存即刻渲染)
            SessionDetailHeader(
                summary = activeSession,
                onSuggestAiTitle = onSuggestAiTitle,
                onRename = onRename,
                onMoveWorkspace = onMoveWorkspace,
                onDelete = onDelete,
                currentTimeEpochMillis = currentTimeEpochMillis
            )

            // 2. 关键指标仪表盘
            SessionMetricsDashboard(
                summary = activeSession,
                detail = activeDetail
            )

            // 3. 异步加载进度指示条 (非破坏性 2dp 极细进度条，防止白屏打断)
            AnimatedVisibility(
                visible = isDetailLoading,
                enter = fadeIn(),
                exit = fadeOut()
            ) {
                LinearProgressIndicator(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(2.dp),
                    color = MaterialTheme.colorScheme.primary,
                    trackColor = MaterialTheme.colorScheme.surfaceVariant
                )
            }

            // 4. 详细时间线与执行步骤展示
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
            ) {
                if (isDetailLoading && activeDetail == null) {
                    Box(
                        modifier = Modifier.fillMaxSize(),
                        contentAlignment = Alignment.Center
                    ) {
                        Column(
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(28.dp),
                                strokeWidth = 2.5.dp,
                                color = MaterialTheme.colorScheme.primary
                            )
                            Text(
                                text = s.sessionsLoadingDetail,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.primary
                            )
                        }
                    }
                } else if (activeDetail != null) {
                    Crossfade(
                        targetState = activeDetail,
                        animationSpec = tween(120),
                        label = "DetailTimelineCrossfade"
                    ) { targetDetail ->
                        SessionExecutionTimeline(
                            detail = targetDetail,
                            hasMoreSteps = hasMoreMessages,
                            isLoadingMore = isLoadingMoreMessages,
                            onLoadMore = onLoadMoreMessages
                        )
                    }
                }
            }
        }
    }
}
