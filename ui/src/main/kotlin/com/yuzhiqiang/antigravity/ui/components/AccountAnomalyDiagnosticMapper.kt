package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.domain.model.quota.isNetworkError
import com.yuzhiqiang.antigravity.i18n.Strings
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/**
 * 账号异常诊断信息模型
 *
 * 聚合账号状态推断得出的徽标文案、弹窗标题、原始报错信息、操作建议以及可能存在的官方验证挑战链接。
 *
 * @property badgeLabel 呈现于卡片微标的极简诊断标签（如“失效”、“待验证”、“异常”）
 * @property title 异常诊断弹窗标题
 * @property rawError 原始错误明细文本（支持滚动与剪贴板一键导出）
 * @property suggestion 针对当前异常类型的行动建议指引
 * @property verificationUrl 从错误明细中解析出的官方网页人机/安全验证直达链接（若有）
 */
internal data class AccountAnomaly(
    val badgeLabel: String,
    val title: String,
    val rawError: String,
    val suggestion: String,
    val verificationUrl: String? = null
)

private val anomalyJson = Json {
    ignoreUnknownKeys = true
    isLenient = true
}

private val validationFieldRegex = Regex(""""validation_?url"\s*:\s*"(https?://[^"]+)"""", RegexOption.IGNORE_CASE)
private val accountsUrlRegex = Regex("""https?://accounts\.google\.com/[^\s"'<>]+""", RegexOption.IGNORE_CASE)

private fun findValidationUrlInJson(element: JsonElement): String? {
    when (element) {
        is JsonObject -> {
            // 1. 优先检查当前层级是否有 validation_url, validationUrl, verify_url
            for ((key, value) in element) {
                if (key.equals("validation_url", ignoreCase = true) ||
                    key.equals("validationUrl", ignoreCase = true) ||
                    key.equals("verify_url", ignoreCase = true)
                ) {
                    val url = value.jsonPrimitive.contentOrNull?.trim()
                    if (!url.isNullOrBlank() && url.startsWith("http")) {
                        return url.replace("\\u0026", "&").replace("\\/", "/")
                    }
                }
            }
            // 2. 递归查找子节点
            for ((_, child) in element) {
                val found = findValidationUrlInJson(child)
                if (found != null) return found
            }
        }
        is JsonArray -> {
            for (child in element) {
                val found = findValidationUrlInJson(child)
                if (found != null) return found
            }
        }
        else -> Unit
    }
    return null
}

/**
 * 从原始报错报文中智能提取安全验证挑战或登录验证 URL。
 *
 * 采用结构化 JSON AST 递归搜索与正则兜底双重保障策略：
 * 1. 优先解析 JSON AST 深度遍历提取 `validation_url`、`validationUrl` 或 `verify_url`。
 * 2. 遍历 `details[].links` 提取非帮助文档外链。
 * 3. 若 JSON 解析失败或未命中，采用预编译正则提取 `validation_url` 键值。
 * 4. 兜底提取 `https://accounts.google.com` 挑战链接并做符号闭合清洗。
 */
internal fun extractVerificationUrl(rawError: String): String? {
    if (rawError.isBlank()) return null
    try {
        val root = anomalyJson.parseToJsonElement(rawError.trim())

        // 1. 递归优先搜索 validation_url 字段
        findValidationUrlInJson(root)?.let { return it }

        // 2. 从 details[].links 数组中提取非 support.google.com 的验证链接
        if (root is JsonObject) {
            val errorObj = (root["error"] as? JsonObject) ?: root
            val details = errorObj["details"] as? JsonArray
            if (details != null) {
                for (detail in details) {
                    val detailObj = detail as? JsonObject ?: continue
                    val links = detailObj["links"] as? JsonArray ?: continue
                    for (link in links) {
                        val linkObj = link as? JsonObject ?: continue
                        val url = linkObj["url"]?.jsonPrimitive?.contentOrNull?.trim() ?: continue
                        val desc = linkObj["description"]?.jsonPrimitive?.contentOrNull.orEmpty()
                        if (url.startsWith("http") &&
                            !url.contains("support.google.com", ignoreCase = true) &&
                            !desc.equals("Learn more", ignoreCase = true)
                        ) {
                            return url.replace("\\u0026", "&").replace("\\/", "/")
                        }
                    }
                }
            }
        }
    } catch (_: Exception) {
        // Ignore JSON parse errors and fall back to regex
    }

    // 3. 正则优先提取 "validation_url" 字段
    validationFieldRegex.find(rawError)?.groupValues?.getOrNull(1)?.let { matched ->
        return matched.replace("\\u0026", "&").replace("\\/", "/")
    }

    // 4. 正则兜底：提取 accounts.google.com/signin 链接
    accountsUrlRegex.find(rawError)?.value?.let { matched ->
        return matched.replace("\\u0026", "&").replace("\\/", "/").trimEnd(',', '}', ']', '"', '.', ')', ';', '>')
    }

    return null
}

/**
 * 根据账号持久化状态模型与实时配额快照，综合诊断账号异常分类。
 *
 * 诊断判定流水线具备严格的优先级层次与防穿透防御：
 * 1. **凭据失效优先**：若 `status == EXPIRED` 或快照呈现 `401 Unauthorized`，最高优先级裁定为“失效”，
 *    避免因历史残留的待验证标记阻断用户重新授权登录。
 * 2. **安全风控判定 (403 Forbidden)**：当配额拉取触发权限拒绝时，先执行网络超时降级防御（避免网络异常误判为风控），
 *    随后提取内嵌验证挑战链接，裁定为“待验证”。
 * 3. **通用网络与服务异常**：兜底处理网络超时、DNS 失败或服务端 5xx 故障。
 */
internal fun resolveAccountAnomaly(
    account: AccountCardUiModel,
    snapshot: AccountQuotaSnapshot?,
    s: Strings
): AccountAnomaly? {
    // 1. 优先判定账号凭据失效 (401 / EXPIRED)，避免被残留的历史待验证标记遮蔽导致用户无法重新登录
    val isExpiredToken = account.status == AccountStatus.EXPIRED || snapshot.isCredentialExpired
    if (isExpiredToken) {
        val errorMsg = snapshot?.errorMessage ?: account.lastErrorMessage
            ?: "HTTP 401 Unauthorized"
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeExpired,
            title = s.accountsAnomalyExpiredTitle,
            rawError = errorMsg,
            suggestion = s.accountsAnomalyExpiredSuggestion
        )
    }

    // 2. 判定 Google 403 Forbidden（安全验证/待验证）
    if (snapshot?.isForbidden == true) {
        val specificError = snapshot.errorMessage?.takeIf { it.isNotBlank() }
            ?: "HTTP 403 Forbidden"

        // 语义防穿透：若快照残留 isForbidden=true 但 errorMessage 明确为网络超时/连接失败，降级为网络异常
        if (snapshot.isNetworkError) {
            return AccountAnomaly(
                badgeLabel = s.accountsBadgeError,
                title = s.accountsAnomalyErrorTitle,
                rawError = specificError,
                suggestion = s.accountsAnomalyErrorSuggestion
            )
        }

        val verificationUrl = extractVerificationUrl(specificError)
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeRestricted,
            title = s.accountsAnomalyRestrictedTitle,
            rawError = specificError,
            suggestion = s.accountsAnomalyRestrictedSuggestion,
            verificationUrl = verificationUrl
        )
    }

    // 3. 通用配额拉取错误 / 网络异常 (isError / ERROR)
    if (snapshot?.isError == true || account.status == AccountStatus.ERROR) {
        val errorMsg = snapshot?.errorMessage ?: account.lastErrorMessage
            ?: s.commonFetchFailed
        return AccountAnomaly(
            badgeLabel = s.accountsBadgeError,
            title = s.accountsAnomalyErrorTitle,
            rawError = errorMsg,
            suggestion = s.accountsAnomalyErrorSuggestion
        )
    }

    return null
}

internal fun resolveAccountAnomaly(
    account: AccountInfo,
    snapshot: AccountQuotaSnapshot?,
    s: Strings
): AccountAnomaly? = resolveAccountAnomaly(account.toUiModel(), snapshot, s)

