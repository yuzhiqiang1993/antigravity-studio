package com.yuzhiqiang.antigravity.i18n.sections

interface CoreStrings {
    val appName: String
    val appSubtitle: String

    // Navigation & Sidebar
    val navOverview: String
    val navAccounts: String
    val navModels: String
    val navActivity: String
    val navSessions: String
    val navSettings: String
    val navDoctor: String
    val sidebarCollapse: String
    val sidebarExpand: String

    // Accounts Screen
    val accountsTitle: String
    val accountsSubtitle: String
    val accountsAddAccount: String
    val accountsAddViaBrowser: String
    val accountsAddViaToken: String
    val accountsActiveInIde: String
    val accountsSetActive: String
    val accountsDelete: String
    val accountsRefreshToken: String
    val accountsCopyToken: String
    val accountsEmptyState: String
    val accountsEmptyDesc: String
    val accountsTokenExpiringSoon: String
    val accountsTokenExpired: String
    val accountsTokenHealthy: String
    val accountsExpiresIn: String
    val accountsAddDialogTitle: String
    val accountsAddDialogBrowserDesc: String
    val accountsAddDialogTokenDesc: String
    val accountsAddDialogTokenPlaceholder: String
    val accountsWaitingBrowserAuth: String
    val accountsAuthSuccess: String
    val accountsAuthFailed: String
    val accountsCopiedEmail: String
    fun accountsEmailTooltip(email: String): String
    val accountsBadgeHostPrimary: String
    val accountsBadgeSuspended: String
    fun accountsBadgeHostSuspended(baseLabel: String): String
    val accountsBadgeHostSuspendedTooltip: String
    val accountsBadgeNoCandidate: String
    val accountsBadgeStandbyReady: String
    val accountsBadgeServingActive: String
    val accountsBadgeDisabled: String
    val accountsRelayQuotaUnknown: String
    val accountsBadgeRelayServing: String
    val accountsBadgePrimaryStandby: String
    val accountsBadgeNextStandby: String
    val accountsBadgeSecondaryStandby: String
    val accountsRelayBannerRunning: String
    val accountsRelayBannerReady: String
    fun accountsRelayCurrent(email: String): String
    fun accountsRelayPrimary(email: String): String
    val accountsRelayServingStatus: String
    val accountsRelayStandbyStatus: String
    fun accountsRelayNext(email: String): String
    val accountsRelayNextNone: String
    val accountsRelayNoAccount: String
    fun accountsRelayRuleThreshold(threshold: Int): String
    val accountsRelayRule429: String
    val accountsRelaySwitchToHost: String
    val accountsRelaySettingsBtn: String
    val accountsRelaySettingsTooltipEnabled: String
    val accountsRelaySettingsTooltipDisabled: String
    val accountsRelaySettingsContentDesc: String
    val accountsSwitchImmediatelyNoRestart: String
    val accountsRelayConfigSaved: String
    fun accountsRelayAssigned(email: String): String
    val accountsRelayAutomaticRestored: String
    fun accountsRelayNotice(from: String, to: String, reason: String): String
    fun accountsRelayReasonThreshold(threshold: Int): String
    val accountsRelayReasonRateLimit: String
    val accountsRelayReasonAuth: String
    val accountsRelayTokenRefreshed: String
    val relayDialogTitle: String
    val relayDialogSubtitle: String
    val relayDialogThresholdLabel: String
    val relayDialogRecommendedSuffix: String
    val relayDialogCandidateMinLabel: String
    val relayDialogCooldownLabel: String
    fun relayDialogMinutes(mins: Int): String
    fun relayDialogHours(hours: Int): String
    val relayDialogAllowedAccountsLabel: String
    val relayDialogResetDefault: String

    // Tray Dynamic Status
    fun trayTooltipRelaying(servingEmail: String, hostEmail: String): String
    fun trayTooltipNormal(hostEmail: String): String

    // Aggregate Capacity Pool & Relay Runway
    val accountsAggregatePoolTitle: String
    fun accountsAggregatePoolDesc(availableCount: Int, totalCount: Int): String
    fun accountsStandbyReadyCount(count: Int): String
    val accountsRelayDisabledGuide: String
    fun accountsRelayDetectAccounts(count: Int): String
    val accountsRelayConfigureEnable: String
    val accountsRelayClickToConfigure: String
    val accountsRelayEnabledNotice: String
    val accountsRelayDisabledNotice: String
    val accountsRelayToggleOffTooltip: String
    val accountsRelayToggleOnTooltip: String
    val accountsRelayConfigureBtn: String
    val accountsRelayEnableBtn: String
    fun relayDashboardThresholdChip(threshold: Int): String
    fun relayDashboardThresholdTooltip(threshold: Int): String
    val accountsAggregateClaudePool: String
    val accountsAggregateGeminiPool: String
    val accountsAggregateFiveHourTooltip: String
    val accountsPipelineTitle: String
    val accountsPipelineRoleHost: String
    val accountsPipelineRoleServing: String
    val accountsPipelineRolePrimaryStandby: String
    val accountsPipelineRoleSecondaryStandby: String
    val accountsPipelineRoleCandidate: String
    val accountsPipelineStatusCooling: String
    val accountsPipelineStatusReady: String
    val accountsPipelineExpand: String
    val accountsPipelineCollapse: String

