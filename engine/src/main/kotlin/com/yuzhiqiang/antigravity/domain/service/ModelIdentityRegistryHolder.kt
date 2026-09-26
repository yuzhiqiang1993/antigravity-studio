package com.yuzhiqiang.antigravity.domain.service

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel

object ModelIdentityRegistryHolder {
    @Volatile
    private var registry: ModelIdentityRegistry = ModelIdentityRegistry.empty()
    private val registryRevision = java.util.concurrent.atomic.AtomicLong(0L)
    private var config: AppConfig = AppConfig()
    private var officialModels: List<OfficialCatalogModel> = emptyList()

    fun snapshot(): ModelIdentityRegistry = registry

    val revision: Long
        @Synchronized
        get() = registryRevision.get()

    @Synchronized
    fun updateConfig(value: AppConfig) {
        config = value
        registry = ModelIdentityRegistry.from(config, officialModels)
        registryRevision.incrementAndGet()
    }

    @Synchronized
    fun updateOfficialModels(value: List<OfficialCatalogModel>) {
        officialModels = value
        registry = ModelIdentityRegistry.from(config, officialModels)
        registryRevision.incrementAndGet()
    }

    @Synchronized
    fun reset() {
        config = AppConfig()
        officialModels = emptyList()
        registry = ModelIdentityRegistry.empty()
        registryRevision.incrementAndGet()
    }
}
