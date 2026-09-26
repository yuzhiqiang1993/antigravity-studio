package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry

/**
 * 模型注册表端口契约，隔离模型目录与标识解析快照的有状态维护。
 */
interface ModelRegistryPort {
    fun snapshot(): ModelIdentityRegistry
    val revision: Long
    fun updateConfig(value: AppConfig)
    fun updateOfficialModels(value: List<OfficialCatalogModel>)
    fun reset()

}
