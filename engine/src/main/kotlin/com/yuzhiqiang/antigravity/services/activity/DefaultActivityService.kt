package com.yuzhiqiang.antigravity.services.activity

import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

/** Transitional composition; owns no additional recorder, database or background job. */
class DefaultActivityService(
    repository: ActivityRepository,
    private val configStore: ConfigStore,
    override val officialModels: StateFlow<List<OfficialCatalogModel>>
) : ActivityService, ActivityRepository by repository {
    override val config get() = configStore.configState
    override val liveLogCapacity get() = ActivityRecorder.MAX_LOGS

    override suspend fun setAutoScroll(enabled: Boolean) = withContext(Dispatchers.IO) {
        configStore.updateConfig { it.copy(activityAutoScroll = enabled) }
    }
}
