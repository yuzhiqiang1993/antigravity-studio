package com.yuzhiqiang.antigravity.i18n.sections

object CoreStringsEn : CoreStrings {
    override val appName = "Antigravity Studio"
    override val appSubtitle = "Account management, local proxy, and custom model tools for Antigravity"

    override val navOverview = "Overview"
    override val navAccounts = "Accounts"
    override val navModels = "Models"
    override val navActivity = "Activity"
    override val navSessions = "Sessions"
    override val navSettings = "Settings"
    override val sidebarCollapse = "Collapse sidebar"
    override val sidebarExpand = "Expand sidebar"

    override val accountsSubtitle = "Manage multiple accounts, monitor AI quotas, and switch seamlessly"
    override val accountsAddAccount = "Add Account"
    override val accountsCopyToken = "Copy Token"
    override val accountsEmptyState = "No accounts configured"
    override val accountsEmptyDesc = "Click 'Add Account' above to sign in or import a Refresh Token"
    override val accountsAddDialogTitle = "Add Google Account"
    override val accountsAddDialogBrowserDesc =
        "Opens Google authorization in your default browser and automatically captures the token."
    override val accountsWaitingBrowserAuth = "Waiting for browser authorization..."
    override val accountsAuthSuccess = "Account authorized successfully!"
    override val accountsAuthFailed = "Authorization failed"
    override val accountsCopiedEmail = "Account email copied to clipboard"
    override fun accountsEmailTooltip(email: String) = "Account email: $email (Click to copy)"
    override val accountsBadgeSuspended = "Suspended"
    override val accountsBadgeHostSuspendedTooltip = "Primary account quota low; backup account is serving requests"
    override val accountsBadgeStandbyReady = "Standby"
    override val accountsBadgeDisabled = "Disabled"
    override val accountsBadgeRelayServing = "Relaying"
    override val accountsBadgeRoundRobinPool = "In Pool"
    override val accountsBadgeRoundRobinPoolTooltip = "Load balancing pool member, sharing incoming requests"
    override fun accountsBadgeSessionBound(count: Int) = if (count <= 1) "1 Session" else "$count Sessions"
    override fun accountsBadgeSessionBoundTooltip(count: Int) = if (count <= 1) "Bound to 1 session" else "Bound to $count sessions"
    override val accountsBadgeStandbyIdle = "Standby"
    override val accountsBadgeStandbyIdleTooltip = "Sticky session candidate, idle in pool"
    override val accountsRelaySwitchToHost = "Switch Back to Primary"
    override val accountsRelayConfigSaved = "Dispatch configuration saved"
    override val accountsRelayAutomaticRestored = "Auto relay restored. Backup accounts will be used if the primary account is restricted."
    override fun accountsRelayNotice(from: String, to: String, reason: String) = "$from: $reason. Switched to $to for relay. Sign-in unchanged."
    override fun accountsRoundRobinNotice(from: String, to: String, reason: String) = "Account $from throttled ($reason), switched to $to."
    override fun accountsStickyNotice(from: String, to: String, reason: String) = "Session account $from throttled ($reason), switched to $to."
    override fun accountsRelayReasonThreshold(threshold: Int) = if (threshold <= 0) "model quota exhausted" else "model quota reached relay threshold (≤$threshold%)"
    override val accountsRelayReasonRateLimit = "rate-limited (429)"
    override val accountsRelayReasonAuth = "credential refresh failed"
    override val accountsRelayReasonForbidden = "permission denied (403)"
    override val accountsRelayTokenRefreshed = "Credentials refreshed; retrying request"
    override val accountsClaudeScreeningTitle = "Claude Availability Test"
    override val accountsClaudeScreeningDesc = "Test Claude model availability across accounts and automatically mark their status."
    override val accountsClaudeScreeningStart = "Start Test"
    override val accountsClaudeScreeningStop = "Stop Test"
    override val accountsClaudeScreeningRounds = "Test Rounds"
    override val accountsClaudeScreeningModels = "Models"
    override val accountsClaudeScreeningSelectAtLeastOneModel = "Please select at least one model"
    override fun accountsClaudeScreeningSuccessCount(passed: Int, failed: Int) = "$passed passed, $failed failed"
    override val accountsClaudeScreeningApply = "Apply Test Results"
    override fun accountsClaudeScreeningStatusTesting(current: Int, total: Int) = "Testing ($current/$total)"
    override val accountsClaudeScreeningStatusSuccess = "Stable & Available"
    override val accountsClaudeScreeningStatusFailed = "Unavailable"
    override val accountsClaudeStatusAvailable = "Available"
    override val accountsClaudeStatusRestricted = "Restricted"
    override val accountsClaudeStatusUntested = "Untested"
    override val accountsProxyConfigTitle = "Dedicated Network Proxy"
    override val accountsProxyConfigDesc = "Configure a dedicated outbound proxy for this account"
    override val accountsProxyInheritGlobal = "Inherit Global Proxy (Default)"
    override val accountsProxyCustomDedicated = "Custom Dedicated Proxy"
    override val accountsProxyProtocol = "Proxy Protocol"
    override val accountsProxyHost = "Proxy Host / IP"
    override val accountsProxyPort = "Proxy Port"
    override val accountsProxyUsername = "Username (Optional)"
    override val accountsProxyPassword = "Password (Optional)"
    override val accountsProxyTestBtn = "Test Proxy Connectivity"
    override val accountsProxyTesting = "Testing proxy connection..."
    override val accountsProxyTestSuccess = "Proxy connection successful"
    override fun accountsProxyTestFailed(reason: String) = "Proxy test failed: $reason"
    override val relayDialogTitle = "Account Pool Dispatch Settings"
    override val relayDialogSubtitle = "Supports Failover Relay, Load Balancing, and Session Isolation for Studio proxy traffic."
    override val relayDialogThresholdLabel = "Relay Threshold"
    override val relayDialogRecommendedSuffix = "(Recommended)"
    override val relayDialogCandidateMinLabel = "Standby Minimum"
    override val relayDialogCandidateMinLabelForPool = "Minimum Available Quota"
    override val relayDialogAllowedAccountsLabel = "Backup accounts for relay:"
    override val relayDialogResetDefault = "Reset to Defaults"

