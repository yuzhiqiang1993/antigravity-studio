package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry

class FakeModelRegistry : ModelRegistryPort {
    private var config = AppConfig()
    private var models: List<OfficialCatalogModel> = emptyList()
    override var revision: Long = 0L
        private set

    override fun snapshot() = ModelIdentityRegistry.from(config, models)
    override fun updateConfig(value: AppConfig) { config = value; revision++ }
    override fun updateOfficialModels(value: List<OfficialCatalogModel>) { models = value; revision++ }
    override fun reset() { config = AppConfig(); models = emptyList(); revision++ }
}
