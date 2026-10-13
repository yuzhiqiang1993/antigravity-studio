package com.yuzhiqiang.antigravity.data.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlin.test.*

class QuotaFetchServiceTest {

    @Test
    fun testParseQuotaFromOfficialCatalogJson() {
        val service = QuotaFetchService()
        val account = AccountInfo(
            id = "acc_1",
            profile = AccountProfile("test@antigravity.ai"),
            tokens = OAuthTokens("access", "refresh", 9999999999L)
        )

        val mockCatalogJson = """
            {
              "response": {
                "models": {
                  "claude-3-7-sonnet": {
                    "quotaInfo": {
                      "remainingFraction": 0.85,
                      "resetTime": "2025-03-30T12:00:00Z"
                    }
                  },
                  "gemini-2.5-pro": {
                    "quotaInfo": {
                      "remainingFraction": 0.50
                    }
                  }
                }
              }
            }
        """.trimIndent()

        val snapshot = service.parseQuotaFromOfficialCatalogJson(account, mockCatalogJson)
        assertEquals("acc_1", snapshot.accountId)
        assertEquals("test@antigravity.ai", snapshot.email)
        assertEquals(2, snapshot.models.size)

        val claude = snapshot.models.first { it.id == "claude-3-7-sonnet" }
        assertEquals(85, claude.percentage)
        assertNotNull(claude.resetTimeEpochSeconds)

        val gemini = snapshot.models.first { it.id == "gemini-2.5-pro" }
        assertEquals(50, gemini.percentage)
    }

    @Test
    fun testCancellationPropagates() = runBlocking {
        val service = QuotaFetchService()
        val account = AccountInfo(
            id = "acc_1",
            profile = AccountProfile("test@antigravity.ai"),
            tokens = OAuthTokens("access", "refresh", 9999999999L)
        )
        val job = launch {
            cancel()
            service.fetchRemoteAccountQuota(account)
        }
        job.join()
        assertTrue(job.isCancelled)
    }

    @Test
    fun testFormatRawErrorResponse() {
        val service = QuotaFetchService()
        val compactJson = """{"error":{"code":403,"message":"Verify your account to continue.","status":"PERMISSION_DENIED","details":[{"reason":"VALIDATION_REQUIRED"}]}}"""
        val formatted = service.formatRawErrorResponse(compactJson)
        assertTrue(formatted.contains("\n"))
        assertTrue(formatted.contains("\"code\": 403"))
        assertTrue(formatted.contains("\"message\": \"Verify your account to continue.\""))
        assertTrue(formatted.contains("\"reason\": \"VALIDATION_REQUIRED\""))
        assertFalse(formatted.contains("Google 提示需安全验证"))

        val plainText = "Custom upstream 403 forbidden error text"
        assertEquals(plainText, service.formatRawErrorResponse(plainText))

        assertEquals("HTTP 403 Forbidden", service.formatRawErrorResponse(""))
        assertEquals("HTTP 403 Forbidden", service.formatRawErrorResponse("   "))
    }