    // Account Pool Relay Config Dialog Refactoring (G1 - G7)
    override val relayDialogMasterSwitchLabel = "Auto-Dispatch Switch"
    override val relayDialogStatusEnabled = "Standby Ready"
    override val relayDialogStatusDisabled = "Disabled"
    override val relayDialogStatusRelaying = "Relaying"
    override val relayDialogHostSectionTitle = "Host Environment Primary Account"
    override val relayDialogHostSectionSubtitle = "Active primary account used by IDE/App. Requests automatically relay when quota is exhausted or 429 occurs."
    override val relayDialogHostStatusDirect = "Serving Directly"
    override val relayDialogHostStatusRelayed = "Relayed (Standby Active)"
    override val relayDialogHostEmpty = "No active host account detected"
    override val relayDialogHostRoleIde = "IDE Active"
    override val relayDialogHostRoleAppCli = "App & CLI Active"
    override val relayDialogHostRoleDual = "IDE & App & CLI Active"
    override val relayDialogHostRoleDefault = "Default Primary"
    override val relayDialogHostBadge = "Host Main"
    override val relayDialogStrategyLabel = "Relay Strategy"
    override val relayDialogStrategyFailover = "Failover Relay"
    override val relayDialogStrategySticky = "Session Isolation"
    override val relayDialogStrategyRoundRobin = "Load Balancing"
    override val relayDialogStrategyFailoverTooltip = "Host account first; auto-switches to top standby account when exhausted or rate-limited until host recovers"
    override val relayDialogStrategyStickyTooltip = "Binds dedicated accounts per client session to avoid crosstalk"
    override val relayDialogStrategyRoundRobinTooltip = "Distributes requests across healthy accounts in round-robin order to minimize 429 rate limits"
    override val relayDialogStrategyFailoverDesc = "Host account first; auto-failovers to top standby account when quota is exhausted or rate-limited"
    override val relayDialogStrategyStickyDesc = "Effective immediately; dedicated accounts per session to avoid crosstalk"
    override val relayDialogStrategyRoundRobinDesc = "Effective immediately; round-robin requests across healthy accounts to prevent 429"
    override val relayDialogNotifyLabel = "Desktop Notification"
    override val relayDialogNotifyDesc = "Show desktop notification when accounts are switched during relay"
    override val relayDialogCandidateSectionTitle = "Account Pool"
    override fun relayDialogCandidateCount(selected: Int, total: Int) = "Selected $selected / $total accounts"
    override val relayDialogSelectAll = "Select All"
    override val relayDialogDeselectAll = "Deselect All"
    override val relayDialogFilterClaudeAvailable = "Claude Available"
    override val relayDialogFilterClaudeAvailableTooltip = "Filter accounts verified as Claude available"
    override val relayDialogSearchPlaceholder = "Search email or note..."
    override val relayDialogCandidateEmptySearch = "No matching accounts found"
    override val relayDialogCandidateEmptyList = "No available accounts (host accounts isolated)"
    override val relayDialogEmptyClaudeAvailable = "No Claude-available accounts found"
    override val relayDialogEmptyCandidateWarning = "No accounts selected. Pool scheduling will not take effect."
    override val relayDialogStandbyPrimary = "Standby Backup"
    override val relayDialogStandbySecondary = "Secondary Standby"
    override val relayDialogStandbyNormal = "Standby"
    override val relayDialogPoolMember = "Pool Member"
    override val relayDialogSessionCandidate = "Candidate"
    override val relayDialogStandbyLowQuota = "Exhausted"
    override val relayDialogStandbyInvalidToken = "Token Expired"
    override val relayDialogStandbyExcluded = "Excluded"

