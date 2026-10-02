package com.yuzhiqiang.antigravity.services.doctor

import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.DoctorNetworkPort
import com.yuzhiqiang.antigravity.contracts.port.DoctorProxyPort
import com.yuzhiqiang.antigravity.contracts.port.HostOperations
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.domain.model.doctor.*
import com.yuzhiqiang.antigravity.domain.model.CompressionPolicyTargetType
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlinx.coroutines.*

class DoctorEngine(
    private val configStore: ConfigRepository,
    private val hostOperations: HostOperations,
    private val proxyPort: DoctorProxyPort,
    private val networkPort: DoctorNetworkPort
) : DoctorService {
    override suspend fun diagnose(): DoctorReport = withContext(Dispatchers.IO) {
        val config = configStore.currentConfig
        val language = com.yuzhiqiang.antigravity.i18n.AppLanguage.fromCode(config.language)
        val s = language.strings
        val isProxyRunning = proxyPort.isRunning.value
        val actualPort = if (isProxyRunning) proxyPort.actualPort.value else config.proxyPort

        suspend fun check(category: DoctorCheckCategory, title: String, block: suspend () -> List<DoctorCheckItem>) =
            runCatchingCancellable { block() }.getOrElse { error ->
                listOf(DoctorCheckItem(
                    id = "check.${category.name.lowercase()}.failed",
                    category = category,
                    title = title,
                    status = DoctorCheckStatus.FAILED,
                    message = error.message ?: s.commonError
                ))
            }

        coroutineScope {
            val proxyDeferred = async { check(DoctorCheckCategory.PROXY, s.doctorCategoryProxy) { checkProxy(s, actualPort, isProxyRunning) } }
            val networkDeferred = async { check(DoctorCheckCategory.NETWORK, s.doctorCategoryNetwork) { checkNetwork(s, config) } }
            val providerDeferred = async { check(DoctorCheckCategory.PROVIDER, s.doctorCategoryProvider) { checkProviders(s, config) } }
            val hostDeferred = async { check(DoctorCheckCategory.HOST, s.doctorCategoryHost) { checkHosts(s, config, actualPort, isProxyRunning) } }

            val items = proxyDeferred.await() + networkDeferred.await() + providerDeferred.await() + hostDeferred.await()

            val overallStatus = when {
                items.any { it.status == DoctorCheckStatus.FAILED } -> DoctorCheckStatus.FAILED
                items.any { it.status == DoctorCheckStatus.WARNING } -> DoctorCheckStatus.WARNING
                else -> DoctorCheckStatus.PASSED
            }

            DoctorReport(
                items = items,
                overallStatus = overallStatus
            )
        }
    }

    private fun checkProxy(
        s: com.yuzhiqiang.antigravity.i18n.Strings,
        actualPort: Int,
        isProxyRunning: Boolean
    ): List<DoctorCheckItem> {
        val items = mutableListOf<DoctorCheckItem>()
        if (!isProxyRunning) {
            items.add(
                DoctorCheckItem(
                    id = "proxy.not_running",
                    category = DoctorCheckCategory.PROXY,
                    title = s.doctorCheckProxyStoppedTitle,
                    status = DoctorCheckStatus.FAILED,
                    message = s.doctorCheckProxyStoppedMsg(actualPort),
                    suggestion = s.doctorCheckProxyStoppedSugg,
                    autoFixable = true,
                    fixAction = DoctorFixAction.StartProxy
                )
            )
        } else {
            val isTcpConnectable = proxyPort.isTcpConnectable(actualPort)

            if (isTcpConnectable) {
                items.add(
                    DoctorCheckItem(
                        id = "proxy.healthy",
                        category = DoctorCheckCategory.PROXY,
                        title = s.doctorCheckProxyOkTitle,
                        status = DoctorCheckStatus.PASSED,
                        message = s.doctorCheckProxyOkMsg(actualPort)
                    )
                )
            } else {
                items.add(
                    DoctorCheckItem(
                        id = "proxy.unreachable",
                        category = DoctorCheckCategory.PROXY,
                        title = s.doctorCheckProxyUnreachableTitle,
                        status = DoctorCheckStatus.FAILED,
                        message = s.doctorCheckProxyUnreachableMsg(actualPort),
                        suggestion = s.doctorCheckProxyUnreachableSugg,
                        autoFixable = true,
                        fixAction = DoctorFixAction.StartProxy
                    )
                )
            }
        }
        return items
    }

    private suspend fun checkNetwork(
        s: com.yuzhiqiang.antigravity.i18n.Strings,
        config: com.yuzhiqiang.antigravity.domain.model.AppConfig
    ): List<DoctorCheckItem> {
        val items = mutableListOf<DoctorCheckItem>()
        val outboundConfig = config.outboundProxy
        val inspection = networkPort.inspectOutboundProxy(outboundConfig)
        val networkResult = networkPort.testOutboundProxy(outboundConfig)

        val modeLabel = when (outboundConfig.mode) {
            com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode.AUTO -> s.settingsOutboundAuto
            com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode.DIRECT -> s.settingsOutboundDirect
            com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode.SYSTEM -> s.settingsOutboundSystem
            com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode.MANUAL -> s.settingsOutboundManual
        }

        if (networkResult.success) {
            val endpoint = networkResult.endpoint
            val routeDesc = when {
                networkResult.fellBackToDirect -> s.doctorCheckNetworkFallbackRouteDesc
                networkResult.direct -> s.doctorCheckNetworkDirectRouteDesc
                endpoint != null -> "${endpoint.protocol.name} ${endpoint.address}"
                else -> s.doctorCheckNetworkDirectRouteDesc
            }

            if (networkResult.fellBackToDirect) {
                items.add(
                    DoctorCheckItem(
                        id = "network.official_cloud_code.fallback",
                        category = DoctorCheckCategory.NETWORK,
                        title = s.doctorCheckNetworkOkTitle,
                        status = DoctorCheckStatus.WARNING,
                        message = s.doctorCheckNetworkFallbackMsg(networkResult.latencyMs, modeLabel),
                        suggestion = s.doctorCheckNetworkFallbackSugg,
                        autoFixable = true,
                        fixAction = DoctorFixAction.OpenNetworkSettings
                    )
                )
            } else {
                items.add(
                    DoctorCheckItem(
                        id = "network.official_cloud_code.healthy",
                        category = DoctorCheckCategory.NETWORK,
                        title = s.doctorCheckNetworkOkTitle,
                        status = DoctorCheckStatus.PASSED,
                        message = s.doctorCheckNetworkOkWithRouteMsg(networkResult.latencyMs, modeLabel, routeDesc)
                    )
                )
            }
        } else {
            items.add(
                DoctorCheckItem(
                    id = "network.official_cloud_code.unreachable",
                    category = DoctorCheckCategory.NETWORK,
                    title = s.doctorCheckNetworkFailedTitle,
                    status = DoctorCheckStatus.FAILED,
                    message = s.doctorCheckNetworkFailedWithModeMsg(
                        networkResult.error ?: "HTTP ${networkResult.statusCode ?: 502}",
                        modeLabel
                    ),
                    suggestion = s.doctorCheckNetworkFailedSugg,
                    autoFixable = true,
                    fixAction = DoctorFixAction.OpenNetworkSettings
                )
            )
        }

        if (outboundConfig.mode == com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode.SYSTEM &&
            inspection.systemProxies.isEmpty() &&
            !outboundConfig.fallbackToDirect
        ) {
            items.add(
                DoctorCheckItem(
                    id = "network.outbound_proxy.no_system_proxy",
                    category = DoctorCheckCategory.NETWORK,
                    title = s.doctorCheckProxyConfigIssueTitle,
                    status = DoctorCheckStatus.WARNING,
                    message = s.doctorCheckProxyConfigNoSystemMsg,
                    suggestion = s.doctorCheckProxyConfigNoSystemSugg,
                    autoFixable = true,
                    fixAction = DoctorFixAction.OpenNetworkSettings
                )
            )
        }
        return items
    }

    private suspend fun checkProviders(
        s: com.yuzhiqiang.antigravity.i18n.Strings,
        config: com.yuzhiqiang.antigravity.domain.model.AppConfig
    ): List<DoctorCheckItem> {
        val items = mutableListOf<DoctorCheckItem>()
        val enabledProviders = config.providers.filter { it.enabled }
        if (enabledProviders.isEmpty()) {
            items.add(
                DoctorCheckItem(
                    id = "config.no_enabled_providers",
                    category = DoctorCheckCategory.CONFIG,
                    title = s.doctorCheckNoProvidersTitle,
                    status = DoctorCheckStatus.WARNING,
                    message = s.doctorCheckNoProvidersMsg,
                    suggestion = s.doctorCheckNoProvidersSugg,
                    autoFixable = true,
                    fixAction = DoctorFixAction.OpenAddProvider
                )
            )
        } else {
            for (provider in enabledProviders) {
                val providerBindings = config.providerModelBindings.filter { binding ->
                    binding.providerConfigId == provider.id && binding.enabled
                }
                if (providerBindings.isEmpty()) {
                    items.add(
                        DoctorCheckItem(
                            id = "provider.${provider.id}.no_models",
                            category = DoctorCheckCategory.PROVIDER,
                            title = s.doctorCheckProviderNoModelsTitle(provider.name),
                            status = DoctorCheckStatus.WARNING,
                            message = s.doctorCheckProviderNoModelsMsg,
                            suggestion = s.doctorCheckProviderNoModelsSugg,
                            autoFixable = true,
                            fixAction = DoctorFixAction.OpenAddProvider
                        )
                    )
                } else {
                    diagnoseProvider(provider, providerBindings, items, s)
                }
            }
        }
        return items
    }

    private fun checkHosts(
        s: com.yuzhiqiang.antigravity.i18n.Strings,
        config: com.yuzhiqiang.antigravity.domain.model.AppConfig,
        actualPort: Int,
        isProxyRunning: Boolean
    ): List<DoctorCheckItem> {
        val items = mutableListOf<DoctorCheckItem>()
        val ideStatus = hostOperations.inspect("ide", actualPort, isProxyRunning, config.customHostPaths)
        if (ideStatus.isInstalled) {
            when {
                ideStatus.needsUpdate -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.ide.mismatch",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckIdeMismatchTitle,
                            status = DoctorCheckStatus.WARNING,
                            message = s.doctorCheckIdeMismatchMsg(
                                ideStatus.configuredEndpoint ?: s.commonUnknown,
                                actualPort
                            ),
                            suggestion = s.doctorCheckIdeMismatchSugg,
                            autoFixable = true,
                            fixAction = DoctorFixAction.UpdateIdeSettings
                        )
                    )
                }

                ideStatus.isProxyActive -> {
                    val statusMsg = if (ideStatus.isRunning) s.doctorCheckIdeRunningSuffix else ""
                    items.add(
                        DoctorCheckItem(
                            id = "host.ide.healthy",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckIdeOkTitle,
                            status = DoctorCheckStatus.PASSED,
                            message = s.doctorCheckIdeOkMsg(actualPort, statusMsg)
                        )
                    )
                }

                else -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.ide.official",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckIdeOfficialTitle,
                            status = DoctorCheckStatus.INFO,
                            message = s.doctorCheckIdeOfficialMsg,
                            autoFixable = true,
                            fixAction = DoctorFixAction.RepairIdeSettings
                        )
                    )
                }
            }
        }

        val appStatus = hostOperations.inspect("app", actualPort, isProxyRunning, config.customHostPaths)
        if (appStatus.isInstalled) {
            when {
                appStatus.needsUpdate -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.app.mismatch",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckAppMismatchTitle,
                            status = DoctorCheckStatus.WARNING,
                            message = s.doctorCheckAppMismatchMsg(
                                appStatus.configuredEndpoint ?: s.commonUnknown,
                                actualPort
                            ),
                            suggestion = s.doctorCheckAppMismatchSugg,
                            autoFixable = true,
                            fixAction = DoctorFixAction.UpdateAppEnvironment
                        )
                    )
                }

                appStatus.isProxyActive -> {
                    val statusMsg = if (appStatus.isRunning) s.doctorCheckAppRunningSuffix else ""
                    items.add(
                        DoctorCheckItem(
                            id = "host.app.healthy",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckAppOkTitle,
                            status = DoctorCheckStatus.PASSED,
                            message = s.doctorCheckAppOkMsg(actualPort, statusMsg)
                        )
                    )
                }

                else -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.app.official",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckAppOfficialTitle,
                            status = DoctorCheckStatus.INFO,
                            message = s.doctorCheckAppOfficialMsg,
                            autoFixable = true,
                            fixAction = DoctorFixAction.RepairAppEnvironment
                        )
                    )
                }
            }
        }

        val cliStatus = hostOperations.inspect("cli", actualPort, isProxyRunning, config.customHostPaths)
        if (cliStatus.isInstalled) {
            when {
                cliStatus.needsUpdate -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.cli.mismatch",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckCliMismatchTitle,
                            status = DoctorCheckStatus.WARNING,
                            message = s.doctorCheckCliMismatchMsg(
                                cliStatus.configuredEndpoint ?: s.commonUnknown,
                                actualPort
                            ),
                            suggestion = s.doctorCheckCliMismatchSugg,
                            autoFixable = true,
                            fixAction = DoctorFixAction.UpdateCliConfig
                        )
                    )
                }

                cliStatus.isProxyActive -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.cli.healthy",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckCliOkTitle,
                            status = DoctorCheckStatus.PASSED,
                            message = s.doctorCheckCliOkMsg(actualPort)
                        )
                    )
                }

                else -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.cli.official",
                            category = DoctorCheckCategory.HOST,
                            title = s.doctorCheckCliOfficialTitle,
                            status = DoctorCheckStatus.INFO,
                            message = s.doctorCheckCliOfficialMsg
                        )
                    )
                }
            }
        }

        val extensionStatus = hostOperations.inspect("extension", actualPort, isProxyRunning, config.customHostPaths)
        if (extensionStatus.isInstalled) {
            when {
                extensionStatus.needsUpdate -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.extension.mismatch",
                            category = DoctorCheckCategory.HOST,
                            title = s.hostExtensionTitle + " " + s.hostStatusNeedsUpdate,
                            status = DoctorCheckStatus.WARNING,
                            message = "${extensionStatus.configuredEndpoint ?: s.commonUnknown} -> $actualPort",
                            suggestion = s.hostExtensionPendingUpdate(actualPort),
                            autoFixable = true,
                            fixAction = DoctorFixAction.UpdateExtensionSettings
                        )
                    )
                }

                extensionStatus.isProxyActive -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.extension.healthy",
                            category = DoctorCheckCategory.HOST,
                            title = s.hostExtensionTitle + " " + s.hostStatusActive,
                            status = DoctorCheckStatus.PASSED,
                            message = s.hostExtensionActiveDesc
                        )
                    )
                }

                else -> {
                    items.add(
                        DoctorCheckItem(
                            id = "host.extension.official",
                            category = DoctorCheckCategory.HOST,
                            title = s.hostExtensionTitle + " " + s.hostStatusInactive,
                            status = DoctorCheckStatus.INFO,
                            message = s.hostExtensionOfficialDirectDesc,
                            autoFixable = true,
                            fixAction = DoctorFixAction.RepairExtensionSettings
                        )
                    )
                }
            }
        }
        return items
    }

    private suspend fun diagnoseProvider(
        provider: Provider,
        providerBindings: List<ProviderModelBinding>,
        items: MutableList<DoctorCheckItem>,
        s: com.yuzhiqiang.antigravity.i18n.Strings
    ) {
        val catalogIds = networkPort.fetchProviderModels(provider)
            .map(::normalizeModelReference)
            .toSet()
        if (catalogIds.isNotEmpty()) {
            val invalidModels = providerBindings
                .filter { binding -> normalizeModelReference(binding.providerModelId) !in catalogIds }
                .map(ProviderModelBinding::providerModelId)
            if (invalidModels.isNotEmpty()) {
                items += DoctorCheckItem(
                    id = "provider.${provider.id}.invalid_models",
                    category = DoctorCheckCategory.PROVIDER,
                    title = s.doctorCheckProviderInvalidModelsTitle(provider.name),
                    status = DoctorCheckStatus.FAILED,
                    message = s.doctorCheckProviderInvalidModelsMsg(invalidModels.joinToString(", ")),
                    suggestion = s.doctorCheckProviderInvalidModelsSugg,
                    autoFixable = true,
                    fixAction = DoctorFixAction.PruneInvalidModels(provider.id, invalidModels)
                )
            } else {
                items += DoctorCheckItem(
                    id = "provider.${provider.id}.healthy",
                    category = DoctorCheckCategory.PROVIDER,
                    title = s.doctorCheckProviderOkTitle(provider.name),
                    status = DoctorCheckStatus.PASSED,
                    message = s.doctorCheckProviderOkMsg(providerBindings.size)
                )
            }
            return
        }

        val connection = networkPort.testProvider(provider)
        if (connection.success) {
            items += DoctorCheckItem(
                id = "provider.${provider.id}.catalog_unavailable",
                category = DoctorCheckCategory.PROVIDER,
                title = s.doctorCheckProviderUnverifiedTitle(provider.name),
                status = DoctorCheckStatus.WARNING,
                message = s.doctorCheckProviderUnverifiedMsg,
                suggestion = s.doctorCheckProviderUnverifiedSugg
            )
        } else {
            items += DoctorCheckItem(
                id = "provider.${provider.id}.unreachable",
                category = DoctorCheckCategory.PROVIDER,
                title = s.doctorCheckProviderNoModelsTitle(provider.name),
                status = DoctorCheckStatus.FAILED,
                message = s.doctorCheckNetworkFailedMsg(connection.error ?: "HTTP ${connection.statusCode}"),
                suggestion = s.doctorCheckProviderNoModelsSugg
            )
        }
    }

    private fun pruneInvalidModels(action: DoctorFixAction.PruneInvalidModels): Boolean {
        val invalidIds = action.invalidModelIds.map(::normalizeModelReference).toSet()
        configStore.updateConfig { current ->
            val removedBindings = current.providerModelBindings.filter { binding ->
                binding.providerConfigId == action.providerId &&
                        normalizeModelReference(binding.providerModelId) in invalidIds
            }
            val removedBindingIds = removedBindings.map(ProviderModelBinding::bindingId).toSet()
            val removedVariantIds = current.modelRouteVariants
                .filter { variant -> variant.bindingId in removedBindingIds }
                .mapTo(mutableSetOf()) { variant -> variant.variantId }
            current.copy(
                providerModelBindings = current.providerModelBindings.filterNot { binding ->
                    binding.bindingId in removedBindingIds
                },
                modelRouteVariants = current.modelRouteVariants.filterNot { variant ->
                    variant.variantId in removedVariantIds
                },
                compressionPolicyAssignments = current.compressionPolicyAssignments.filterNot { assignment ->
                    when (assignment.targetType) {
                        CompressionPolicyTargetType.PROVIDER_MODEL_BINDING -> assignment.targetId in removedBindingIds
                        CompressionPolicyTargetType.MODEL_ROUTE_VARIANT -> assignment.targetId in removedVariantIds
                        CompressionPolicyTargetType.OFFICIAL_CATALOG_MODEL -> false
                    }
                }
            )
        }
        return true
    }

    private fun normalizeModelReference(value: String): String {
        return value.trim().removePrefix("models/")
    }

    override suspend fun autoFix(action: DoctorFixAction): Boolean = withContext(Dispatchers.IO) {
        val port = if (proxyPort.isRunning.value) {
            proxyPort.actualPort.value
        } else {
            configStore.currentConfig.proxyPort
        }
        try {
            when (action) {
                is DoctorFixAction.StartProxy -> {
                    proxyPort.start(configStore.currentConfig.proxyPort).isSuccess
                }

                is DoctorFixAction.RepairIdeSettings -> {
                    hostOperations.setIntegration("ide", true, port, configStore.currentConfig.customHostPaths["ide"]).isSuccess
                }

                is DoctorFixAction.RepairAppEnvironment -> {
                    hostOperations.setIntegration("app", true, port, configStore.currentConfig.customHostPaths["app"]).isSuccess
                }

                is DoctorFixAction.UpdateIdeSettings -> {
                    val ok = hostOperations.setIntegration("ide", true, port, configStore.currentConfig.customHostPaths["ide"]).isSuccess
                    if (ok && hostOperations.isRunning("ide", configStore.currentConfig.customHostPaths["ide"])) {
                        hostOperations.process("ide", HostProcessAction.RESTART, port, configStore.currentConfig.customHostPaths["ide"])
                    }
                    ok
                }

                is DoctorFixAction.UpdateAppEnvironment -> {
                    hostOperations.setIntegration("app", true, port, configStore.currentConfig.customHostPaths["app"]).isSuccess
                }

                is DoctorFixAction.UpdateCliConfig -> {
                    hostOperations.setIntegration("cli", true, port, configStore.currentConfig.customHostPaths["cli"]).isSuccess
                }

                is DoctorFixAction.ResetIdeHostToOfficial -> {
                    val ok = hostOperations.setIntegration("ide", false, port, configStore.currentConfig.customHostPaths["ide"]).isSuccess
                    if (ok && hostOperations.isRunning("ide", configStore.currentConfig.customHostPaths["ide"])) {
                        hostOperations.process("ide", HostProcessAction.RESTART, port, configStore.currentConfig.customHostPaths["ide"])
                    }
                    ok
                }

                is DoctorFixAction.ResetAppHostToOfficial -> {
                    hostOperations.setIntegration("app", false, port, configStore.currentConfig.customHostPaths["app"]).isSuccess
                }

                is DoctorFixAction.ResetCliHostToOfficial -> {
                    hostOperations.setIntegration("cli", false, port, configStore.currentConfig.customHostPaths["cli"]).isSuccess
                }

                is DoctorFixAction.RepairExtensionSettings -> {
                    hostOperations.setIntegration("extension", true, port, configStore.currentConfig.customHostPaths["extension"]).isSuccess
                }

                is DoctorFixAction.UpdateExtensionSettings -> {
                    hostOperations.setIntegration("extension", true, port, configStore.currentConfig.customHostPaths["extension"]).isSuccess
                }

                is DoctorFixAction.ResetExtensionHostToOfficial -> {
                    hostOperations.setIntegration("extension", false, port, configStore.currentConfig.customHostPaths["extension"]).isSuccess
                }

                is DoctorFixAction.RestartIdeHost -> {
                    hostOperations.process("ide", HostProcessAction.RESTART, port, configStore.currentConfig.customHostPaths["ide"])
                }

                is DoctorFixAction.RestartAppHost -> {
                    val configured = hostOperations.configuredAppLaunchEndpoint().getOrThrow()
                    if (configured != null && !proxyPort.isRunning.value) false
                    else hostOperations.process("app", HostProcessAction.RESTART, port, configStore.currentConfig.customHostPaths["app"])
                }

                is DoctorFixAction.PruneInvalidModels -> {
                    pruneInvalidModels(action)
                }

                is DoctorFixAction.RetestNetwork -> {
                    networkPort.testOfficialService()
                }

                else -> false
            }
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            false
        }
    }
}
