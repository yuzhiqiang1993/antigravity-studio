package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.runBlocking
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
    private lateinit var viewModel: ActivityViewModel
    private val testScope = CoroutineScope(Dispatchers.Default + SupervisorJob())

    @Before
    fun setUp() {
        tempDir = File.createTempFile("activity_vm_test_", "")
        tempDir.delete()
        tempDir.mkdirs()

        configStore = ConfigStore(customRootDir = tempDir)
        viewModel = ActivityViewModel(configStore = configStore, scope = testScope)
    }

    @After
    fun tearDown() {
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
        viewModel.setActivityPage(3)
        assertEquals(3, viewModel.currentPage.value)

        viewModel.setActivityPageSize(100)
        assertEquals(100, viewModel.pageSize.value)
        assertEquals(1, viewModel.currentPage.value)

        viewModel.setActivityPage(5)
        assertEquals(5, viewModel.currentPage.value)

        viewModel.jumpToLatestActivityPage()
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
        viewModel.setActivityAutoScroll(false).join()
        assertEquals(false, configStore.currentConfig.activityAutoScroll)

        viewModel.setActivityAutoScroll(true).join()
        assertEquals(true, configStore.currentConfig.activityAutoScroll)
    }

    @Test
    fun testCrossViewModelPrivacyModeSynchronization() {
        val repo = com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository(scope = testScope)
        val vm1 = ActivityViewModel(configStore = configStore, activityRepository = repo, scope = testScope)
        val vm2 = ActivityViewModel(configStore = configStore, activityRepository = repo, scope = testScope)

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
