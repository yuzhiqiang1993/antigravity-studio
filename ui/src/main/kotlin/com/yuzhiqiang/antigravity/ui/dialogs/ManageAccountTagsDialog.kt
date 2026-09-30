package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.LocalOffer
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.*

@Composable
internal fun ManageAccountTagsDialog(
    tags: List<String>,
    tagCounts: Map<String, Int>,
    onDismiss: () -> Unit,
    onCreate: () -> Unit,
    onRename: (String) -> Unit,
    onDelete: (String) -> Unit,
    s: Strings
) {
    StudioDialogScaffold(
        title = s.accountsTagManage,
        icon = Icons.Outlined.LocalOffer,
        onDismiss = onDismiss,
        maxWidth = 440.dp,
        actions = { StudioButton(text = s.accountsTagAdd, onClick = onCreate) }
    ) {
        Column(modifier = Modifier.fillMaxWidth().heightIn(max = 360.dp).verticalScroll(rememberScrollState())) {
            if (tags.isEmpty()) {
                Text(s.accountsTagUntagged, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            tags.forEach { tag ->
                Row(
                    modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(tag, modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text((tagCounts[tag] ?: 0).toString(), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    StudioTooltip(text = s.accountsTagRename) {
                        IconButton(onClick = { onRename(tag) }, modifier = Modifier.size(32.dp)) {
                            Icon(Icons.Outlined.Edit, contentDescription = s.accountsTagRename, modifier = Modifier.size(16.dp))
                        }
                    }
                    StudioTooltip(text = s.accountsTagDelete) {
                        IconButton(onClick = { onDelete(tag) }, modifier = Modifier.size(32.dp)) {
                            Icon(Icons.Outlined.Delete, contentDescription = s.accountsTagDelete, tint = MaterialTheme.colorScheme.error, modifier = Modifier.size(16.dp))
                        }
                    }
                }
            }
        }
    }
}
