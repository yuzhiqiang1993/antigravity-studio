package com.yuzhiqiang.antigravity.services.models

import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry

import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel

class ModelIdentityRegistryHolder : ModelRegistryPort {
    @Volatile private var registry = ModelIdentityRegistry.empty()
    private val registryRevision = java.util.concurrent.atomic.AtomicLong()
    private var config = AppConfig()
    private var officialModels: List<OfficialCatalogModel> = emptyList()

    override fun snapshot(): ModelIdentityRegistry = registry
    override val revision: Long get() = registryRevision.get()

    @Synchronized
    override fun updateConfig(value: AppConfig) {
        config = value
        registry = ModelIdentityRegistry.from(config, officialModels)
        registryRevision.incrementAndGet()
    }

    @Synchronized
    override fun updateOfficialModels(value: List<OfficialCatalogModel>) {
        officialModels = value
        registry = ModelIdentityRegistry.from(config, officialModels)
        registryRevision.incrementAndGet()
    }

    @Synchronized
    override fun reset() {
        config = AppConfig()
        officialModels = emptyList()
        registry = ModelIdentityRegistry.empty()
        registryRevision.incrementAndGet()
    }
}
