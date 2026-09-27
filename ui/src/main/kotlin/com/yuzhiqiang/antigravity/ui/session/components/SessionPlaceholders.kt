package com.yuzhiqiang.antigravity.ui.session.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens

/**
 * 会话列表空状态 (SessionListEmptyState):
 * 当无搜索结果、筛选无匹配或来源暂无会话时展示。
 */
@Composable
fun SessionListEmptyState(
    query: String,
    hasFilter: Boolean,
    onResetFilter: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 24.dp, horizontal = 12.dp),
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.card),
        color = StudioGlassTokens.cardBackgroundColor(isDark),
        border = BorderStroke(1.dp, StudioGlassTokens.cleanBorderColor(isDark))
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(24.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(48.dp)
                    .clip(CircleShape)
                    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.50f)),
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = if (query.isNotBlank()) Icons.Outlined.SearchOff else Icons.Outlined.ChatBubbleOutline,
                    contentDescription = null,
                    modifier = Modifier.size(24.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.55f)
                )
            }

            Text(
                text = if (query.isNotBlank()) s.sessionsSearchNoResults(query) else s.sessionsEmptyTitle,
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurface,
                fontWeight = FontWeight.SemiBold,
                textAlign = TextAlign.Center
            )

            Text(
                text = if (query.isNotBlank()) s.sessionsSearchNoResultsDesc else s.sessionsEmptyDesc,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center
            )

            if (hasFilter) {
                Spacer(Modifier.height(4.dp))
                StudioOutlinedButton(
                    text = s.sessionsResetAllFilters,
                    icon = Icons.Outlined.Close,
                    onClick = onResetFilter,
                    height = 30.dp
                )
            }
        }
    }
}

