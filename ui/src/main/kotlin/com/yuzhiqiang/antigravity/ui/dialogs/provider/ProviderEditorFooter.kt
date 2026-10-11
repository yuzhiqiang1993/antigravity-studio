package com.yuzhiqiang.antigravity.ui.dialogs.provider

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.ui.i18n.strings

@Composable
fun ProviderEditorFooter(
    currentStep: ProviderEditStep,
    isSingleModelMode: Boolean,
    initialProvider: Provider?,
    isFetching: Boolean,
    isDebugFetching: Boolean,
    isDebugMode: Boolean,
    name: String,
    baseUrl: String,
    selectedModelCount: Int,
    incompleteSelectedCount: Int = 0,
    saveError: String? = null,
    onDismissSaveError: () -> Unit = {},
    onPrevStep: () -> Unit,
    onDebugCatalog: () -> Unit,
    onSkipFetch: () -> Unit,
    onFetchModels: () -> Unit,
    onCancel: () -> Unit,
    onSave: () -> Unit,
    isSaving: Boolean = false
) {
    val s = strings()

    Column(modifier = Modifier.fillMaxWidth()) {
        AnimatedVisibility(
            visible = saveError != null,
            enter = expandVertically() + fadeIn(),
            exit = shrinkVertically() + fadeOut()
        ) {
            if (saveError != null) {
                Surface(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 22.dp, vertical = 6.dp),
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.65f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.45f))
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.ErrorOutline,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.error,
                            modifier = Modifier.size(18.dp)
                        )
                        Text(
                            text = saveError,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium
                            ),
                            color = MaterialTheme.colorScheme.error,
                            modifier = Modifier.weight(1f)
                        )
                        IconButton(
                            onClick = onDismissSaveError,
                            modifier = Modifier.size(24.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Close,
                                contentDescription = "关闭",
                                tint = MaterialTheme.colorScheme.error.copy(alpha = 0.8f),
                                modifier = Modifier.size(16.dp)
                            )
                        }
                    }
                }
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Row(
            modifier = Modifier
                .fillMaxWidth(
                ).height(58.dp)
                .padding(horizontal = 22.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                if (!isSingleModelMode && currentStep == ProviderEditStep.CONFIG_CONNECTION && initialProvider == null) {
                    TextButton(
                        enabled = !isFetching && !isDebugFetching && !isSaving,
                        onClick = onPrevStep,
                        colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.primary)
                    ) {
                        Text(s.providerPrevStep, style = MaterialTheme.typography.labelMedium.copy(fontSize = 14.sp, fontWeight = FontWeight.SemiBold))
                    }
                } else if (!isSingleModelMode && currentStep == ProviderEditStep.SELECT_MODELS) {
                    TextButton(
                        enabled = !isFetching && !isDebugFetching && !isSaving,
                        onClick = onPrevStep,
                        colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.primary)
                    ) {
                        Text(s.providerPrevStep, style = MaterialTheme.typography.labelMedium.copy(fontSize = 14.sp, fontWeight = FontWeight.SemiBold))
                    }
                }
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                if (currentStep == ProviderEditStep.SELECT_MODELS && !isSingleModelMode) {
                    Text(
                        text = if (selectedModelCount > 0) s.providerFilterSelected(selectedModelCount) else s.providerNoModelsEmpty,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                if (isDebugMode && currentStep != ProviderEditStep.SELECT_PRESET) {
                    val isFormValid = name.isNotBlank() && baseUrl.isNotBlank()
                    OutlinedButton(
                        enabled = isFormValid && !isFetching && !isDebugFetching && !isSaving,
                        onClick = onDebugCatalog,
                        modifier = Modifier.height(38.dp),
                        shape = RoundedCornerShape(8.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp),
                        border = BorderStroke(
                            1.dp,
                            if (isDebugFetching) MaterialTheme.colorScheme.primary.copy(alpha = 0.8f)
                            else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f)
                        ),
                        colors = ButtonDefaults.outlinedButtonColors(
                            contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                            disabledContentColor = if (isDebugFetching) {
                                MaterialTheme.colorScheme.primary
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.38f)
                            }
                        )
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            if (isDebugFetching) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(14.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.primary
                                )
                            } else {
                                Icon(
                                    imageVector = Icons.Outlined.Code,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp)
                                )
                            }
                            Text(
                                text = if (isDebugFetching) s.modelsFetchingModels else s.providerViewModelsResponse,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 12.sp,
                                    fontWeight = if (isDebugFetching) FontWeight.SemiBold else FontWeight.Normal
                                ),
                                color = if (isDebugFetching) MaterialTheme.colorScheme.primary else Color.Unspecified
                            )
                        }
                    }
                }

                if (currentStep == ProviderEditStep.CONFIG_CONNECTION) {
                    OutlinedButton(
                        enabled = name.isNotBlank() && baseUrl.isNotBlank() && !isFetching && !isDebugFetching && !isSaving,
                        onClick = onSkipFetch,
                        modifier = Modifier.height(38.dp),
                        shape = RoundedCornerShape(8.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f)),
                        colors = ButtonDefaults.outlinedButtonColors(
                            contentColor = MaterialTheme.colorScheme.onSurface
                        )
                    ) {
                        Text(s.providerSkipFetchManualAdd, style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium))
                    }
                }

                OutlinedButton(
                    enabled = !isFetching && !isDebugFetching && !isSaving,
                    onClick = onCancel,
                    modifier = Modifier.height(38.dp),
                    shape = RoundedCornerShape(8.dp),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f)),
                    colors = ButtonDefaults.outlinedButtonColors(
                        contentColor = MaterialTheme.colorScheme.onSurface
                    )
                ) {
                    Text(s.commonCancel, style = MaterialTheme.typography.labelMedium.copy(fontSize = 14.sp, fontWeight = FontWeight.SemiBold))
                }

                if (currentStep == ProviderEditStep.CONFIG_CONNECTION) {
                    val isFormValid = name.isNotBlank() && baseUrl.isNotBlank()
                    Button(
                        enabled = isFormValid && !isFetching && !isDebugFetching && !isSaving,
                        modifier = Modifier.height(38.dp),
                        shape = RoundedCornerShape(8.dp),
                        onClick = onFetchModels,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = MaterialTheme.colorScheme.primary,
                            contentColor = MaterialTheme.colorScheme.onPrimary,
                            disabledContainerColor = if (isFetching) {
                                MaterialTheme.colorScheme.primary
                            } else {
                                MaterialTheme.colorScheme.surfaceVariant
                            },
                            disabledContentColor = if (isFetching) {
                                MaterialTheme.colorScheme.onPrimary
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.38f)
                            }
                        )
                    ) {
                        if (isFetching) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(16.dp),
                                    strokeWidth = 2.dp,
                                    color = MaterialTheme.colorScheme.onPrimary
                                )
                                Text(
                                    text = s.modelsFetchingModels,
                                    style = MaterialTheme.typography.labelMedium.copy(
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.SemiBold
                                    ),
                                    color = MaterialTheme.colorScheme.onPrimary
                                )
                            }
                        } else {
                            Text(
                                text = s.modelsFetchModels,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            )
                        }
                    }
                } else if (currentStep == ProviderEditStep.SELECT_MODELS) {
                    if (incompleteSelectedCount > 0) {
                        Text(
                            text = s.providerTokenLimitRequiredPrompt,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontSize = 12.sp,
                                color = com.yuzhiqiang.antigravity.ui.theme.AppStatusColors.warning
                            ),
                            modifier = Modifier.padding(end = 4.dp)
                        )
                    }
                    Button(
                        enabled = selectedModelCount > 0 && incompleteSelectedCount == 0 && !isSaving,
                        modifier = Modifier.height(38.dp),
                        shape = RoundedCornerShape(8.dp),
                        onClick = onSave,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = MaterialTheme.colorScheme.primary,
                            contentColor = MaterialTheme.colorScheme.onPrimary,
                            disabledContainerColor = MaterialTheme.colorScheme.surfaceVariant,
                            disabledContentColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.38f)
                        )
                    ) {
                        Text(s.commonSave, style = MaterialTheme.typography.labelMedium.copy(fontSize = 14.sp, fontWeight = FontWeight.SemiBold))
                    }
                }
            }
        }
    }
}