    // Tray Dynamic Status
    override fun trayTooltipRelaying(servingEmail: String, hostEmail: String) = "Antigravity Studio - ⚡️ Relay Active: via $servingEmail (Primary: $hostEmail)"
    override fun trayTooltipRoundRobin(servingEmail: String, totalAccounts: Int) = "Antigravity Studio - 🔄 Round Robin: active via $servingEmail ($totalAccounts accounts in pool)"
    override fun trayTooltipSticky(servingEmail: String, hostEmail: String) =
        if (servingEmail == hostEmail || hostEmail == "--") "Antigravity Studio - 🔗 Sticky Session: active via $servingEmail"
        else "Antigravity Studio - 🔗 Sticky Session: active via $servingEmail (Primary: $hostEmail)"
    override fun trayTooltipNormal(hostEmail: String) = "Antigravity Studio - Proxy Active: $hostEmail"

    // Aggregate Capacity Pool & Relay Runway
    override val accountsAggregatePoolTitle = "Account Pool Dispatch"
    override val accountsRelayTooltip = "Intelligent account pool dispatching: supports Failover Relay (auto standby on low quota), Round-Robin load balancing (fair request sharing), and Sticky Sessions (dedicated per client), preventing quota exhaustion."
    override val accountsRelayDisabledGuide = "Supports Failover Relay, Round-Robin, and Session Isolation for continuous coding"
    override fun accountsRelayDetectAccounts(count: Int) = "$count accounts detected"
    override val accountsRelayEnabledNotice = "Account pool dispatch enabled"
    override val accountsRelayDisabledNotice = "Account pool dispatch disabled"
    override val accountsRelayConfigureBtn = "Settings"
    override val accountsRelayEnableBtn = "Enable Dispatch"
    override val accountsRelayDisableBtn = "Disable"
    override fun relayDashboardThresholdChip(threshold: Int) = "Trigger: Rem. ≤ $threshold%"
    override fun relayDashboardThresholdTooltip(threshold: Int) = "Active Strategy: Auto-relays when quota drops below $threshold% (click to adjust)"
    override val accountsPipelineRolePrimaryStandby = "Standby"

