package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.contracts.port.FakeUsageScanner
import com.yuzhiqiang.antigravity.contracts.port.ScannedUsageTarget
import com.yuzhiqiang.antigravity.contracts.port.UsageParseBatchResult
import com.yuzhiqiang.antigravity.contracts.port.UsageScanSnapshot
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.CanonicalModel
import com.yuzhiqiang.antigravity.domain.model.usage.ConversationUsageData
import com.yuzhiqiang.antigravity.domain.model.usage.TokenEntry
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import kotlinx.coroutines.runBlocking
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class UsageRepositoryTest {

    private fun createTempRoot(): File {
        val dir = File(System.getProperty("java.io.tmpdir"), "usage_repo_test_${System.nanoTime()}")
        dir.mkdirs()
        return dir
    }

    @Test
    fun testRefreshWithFakeScannerAggregatesAndCaches() = runBlocking {
        val root = createTempRoot()
        try {
            val target = ScannedUsageTarget(
                conversationId = "session-1",
                appSource = "ide",
                lastModified = 1000L
            )
            val conversation = ConversationUsageData(
                conversationId = "session-1",
                appSource = "ide",
                entries = listOf(
                    TokenEntry(
                        responseId = "r1",
                        input = 100L,
                        output = 50L,
                        modelObservation = ModelObservation(responseModelId = "gpt-4o"),
                        timestamp = "2026-09-01T00:00:00Z",
                        conversationId = "session-1",
                        appSource = "ide"
                    )
                )
            )

            val fakeScanner = FakeUsageScanner(
                snapshot = UsageScanSnapshot(listOf(target), complete = true),
                parseResult = UsageParseBatchResult(listOf(conversation), successfulKeys = setOf("ide:session-1"), failedKeys = emptySet())
            )

            val testRegistry = ModelIdentityRegistry.from(
                AppConfig(
                    canonicalModels = listOf(
                        CanonicalModel(canonicalModelId = "gpt-4o", providerVendor = "openai", displayName = "gpt-4o")
                    )
                )
            )

            val repository = UsageRepository(
                pricingService = PricingCatalogService(customRootDir = root),
                scanner = fakeScanner,
                customRootDir = root,
                refreshPricingCatalog = false,
                identityRegistryProvider = { testRegistry }
            )

            repository.setTimeRange(UsageTimeRange.ALL_TIME)
            val stats = repository.refresh(false).getOrThrow()

            assertEquals(100L, stats.totalInput)
            assertEquals(50L, stats.totalOutput)
            assertEquals(1L, stats.totalConversations)

            // 验证磁盘缓存存在
            val cacheFile = File(root, ".deep_stats_cache.json")
            assertTrue(cacheFile.exists())
            assertTrue(cacheFile.readText().contains("session-1"))

            // 验证再次创建的 repository 能读取磁盘缓存
            val restored = UsageRepository(
                pricingService = PricingCatalogService(customRootDir = root),
                scanner = fakeScanner,
                customRootDir = root,
                refreshPricingCatalog = false,
                identityRegistryProvider = { testRegistry }
            )
            restored.setTimeRange(UsageTimeRange.ALL_TIME)
            assertEquals(100L, restored.usageStats.value.totalInput)
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun testIgnoresOutdatedDiskCacheVersion() = runBlocking {
        val root = createTempRoot()
        try {
            val cacheFile = File(root, ".deep_stats_cache.json")
            cacheFile.writeText(
                """
                {
                  "version": 9,
                  "updatedAt": 1,
                  "sourceMtimes": {"ide:cached": 1},
                  "conversations": [
                    {
                      "conversationId": "cached",
                      "appSource": "ide",
                      "entries": [{"input": 999, "model": "gpt-4o"}]
                    }
                  ]
                }
                """.trimIndent()
            )

            val repository = UsageRepository(
                pricingService = PricingCatalogService(customRootDir = root),
                scanner = FakeUsageScanner(),
                customRootDir = root,
                refreshPricingCatalog = false
            )
            repository.setTimeRange(UsageTimeRange.ALL_TIME)

            // 旧缓存被备份，内存中无旧数据
            assertEquals(0L, repository.usageStats.value.totalInput)
            assertTrue(File(root, ".deep_stats_cache.json.v9.bak").exists())
        } finally {
            root.deleteRecursively()
        }
    }
}