    // Overview & Proxy Card
    val overviewProxyCardTitle: String
    val overviewProxyRunning: String
    val overviewProxyStopped: String
    val overviewProxyPort: String
    val overviewStartProxy: String
    val overviewStopProxy: String
    val overviewRestartProxy: String
    val overviewSubtitle: String
    val overviewCopyAddress: String
    val overviewDiagnostics: String
    val overviewProviderMetric: String
    val overviewModelMetric: String
    val overviewDisabledMetric: String
    val overviewHostSection: String
    val overviewNotice: String
    val overviewCopiedProxyAddress: String
    val hostUpdateFailed: String

    // Host Titles & Descriptions
    val hostIdeTitle: String
    val hostIdeDesc: String
    val hostAppTitle: String
    val hostAppDesc: String
    val hostCliTitle: String
    val hostCliDesc: String

    // Host Status Labels
    val hostStatusActive: String
    val hostStatusInactive: String
    val hostStatusNotInstalled: String
    val hostStatusReady: String
    val hostStatusInstalled: String
    val hostStatusRunning: String
    val hostStatusNeedsUpdate: String
    val hostStatusMismatch: String

    // Host Actions
    val hostEnable: String
    val hostDisable: String
    val hostRestartNotice: String
    val hostLaunch: String
    val hostRestart: String
    val hostUpdateAction: String
    val hostConfigurePath: String
    val hostForceReset: String
    fun hostCustomPath(path: String): String
    val hostProxyMode: String

    // Host Detail Status Text
    fun hostIdePortMismatch(endpoint: String): String
    val hostIdeRunning: String
    val hostIdeRunningAndConfigured: String
    val hostIdeReady: String
    val hostIdeNotDetected: String
    fun hostIdePendingUpdate(port: Int): String
    val hostIdeActiveDesc: String
    val hostOfficialDirectDesc: String

    // Ecosystem & Cockpit Plugin Promotion
    val hostIdeCockpitBannerTip: String
    val hostIdeCockpitInstallBtn: String
    val ecosystemCockpitTitle: String
    val ecosystemCockpitSubtitle: String
    val ecosystemCockpitFeature1: String
    val ecosystemCockpitFeature2: String
    val ecosystemCockpitFeature3: String
    val ecosystemCockpitGetPluginBtn: String
    val ecosystemCockpitOpenVsxBtn: String
    val ecosystemCockpitWebsiteBtn: String

    fun hostAppPortMismatch(endpoint: String): String
    val hostAppRunning: String
    val hostAppRunningAndConfigured: String
    val hostAppReady: String
    val hostAppNotDetected: String
    fun hostAppPendingUpdate(port: Int): String
    val hostAppActiveDesc: String
    val hostAppOfficialDirectDesc: String

    fun hostCliPortMismatch(endpoint: String): String
    val hostCliInstalledDesc: String
    val hostCliNotDetected: String
    fun hostCliPendingUpdate(port: Int): String
    val hostCliActiveDesc: String
    val hostCliOfficialDirectDesc: String
    val hostCopyCliLaunchCommand: String
    val hostCliLaunchCommandCopied: String
    val hostCliLaunchCommandRequiresProxy: String
    val hostCliLaunchCommandRequiresIntegration: String

    // Host Confirm Dialogs & Notices
    val hostIdeUpdateConfirmTitle: String
    fun hostIdeUpdateConfirmMessageRunning(endpoint: String, port: Int): String
    fun hostIdeUpdateConfirmMessageStopped(endpoint: String, port: Int): String
    val hostIdeEnableConfirmTitle: String
    val hostIdeEnableConfirmMessageRunning: String
    val hostIdeEnableConfirmMessageStopped: String
    val hostIdeDisableConfirmTitle: String
    val hostIdeDisableConfirmMessageRunning: String
    val hostIdeDisableConfirmMessageStopped: String
    val hostIdeUpdatedAndRestarted: String
    val hostIdeEnabledAndRestarted: String
    val hostIdeEnabledPendingStart: String
    val hostIdeConfigUpdatedRestartFailed: String
    val hostIdeEnableFailed: String
    val hostIdeRestoredAndRestarted: String
    val hostIdeRestored: String
    val hostIdeDisableFailed: String