    // Multi-Strategy Dispatch Runway & Badges
    override val accountsPoolStrategyRelay = "Failover Relay"
    override val accountsPoolStrategyRoundRobin = "Round Robin"
    override val accountsPoolStrategySticky = "Sticky Session"
    override val accountsPoolStatusRelayStandby = "Primary Standby"
    override val accountsPoolStatusRelaying = "Relaying Active"
    override val accountsPoolStatusRoundRobin = "Round-Robin Active"
    override val accountsPoolStatusSticky = "Session Sticky Active"
    override val accountsPoolRunwayRoundRobinTag = "Instant Round-Robin"
    override val accountsPoolRunwayStickyTag = "Session Affinity"
    override fun accountsPoolRunwayRoundRobinDesc(count: Int) = "$count healthy accounts actively shared"
    override fun accountsPoolRunwayStickyDesc(count: Int) = "$count accounts assigned across sessions"
    override fun accountsPoolStrategyTooltip(strategyName: String) = "Active Strategy: $strategyName (click to adjust)"
    override val accountsPoolRoleActive = "Active"

    override val overviewProxyCardTitle = "Local Proxy Server"
    override val overviewProxyRunning = "Running"
    override val overviewProxyStopped = "Stopped"
    override val overviewStartProxy = "Start Proxy"
    override val overviewStopProxy = "Stop Proxy"
    override val overviewCopyAddress = "Copy address"
    override val overviewDiagnostics = "Run Diagnostics"
    override val overviewCopiedProxyAddress = "Proxy address copied to clipboard"

    override val hostIdeTitle = "Antigravity IDE"
    override val hostAppTitle = "Antigravity 2.0"
    override val hostCliTitle = "Antigravity CLI"
    override val hostExtensionTitle = "Antigravity for VS Code"

    override val hostStatusActive = "Active"
    override val hostStatusInactive = "Official Direct"
    override val hostStatusNotInstalled = "Not Detected"
    override val hostStatusInstalled = "Installed"
    override val hostStatusRunning = "Running"
    override val hostStatusNeedsUpdate = "Needs Update"

    override val hostEnable = "Enable Proxy"
    override val hostDisable = "Official Direct"
    override val hostLaunch = "Launch"
    override val hostRestart = "Restart"
    override val hostKill = "Kill Process"
    override val hostUpdateAction = "Update Config"
    override val hostConfigurePath = "Configure Path"
    override val hostForceReset = "Reset to Official"
    override val hostProxyMode = "Proxy Mode"
    override val hostQuitTooltip = "Quit application instance"

    // Host Adaptive & Discovery
    override val hostDiscoverMoreTitle = "Connect More Clients"
    override val hostDiscoverMoreSubtitle = "Supports VS Code, JetBrains, Desktop App & CLI"
    override val hostDiscoverMoreAction = "Explore Ecosystem"
    override val hostAvailableCollapse = "Collapse uninstalled clients"
    override fun hostAvailableExpand(count: Int) = "Discover more available clients ($count)"
    override val hostOnboardingTitle = "Welcome to Antigravity Studio"
    override val hostOnboardingDesc = "No installed Antigravity host environment detected. Choose any of the following ways to connect:"
    override val hostDiscoveryDialogTitle = "Antigravity Host Ecosystem"
    override val hostDiscoveryDialogSubtitle = "Unified AI engine powering your favorite IDEs and development tools"

    override val hostIdeRunning = "Antigravity IDE is running"
    override val hostIdeReady = "Antigravity IDE is installed"
    override val hostIdeNotDetected = "Antigravity IDE installation not detected"
    override fun hostIdePendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostIdeActiveDesc = "Proxy mode active"
    override val hostIdeActiveRunningDesc = "Connected to proxy, instance is actively running"
    override val hostOfficialDirectDesc = "Currently using official direct mode"

    override val ecosystemCockpitTitle = "Pair with Antigravity Cockpit for an Immersive IDE Experience"
    override val ecosystemCockpitSubtitle = "Dedicated dashboard extension for Antigravity IDE: monitor quotas & tokens in status bar, switch accounts seamlessly, and sync with Studio proxy."
    override val ecosystemCockpitFeature1 = "Status Bar Quotas"
    override val ecosystemCockpitFeature2 = "1-Click Hot Switch"
    override val ecosystemCockpitFeature3 = "Studio Proxy Sync"
    override val ecosystemCockpitOpenVsxBtn = "Open VSX ↗"
    override val ecosystemCockpitWebsiteBtn = "Website ↗"

