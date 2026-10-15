package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchHostOperations
import com.yuzhiqiang.antigravity.contracts.port.HostAccountProbePort
import com.yuzhiqiang.antigravity.contracts.port.HostOperations
import com.yuzhiqiang.antigravity.contracts.port.PortProcessProbe
import com.yuzhiqiang.antigravity.contracts.port.ParentSessionQuery
import com.yuzhiqiang.antigravity.contracts.port.UpdateInstallerPort
import com.yuzhiqiang.antigravity.contracts.port.UsageScannerPort
import com.yuzhiqiang.antigravity.core.lifecycle.AppCloseable
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.session.title.SessionAiTitleService
import com.yuzhiqiang.antigravity.host.HostProcessOperations
import com.yuzhiqiang.antigravity.host.credentials.DefaultAccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.host.credentials.DefaultHostAccountProbePort
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.host.lifecycle.DefaultAccountSwitchHostOperations
import com.yuzhiqiang.antigravity.host.process.DefaultPortProcessProbe
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.host.session.source.IdeSessionStorageHelper
import com.yuzhiqiang.antigravity.host.session.source.ParentSessionResolver
import com.yuzhiqiang.antigravity.host.usage.UsageLogScanner
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.studio.update.AppUpdateInstaller
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.network.HostUserAgentProvider
import org.koin.dsl.module

val hostModule = module {
    single<HostOperations>(createdAtStart = true) {
        HostUserAgentProvider.versionResolver = {
            AppHostManager.detectVersion()
                ?: CliHostManager.detectVersion()
                ?: IdeHostManager.detectVersion()
        }
        HostProcessOperations()
    }

    single<PortProcessProbe>(createdAtStart = true) {
        DefaultPortProcessProbe().also { PortHostTracker.processProbe = it }
    }

    single { OfficialCredentialsStore() }

    single<UsageScannerPort> {
        UsageLogScanner()
    }

    single<AccountSwitchHostOperations> {
        DefaultAccountSwitchHostOperations
    }

    single<AccountSwitchCredentialOperations> {
        DefaultAccountSwitchCredentialOperations(
            officialCredentialsStore = get()
        )
    }

    single<HostAccountProbePort> {
        DefaultHostAccountProbePort(
            officialCredentialsStore = get()
        )
    }

    single { HostActiveStateHolder() }

    single<ParentSessionQuery>(createdAtStart = true) {
        val query = ParentSessionResolver
        ActivityRecorder.parentSessionQuery = query
        ClientSourceDetector.vsCodeSessionChecker = {
            IdeSessionStorageHelper.isKnownVsCodeSession(it)
        }
        query
    }

    single<com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe>(createdAtStart = true) {
        val probe = com.yuzhiqiang.antigravity.host.session.source.DefaultSessionActivityProbe()
        ActivityRecorder.sessionActivityProbe = probe
        AppLifecycle.register(AppCloseable.of("SessionActivityProbe", priority = 74, timeoutMs = 2000L) {
            ActivityRecorder.resetActiveTracking()
            probe.close()
        })
        probe
    }

    single<SessionRepository> {
        val titleService = get<SessionAiTitleService>()
        SessionRepositoryImpl(
            dispatchers = get(),
            aiTitleSuggester = { sessionId, currentTitle, transcriptFile, taskFile, dbFile, cliHistoryFile, planFile, walkthroughFile, workspaceName, languageCode, rejectedTitles ->
                titleService.suggestTitle(
                    sessionId = sessionId,
                    currentTitle = currentTitle,
                    transcriptFile = transcriptFile,
                    taskFile = taskFile,
                    dbFile = dbFile,
                    cliHistoryFile = cliHistoryFile,
                    planFile = planFile,
                    walkthroughFile = walkthroughFile,
                    workspaceName = workspaceName,
                    isZh = languageCode.startsWith("zh", ignoreCase = true),
                    rejectedTitles = rejectedTitles
                )
            }
        )
    }

    single<UpdateInstallerPort> {
        AppUpdateInstaller
    }
}
