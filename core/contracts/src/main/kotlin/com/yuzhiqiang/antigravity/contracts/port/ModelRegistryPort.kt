package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import java.util.concurrent.atomic.AtomicLong

/**
 * 模型注册表端口契约，隔离模型目录与标识解析快照的有状态维护。
 */
interface ModelRegistryPort {
    fun snapshot(): ModelIdentityRegistry
    val revision: Long
    fun updateConfig(value: AppConfig)
    fun updateOfficialModels(value: List<OfficialCatalogModel>)
    fun reset()

    companion object {
        @Volatile
        var defaultInstance: ModelRegistryPort = DefaultModelRegistryPort()
    }
}

class DefaultModelRegistryPort : ModelRegistryPort {
    @Volatile
    private var registry: ModelIdentityRegistry = ModelIdentityRegistry.empty()
    private val registryRevision = AtomicLong(0L)
    private var config: AppConfig = AppConfig()
    private var officialModels: List<OfficialCatalogModel> = emptyList()

    override fun snapshot(): ModelIdentityRegistry = registry

    override val revision: Long
        @Synchronized
        get() = registryRevision.get()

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
