package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

@Composable
internal fun AccountTagSearchField(
    searchQuery: String,
    onSearchQueryChange: (String) -> Unit,
    selectedTag: String?,
    onSelectTag: (String?) -> Unit,
    allAvailableTags: List<String>,
    tagCounts: Map<String, Int>,
    totalCount: Int,
    onManageTags: () -> Unit,
    s: Strings,
    modifier: Modifier = Modifier,
    height: Dp = StudioDesignTokens.Sizes.searchFieldHeight,
    fontSize: TextUnit = StudioDesignTokens.TextSize.body
) {
    var expanded by remember { mutableStateOf(false) }
    StudioSearchField(
        value = searchQuery,
        onValueChange = onSearchQueryChange,
        placeholder = s.accountsSearchPlaceholder,
        height = height,
        fontSize = fontSize,
        modifier = modifier,
        leadingContent = if (selectedTag != null) {
            {
                Surface(
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                    color = MaterialTheme.colorScheme.primaryContainer,
                    contentColor = MaterialTheme.colorScheme.onPrimaryContainer
                ) {
                    Row(
                        modifier = Modifier.padding(start = 6.dp, end = 2.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = selectedTag,
                            style = MaterialTheme.typography.labelSmall,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 80.dp)
                        )
                        StudioTooltip(text = s.commonClear) {
                            IconButton(onClick = { onSelectTag(null) }, modifier = Modifier.size(24.dp)) {
                                Icon(Icons.Outlined.Close, contentDescription = s.commonClear, modifier = Modifier.size(14.dp))
                            }
                        }
                    }
                }
            }
        } else null,
        trailingContent = {
            VerticalDivider(modifier = Modifier.height(20.dp))
            Box {
                Row(
                    modifier = Modifier
                        .fillMaxHeight()
                        .pointerHoverIcon(PointerIcon.Hand)
                        .clickable { expanded = true }
                        .padding(horizontal = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    Text(s.accountsTagFilter, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurface)
                    Icon(Icons.Outlined.ExpandMore, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(16.dp))
                }
                StudioDropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }, modifier = Modifier.widthIn(min = 220.dp)) {
                    AccountTagFilterMenuContent(
                        selectedTag = selectedTag,
                        onSelectTag = { onSelectTag(it); expanded = false },
                        allAvailableTags = allAvailableTags,
                        tagCounts = tagCounts,
                        totalCount = totalCount,
                        onManageTags = { expanded = false; onManageTags() },
                        s = s
                    )
                }
            }
        }
    )
}

@Composable
internal fun AccountTagFilterMenuContent(
    selectedTag: String?,
    onSelectTag: (String?) -> Unit,
    allAvailableTags: List<String>,
    tagCounts: Map<String, Int>,
    totalCount: Int,
    onManageTags: () -> Unit,
    s: Strings
) {
    StudioDropdownMenuItem(
        text = s.accountsTagAll,
        trailingText = totalCount.toString(),
        isSelected = selectedTag == null,
        showCheckSlot = true,
        onClick = { onSelectTag(null) }
    )
    allAvailableTags.forEach { tag ->
        StudioDropdownMenuItem(
            text = tag,
            trailingText = (tagCounts[tag] ?: 0).toString(),
            isSelected = selectedTag == tag,
            showCheckSlot = true,
            onClick = { onSelectTag(if (selectedTag == tag) null else tag) }
        )
    }
    HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp))
    StudioDropdownMenuItem(text = s.accountsTagManage, onClick = onManageTags)
}