    override val hostAppRunning = "Antigravity 2.0 is running"
    override val hostAppReady = "Antigravity 2.0 is installed"
    override val hostAppNotDetected = "Antigravity 2.0 not detected"
    override fun hostAppPendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostAppActiveDesc = "Proxy configured; launch from Studio to connect"
    override val hostAppActiveRunningDesc = "Connected to proxy, instance is actively running"
    override val hostAppOfficialDirectDesc = "Currently using official direct mode"

    override val hostCliInstalledDesc = "Antigravity CLI (agy) is installed"
    override val hostCliNotDetected = "agy CLI executable not detected"
    override fun hostCliPendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostCliActiveDesc = "Proxy configured; run agy-studio in terminal to connect"
    override val hostCliOfficialDirectDesc = "Currently using official direct mode"
    override val hostCopyCliLaunchCommand = "Copy Launch Command"
    override val hostCliLaunchCommandCopied = "Launch command copied. Run agy-studio in terminal"
    override val hostCliLaunchCommandRequiresProxy = "Please start the local proxy before copying launch command"
    override val hostCliLaunchCommandRequiresIntegration = "Please click 'Enable Proxy' before copying launch command"
 
    override val hostExtensionRunning = "Antigravity for VS Code is running"
    override val hostExtensionReady = "Antigravity for VS Code is installed"
    override val hostExtensionNotDetected = "Antigravity for VS Code not detected"
    override fun hostExtensionPendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostExtensionActiveDesc = "Proxy configured; launch from Studio to connect"
    override val hostExtensionActiveRunningDesc = "Connected to proxy, instance is actively running"
    override val hostExtensionOfficialDirectDesc = "Currently using official direct mode"
    override val hostIdeSubtitle = "Official standalone IDE"
    override val hostAppSubtitle = "Official desktop application"
    override val hostCliSubtitle = "Command-line & terminal automation toolkit"
    override val hostExtensionSubtitle = "Visual Studio Code extension"

    override val hostIdeUpdateConfirmTitle = "Update IDE Proxy Config"
    override fun hostIdeUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "Proxy port changed to $port. Restart Antigravity IDE to apply the updated configuration. Continue?"

    override fun hostIdeUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        "Proxy port changed to $port. Update IDE configuration now?"

    override val hostIdeEnableConfirmTitle = "Enable IDE Proxy"
    override val hostIdeEnableConfirmMessageRunning =
        "IDE will use models configured in Studio. Running instances must be restarted to apply the proxy. Continue?"
    override val hostIdeEnableConfirmMessageStopped =
        "IDE will use models configured in Studio on next launch. Continue?"
    override val hostIdeDisableConfirmTitle = "Restore IDE Direct Mode"
    override val hostIdeDisableConfirmMessageRunning =
        "Proxy configuration will be cleared and direct mode restored after restarting the running IDE. Continue?"
    override val hostIdeDisableConfirmMessageStopped =
        "Proxy configuration will be cleared to restore direct mode on next launch. Continue?"
    override val hostIdeUpdatedAndRestarted = "IDE proxy config updated; restart IDE to apply"
    override val hostIdeEnabledAndRestarted = "IDE proxy enabled; restart IDE to apply"
    override val hostIdeEnabledPendingStart = "IDE proxy mode enabled; will apply on next launch"
    override val hostIdeConfigUpdatedRestartFailed = "Config updated, but failed to auto-restart IDE. Please restart manually"
    override val hostIdeEnableFailed = "Failed to configure Antigravity IDE proxy"
    override val hostIdeRestoredAndRestarted = "Official direct mode configured; restart IDE to apply"
    override val hostIdeRestored = "Restored to official direct mode"
    override val hostIdeDisableFailed = "Failed to restore official direct mode"

