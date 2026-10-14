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

    val routingTitle: String
    val routingSubtitle: String
    val routingIdleTitle: String
    val routingIdleDesc: String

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
    val accountsBadgeSuspendedPreemptiveLabel: String
    val accountsBadgeSuspendedQuotaLowLabel: String
    val accountsBadgeSuspendedRateLimitedLabel: String
    val accountsBadgeSuspendedPreemptive: String
    val accountsBadgeSuspendedQuotaLow: String
    val accountsBadgeSuspendedRateLimited: String
    fun accountsBadgeSuspendedPreemptiveTooltip(servingEmail: String?): String
    fun accountsBadgeSuspendedQuotaLowTooltip(threshold: Int, servingEmail: String?): String
    fun accountsBadgeSuspendedRateLimitedTooltip(servingEmail: String?): String
    val accountsHostTooltipAppCli: String
    val accountsHostTooltipIde: String
    val accountsHostTooltipAll: String
    val accountsBadgeRelayServing: String
    val accountsBadgeRelayServingTooltip: String
    val accountsBadgeExpiringServing: String
    val accountsBadgeExpiringServingTooltip: String
    val accountsSessionStateUnknown: String
    val accountsSessionStateUnknownTooltip: String
    val accountsBadgeRoundRobinPool: String
    val accountsBadgeRoundRobinPoolTooltip: String
    fun accountsBadgeSessionBound(count: Int): String
    fun accountsBadgeSessionBoundTooltip(count: Int): String
    val accountsBadgeRestricted: String
    val accountsBadgeExpired: String
    fun accountsHeaderExpiredBadge(count: Int): String
    fun accountsHeaderExpiredTooltip(count: Int): String
    val accountsBadgeError: String
    val accountsTierProPaid: String
    val accountsTierProPaidTooltip: String
    val accountsTierProExpiring: String
    val accountsTierProExpiringTooltip: String
    val accountsTierProGeminiOnly: String
    val accountsTierProGeminiOnlyTooltip: String
    val accountsClaudeRestrictedTitle: String
    val accountsClaudeRestrictedDescription: String
    val accountsClaudeRestrictedTooltip: String
    fun accountsModelTabGemini(count: Int): String
    fun accountsModelTabClaude(count: Int): String
    val accountsClaudeSearchNoMatch: String
    val accountsAnomalyRestrictedTitle: String
    val accountsAnomalyExpiredTitle: String
    val accountsAnomalyErrorTitle: String
    val accountsAnomalyRestrictedSuggestion: String
    val accountsAnomalyExpiredSuggestion: String
    val accountsAnomalyErrorSuggestion: String
    val accountsAnomalyViewMoreHint: String
    val accountsAnomalyCopyVerificationUrl: String
    val accountsAnomalyRawErrorLabel: String
    val accountsAnomalySuggestionLabel: String
    val accountsAnomalyCopyError: String
    val accountsAnomalyRefreshAccount: String
    val accountsAnomalyAcknowledge: String
    val accountsQuotaRestricted: String
    val accountsQuotaFetchFailed: String
    val accountsClickToViewSession: String
    val accountsRelaySwitchToHost: String
    val accountsRelayConfigSaved: String
    val accountsRelayAutomaticRestored: String
    fun accountsRelayNotice(from: String, to: String, reason: String): String
    val accountsRelayReasonRateLimit: String
    val accountsRelayReasonAuth: String
    val accountsRelayReasonForbidden: String
    val accountsRelayTokenRefreshed: String
    fun accountsAllExhaustedError(modelOrFamily: String): String
    fun accountsQuotaExhaustedError(modelOrFamily: String): String
    fun accountRateLimitedError(accountEmail: String, modelOrFamily: String): String
    fun accountsAllRateLimitedError(modelOrFamily: String): String
    fun accountsAllBelowThresholdError(modelOrFamily: String, thresholdPercent: Int): String
    fun accountsNoneAvailableError(modelOrFamily: String): String
    fun accountsClaudeRestrictedError(): String
    fun accountForbiddenError(accountEmail: String, modelOrFamily: String): String
    val commonFetchFailed: String
    fun claudeModelFetchFailed(error: String): String
    fun claudeModelSyncSuccess(count: Int): String
    val claudeModelSyncEmpty: String
    fun claudeScreeningCompleteSuccess(count: Int): String
    val claudeScreeningCompleteNone: String
    val claudeScreeningStopped: String
    val accountsWakeTitle: String
    val accountsWakeDesc: String
    val accountsWakeMenuLabel: String
    val accountsWakeTargetGemini: String
    val accountsWakeTargetClaude: String
    val accountsWakeConcurrencyLabel: String
    fun accountsWakeConcurrencyHint(recommended: Int, min: Int, max: Int): String
    val accountsWakeSelectAll: String
    val accountsWakeDeselectAll: String
    val accountsWakeSelectOnlyInactive: String
    val accountsWakeStartBtn: String
    val accountsWakeStopBtn: String
    fun accountsWakeSelectedSummary(selectedCount: Int, concurrency: Int): String
    fun accountsWakeSelectedGroupSummary(groupSelected: Int, groupTotal: Int): String
    fun accountsWakeStatusRunning(current: Int, total: Int): String
    val accountsWakeStatusSuccess: String
    val accountsWakeStatusPartial: String
    val accountsWakeStatusRateLimited: String
    val accountsWakeStatusFailed: String
    val accountsWakePromptLabel: String
    val accountsWakePromptReset: String
    val accountsWakeDefaultPrompt: String
    val accountsWakePromptPlaceholder: String
    val accountsWakeDetailsRequest: String
    val accountsWakeDetailsModel: String
    val accountsWakeDetailsNoResponse: String
    val accountsWakeDetailsPendingCall: String
    val accountsWakeDetailsCalling: String
    val accountsWakeFilterEmpty: String
    val accountsWakeResetFilter: String
    val accountsWakeStep1Title: String
    val accountsWakeStep2Title: String
    val accountsWakeStep3Title: String
    val accountsWakeNextStep: String
    val accountsWakePrevStep: String
    val accountsWakeRunInBackground: String
    val accountsWakeReconfigure: String
    val accountsWakeCompleteBtn: String
    val accountsWakeStep3RunningHint: String
    fun accountsWakeStep3FinishedSummary(success: Int, failed: Int, total: Int): String
    val accountsWakeWindowInactive: String
    fun accountsWakeSuccessNotice(count: Int): String
    val accountsProxyConfigTitle: String
    val accountsProxyConfigDesc: String
    val accountsProxyInheritGlobal: String
    val accountsProxyInheritGlobalDesc: String
    val accountsProxyCustomDedicated: String
    val accountsDedicatedProxyUpdated: String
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

    // Account Pool Relay Config Dialog Refactoring (G1 - G7)
    val relayDialogStatusRelaying: String
    val relayDialogStrategyLabel: String
    val relayDialogStrategyResetFirst: String
    val relayDialogStrategyFailover: String
    val relayDialogStrategySticky: String
    val relayDialogStrategyRoundRobin: String
    val relayDialogStrategyResetFirstTooltip: String
    val relayDialogStrategyFailoverTooltip: String
    val relayDialogStrategyStickyTooltip: String
    val relayDialogStrategyRoundRobinTooltip: String
    val relayDialogStrategyResetFirstDesc: String
    val relayDialogStrategyFailoverDesc: String
    val relayDialogStrategyStickyDesc: String
    val relayDialogStrategyRoundRobinDesc: String
    val relayDialogSelectionHelpTitle: String
    val relayDialogSelectionHelpTooltip: String
    fun strategySelectionLogicTitle(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): String
    fun strategySelectionLogicSummary(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): String
    fun strategySelectionLogicRules(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): List<Pair<String, String>>
    val relayDialogStrategyRulesHelp: String
    val relayDialogCandidateThresholdLabel: String
    val relayDialogCandidateThresholdTooltip: String
    val accountsPoolThresholdPrefix: String
    val accountsPoolThresholdSuffix: String
    fun accountsPoolThresholdBadge(percent: Int): String
    fun accountsPoolThresholdTooltip(percent: Int): String
    val accountsPoolThresholdDefaultSuffix: String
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
    val relayDialogEmptyTagCandidate: String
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
    fun trayTooltipExpiring(servingEmail: String, hostEmail: String): String
    fun trayTooltipRoundRobin(servingEmail: String, totalAccounts: Int): String
    fun trayTooltipSticky(servingEmail: String, hostEmail: String): String
    fun trayTooltipNormal(hostEmail: String): String

    // Aggregate Capacity Pool & Relay Runway
    val accountsAggregatePoolTitle: String
    val accountsAggregatePoolShortTitle: String
    val accountsAggregatePoolClaudeTitle: String
    val accountsAggregatePoolClaudeShortTitle: String
    val accountsRelayEnabledNotice: String
    val accountsRelayDisabledNotice: String
    val accountsRelayConfigureBtn: String

    // Multi-Strategy Dispatch Runway & Badges
    val accountsPoolStrategyResetFirst: String
    val accountsPoolStrategyRelay: String
    val accountsPoolStrategyRoundRobin: String
    val accountsPoolStrategySticky: String
    val accountsPoolStatusRelayStandby: String
    val accountsPoolStatusRelaying: String
    val accountsPoolStatusResetStandby: String
    val accountsPoolStatusResetRelaying: String
    val accountsPoolNoStandby: String
    val accountsPoolStatusRoundRobin: String
    val accountsPoolDisabledStatus: String
    fun accountsPoolBindingCount(count: Int): String
    val accountsPoolBindingDetails: String
    fun accountsPoolBindingAccountCount(count: Int): String
    val accountsPoolNoAssignedSessions: String
    val accountsPoolNoAssignedSessionsHint: String
    val accountsPoolAssignedSessionIdCopied: String
    fun accountsPoolAssignedToAccount(email: String): String

    // Relay dispatch details popover
    val accountsPoolRelayDetails: String
    val accountsPoolRelayServingSection: String
    val accountsPoolRelayServingRelayDesc: String
    fun accountsPoolRelayRuleTip(threshold: Int): String
    val accountsPoolRelayingBadge: String
    val accountsPoolRelayTagGemini: String
    val accountsPoolRelayTagClaude: String
    val accountsPoolRelayStandbyIdleTitle: String
    val accountsPoolRelayStandbyIdleDesc: String
    fun accountsPoolStatusRelayingMulti(count: Int): String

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
    val accountsPoolQuotaFiveHourFullLabel: String
    val accountsPoolQuotaWeeklyFullLabel: String
    val accountsPoolQuotaOverview: String
    val accountsPoolQuotaTooltip: String
    val accountsPoolQuotaKnownOnly: String
    val accountsPoolQuotaNoData: String
    fun accountsPoolQuotaSampleCount(count: Int): String
    fun accountsPoolQuotaWeeklyExhaustedCount(count: Int): String
    val accountsQuotaWeeklyExhaustedBadge: String
    fun accountsQuotaWaitWeeklyReset(countdown: String): String

    // Account Tags & Groups
    val accountsTagFilter: String
    val accountsTagSection: String
    val accountsTagAll: String
    val accountsTagUntagged: String
    val accountsTagAdd: String
    val accountsTagManage: String
    val accountsTagRename: String
    val accountsTagDelete: String
    fun accountsTagDeleteConfirm(tag: String): String
    val accountsManageTagsDialogTitle: String
    val accountsCurrentTagsLabel: String
    val accountsQuickAddTagPlaceholder: String
    val accountsAvailableTagsLabel: String
    val accountsCustomNoteLabel: String
    val accountsCustomNotePlaceholder: String
    val accountsTagSaveSuccess: String

    // Overview & Proxy Card
    val overviewProxyCardTitle: String
    val overviewProxyRunning: String
    val overviewProxyStopped: String
    val overviewCopyAddress: String
    val overviewCopiedProxyAddress: String
    fun overviewGatewayRunningTooltip(port: Int): String
    val overviewGatewayStoppedTooltip: String

    // Overview Topology, Ticker & Gateway
    val topologyTickerLatestDispatch: String
    val topologyTickerLatestCall: String
    val topologyTickerThirdPartyService: String
    fun topologyTickerProviderInProgress(provider: String): String
    fun topologyTickerProviderSucceeded(provider: String): String
    fun topologyTickerProviderFailed(provider: String, statusCode: Int): String
    fun topologyTickerSessionContext(client: String, model: String): String
    fun topologyTickerSubagentContext(client: String, model: String): String
    val topologySubagentBadge: String
    fun topologyTickerUpstreamModel(model: String): String
    val topologyTickerUpstreamModelTooltip: String
    fun topologyTickerConcurrentRequests(count: Int): String
    fun topologyTickerRequestIdentity(sessionId: String?, requestId: String): String
    fun topologyTickerStatusFailed(statusCode: Int): String
    val topologyTickerStatusInProgress: String
    val topologyTickerStreamingTelemetry: String
    val topologyTickerStatusCompleted: String
    val topologyTickerCollapse: String
    val topologyTickerExpand: String
    val topologyTickerGatewayReady: String
    val topologyTickerGatewayStopped: String
    val topologyGatewayActiveSessions: String
    val topologyGatewayActiveUnit: String
    val topologyGatewayPoolStrategy: String
    val topologyGatewayRecentRequests: String
    val topologyGatewayRecentSampleTooltip: String
    val topologyGatewayRecentUnit: String
    val topologyGatewayAvgLatency: String
    val topologyGatewayHubContentDesc: String
    val topologyHostUnintegratedTitle: String
    val topologyHostUnintegratedDesc: String
    val topologyHostUnintegratedContentDesc: String
    fun topologyPortLabel(port: Int): String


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
    val hostExtensionEnableConfirmTitle: String
    val hostExtensionEnableConfirmMessageRunning: String
    val hostExtensionEnableConfirmMessageStopped: String
    val hostExtensionDisableConfirmTitle: String
    val hostExtensionDisableConfirmMessageRunning: String
    val hostExtensionDisableConfirmMessageStopped: String
    val hostExtensionEnabledPendingStart: String
    val hostExtensionEnabledRunning: String
    val hostExtensionRestored: String
    val hostExtensionRestoredRunning: String
    val hostExtensionEnableFailed: String
    val hostExtensionDisableFailed: String
    val hostExtensionNotInstalled: String

    fun hostStartProxyFirstNotice(hostName: String): String
    fun hostForceResetConfirmTitle(hostName: String): String
    fun hostForceResetConfirmMessage(hostName: String): String
    fun hostForceResetSuccess(hostName: String): String
    fun hostForceResetFailed(hostName: String): String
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
    fun hostVersionUpdateAvailable(version: String): String = hostVersionUpdateAvailable(version, null)
    fun hostVersionUpdateAvailable(version: String, rolloutPercent: Int?): String
    fun hostVersionStagedRolloutTooltip(rolloutPercent: Int): String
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

    // Common Feedback & Tray
    val commonSave: String
    val commonCancel: String
    val commonConfirm: String
    val commonDelete: String
    val commonClose: String
    val commonError: String
    val commonCopied: String
    val commonGotIt: String
    val commonRefresh: String
    val commonSearch: String
    val commonClear: String
    val commonNotSet: String
    val commonUnknown: String
    val commonAndMore: String
    val trayShowMainWindow: String
    val trayQuitApplication: String
}
