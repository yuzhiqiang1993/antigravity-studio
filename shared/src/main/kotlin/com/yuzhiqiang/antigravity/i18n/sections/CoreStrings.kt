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
    val sidebarCollapse: String
    val sidebarExpand: String

    val accountsStorageWarning: String
    val accountsSubtitle: String
    val accountsAddAccount: String
    val accountsCopyToken: String
    val accountsEmptyState: String
    val accountsEmptyDesc: String
    val accountsAddDialogTitle: String
    val accountsAddDialogBrowserDesc: String
    val accountsWaitingBrowserAuth: String
    val accountsAuthSuccess: String
    val accountsAuthFailed: String
    val accountsCopiedEmail: String
    fun accountsEmailTooltip(email: String): String
    val accountsBadgeSuspended: String
    val accountsBadgeHostSuspendedTooltip: String
    val accountsBadgeStandbyReady: String
    val accountsBadgeDisabled: String
    val accountsBadgeRelayServing: String
    val accountsBadgeRoundRobinPool: String
    val accountsBadgeRoundRobinPoolTooltip: String
    fun accountsBadgeSessionBound(count: Int): String
    fun accountsBadgeSessionBoundTooltip(count: Int): String
    val accountsClickToViewSession: String
    val accountsBadgeStandbyIdle: String
    val accountsBadgeStandbyIdleTooltip: String
    val accountsRelaySwitchToHost: String
    val accountsRelayConfigSaved: String
    val accountsRelayAutomaticRestored: String
    fun accountsRelayNotice(from: String, to: String, reason: String): String
    fun accountsRoundRobinNotice(from: String, to: String, reason: String): String
    fun accountsStickyNotice(from: String, to: String, reason: String): String
    fun accountsRelayReasonThreshold(threshold: Int): String
    val accountsRelayReasonRateLimit: String
    val accountsRelayReasonAuth: String
    val accountsRelayReasonForbidden: String
    val accountsRelayTokenRefreshed: String
    fun accountsAllExhaustedError(modelOrFamily: String): String
    val accountsClaudeScreeningTitle: String
    val accountsClaudeScreeningDesc: String
    val accountsClaudeScreeningStart: String
    val accountsClaudeScreeningStop: String
    val accountsClaudeScreeningRounds: String
    val accountsClaudeScreeningModels: String
    val accountsClaudeScreeningSelectAtLeastOneModel: String
    fun accountsClaudeScreeningSuccessCount(passed: Int, failed: Int): String
    val accountsClaudeScreeningApply: String
    fun accountsClaudeScreeningStatusTesting(current: Int, total: Int): String
    val accountsClaudeScreeningStatusSuccess: String
    val accountsClaudeScreeningStatusFailed: String
    val accountsClaudeScreeningSyncingModels: String
    val accountsClaudeScreeningNoModels: String
    val accountsClaudeScreeningRefreshModels: String
    fun accountsClaudeScreeningRoundOption(rounds: Int, recommended: Boolean): String
    fun accountsClaudeScreeningSelectAccounts(selected: Int, total: Int): String
    val accountsClaudeScreeningStatusPending: String
    val accountsClaudeScreeningStatusOccasionalRateLimit: String
    val accountsClaudeScreeningStatusFirstRateLimit: String
    fun accountsClaudeScreeningResultsSaved(count: Int): String
    val accountsClaudeScreeningRunInBackground: String
    val accountsClaudeStatusAvailable: String
    val accountsClaudeStatusRestricted: String
    val accountsClaudeStatusUntested: String
    val commonFetchFailed: String
    fun claudeModelFetchFailed(error: String): String
    fun claudeModelSyncSuccess(count: Int): String
    val claudeModelSyncEmpty: String
    fun claudeScreeningCompleteSuccess(count: Int): String
    val claudeScreeningCompleteNone: String
    val claudeScreeningStopped: String
    val accountsProxyConfigTitle: String
    val accountsProxyConfigDesc: String
    val accountsProxyInheritGlobal: String
    val accountsProxyCustomDedicated: String
    val accountsProxyProtocol: String
    val accountsProxyHost: String
    val accountsProxyPort: String
    val accountsProxyUsername: String
    val accountsProxyPassword: String
    val accountsProxyTestBtn: String
    val accountsProxyTesting: String
    val accountsProxyTestSuccess: String
    fun accountsProxyTestFailed(reason: String): String
    val relayDialogTitle: String
    val relayDialogSubtitle: String
    val relayDialogThresholdLabel: String
    val relayDialogRecommendedSuffix: String
    val relayDialogCandidateMinLabel: String
    val relayDialogCandidateMinLabelForPool: String
    val relayDialogAllowedAccountsLabel: String
    val relayDialogResetDefault: String

    // Account Pool Relay Config Dialog Refactoring (G1 - G7)
    val relayDialogMasterSwitchLabel: String
    val relayDialogStatusEnabled: String
    val relayDialogStatusDisabled: String
    val relayDialogStatusRelaying: String
    val relayDialogHostSectionTitle: String
    val relayDialogHostSectionSubtitle: String
    val relayDialogHostStatusDirect: String
    val relayDialogHostStatusRelayed: String
    val relayDialogHostEmpty: String
    val relayDialogHostRoleIde: String
    val relayDialogHostRoleAppCli: String
    val relayDialogHostRoleDual: String
    val relayDialogHostRoleDefault: String
    val relayDialogStrategyLabel: String
    val relayDialogStrategyFailover: String
    val relayDialogStrategySticky: String
    val relayDialogStrategyRoundRobin: String
    val relayDialogStrategyFailoverTooltip: String
    val relayDialogStrategyStickyTooltip: String
    val relayDialogStrategyRoundRobinTooltip: String
    val relayDialogStrategyFailoverDesc: String
    val relayDialogStrategyStickyDesc: String
    val relayDialogStrategyRoundRobinDesc: String
    val relayDialogSelectionHelpTitle: String
    val relayDialogSelectionHelpTooltip: String
    val relayDialogHostBadge: String
    val relayDialogNotifyLabel: String
    val relayDialogNotifyDesc: String
    val relayDialogCandidateSectionTitle: String
    fun relayDialogCandidateCount(selected: Int, total: Int): String
    val relayDialogSelectAll: String
    val relayDialogDeselectAll: String
    val relayDialogFilterClaudeAvailable: String
    val relayDialogFilterClaudeAvailableTooltip: String
    val relayDialogSearchPlaceholder: String
    val relayDialogCandidateEmptySearch: String
    val relayDialogCandidateEmptyList: String
    val relayDialogEmptyClaudeAvailable: String
    val relayDialogEmptyCandidateWarning: String
    val relayDialogStandbyPrimary: String
    val relayDialogStandbySecondary: String
    val relayDialogStandbyNormal: String
    val relayDialogPoolMember: String
    val relayDialogSessionCandidate: String
    val relayDialogStandbyLowQuota: String
    val relayDialogStandbyInvalidToken: String
    val relayDialogStandbyExcluded: String

    // Tray Dynamic Status
    fun trayTooltipRelaying(servingEmail: String, hostEmail: String): String
    fun trayTooltipRoundRobin(servingEmail: String, totalAccounts: Int): String
    fun trayTooltipSticky(servingEmail: String, hostEmail: String): String
    fun trayTooltipNormal(hostEmail: String): String

    // Aggregate Capacity Pool & Relay Runway
    val accountsAggregatePoolTitle: String
    val accountsAggregatePoolShortTitle: String
    val accountsRelayTooltip: String
    val accountsRelayDisabledGuide: String
    fun accountsRelayDetectAccounts(count: Int): String
    val accountsRelayEnabledNotice: String
    val accountsRelayDisabledNotice: String
    val accountsRelayConfigureBtn: String
    val accountsRelayEnableBtn: String
    val accountsRelayDisableBtn: String
    fun relayDashboardThresholdChip(threshold: Int): String
    fun relayDashboardThresholdTooltip(threshold: Int): String
    val accountsPipelineRolePrimaryStandby: String

    // Multi-Strategy Dispatch Runway & Badges
    val accountsPoolStrategyRelay: String
    val accountsPoolStrategyRoundRobin: String
    val accountsPoolStrategySticky: String
    val accountsPoolStatusRelayStandby: String
    val accountsPoolStatusRelaying: String
    val accountsPoolNoStandby: String
    val accountsPoolStatusRoundRobin: String
    val accountsPoolStatusSticky: String
    val accountsPoolRunwayRoundRobinTag: String
    val accountsPoolRunwayStickyTag: String
    fun accountsPoolRunwayRoundRobinDesc(count: Int): String
    fun accountsPoolRunwayStickyDesc(count: Int): String
    fun accountsPoolStrategyTooltip(strategyName: String): String
    val accountsPoolRoleActive: String
    val accountsPoolDisabledStatus: String
    fun accountsPoolBindingCount(count: Int): String
    val accountsPoolBindingDetails: String
    fun accountsPoolBindingAccountCount(count: Int): String
    val accountsPoolNoAssignedSessions: String
    val accountsPoolNoAssignedSessionsHint: String
    val accountsPoolAssignedSessionIdCopied: String
    fun accountsPoolAssignedToAccount(email: String): String
    val accountsPoolBadgeSubagent: String
    fun accountsPoolSubagentTitle(shortId: String): String

    // Relay dispatch details popover
    val accountsPoolRelayDetails: String
    val accountsPoolRelayServingSection: String
    val accountsPoolRelayStandbySection: String
    val accountsPoolRelayServingHostDesc: String
    val accountsPoolRelayServingRelayDesc: String
    fun accountsPoolRelayStandbyCount(count: Int): String
    val accountsPoolRelayNoStandbyDesc: String
    fun accountsPoolRelayRuleTip(threshold: Int): String
    val accountsPoolPrimaryBadge: String
    val accountsPoolRelayingBadge: String

    // Round Robin details popover
    val accountsPoolRoundRobinDetails: String
    val accountsPoolRoundRobinMembersSection: String
    fun accountsPoolRoundRobinMemberCount(count: Int): String
    val accountsPoolRoundRobinRuleTip: String
    val accountsPoolRoundRobinNoMembers: String
    val accountsPoolStatusReady: String
    fun accountsPoolQuotaRemaining(percent: Int): String

    // Pool Total Quota Runway
    val accountsPoolQuotaFiveHourLabel: String
    val accountsPoolQuotaWeeklyLabel: String
    val accountsPoolQuotaOverview: String
    val accountsPoolQuotaTooltip: String
    val accountsPoolQuotaKnownOnly: String
    val accountsPoolQuotaNoData: String
    val accountsPoolQuotaAverageLabel: String
    fun accountsPoolQuotaSampleCount(count: Int): String

    // Overview & Proxy Card
    val overviewProxyCardTitle: String
    val overviewProxyRunning: String
    val overviewProxyStopped: String
    val overviewStartProxy: String
    val overviewStopProxy: String
    val overviewCopyAddress: String
    val overviewDiagnostics: String
    val overviewCopiedProxyAddress: String

    // Host Titles & Descriptions
    val hostIdeTitle: String
    val hostAppTitle: String
    val hostCliTitle: String
    val hostExtensionTitle: String

    // Host Status Labels
    val hostStatusActive: String
    val hostStatusInactive: String
    val hostStatusNotInstalled: String
    val hostStatusInstalled: String
    val hostStatusRunning: String
    val hostStatusNeedsUpdate: String

    // Host Actions
    val hostEnable: String
    val hostDisable: String
    val hostLaunch: String
    val hostRestart: String
    val hostKill: String
    val hostUpdateAction: String
    val hostConfigurePath: String
    val hostForceReset: String
    val hostProxyMode: String
    val hostQuitTooltip: String

    // Host Adaptive & Discovery
    val hostDiscoverMoreTitle: String
    val hostDiscoverMoreSubtitle: String
    val hostDiscoverMoreAction: String
    val hostAvailableCollapse: String
    fun hostAvailableExpand(count: Int): String
    val hostOnboardingTitle: String
    val hostOnboardingDesc: String
    val hostDownloadOfficial: String
    val hostDownloadAction: String
    val hostDiscoveryDialogTitle: String
    val hostDiscoveryDialogSubtitle: String
    val hostDiscoveryDialogOfficialHint: String
    val hostDiscoveryDialogVisitOfficial: String

    val hostIdeRunning: String
    val hostIdeReady: String
    val hostIdeNotDetected: String
    fun hostIdePendingUpdate(port: Int): String
    val hostIdeActiveDesc: String
    val hostIdeActiveRunningDesc: String
    val hostOfficialDirectDesc: String

    val ecosystemCockpitTitle: String
    val ecosystemCockpitSubtitle: String
    val ecosystemCockpitFeature1: String
    val ecosystemCockpitFeature2: String
    val ecosystemCockpitFeature3: String
    val ecosystemCockpitOpenVsxBtn: String
    val ecosystemCockpitWebsiteBtn: String

    val hostAppRunning: String
    val hostAppReady: String
    val hostAppNotDetected: String
    fun hostAppPendingUpdate(port: Int): String
    val hostAppActiveDesc: String
    val hostAppActiveRunningDesc: String
    val hostAppOfficialDirectDesc: String

    val hostCliInstalledDesc: String
    val hostCliNotDetected: String
    fun hostCliPendingUpdate(port: Int): String
    val hostCliActiveDesc: String
    val hostCliOfficialDirectDesc: String
    val hostCopyCliLaunchCommand: String
    val hostCliLaunchCommandCopied: String
    val hostCliLaunchCommandRequiresProxy: String
    val hostCliLaunchCommandRequiresIntegration: String

    val hostExtensionRunning: String
    val hostExtensionReady: String
    val hostExtensionNotDetected: String
    fun hostExtensionPendingUpdate(port: Int): String
    val hostExtensionActiveDesc: String
    val hostExtensionActiveRunningDesc: String
    val hostExtensionOfficialDirectDesc: String
    val hostIdeSubtitle: String
    val hostAppSubtitle: String
    val hostCliSubtitle: String
    val hostExtensionSubtitle: String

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
    val hostAppEnabledPendingStart: String
    val hostAppEnabledRunning: String
    val hostAppEnableFailed: String
    val hostAppRestored: String
    val hostAppRestoredRunning: String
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

    val hostExtensionUpdateConfirmTitle: String
    fun hostExtensionUpdateConfirmMessageRunning(endpoint: String, port: Int): String
    fun hostExtensionUpdateConfirmMessageStopped(endpoint: String, port: Int): String
    fun hostExtensionUpdateConfirmMessage(port: Int): String
    val hostExtensionEnableConfirmTitle: String
    val hostExtensionEnableConfirmMessageRunning: String
    val hostExtensionEnableConfirmMessageStopped: String
    val hostExtensionEnableConfirmMessage: String
    val hostExtensionDisableConfirmTitle: String
    val hostExtensionDisableConfirmMessageRunning: String
    val hostExtensionDisableConfirmMessageStopped: String
    val hostExtensionDisableConfirmMessage: String
    val hostExtensionEnabledPendingStart: String
    val hostExtensionEnabledRunning: String
    val hostExtensionEnabledNotice: String
    val hostExtensionRestored: String
    val hostExtensionRestoredRunning: String
    val hostExtensionDisabledNotice: String
    val hostExtensionEnableFailed: String
    val hostExtensionDisableFailed: String
    val hostExtensionNotInstalled: String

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
    fun hostKillConfirmTitle(hostName: String): String
    fun hostKillConfirmMessage(hostName: String): String
    fun hostKillSuccess(hostName: String): String
    fun hostKillFailed(hostName: String): String
    fun hostVersionUpdateAvailable(version: String): String
    fun hostVersionUpToDate(version: String): String
    val hostOpenOfficialPageTooltip: String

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
    val hostPathSuggestedTitle: String
    val hostPathSelectFile: String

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
}