    override val hostAppUpdateConfirmTitle = "Update App Proxy Config"
    override fun hostAppUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "Proxy port changed to $port. Restart Antigravity 2.0 to apply the updated configuration. Continue?"

    override fun hostAppUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        hostAppUpdateConfirmMessageRunning(endpoint, port)

    override val hostAppEnableConfirmTitle = "Enable App Proxy"
    override val hostAppEnableConfirmMessageRunning =
        "Antigravity 2.0 will connect to the proxy after restart. Continue?"
    override val hostAppEnableConfirmMessageStopped =
        "Launching from Studio will connect to the proxy without affecting existing windows or system settings. Continue?"
    override val hostAppDisableConfirmTitle = "Restore App Direct Mode"
    override val hostAppDisableConfirmMessageRunning =
        "Proxy config will be cleared and direct mode restored after restarting Antigravity 2.0. Continue?"
    override val hostAppDisableConfirmMessageStopped =
        "Future launches from Studio will no longer use the proxy. Continue?"
    override val hostAppEnabledPendingStart = "App proxy configured; click Launch to apply"
    override val hostAppEnabledRunning = "Proxy configured; restart Antigravity 2.0 to apply."
    override val hostAppEnableFailed = "Failed to configure App proxy"
    override val hostAppRestored = "App restored to official direct mode"
    override val hostAppRestoredRunning = "Official direct mode configured; restart Antigravity 2.0 to apply."
    override val hostAppDisableFailed = "Failed to restore App direct mode"
    override val hostAppNotInstalled = "Antigravity App not detected"

    override val hostCliUpdateConfirmTitle = "Update CLI Proxy Config"
    override fun hostCliUpdateConfirmMessage(endpoint: String, port: Int) =
        "Proxy port changed to $port. Re-run agy-studio in your terminal to apply. Continue?"

    override val hostCliEnableConfirmTitle = "Enable CLI Proxy"
    override val hostCliEnableConfirmMessage =
        "Run agy-studio in your terminal to connect. Native agy commands remain untouched. Continue?"
    override val hostCliDisableConfirmTitle = "Restore CLI Direct Mode"
    override val hostCliDisableConfirmMessage =
        "Removes agy-studio proxy config and restores direct mode. Continue?"
    override val hostCliEnabledNotice = "CLI proxy configured; click copy command and run in terminal"
    override val hostCliDisabledNotice = "CLI restored to official direct mode"
    override val hostCliEnableFailed = "Failed to configure CLI proxy"
    override val hostCliDisableFailed = "Failed to restore CLI direct mode"
    override val hostCliNotInstalled = "agy CLI not detected"

    override val hostExtensionUpdateConfirmTitle = "Update Antigravity for VS Code Proxy Config"
    override fun hostExtensionUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "Proxy port changed to $port. Restart VS Code or reload window to take effect. Continue?"
    override fun hostExtensionUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        hostExtensionUpdateConfirmMessageRunning(endpoint, port)
    override fun hostExtensionUpdateConfirmMessage(port: Int) =
        "Proxy port changed to $port. Restart VS Code or reload window to take effect. Continue?"
    override val hostExtensionEnableConfirmTitle = "Enable Antigravity for VS Code Proxy"
    override val hostExtensionEnableConfirmMessageRunning =
        "Requests from VS Code will route through Studio proxy. Restart VS Code or reload window to apply. Continue?"
    override val hostExtensionEnableConfirmMessageStopped =
        "Proxy enabled. Launch Visual Studio Code to route requests through Studio proxy. Continue?"
    override val hostExtensionEnableConfirmMessage =
        hostExtensionEnableConfirmMessageRunning
    override val hostExtensionDisableConfirmTitle = "Restore Antigravity for VS Code Official Direct"
    override val hostExtensionDisableConfirmMessageRunning =
        "Proxy configuration will be removed. Restart VS Code or reload window to apply. Continue?"
    override val hostExtensionDisableConfirmMessageStopped =
        "Proxy configuration removed. Launching Visual Studio Code will connect directly to official servers. Continue?"
    override val hostExtensionDisableConfirmMessage =
        hostExtensionDisableConfirmMessageRunning
    override val hostExtensionEnabledPendingStart = "Antigravity for VS Code proxy ready. Launch to connect"
    override val hostExtensionEnabledRunning = "Proxy enabled. Restart VS Code or reload window to apply"
    override val hostExtensionEnabledNotice = hostExtensionEnabledRunning
    override val hostExtensionRestored = "Official direct mode restored"
    override val hostExtensionRestoredRunning = "Configured for direct mode. Restart VS Code or reload window to apply"
    override val hostExtensionDisabledNotice = hostExtensionRestoredRunning
    override val hostExtensionEnableFailed = "Failed to configure Antigravity for VS Code proxy"
    override val hostExtensionDisableFailed = "Failed to restore official direct mode"
    override val hostExtensionNotInstalled = "Antigravity for VS Code not detected"

