package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.services.models.DefaultModelService
import kotlinx.coroutines.flow.MutableStateFlow

internal fun isolatedModelService(config: ConfigStore, accounts: AccountStore) = DefaultModelService(
    configStore = config,
    accounts = accounts.accountsState,
    catalogUpdates = MutableStateFlow(emptyList()),
    activeAccount = accounts::currentActiveAccount,
    rawCatalog = { "{}" }, modifiedCatalog = { _, _ -> "{}" }, fetchCatalog = { _, _ -> error("Persistence tests must not fetch catalogs") },
    discoverModels = { error("Persistence tests must not discover providers") },
    probeModel = { _, _, _ -> error("Persistence tests must not probe models") }
)