    @Test
    fun testIsGoogleValidationChallenge() {
        val service = QuotaFetchService()

        // 1. Google 官方风控 JSON：包含 VALIDATION_REQUIRED
        val googleChallengeJson1 = """
            {
              "error": {
                "code": 403,
                "message": "Verify your account to continue.",
                "status": "PERMISSION_DENIED",
                "details": [
                  {
                    "reason": "VALIDATION_REQUIRED"
                  }
                ]
              }
            }
        """.trimIndent()
        assertTrue(service.isGoogleValidationChallenge(googleChallengeJson1))

        // 2. Google 官方风控 JSON：包含 accounts.google.com
        val googleChallengeJson2 = """
            {
              "error": {
                "code": 403,
                "message": "Challenge required",
                "details": [
                  {
                    "url": "https://accounts.google.com/signin/continue?sarp=1"
                  }
                ]
              }
            }
        """.trimIndent()
        assertTrue(service.isGoogleValidationChallenge(googleChallengeJson2))

        // 3. 常见 Cloudflare / 代理网关 HTML 403 页面：必须被排除
        val cloudflareHtml = """
            <!DOCTYPE html>
            <html lang="en">
            <head><title>403 Forbidden</title></head>
            <body><p>Cloudflare error: Access denied</p></body>
            </html>
        """.trimIndent()
        assertFalse(service.isGoogleValidationChallenge(cloudflareHtml))

        val nginxHtml = "<html><head><title>403 Forbidden</title></head><body><center><h1>403 Forbidden</h1></center></body></html>"
        assertFalse(service.isGoogleValidationChallenge(nginxHtml))

        // 4. 普通非 Google 403 JSON 或纯文本：必须被排除
        val genericJson = """{"error":{"code":403,"message":"IP restricted by proxy"}}"""
        assertFalse(service.isGoogleValidationChallenge(genericJson))

        val genericText = "403 Forbidden: proxy connection denied"
        assertFalse(service.isGoogleValidationChallenge(genericText))

        // 5. 巧合包含 accounts.google.com 的代理/网关拦截报错：绝不能误判为 Google 挑战！
        val proxyPlainTextWithGoogleUrl = "403 Forbidden: Transparent proxy failed to reach accounts.google.com"
        assertFalse(service.isGoogleValidationChallenge(proxyPlainTextWithGoogleUrl), "包含 accounts.google.com 的纯文本代理报错不得被判定为 Google 挑战")

        val proxyJsonWithGoogleUrl = """{"error":"Connection to accounts.google.com timed out","status":403}"""
        assertFalse(service.isGoogleValidationChallenge(proxyJsonWithGoogleUrl), "包含 accounts.google.com 但非 Google 风控结构的代理 JSON 不得被判定为挑战")

        // 6. 包含 validation_url 键的 Google PA 挑战 JSON
        val validationUrlJson = """{"error":{"code":403,"details":[{"metadata":{"validation_url":"https://accounts.google.com/signin/v2/challenge"}}]}}"""
        assertTrue(service.isGoogleValidationChallenge(validationUrlJson))

        // 7. 空串或空白：必须被排除
        assertFalse(service.isGoogleValidationChallenge(""))
        assertFalse(service.isGoogleValidationChallenge("   "))
    }

    @Test
    fun testResolveProChannelTierMatrix() {
        val service = QuotaFetchService()

        // 1. FREE 账号始终为 FREE
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.FREE,
            service.resolveProChannelTier(
                isPro = false,
                hasClaudeGroup = true,
                hasClaudeModel = true,
                hasExpiringNotice = false
            )
        )

