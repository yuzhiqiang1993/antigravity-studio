package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.LocalOffer
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

@Composable
fun CreateOrRenameTagDialog(
    initialName: String = "",
    isRename: Boolean = false,
    onDismiss: () -> Unit,
    onConfirm: (newName: String) -> Unit
) {
    val s = strings()
    var name by remember { mutableStateOf(initialName) }

    fun submit() {
        val trimmed = name.trim()
        if (trimmed.isNotEmpty()) {
            onConfirm(trimmed)
            onDismiss()
        }
    }

    StudioDialogScaffold(
        title = if (isRename) s.accountsTagRename else s.accountsTagAdd,
        subtitle = if (isRename) initialName else null,
        icon = Icons.Outlined.LocalOffer,
        onDismiss = onDismiss,
        maxWidth = 420.dp,
        actions = {
            StudioOutlinedButton(
                text = s.commonCancel,
                onClick = onDismiss
            )
            Spacer(modifier = Modifier.width(AppTokens.Spacing.sm))
            StudioButton(
                text = s.commonConfirm,
                enabled = name.trim().isNotEmpty() && (!isRename || name.trim() != initialName),
                onClick = ::submit
            )
        }
    ) {
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            StudioTextField(
                value = name,
                onValueChange = { name = it },
                placeholder = s.accountsQuickAddTagPlaceholder,
                leadingIcon = {
                    Icon(
                        imageVector = Icons.Outlined.LocalOffer,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                },
                singleLine = true,
                modifier = Modifier.fillMaxWidth()
            )
        }
    }
}
