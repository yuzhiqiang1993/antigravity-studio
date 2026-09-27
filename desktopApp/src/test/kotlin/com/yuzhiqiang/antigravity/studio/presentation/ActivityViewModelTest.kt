package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.services.activity.DefaultActivityService
import kotlinx.coroutines.flow.MutableStateFlow
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import kotlinx.coroutines.*
import org.junit.After
import org.junit.Before
import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ActivityViewModelTest {

    private lateinit var tempDir: File
    private lateinit var configStore: ConfigStore
    private lateinit var activityRepository: com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository
    private lateinit var viewModel: ActivityViewModel
    private val testScope = CoroutineScope(Dispatchers.Default + SupervisorJob())

    @Before
    fun setUp() {
        tempDir = File.createTempFile("activity_vm_test_", "")
        tempDir.delete()
        tempDir.mkdirs()

        configStore = ConfigStore(customRootDir = tempDir)
        activityRepository = com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository(scope = testScope, liveActivityBuffer = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder)
        viewModel = ActivityViewModel(
            activityService = DefaultActivityService(activityRepository, configStore, MutableStateFlow(emptyList()), liveActivityBuffer = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder),
            scope = testScope
        )
    }

    @After
    fun tearDown() {
        runBlocking { activityRepository.close() }
        testScope.cancel()
        tempDir.deleteRecursively()
    }

    @Test
    fun testInitialState() {
        assertEquals(1, viewModel.currentPage.value)
        assertEquals(50, viewModel.pageSize.value)
        assertFalse(viewModel.isPrivacyMode.value)
    }

    @Test
    fun testPaginationControls() {
        viewModel.setPage(3)
        assertEquals(3, viewModel.currentPage.value)

        viewModel.setPageSize(100)
        assertEquals(100, viewModel.pageSize.value)
        assertEquals(1, viewModel.currentPage.value)

        viewModel.setPage(5)
        assertEquals(5, viewModel.currentPage.value)

        viewModel.jumpToLatestPage()
        assertEquals(1, viewModel.currentPage.value)
    }

    @Test
    fun testTogglePrivacyMode() {
        assertFalse(viewModel.isPrivacyMode.value)
        viewModel.togglePrivacyMode()
        assertTrue(viewModel.isPrivacyMode.value)
        viewModel.togglePrivacyMode()
        assertFalse(viewModel.isPrivacyMode.value)
    }

    @Test
    fun testAutoScrollSetting() = runBlocking {
        viewModel.setAutoScroll(false).join()
        assertEquals(false, configStore.currentConfig.activityAutoScroll)

        viewModel.setAutoScroll(true).join()
        assertEquals(true, configStore.currentConfig.activityAutoScroll)
    }

    @Test
    fun failedPersistenceKeepsPublishedConfigurationUnchanged() = runBlocking {
        val original = configStore.currentConfig
        configStore.configFile.delete()
        configStore.configFile.mkdir()
        try {
            viewModel.setAutoScroll(!original.activityAutoScroll).join()
            assertEquals(original, viewModel.config.value)
            assertEquals(com.yuzhiqiang.antigravity.ui.components.NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        } finally {
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun testCrossViewModelPrivacyModeSynchronization() {
        val repo = com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository(scope = testScope, liveActivityBuffer = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder)
        val vm1 = ActivityViewModel(activityService = DefaultActivityService(repo, configStore, MutableStateFlow(emptyList()), liveActivityBuffer = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder), scope = testScope)
        val vm2 = ActivityViewModel(activityService = DefaultActivityService(repo, configStore, MutableStateFlow(emptyList()), liveActivityBuffer = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder), scope = testScope)

        assertFalse(vm1.isPrivacyMode.value)
        assertFalse(vm2.isPrivacyMode.value)

        vm1.togglePrivacyMode()
        assertTrue(vm1.isPrivacyMode.value)
        assertTrue(vm2.isPrivacyMode.value)

        vm2.togglePrivacyMode()
        assertFalse(vm1.isPrivacyMode.value)
        assertFalse(vm2.isPrivacyMode.value)
    }
}