        // 2. PRO 账号 + 有 Claude + 无退场告警 -> COMMERCIAL_PAID
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = true,
                hasClaudeModel = true,
                hasExpiringNotice = false
            )
        )

        // 3. PRO 账号 + 有 Claude（无论目录中是否含临时通知）均稳定作为全功能 Pro -> COMMERCIAL_PAID
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = true,
                hasClaudeModel = true,
                hasExpiringNotice = true
            )
        )

        // 4. PRO 账号 + 无 Claude (Jio / 促销受限号) -> PROMO_GEMINI_ONLY
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = false,
                hasClaudeModel = false,
                hasExpiringNotice = false
            )
        )

        // 5. 【核心边界防击穿】配额汇总中无 Claude 分组，即便目录中有 Claude 模型也权威判定为 PROMO_GEMINI_ONLY
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = false,
                hasClaudeModel = true,
                hasExpiringNotice = false,
                hasQuotaGroups = true
            )
        )

        // 6. 配额汇总中无 Claude 分组，即便存在退场 Notice 也权威判定为 PROMO_GEMINI_ONLY (已实际剥离)
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = false,
                hasClaudeModel = true,
                hasExpiringNotice = true,
                hasQuotaGroups = true
            )
        )

        // 7. 纯模型池无配额组场景（hasQuotaGroups = false）回退至模型目录判定
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = false,
                hasClaudeModel = true,
                hasExpiringNotice = false,
                hasQuotaGroups = false
            )
        )
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = false,
                hasClaudeModel = true,
                hasExpiringNotice = true,
                hasQuotaGroups = false
            )
        )
        assertEquals(
            com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY,
            service.resolveProChannelTier(
                isPro = true,
                hasClaudeGroup = false,
                hasClaudeModel = false,
                hasExpiringNotice = false,
                hasQuotaGroups = false
            )
        )
    }

    @Test
    fun testHasClaudeExpiringNotice() {
        val service = QuotaFetchService()

        // 官方真实抓包报文（claude-sonnet-4-6 携带 Notice 告警）
        val noticeJson = """
            {
              "response": {
                "models": {
                  "claude-sonnet-4-6": {
                    "displayName": "Claude Sonnet 4.6 (Thinking)",
                    "apiProvider": "API_PROVIDER_ANTHROPIC_VERTEX",
                    "modelProvider": "MODEL_PROVIDER_ANTHROPIC",
                    "tagTitle": "Notice",
                    "tagDescription": "Sonnet 5.5 is now available on paid Pro and Ultra plans. Third-party model access will no longer be available on your current plan starting on November 2, 2026."
                  }
                }
              }
            }
        """.trimIndent()
        assertTrue(service.hasClaudeExpiringNotice(noticeJson))

        // 普通无告警报文
        val cleanJson = """
            {
              "response": {
                "models": {
                  "claude-sonnet-4-6": {
                    "displayName": "Claude Sonnet 4.6",
                    "apiProvider": "API_PROVIDER_ANTHROPIC_VERTEX"
                  }
                }
              }
            }
        """.trimIndent()
        assertFalse(service.hasClaudeExpiringNotice(cleanJson))

        // 告警出现在非 Claude 模型（例如 Gemini）上不得触发
        val geminiNoticeJson = """
            {
              "response": {
                "models": {
                  "gemini-2.5-pro": {
                    "displayName": "Gemini 2.5 Pro",
                    "apiProvider": "API_PROVIDER_GOOGLE_GEMINI",
                    "tagDescription": "Third-party model access will no longer be available on your current plan starting on November 2, 2026."
                  }
                }
              }
            }
        """.trimIndent()
        assertFalse(service.hasClaudeExpiringNotice(geminiNoticeJson))
    }

    @Test
    fun testParseQuotaFromOfficialCatalogJsonWithChannelTiers() {
        val service = QuotaFetchService()
        val proAccount = AccountInfo(
            id = "acc_pro",
            profile = AccountProfile("pro@antigravity.ai", tier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO),
            tokens = OAuthTokens("access", "refresh", 9999999999L)
        )

        // 1. 付费 Pro 含有 Claude 且无退场告警
        val paidJson = """
            {
              "response": {
                "models": {
                  "claude-3-7-sonnet": { "quotaInfo": { "remainingFraction": 1.0 } },
                  "gemini-2.5-pro": { "quotaInfo": { "remainingFraction": 1.0 } }
                }
              }
            }
        """.trimIndent()
        val paidSnapshot = service.parseQuotaFromOfficialCatalogJson(proAccount, paidJson)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID, paidSnapshot.proChannelTier)

        // 2. 促销过渡期 Pro 含有 Claude 退场告警
        val promoExpiringJson = """
            {
              "response": {
                "models": {
                  "claude-sonnet-4-6": {
                    "apiProvider": "API_PROVIDER_ANTHROPIC_VERTEX",
                    "tagTitle": "Notice",
                    "tagDescription": "Third-party model access will no longer be available on your current plan starting on November 2, 2026.",
                    "quotaInfo": { "remainingFraction": 1.0 }
                  },
                  "gemini-2.5-pro": { "quotaInfo": { "remainingFraction": 1.0 } }
                }
              }
            }
        """.trimIndent()
        val expiringSnapshot = service.parseQuotaFromOfficialCatalogJson(proAccount, promoExpiringJson)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.COMMERCIAL_PAID, expiringSnapshot.proChannelTier)

        // 3. 渠道受限 Pro (Jio 账号) 仅有 Gemini，无 Claude
        val jioJson = """
            {
              "response": {
                "models": {
                  "gemini-2.5-pro": { "quotaInfo": { "remainingFraction": 1.0 } },
                  "gemini-2.5-flash": { "quotaInfo": { "remainingFraction": 1.0 } }
                }
              }
            }
        """.trimIndent()
        val jioSnapshot = service.parseQuotaFromOfficialCatalogJson(proAccount, jioJson)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.PROMO_GEMINI_ONLY, jioSnapshot.proChannelTier)

        // 4. 普通 FREE 账号
        val freeAccount = AccountInfo(
            id = "acc_free",
            profile = AccountProfile("free@antigravity.ai", tier = com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE),
            tokens = OAuthTokens("access", "refresh", 9999999999L)
        )
        val freeSnapshot = service.parseQuotaFromOfficialCatalogJson(freeAccount, jioJson)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier.FREE, freeSnapshot.proChannelTier)
    }
}

