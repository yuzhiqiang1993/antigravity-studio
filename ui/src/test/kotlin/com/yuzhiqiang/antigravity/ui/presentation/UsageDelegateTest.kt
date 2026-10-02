package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageService
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlin.test.*

class UsageDelegateTest {
    private suspend fun withPage(action: suspend (FakeUsageService, UsageViewModel) -> Unit) {
        UiEventBus.dismissNotice()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val service = FakeUsageService()
        try {
            action(service, UsageViewModel(UsageDelegate(scope, service)))
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun constructionSharesStreamsAndDoesNotStartScanning() = runBlocking {
        withPage { service, page ->
            assertSame(service.usageStats, page.usageStats)
            assertSame(service.autoRefreshInterval, page.autoRefreshInterval)
            assertEquals(60, UsageService.DEFAULT_AUTO_REFRESH_INTERVAL_SECONDS)
            assertEquals(60, page.autoRefreshInterval.value)
            assertTrue(service.refreshes.isEmpty())
            page.setAutoRefreshInterval(30)
            assertEquals(30, service.autoRefreshInterval.value)
            page.setAutoRefreshInterval(-10)
            assertEquals(0, service.autoRefreshInterval.value)
            assertTrue(service.refreshes.isEmpty())
        }
    }

    @Test
    fun userFiltersAndRefreshUseContract() = runBlocking {
        withPage { service, page ->
            page.toggleSource("ide")
            assertEquals(setOf("ide"), service.selectedSources.value)
            page.toggleSource("cli")
            assertEquals(setOf("ide", "cli"), service.selectedSources.value)
            page.toggleSource("all")
            assertEquals(setOf("all"), service.selectedSources.value)
            page.setSelectedModel("test-model")
            assertEquals("test-model", page.selectedModel.value)
            page.refresh(true)
            assertEquals(listOf(true), service.refreshes)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun pricingWritesRemainOrderedAndFailuresDoNotEscape() = runBlocking {
        withPage { service, page ->
            val entered = CompletableDeferred<Unit>()
            val resume = CompletableDeferred<Unit>()
            service.beforeSave = {
                if (!entered.isCompleted) {
                    entered.complete(Unit)
                    resume.await()
                }
            }
            val first = page.updateCustomPricingPath("first.json")
            withTimeout(3.seconds) { entered.await() }
            val second = page.updateCustomPricingPath(null)
            assertTrue(service.prices.isEmpty())
            resume.complete(Unit)
            withTimeout(3.seconds) { joinAll(first, second) }
            assertEquals(listOf("first.json", null), service.prices)
            service.beforeSave = { error("save failed") }
            page.updateCustomPricingPath("failed.json").join()
            assertEquals(listOf("first.json", null), service.prices)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }
}
