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
    override val navDoctor = "Doctor"
    override val sidebarCollapse = "Collapse sidebar"
    override val sidebarExpand = "Expand sidebar"

    override val accountsTitle = "Accounts & Quota"
    override val accountsSubtitle = "Manage multiple accounts, monitor AI quotas, and switch seamlessly"
    override val accountsAddAccount = "Add Account"
    override val accountsAddViaBrowser = "Google Sign In"
    override val accountsAddViaToken = "Manual Token"
    override val accountsActiveInIde = "Active in IDE"
    override val accountsSetActive = "Set Active"
    override val accountsDelete = "Delete"
    override val accountsRefreshToken = "Refresh Token"
    override val accountsCopyToken = "Copy Token"
    override val accountsEmptyState = "No accounts configured"
    override val accountsEmptyDesc = "Click 'Add Account' above to sign in or import a Refresh Token"
    override val accountsTokenExpiringSoon = "Expiring soon"
    override val accountsTokenExpired = "Expired"
    override val accountsTokenHealthy = "Active"
    override val accountsExpiresIn = "expires in"
    override val accountsAddDialogTitle = "Add Google Account"
    override val accountsAddDialogBrowserDesc =
        "Opens Google authorization in your default browser and automatically captures the token."
    override val accountsAddDialogTokenDesc =
        "Paste a Google OAuth Refresh Token. Studio will fetch user profile and tokens automatically."
    override val accountsAddDialogTokenPlaceholder = "Paste Refresh Token (e.g. 1//0g...)"
    override val accountsWaitingBrowserAuth = "Waiting for browser authorization..."
    override val accountsAuthSuccess = "Account authorized successfully!"
    override val accountsAuthFailed = "Authorization failed"
    override val accountsCopiedEmail = "Account email copied to clipboard"
    override fun accountsEmailTooltip(email: String) = "Account email: $email (Click to copy)"
    override val accountsBadgeHostPrimary = "Signed-in Primary"
    override val accountsBadgeNoCandidate = "None"
    override val accountsBadgeStandbyReady = "Standby"
    override val accountsBadgeServingActive = "Relaying"
    override val accountsRelayQuotaUnknown = "Quota Ready"
    override val accountsBadgeRelayServing = "Relaying"
    override val accountsBadgePrimaryStandby = "Preferred Backup"
    override val accountsBadgeNextStandby = "Backup Candidate"
    override val accountsBadgeSecondaryStandby = "Secondary Backup"
    override val accountsRelayBannerRunning = "Backup Account Relaying"
    override val accountsRelayBannerReady = "Auto Relay Enabled · Standby"
    override fun accountsRelayCurrent(email: String) = "Serving Account: $email"
    override fun accountsRelayPrimary(email: String) = "Preferred Backup: $email"
    override val accountsRelayServingStatus = "(Relaying)"
    override val accountsRelayStandbyStatus = "(Standby)"
    override fun accountsRelayNext(email: String) = "Backup Candidate: $email"
    override val accountsRelayNextNone = "Backup Candidate: None"
    override val accountsRelayNoAccount = "No Backup Account Available"
    override fun accountsRelayRuleThreshold(threshold: Int) = "Relay if Any Primary-Model Quota ≤$threshold%"
    override val accountsRelayRule429 = "Try a Backup on Rate Limits"
    override val accountsRelaySwitchToHost = "Restore Automatic Selection"
    override val accountsRelaySettingsBtn = "Relay Settings"
    override val accountsRelaySettingsTooltipEnabled = "Account Relay Settings (Enabled)"
    override val accountsRelaySettingsTooltipDisabled = "Account Relay Settings (Disabled)"
    override val accountsRelaySettingsContentDesc = "Account Relay Settings"
    override val accountsSwitchImmediatelyNoRestart = "Use for Proxy Requests"
    override val accountsRelayConfigSaved = "Account relay settings saved"
    override fun accountsRelayAssigned(email: String) = "$email will handle subsequent proxy requests. Your client sign-in is unchanged."
    override val accountsRelayAutomaticRestored = "Automatic selection restored. Backup accounts may still be used if the signed-in account remains restricted."
    override fun accountsRelayNotice(from: String, to: String, reason: String) = "$from: $reason. Trying $to for proxy requests. Your client sign-in is unchanged."
    override fun accountsRelayReasonThreshold(threshold: Int) = "primary-model quota reached the relay threshold (≤$threshold%)"
    override val accountsRelayReasonRateLimit = "rate-limited (429)"
    override val accountsRelayReasonAuth = "credential refresh failed"
    override val accountsRelayTokenRefreshed = "Credentials refreshed; retrying the request"
    override val relayDialogTitle = "Account Relay"
    override val relayDialogSubtitle = "Keep your client signed in while backup accounts handle requests when needed. Applies only to official requests routed through the Studio local proxy."
    override val relayDialogImmediateTitle = "Select a Serving Account by Quota"
    override val relayDialogImmediateDesc = "Choose an account outside cooldown based on remaining primary-model quota to handle subsequent proxy requests. Your client sign-in stays unchanged."
    override val relayDialogImmediateBtn = "Relay Now"
    override val relayDialogEnableTitle = "Enable Auto Relay"
    override val relayDialogEnableDesc = "Try a backup when the signed-in account reaches the quota threshold or is rate-limited. In automatic mode, subsequent requests return to the signed-in account once recovery conditions are met."
    override val relayDialogThresholdLabel = "Preemptive Relay Threshold:"
    override val relayDialogThresholdRateLimitOnly = "No Quota-Based Relay"
    override val relayDialogRecommendedSuffix = "(Recommended)"
    override val relayDialogCandidateMinLabel = "Min Backup Quota (Not Yet Applied):"
    override val relayDialogCooldownLabel = "Default Rate-Limit Cooldown:"
    override fun relayDialogMinutes(mins: Int) = "$mins min"
    override fun relayDialogHours(hours: Int) = "$hours hr"
    override val relayDialogNotifyTitle = "Relay Notifications (Toggle Not Yet Applied)"
    override val relayDialogNotifyDesc = "Serving-account changes currently appear as in-app notices. This toggle does not yet control desktop notifications."
    override val relayDialogAllowedAccountsLabel = "Backup Accounts for Auto Relay:"
    override val relayDialogResetDefault = "Reset to Default (Disabled)"


    override val overviewProxyCardTitle = "Local Proxy Server"
    override val overviewProxyRunning = "Running"
    override val overviewProxyStopped = "Stopped"
    override val overviewProxyPort = "Listening Address"
    override val overviewStartProxy = "Start Proxy"
    override val overviewStopProxy = "Stop Proxy"
    override val overviewRestartProxy = "Restart Server"
    override val overviewSubtitle = "Manage the local proxy, host integrations and model routes"
    override val overviewCopyAddress = "Copy address"
    override val overviewDiagnostics = "Run Diagnostics"
    override val overviewProviderMetric = "Custom providers"
    override val overviewModelMetric = "Available models"
    override val overviewDisabledMetric = "Hidden official"
    override val overviewHostSection = "Host integrations"
    override val overviewNotice = "Restart the host application after changing an integration."
    override val overviewCopiedProxyAddress = "Proxy address copied to clipboard"
    override val hostUpdateFailed = "Host integration failed; check settings file permissions"

    override val hostIdeTitle = "Antigravity IDE"
    override val hostIdeDesc = "Intercept IDE requests via settings.json cloudCodeUrl"
    override val hostAppTitle = "Antigravity App"
    override val hostAppDesc = "Intercept App requests via session environment variable"
    override val hostCliTitle = "Antigravity CLI"
    override val hostCliDesc = "Intercept CLI commands via user CLOUD_CODE_URL"

    override val hostStatusActive = "Active"
    override val hostStatusInactive = "Official Direct"
    override val hostStatusNotInstalled = "Not Detected"
    override val hostStatusReady = "Ready"
    override val hostStatusInstalled = "Installed"
    override val hostStatusRunning = "Running"
    override val hostStatusNeedsUpdate = "Needs Update"
    override val hostStatusMismatch = "Port Mismatch"

    override val hostEnable = "Enable Proxy"
    override val hostDisable = "Restore Official"
    override val hostRestartNotice = "Please restart host application to take full effect"
    override val hostLaunch = "Launch"
    override val hostRestart = "Restart"
    override val hostUpdateAction = "Update Config"
    override val hostConfigurePath = "Configure Path"
    override val hostForceReset = "Reset to Official"
    override fun hostCustomPath(path: String) = "Custom path: $path"
    override val hostProxyMode = "Proxy Mode"

    override fun hostIdePortMismatch(endpoint: String) = "Proxy config differs from current port ($endpoint)"
    override val hostIdeRunning = "Antigravity IDE is running"
    override val hostIdeRunningAndConfigured = "Antigravity IDE is running and configured"
    override val hostIdeReady = "Antigravity IDE is installed"
    override val hostIdeNotDetected = "Antigravity IDE installation not detected"
    override fun hostIdePendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostIdeActiveDesc = "Proxy mode active"
    override val hostOfficialDirectDesc = "Currently using official direct mode"

    // Ecosystem & Cockpit Plugin Promotion
    override val hostIdeCockpitBannerTip = "Recommended with Cockpit: Status bar quota & 1-click account switch in IDE"
    override val hostIdeCockpitInstallBtn = "Install Plugin ↗"
    override val ecosystemCockpitTitle = "Pair with Antigravity Cockpit for an Immersive IDE Experience"
    override val ecosystemCockpitSubtitle = "Dedicated dashboard extension for Antigravity IDE: monitor quotas & tokens in status bar, switch accounts seamlessly, and sync with Studio proxy."
    override val ecosystemCockpitFeature1 = "Status Bar Quotas"
    override val ecosystemCockpitFeature2 = "1-Click Hot Switch"
    override val ecosystemCockpitFeature3 = "Studio Proxy Sync"
    override val ecosystemCockpitGetPluginBtn = "Get VS Code Extension ↗"
    override val ecosystemCockpitOpenVsxBtn = "Open VSX ↗"
    override val ecosystemCockpitWebsiteBtn = "Website ↗"

    override fun hostAppPortMismatch(endpoint: String) = "Proxy port mismatch ($endpoint)"
    override val hostAppRunning = "Antigravity App is running"
    override val hostAppRunningAndConfigured = "Antigravity App is running"
    override val hostAppReady = "Antigravity App is installed"
    override val hostAppNotDetected = "Antigravity App installation not detected"
    override fun hostAppPendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostAppActiveDesc = "Proxy configured; launch from Studio to connect"
    override val hostAppOfficialDirectDesc = "Currently using official direct mode"

    override fun hostCliPortMismatch(endpoint: String) = "Proxy port mismatch ($endpoint)"
    override val hostCliInstalledDesc = "Antigravity CLI (agy) is installed"
    override val hostCliNotDetected = "agy CLI executable not detected"
    override fun hostCliPendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostCliActiveDesc = "Proxy configured; run agy-studio in terminal to connect"
    override val hostCliOfficialDirectDesc = "Currently using official direct mode"
    override val hostCopyCliLaunchCommand = "Copy Launch Command"
    override val hostCliLaunchCommandCopied = "Launch command copied. Run agy-studio in terminal"
    override val hostCliLaunchCommandRequiresProxy = "Please start the local proxy before copying launch command"
    override val hostCliLaunchCommandRequiresIntegration = "Please click 'Enable Proxy' before copying launch command"

    override val hostIdeUpdateConfirmTitle = "Update IDE Proxy Config"
    override fun hostIdeUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "Proxy port changed to $port. Update configuration and restart IDE now?"

    override fun hostIdeUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        "Proxy port changed to $port. Update IDE configuration now?"

    override val hostIdeEnableConfirmTitle = "Enable IDE Proxy"
    override val hostIdeEnableConfirmMessageRunning =
        "IDE will use models configured in Studio and restart automatically to apply. Continue?"
    override val hostIdeEnableConfirmMessageStopped =
        "IDE will use models configured in Studio on next launch. Continue?"
    override val hostIdeDisableConfirmTitle = "Restore IDE Direct Mode"
    override val hostIdeDisableConfirmMessageRunning =
        "Proxy configuration will be cleared and IDE will restart to restore direct mode. Continue?"
    override val hostIdeDisableConfirmMessageStopped =
        "Proxy configuration will be cleared to restore direct mode on next launch. Continue?"
    override val hostIdeUpdatedAndRestarted = "IDE proxy config updated and restarted"
    override val hostIdeEnabledAndRestarted = "IDE proxy mode enabled and restarted"
    override val hostIdeEnabledPendingStart = "IDE proxy mode enabled; will apply on next launch"
    override val hostIdeConfigUpdatedRestartFailed = "Config updated, but failed to auto-restart IDE. Please restart manually"
    override val hostIdeEnableFailed = "Failed to configure Antigravity IDE proxy"
    override val hostIdeRestoredAndRestarted = "Restored to official direct mode and restarted"
    override val hostIdeRestored = "Restored to official direct mode"
    override val hostIdeDisableFailed = "Failed to restore official direct mode"

    override val hostAppUpdateConfirmTitle = "Update App Proxy Config"
    override fun hostAppUpdateConfirmMessageRunning(endpoint: String, port: Int) =
        "Proxy port changed to $port. Re-launch from Studio to apply without affecting current windows. Continue?"

    override fun hostAppUpdateConfirmMessageStopped(endpoint: String, port: Int) =
        hostAppUpdateConfirmMessageRunning(endpoint, port)

    override val hostAppEnableConfirmTitle = "Enable App Proxy"
    override val hostAppEnableConfirmMessageRunning =
        "Launching from Studio will connect to the proxy without affecting existing windows or system settings. Continue?"
    override val hostAppEnableConfirmMessageStopped = hostAppEnableConfirmMessageRunning
    override val hostAppDisableConfirmTitle = "Restore App Direct Mode"
    override val hostAppDisableConfirmMessageRunning =
        "Future launches from Studio will no longer use the proxy. Continue?"
    override val hostAppDisableConfirmMessageStopped = hostAppDisableConfirmMessageRunning
    override val hostAppUpdatedAndRestarted = "App proxy config updated; click Launch to apply"
    override val hostAppEnabledAndRestarted = "App proxy configured; click Launch to apply"
    override val hostAppEnabledPendingStart = "App proxy configured; click Launch to apply"
    override val hostAppConfigUpdatedRestartFailed = "App proxy config updated, but launch failed"
    override val hostAppEnableFailed = "Failed to configure App proxy"
    override val hostAppRestoredAndRestarted = "App restored to official direct mode"
    override val hostAppRestored = "App restored to official direct mode"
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
    override val hostPathBrowse = "Browse..."
    override val hostPathSuggestedTitle = "Detected candidate paths"
    override val hostPathSelectFile = "Browse"

    override val onboardingTitle = "Quick Start Guide"
    override val onboardingSubtitle = "Get familiar with the key features and tips across each page"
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
    override val tourStep3Desc = "Connect your own model APIs directly into the host model list, and freely adjust context compression strategies as needed."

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

    override val tourStep10Title = "Custom Providers & Strategies"
    override val tourStep10Desc = "Click 'Add Provider' to connect your custom model services directly into the host model list, and freely adjust compression strategies."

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
