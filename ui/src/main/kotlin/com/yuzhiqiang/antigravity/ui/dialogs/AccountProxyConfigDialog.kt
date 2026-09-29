package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.PersonOutline
import androidx.compose.material.icons.outlined.Public
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import kotlinx.coroutines.launch

/**
 * 账号专属网络代理配置对话框 (遵循 Antigravity Studio MD3 桌面端设计规范)。
 */
@Composable
fun AccountProxyConfigDialog(
    account: AccountInfo,
    onDismiss: () -> Unit,
    onSave: (AccountProxyConfig?) -> Unit,
    onTestProxy: (suspend (OutboundProxyConfig) -> OutboundProxyTestResult)? = null
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val coroutineScope = rememberCoroutineScope()

    val initialConfig = account.proxyConfig
    var isCustomMode by remember { mutableStateOf(initialConfig?.enabled == true) }
    var protocol by remember { mutableStateOf(initialConfig?.protocol ?: OutboundProxyProtocol.SOCKS5) }
    var host by remember { mutableStateOf(initialConfig?.host.orEmpty()) }
    var portText by remember { mutableStateOf(initialConfig?.port?.takeIf { it > 0 }?.toString() ?: "1080") }
    var username by remember { mutableStateOf(initialConfig?.username.orEmpty()) }
    var password by remember { mutableStateOf(initialConfig?.password.orEmpty()) }

    var expandedProtocolMenu by remember { mutableStateOf(false) }
    var isTesting by remember { mutableStateOf(false) }
    var testResultText by remember { mutableStateOf<String?>(null) }
    var isTestSuccess by remember { mutableStateOf<Boolean?>(null) }

    val isPortValid = portText.toIntOrNull()?.let { it in 1..65535 } == true
    val isHostValid = host.isNotBlank()
    val canSave = !isCustomMode || (isHostValid && isPortValid)

    fun runTest() {
        val port = portText.toIntOrNull() ?: return
        if (host.isBlank()) return
        isTesting = true
        testResultText = null
        isTestSuccess = null
        coroutineScope.launch {
            val testConfig = OutboundProxyConfig(
                mode = OutboundProxyMode.MANUAL,
                protocol = protocol,
                host = host.trim(),
                port = port
            )
            val result = onTestProxy?.invoke(testConfig) ?: OutboundProxyTestResult(
                success = false,
                latencyMs = 0L,
                error = "Test runner not available"
            )
            isTesting = false
            isTestSuccess = result.success
            testResultText = if (result.success) {
                "${s.accountsProxyTestSuccess} (${result.latencyMs}ms)"
            } else {
                s.accountsProxyTestFailed(result.error ?: "未知错误")
            }
        }
    }

    StudioDialogScaffold(
        title = account.email.ifBlank { account.displayName },
        subtitle = s.accountsProxyConfigDesc,
        icon = Icons.Outlined.Dns,
        onDismiss = onDismiss,
        maxWidth = 490.dp,
        actions = {
            StudioOutlinedButton(
                text = s.commonCancel,
                onClick = onDismiss
            )
            Spacer(modifier = Modifier.width(AppTokens.Spacing.sm))
            StudioButton(
                text = s.commonSave,
                onClick = {
                    if (!isCustomMode) {
                        onSave(null)
                    } else {
                        val port = portText.toIntOrNull() ?: 1080
                        val config = AccountProxyConfig(
                            enabled = true,
                            protocol = protocol,
                            host = host.trim(),
                            port = port,
                            username = username.trim().takeIf { it.isNotBlank() },
                            password = password.trim().takeIf { it.isNotBlank() }
                        )
                        onSave(config)
                    }
                },
                enabled = canSave
            )
        }
    ) {
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            // 1. 模式分段选择器 (SegmentedControl 胶囊切换，各占 50% 宽度)
            val modeTabs = remember(s) {
                listOf(
                    StudioTabItem(false, s.accountsProxyInheritGlobal),
                    StudioTabItem(true, s.accountsProxyCustomDedicated)
                )
            }
            StudioSegmentedControl(
                items = modeTabs,
                selectedKey = isCustomMode,
                onSelect = {
                    isCustomMode = it
                    testResultText = null
                },
                equalWidth = true,
                height = 34.dp,
                modifier = Modifier.fillMaxWidth()
            )

            // 2. 模式内容面板
            AnimatedVisibility(
                visible = !isCustomMode,
                enter = fadeIn() + expandVertically(),
                exit = fadeOut() + shrinkVertically()
            ) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(AppTokens.Radius.medium),
                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.28f else 0.45f),
                    border = BorderStroke(
                        1.dp,
                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.55f)
                    )
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(36.dp)
                                .clip(CircleShape)
                                .background(MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.18f else 0.10f)),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Public,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(19.dp)
                            )
                        }
                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                text = s.accountsProxyInheritGlobal,
                                style = MaterialTheme.typography.bodyMedium.copy(
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 13.sp
                                ),
                                color = MaterialTheme.colorScheme.onSurface
                            )
                            Text(
                                text = s.accountsProxyInheritGlobalDesc,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                }
            }

            AnimatedVisibility(
                visible = isCustomMode,
                enter = fadeIn() + expandVertically(),
                exit = fadeOut() + shrinkVertically()
            ) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(AppTokens.Radius.medium),
                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.22f else 0.40f),
                    border = BorderStroke(
                        1.dp,
                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.55f)
                    )
                ) {
                    Column(
                        modifier = Modifier.padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        // 第一行：协议 + 主机 + 端口
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            // 协议选择下拉
                            Box(modifier = Modifier.width(112.dp)) {
                                StudioSelectField(
                                    label = protocol.name,
                                    isExpanded = expandedProtocolMenu,
                                    onClick = { expandedProtocolMenu = true }
                                )
                                StudioDropdownMenu(
                                    expanded = expandedProtocolMenu,
                                    onDismissRequest = { expandedProtocolMenu = false }
                                ) {
                                    OutboundProxyProtocol.entries.forEach { p ->
                                        StudioDropdownMenuItem(
                                            text = p.name,
                                            onClick = {
                                                protocol = p
                                                expandedProtocolMenu = false
                                                testResultText = null
                                            }
                                        )
                                    }
                                }
                            }

                            // 主机 / IP 输入框
                            StudioTextField(
                                value = host,
                                onValueChange = {
                                    host = it
                                    testResultText = null
                                },
                                placeholder = s.accountsProxyHost,
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Outlined.Dns,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(15.dp)
                                    )
                                },
                                singleLine = true,
                                modifier = Modifier.weight(1f)
                            )

                            // 端口输入框
                            StudioTextField(
                                value = portText,
                                onValueChange = {
                                    portText = it.filter { ch -> ch.isDigit() }.take(5)
                                    testResultText = null
                                },
                                placeholder = s.accountsProxyPort,
                                singleLine = true,
                                modifier = Modifier.width(88.dp)
                            )
                        }

                        // 第二行：用户名 + 密码 (选填)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            StudioTextField(
                                value = username,
                                onValueChange = { username = it },
                                placeholder = s.accountsProxyUsername,
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Outlined.PersonOutline,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(15.dp)
                                    )
                                },
                                singleLine = true,
                                modifier = Modifier.weight(1f)
                            )

                            StudioTextField(
                                value = password,
                                onValueChange = { password = it },
                                placeholder = s.accountsProxyPassword,
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Outlined.Lock,
                                        contentDescription = null,
                                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.size(15.dp)
                                    )
                                },
                                singleLine = true,
                                modifier = Modifier.weight(1f)
                            )
                        }

                        // 第三行：连通性测试按钮与结果状态徽章
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            StudioOutlinedButton(
                                text = if (isTesting) s.accountsProxyTesting else s.accountsProxyTestBtn,
                                onClick = ::runTest,
                                icon = if (isTesting) null else Icons.Outlined.Refresh,
                                isLoading = isTesting,
                                enabled = !isTesting && isHostValid && isPortValid,
                                height = 30.dp
                            )

                            if (testResultText != null) {
                                val isSuccess = isTestSuccess == true
                                val badgeColor = if (isSuccess) AppStatusColors.success else MaterialTheme.colorScheme.error
                                StudioTooltip(text = testResultText.orEmpty()) {
                                    Surface(
                                        shape = RoundedCornerShape(AppTokens.Radius.xs),
                                        color = badgeColor.copy(alpha = if (isDark) 0.18f else 0.10f),
                                        border = BorderStroke(1.dp, badgeColor.copy(alpha = if (isDark) 0.40f else 0.30f))
                                    ) {
                                        Row(
                                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                                        ) {
                                            Icon(
                                                imageVector = if (isSuccess) Icons.Outlined.CheckCircle else Icons.Outlined.ErrorOutline,
                                                contentDescription = null,
                                                tint = badgeColor,
                                                modifier = Modifier.size(13.dp)
                                            )
                                            Text(
                                                text = testResultText.orEmpty(),
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = 11.5.sp,
                                                    fontWeight = FontWeight.Medium
                                                ),
                                                color = badgeColor,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.widthIn(max = 240.dp)
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