    override fun hostStartProxyFirstNotice(hostName: String) =
        "Please start the local proxy server before integrating with $hostName"

    override fun hostForceResetConfirmTitle(hostName: String) = "Force Reset $hostName to Official Mode"
    override fun hostForceResetConfirmMessage(hostName: String) =
        "This will clear proxy settings and restore clean official direct mode for $hostName. Continue?"

    override fun hostForceResetSuccess(hostName: String) = "$hostName has been reset to official direct mode"
    override val hostMigrateSharedEnvironment = "Clean Up Legacy Shared Integration"
    override val hostMigrateSharedEnvironmentConfirmMessage = "This separately cleans up legacy Studio shared integration. The previous environment is restored only if the old receipt matches its current value; otherwise external settings are preserved. App / CLI Studio launch switches remain unchanged. Running processes are not immediately affected. Continue?"
    override val hostMigrateSharedEnvironmentSuccess = "Legacy shared integration cleanup complete; external settings, launch switches and running processes are preserved"
    override fun hostLaunchResetConfirmTitle(hostName: String) = "Reset $hostName Studio Launch"
    override fun hostLaunchResetConfirmMessage(hostName: String) =
        "Clear only Studio launch settings for $hostName, without changing shared or external environment settings. Running processes and copied CLI commands stay unchanged. Continue?"
    override fun hostExternalEnvironmentNotice(endpoint: String) =
        "Shared environment CLOUD_CODE_URL=$endpoint detected. App / CLI launched outside Studio's dedicated launch flow may still use it. Local switches do not overwrite this setting."
    override fun hostRestartConfirmTitle(hostName: String) = "Confirm Restart $hostName"
    override fun hostRestartConfirmMessage(hostName: String) =
        "Are you sure you want to restart $hostName? This will close running instances and launch a new process. Continue?"

    override fun hostRestartSuccess(hostName: String) = "Restarted $hostName"
    override fun hostRestartFailed(hostName: String) = "Failed to restart $hostName"
    override fun hostLaunchSuccess(hostName: String) = "Launched $hostName"
    override fun hostLaunchFailed(hostName: String) = "Failed to launch $hostName"
    override fun hostLaunchProxyNotRunning(hostName: String) =
        "$hostName is configured for proxy mode; please start the local proxy first"
    override fun hostKillConfirmTitle(hostName: String) = "Confirm Terminate $hostName"
    override fun hostKillConfirmMessage(hostName: String) =
        "Are you sure you want to forcibly terminate $hostName and all related child processes? Any unsaved work may be lost. Continue?"
    override fun hostKillSuccess(hostName: String) = "Terminated $hostName process"
    override fun hostKillFailed(hostName: String) = "Failed to terminate $hostName process"
    override fun hostVersionUpdateAvailable(version: String) = "Update to $version"
    override fun hostVersionUpToDate(version: String) = "Up to date ($version)"