    val hostAppUpdateConfirmTitle: String
    fun hostAppUpdateConfirmMessageRunning(endpoint: String, port: Int): String
    fun hostAppUpdateConfirmMessageStopped(endpoint: String, port: Int): String
    val hostAppEnableConfirmTitle: String
    val hostAppEnableConfirmMessageRunning: String
    val hostAppEnableConfirmMessageStopped: String
    val hostAppDisableConfirmTitle: String
    val hostAppDisableConfirmMessageRunning: String
    val hostAppDisableConfirmMessageStopped: String
    val hostAppUpdatedAndRestarted: String
    val hostAppEnabledAndRestarted: String
    val hostAppEnabledPendingStart: String
    val hostAppConfigUpdatedRestartFailed: String
    val hostAppEnableFailed: String
    val hostAppRestoredAndRestarted: String
    val hostAppRestored: String
    val hostAppDisableFailed: String
    val hostAppNotInstalled: String

    val hostCliUpdateConfirmTitle: String
    fun hostCliUpdateConfirmMessage(endpoint: String, port: Int): String
    val hostCliEnableConfirmTitle: String
    val hostCliEnableConfirmMessage: String
    val hostCliDisableConfirmTitle: String
    val hostCliDisableConfirmMessage: String
    val hostCliEnabledNotice: String
    val hostCliDisabledNotice: String
    val hostCliEnableFailed: String
    val hostCliDisableFailed: String
    val hostCliNotInstalled: String

    fun hostStartProxyFirstNotice(hostName: String): String
    fun hostForceResetConfirmTitle(hostName: String): String
    fun hostForceResetConfirmMessage(hostName: String): String
    fun hostForceResetSuccess(hostName: String): String
    fun hostLaunchResetConfirmTitle(hostName: String): String
    fun hostLaunchResetConfirmMessage(hostName: String): String
    fun hostExternalEnvironmentNotice(endpoint: String): String
    val hostMigrateSharedEnvironment: String
    val hostMigrateSharedEnvironmentConfirmMessage: String
    val hostMigrateSharedEnvironmentSuccess: String
    fun hostRestartConfirmTitle(hostName: String): String
    fun hostRestartConfirmMessage(hostName: String): String
    fun hostRestartSuccess(hostName: String): String
    fun hostRestartFailed(hostName: String): String
    fun hostLaunchSuccess(hostName: String): String
    fun hostLaunchFailed(hostName: String): String
    fun hostLaunchProxyNotRunning(hostName: String): String

    // Custom Host Path Dialog
    fun hostPathDialogTitle(hostTitle: String): String
    val hostPathDialogDesc: String
    val hostPathInputLabel: String
    val hostPathStatusValid: String
    val hostPathStatusNotFound: String
    val hostPathStatusEmpty: String
    val hostPathResetDefault: String
    val hostPathSavedCustom: String
    val hostPathResetNotice: String
    val hostPathBrowse: String
    val hostPathSuggestedTitle: String
    val hostPathSelectFile: String

    val onboardingTitle: String
    val onboardingSubtitle: String
    val onboardingSkip: String
    val onboardingPrev: String
    val onboardingNext: String
    val onboardingFinish: String
    val onboardingReopen: String
    val onboardingReopenDesc: String
    val onboardingCompletedToast: String

    val tourStep1Title: String
    val tourStep1Desc: String
    val tourStep2Title: String
    val tourStep2Desc: String
    val tourStep3Title: String
    val tourStep3Desc: String
    val tourStep4Title: String
    val tourStep4Desc: String
    val tourStep5Title: String
    val tourStep5Desc: String
    val tourStep6Title: String
    val tourStep6Desc: String
    val tourStep7Title: String
    val tourStep7Desc: String
    val tourStep8Title: String
    val tourStep8Desc: String
    val tourStep9Title: String
    val tourStep9Desc: String
    val tourStep10Title: String
    val tourStep10Desc: String
    val tourStep11Title: String
    val tourStep11Desc: String
    val tourStep12Title: String
    val tourStep12Desc: String
    val tourStep13Title: String
    val tourStep13Desc: String
    val tourStep14Title: String
    val tourStep14Desc: String

    val tourStepSessionsSidebarTitle: String
    val tourStepSessionsSidebarDesc: String
    val tourStepSessionsPanelTitle: String
    val tourStepSessionsPanelDesc: String
}
