package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import kotlinx.coroutines.runBlocking
import java.nio.file.Files
import kotlin.test.*

class ActivityCostEstimatorTest {
    @Test
    fun currentCatalogPricesNormalizedComponentsAndDistinguishesUnknownZeroAndLowerBound() = runBlocking {
        val root = Files.createTempDirectory("activity-cost").toFile()
        try {
            val service = PricingCatalogService(customRootDir = root)
            val file = root.resolve("prices.json")
            file.writeText("""{"vendor/exact":{"input":2,"output":4,"cache_read":0.5,"cache_write":3,"reasoning":5}}""")
            service.setCustomPricingSource(file.path)
            val registry = ModelIdentityRegistry.empty()
            val log = ActivityLog("id", method = "POST", path = "/generate",
                modelIdentity = ActivityModelIdentity(canonicalModelId = "vendor/exact",
                    identityResolution = ModelIdentityResolution(status = ModelIdentityStatus.RESOLVED)),
                inputTokens = 1000000, outputTokens = 1000000, cacheReadTokens = 1000000,
                cacheWriteTokens = 1000000, reasoningTokens = 1000000, totalTokens = 5000000)
            val full = assertNotNull(service.estimateActivityCost(log, registry))
            assertEquals(14.5, full.costUsd)
            assertFalse(full.lowerBound)
            assertNull(service.estimateActivityCost(log.copy(isPending = true), registry))
            assertNull(service.estimateActivityCost(log.copy(modelIdentity = null), registry)?.costUsd)
            val conflict = log.modelIdentity!!.copy(identityResolution = ModelIdentityResolution(status = ModelIdentityStatus.CONFLICT))
            assertNull(service.estimateActivityCost(log.copy(modelIdentity = conflict), registry)?.costUsd)
            assertTrue(service.estimateActivityCost(log.copy(totalTokens = 6000000), registry)!!.lowerBound)
            assertTrue(service.estimateActivityCost(log.copy(outputTokens = null, totalTokens = null), registry)!!.lowerBound)
            val before = service.revisions.value
            file.writeText("""{"vendor/exact":{"input":0,"output":0,"cache_read":0,"cache_write":0,"reasoning":0}}""")
            service.setCustomPricingSource(file.path)
            assertTrue(service.revisions.value > before)
            val free = service.estimateActivityCost(log, registry)!!
            assertEquals(0.0, free.costUsd)
            assertFalse(free.lowerBound)
            file.writeText("""{"vendor/exact":{"input":2,"output":4}}""")
            service.setCustomPricingSource(file.path)
            val missingCache = service.estimateActivityCost(log, registry)!!
            assertTrue(missingCache.lowerBound)
            assertTrue(missingCache.lowConfidence)
        } finally { root.deleteRecursively() }
    }
}