    override fun hostPathDialogTitle(hostTitle: String) = "Configure $hostTitle Path"
    override val hostPathDialogDesc =
        "When auto-detection fails, enter the custom installation directory (e.g. .app bundle or install folder) or main executable path."
    override val hostPathInputLabel = "Installation Directory or Executable Path"
    override val hostPathStatusValid = "Path detected and exists on filesystem"
    override val hostPathStatusNotFound = "Path does not exist on filesystem; please check the path"
    override val hostPathStatusEmpty =
        "Leaving empty and saving will clear custom configuration and restore system auto-detection."
    override val hostPathResetDefault = "Reset to Default"
    override val hostPathSavedCustom = "Custom path configured; re-scanning host"
    override val hostPathResetNotice = "Reset to default auto-detection path"
    override val hostPathSuggestedTitle = "Detected candidate paths"
    override val hostPathSelectFile = "Browse"

    override val onboardingSkip = "Skip"
    override val onboardingPrev = "Previous"
    override val onboardingNext = "Next"
    override val onboardingFinish = "Get Started"
    override val onboardingReopen = "Quick Start Guide"
    override val onboardingReopenDesc = "Re-open the guide to review page features and workflows"
    override val onboardingCompletedToast = "Quick start guide completed. Enjoy using Studio!"

    override val tourStep1Title = "Overview"
    override val tourStep1Desc = "The main control hub. Quickly check if the local proxy is running and whether your IDE or App tools are hooked."

    override val tourStep2Title = "Accounts & Quota"
    override val tourStep2Desc = "Add and manage multiple accounts. Check remaining model quotas and recovery countdowns, and switch accounts anytime."

    override val tourStep3Title = "Model Management"
    override val tourStep3Desc = "Connect your own model APIs directly into the host model list, and freely adjust context window configurations as needed."

    override val tourStep4Title = "Usage Analytics"
    override val tourStep4Desc = "Track token consumption, request volume, and estimated costs with hourly/daily trends and multi-source filtering."

    override val tourStep5Title = "Activity Logs"
    override val tourStep5Desc = "Every completion and chat request from your IDE is logged here. Check latency, token usage, and errors at a glance."

    override val tourStep6Title = "Settings"
    override val tourStep6Desc = "Change proxy ports, configure upstream corporate proxies, switch themes and languages, or replay this guide anytime."

    override val tourStep7Title = "Local Proxy Service"
    override val tourStep7Desc = "Studio runs a local proxy service. Start/stop the service, check latency, or run instant health diagnostics for network issues."

    override val tourStep8Title = "One-Click Client Hook"
    override val tourStep8Desc = "Automatically scans installed IDEs and clients on your machine. Click 'Connect Proxy' to hook networks without manual port edits."

    override val tourStep9Title = "Add & Manage Accounts"
    override val tourStep9Desc = "Click 'Add Account' to log in via browser or paste a Token. Sort by remaining quota, mask emails for privacy, and export backups."

    override val tourStep10Title = "Custom Providers & Context Window"
    override val tourStep10Desc = "Click 'Add Provider' to connect your custom model services directly into the host model list, and freely adjust context window configurations."

    override val tourStep11Title = "Cost Estimation & Usage Trends"
    override val tourStep11Desc = "Filter by time presets, models, and sources. The dashboard visualizes 5D token breakdowns, daily trend charts, and top model rankings."

    override val tourStep12Title = "Real-Time Audit Stream"
    override val tourStep12Desc = "Lists all incoming requests chronologically. Filter by keywords or status codes, and click to inspect latencies and stream data."

    override val tourStep13Title = "Ports, Network & Themes"
    override val tourStep13Desc = "Change the port if occupied, or set up upstream corporate proxies. Pick your favorite style from a variety of dark and light themes."

    override val tourStep14Title = "Updates & Reopening Guide"
    override val tourStep14Desc = "Check for new updates or open the config directory. Replay this walkthrough anytime by clicking the 'Quick Start Guide' card!"

    override val tourStepSessionsSidebarTitle = "Sessions"
    override val tourStepSessionsSidebarDesc = "Centrally manage sessions across IDEs, App, and CLI with workspace organization, renaming, and AI title generation."

    override val tourStepSessionsPanelTitle = "Session Management & AI Organization"
    override val tourStepSessionsPanelDesc = "Browse and filter sessions across sources. Batch move sessions between workspaces, set cleanup rules, and generate readable titles with AI."
}
