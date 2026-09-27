package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import kotlinx.coroutines.launch

@Composable
fun AccountProxyConfigDialog(
    account: AccountInfo,
    onDismiss: () -> Unit,
    onSave: (AccountProxyConfig?) -> Unit,
    onTestProxy: (suspend (OutboundProxyConfig) -> OutboundProxyTestResult)? = null
) {
    val s = strings()
    val statusColors = AppStatusColors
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

    Dialog(onDismissRequest = onDismiss) {
        Surface(
            modifier = Modifier.width(460.dp),
            shape = RoundedCornerShape(14.dp),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f)),
            shadowElevation = 18.dp
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(22.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp)
            ) {
                // 标题与说明
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Dns,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(20.dp)
                        )
                        Text(
                            text = "${s.accountsProxyConfigTitle} · ${account.displayName}",
                            style = MaterialTheme.typography.titleMedium.copy(
                                fontSize = 16.sp,
                                fontWeight = FontWeight.Bold
                            ),
                            color = MaterialTheme.colorScheme.onSurface
                        )
                    }
                    Text(
                        text = s.accountsProxyConfigDesc,
                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                // 模式选择: 跟随全局 vs 独立专属
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    // 选项 1: 跟随全局
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(
                                if (!isCustomMode) MaterialTheme.colorScheme.primary.copy(alpha = 0.08f)
                                else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.3f)
                            )
                            .border(
                                1.dp,
                                if (!isCustomMode) MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
                                else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                                RoundedCornerShape(8.dp)
                            )
                            .clickable {
                                isCustomMode = false
                                testResultText = null
                            }
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        RadioButton(
                            selected = !isCustomMode,
                            onClick = {
                                isCustomMode = false
                                testResultText = null
                            },
                            colors = RadioButtonDefaults.colors(selectedColor = MaterialTheme.colorScheme.primary)
                        )
                        Text(
                            text = s.accountsProxyInheritGlobal,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 13.sp,
                                fontWeight = if (!isCustomMode) FontWeight.SemiBold else FontWeight.Normal
                            ),
                            color = MaterialTheme.colorScheme.onSurface
                        )
                    }

                    // 选项 2: 独立专属
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(
                                if (isCustomMode) MaterialTheme.colorScheme.primary.copy(alpha = 0.08f)
                                else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.3f)
                            )
                            .border(
                                1.dp,
                                if (isCustomMode) MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
                                else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                                RoundedCornerShape(8.dp)
                            )
                            .clickable { isCustomMode = true }
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        RadioButton(
                            selected = isCustomMode,
                            onClick = { isCustomMode = true },
                            colors = RadioButtonDefaults.colors(selectedColor = MaterialTheme.colorScheme.primary)
                        )
                        Text(
                            text = s.accountsProxyCustomDedicated,
                            style = MaterialTheme.typography.bodyMedium.copy(
                                fontSize = 13.sp,
                                fontWeight = if (isCustomMode) FontWeight.SemiBold else FontWeight.Normal
                            ),
                            color = MaterialTheme.colorScheme.onSurface
                        )
                    }
                }

                // 独立专属表单
                AnimatedVisibility(visible = isCustomMode) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.25f))
                            .border(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f), RoundedCornerShape(10.dp))
                            .padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        // 协议 + 主机 + 端口
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            // 协议下拉
                            Box(modifier = Modifier.width(110.dp)) {
                                OutlinedButton(
                                    onClick = { expandedProtocolMenu = true },
                                    modifier = Modifier.fillMaxWidth().height(42.dp),
                                    shape = RoundedCornerShape(8.dp),
                                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp),
                                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        modifier = Modifier.fillMaxWidth()
                                    ) {
                                        Text(protocol.name, style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold))
                                        Icon(Icons.Outlined.ExpandMore, contentDescription = null, modifier = Modifier.size(14.dp))
                                    }
                                }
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
                                            }
                                        )
                                    }
                                }
                            }

                            // 主机
                            OutlinedTextField(
                                value = host,
                                onValueChange = { host = it },
                                placeholder = { Text(s.accountsProxyHost, fontSize = 12.sp) },
                                modifier = Modifier.weight(1f).height(48.dp),
                                singleLine = true,
                                shape = RoundedCornerShape(8.dp),
                                textStyle = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp)
                            )

                            // 端口
                            OutlinedTextField(
                                value = portText,
                                onValueChange = { portText = it.filter { ch -> ch.isDigit() }.take(5) },
                                placeholder = { Text(s.accountsProxyPort, fontSize = 12.sp) },
                                modifier = Modifier.width(80.dp).height(48.dp),
                                singleLine = true,
                                shape = RoundedCornerShape(8.dp),
                                textStyle = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp)
                            )
                        }

                        // 用户名 + 密码 (选填)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            OutlinedTextField(
                                value = username,
                                onValueChange = { username = it },
                                placeholder = { Text(s.accountsProxyUsername, fontSize = 12.sp) },
                                modifier = Modifier.weight(1f).height(48.dp),
                                singleLine = true,
                                shape = RoundedCornerShape(8.dp),
                                textStyle = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp)
                            )
                            OutlinedTextField(
                                value = password,
                                onValueChange = { password = it },
                                placeholder = { Text(s.accountsProxyPassword, fontSize = 12.sp) },
                                modifier = Modifier.weight(1f).height(48.dp),
                                singleLine = true,
                                shape = RoundedCornerShape(8.dp),
                                textStyle = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp)
                            )
                        }

                        // 测试按钮与结果展示
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            OutlinedButton(
                                onClick = ::runTest,
                                enabled = !isTesting && host.isNotBlank() && portText.toIntOrNull() != null,
                                shape = RoundedCornerShape(6.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 0.dp),
                                modifier = Modifier.height(28.dp),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    if (isTesting) {
                                        CircularProgressIndicator(modifier = Modifier.size(11.dp), strokeWidth = 2.dp)
                                        Text(s.accountsProxyTesting, fontSize = 11.5.sp)
                                    } else {
                                        Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(12.dp))
                                        Text(s.accountsProxyTestBtn, fontSize = 11.5.sp)
                                    }
                                }
                            }

                            if (testResultText != null) {
                                val success = isTestSuccess == true
                                Text(
                                    text = testResultText.orEmpty(),
                                    style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.sp, fontWeight = FontWeight.Medium),
                                    color = if (success) statusColors.success else MaterialTheme.colorScheme.error,
                                    maxLines = 1
                                )
                            }
                        }
                    }
                }

                // 底部操作栏
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    TextButton(
                        onClick = onDismiss,
                        shape = RoundedCornerShape(AppTokens.Radius.small)
                    ) {
                        Text(s.commonCancel)
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Button(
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
                        enabled = !isCustomMode || (host.isNotBlank() && portText.toIntOrNull() != null),
                        shape = RoundedCornerShape(AppTokens.Radius.small)
                    ) {
                        Text(s.commonSave)
                    }
                }
            }
        }
    }
}
