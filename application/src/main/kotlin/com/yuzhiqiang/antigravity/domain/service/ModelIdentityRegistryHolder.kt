package com.yuzhiqiang.antigravity.domain.service

import com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel

object ModelIdentityRegistryHolder {
    var port: ModelRegistryPort
        get() = ModelRegistryPort.defaultInstance
        set(value) { ModelRegistryPort.defaultInstance = value }

    fun snapshot(): ModelIdentityRegistry = port.snapshot()

    val revision: Long
        get() = port.revision

    fun updateConfig(value: AppConfig) {
        port.updateConfig(value)
    }

    fun updateOfficialModels(value: List<OfficialCatalogModel>) {
        port.updateOfficialModels(value)
    }

    fun reset() {
        port.reset()
    }
}
