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

    override val routingTitle = "Routing Topology"
    override val routingSubtitle = "Real-time request dispatching, model routing and decision telemetry"
    override val routingIdleTitle = "Awaiting Sessions"
    override val routingIdleDesc = "Active model routes will appear here once a session begins"

    override val accountsStorageWarning = "Account file could not be loaded. The original will be preserved before writing; see diagnostics and backup location below."
    override val accountsSubtitle = "Manage multiple accounts, monitor AI quotas, and switch on demand"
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
    override val accountsBadgeSuspended = "Standby"
    override val accountsBadgeSuspendedPreemptiveLabel = "Standby"
    override val accountsBadgeSuspendedQuotaLowLabel = "Quota Alert"
    override val accountsBadgeSuspendedRateLimitedLabel = "Rate Limited"
    override val accountsBadgeSuspendedPreemptive = "Reset-first standby: Priority given to expiring account, primary on standby"
    override val accountsBadgeSuspendedQuotaLow = "Quota dropped below safety line, failover triggered"
    override val accountsBadgeSuspendedRateLimited = "Encountered 429 rate limit cooling, failover triggered"

    override fun accountsBadgeSuspendedPreemptiveTooltip(servingEmail: String?) =
        if (servingEmail.isNullOrBlank()) "Reset-first standby: Priority given to expiring account, primary on standby"
        else "Reset-first standby: Priority given to expiring account ($servingEmail), primary on standby"

    override fun accountsBadgeSuspendedQuotaLowTooltip(threshold: Int, servingEmail: String?) =
        if (servingEmail.isNullOrBlank()) "Quota dropped below safety line ($threshold%), failover triggered"
        else "Quota dropped below safety line ($threshold%), failover triggered to standby ($servingEmail)"

    override fun accountsBadgeSuspendedRateLimitedTooltip(servingEmail: String?) =
        if (servingEmail.isNullOrBlank()) "Encountered 429 rate limit cooling, failover triggered"
        else "Encountered 429 rate limit cooling, failover triggered to standby ($servingEmail)"

    override val accountsHostTooltipAppCli = "Current account logged into Antigravity & CLI"
    override val accountsHostTooltipIde = "Current account logged into Antigravity IDE"
    override val accountsHostTooltipAll = "Current account logged into Antigravity IDE, Antigravity & CLI"
    override val accountsBadgeRelayServing = "Taking Over"
    override val accountsBadgeRelayServingTooltip = "Failover in progress: Primary account failed, currently taken over by this account"
    override val accountsBadgeExpiringServing = "In Use"
    override val accountsBadgeExpiringServingTooltip = "Reset-first in progress: Weekly quota expiring soon, prioritizing consumption"
    override val accountsSessionStateUnknown = "Session status unknown"
    override val accountsSessionStateUnknownTooltip = "Session execution cannot currently be confirmed. The status updates when reliable observation resumes."
    override val accountsBadgeRoundRobinPool = "In Pool"
    override val accountsBadgeRoundRobinPoolTooltip = "Load balancing pool member, sharing incoming requests"
    override fun accountsBadgeSessionBound(count: Int) = if (count <= 1) "1 Session" else "$count Sessions"
    override fun accountsBadgeSessionBoundTooltip(count: Int) = if (count <= 1) "Assigned to 1 session" else "Assigned to $count sessions"
    override val accountsBadgeRestricted = "Pending Verification"
    override val accountsBadgeExpired = "Expired"
    override fun accountsHeaderExpiredBadge(count: Int) = "$count Expired"
    override fun accountsHeaderExpiredTooltip(count: Int) =
        if (count <= 1) "1 account has expired credentials, click to locate"
        else "$count accounts have expired credentials, click to locate"
    override val accountsBadgeError = "Error"
    override val accountsTierProPaid = "Pro"
    override val accountsTierProPaidTooltip = "Google AI Pro"
    override val accountsTierProExpiring = "Pro"
    override val accountsTierProExpiringTooltip = "Google AI Pro"
    override val accountsTierProGeminiOnly = "Pro"
    override val accountsTierProGeminiOnlyTooltip = "Pro (Gemini Only)"
    override val accountsClaudeRestrictedTitle = "Claude Models"
    override val accountsClaudeRestrictedDescription = "Channel not authorized for Claude, Gemini models only"
    override val accountsClaudeRestrictedTooltip = "Under Google AI policy, third-party models (Claude) are only available on paid Pro and Ultra plans. Current plan does not include Claude access."
    override fun accountsModelTabGemini(count: Int): String = "Gemini ($count)"
    override fun accountsModelTabClaude(count: Int): String = "Claude ($count)"
    override val accountsClaudeSearchNoMatch: String = "No matching accounts with Claude support found"
    override val accountsAnomalyRestrictedTitle = "Account Verification Required (403 Forbidden)"
    override val accountsAnomalyExpiredTitle = "Credentials Expired (401 Unauthorized)"
    override val accountsAnomalyErrorTitle = "Quota Fetch Failed"
    override val accountsAnomalyRestrictedSuggestion = "Please copy and open the verification link in a browser window where this account is signed in to complete verification (or sign in to this account in Antigravity). Once verified, click 'Refresh Account' below or remove and re-add the account."
    override val accountsAnomalyExpiredSuggestion = "Account credentials have expired or been revoked. Sign in again in Antigravity or re-authenticate in Studio."
    override val accountsAnomalyErrorSuggestion = "API request failed. Check network or proxy connectivity, or click refresh ⟳ after signing in to Antigravity."
    override val accountsAnomalyViewMoreHint = "Click to view more details"
    override val accountsAnomalyCopyVerificationUrl = "Copy Link"
    override val accountsAnomalyRawErrorLabel = "Raw API Error:"
    override val accountsAnomalySuggestionLabel = "Recommended Action:"
    override val accountsAnomalyCopyError = "Copy Error Details"
    override val accountsAnomalyRefreshAccount = "Refresh Account"
    override val accountsAnomalyAcknowledge = "Got it"
    override val accountsQuotaRestricted = "Pending Verification"
    override val accountsQuotaFetchFailed = "Fetch Failed"
    override val accountsClickToViewSession = "Click to view session"
    override val accountsRelaySwitchToHost = "Switch Back to Primary"
    override val accountsRelayConfigSaved = "Dispatch configuration saved"
    override val accountsRelayAutomaticRestored = "Auto relay restored. Backup accounts will be used if primary account quota is insufficient."
    override fun accountsRelayNotice(from: String, to: String, reason: String) = "$from: $reason. Switched to $to for relay. Sign-in unchanged."
    override val accountsRelayReasonRateLimit = "rate-limited (429)"
    override val accountsRelayReasonAuth = "credential refresh failed"
    override val accountsRelayReasonForbidden = "permission denied (403)"
    override val accountsRelayTokenRefreshed = "Credentials refreshed; retrying request"
    override fun accountsAllExhaustedError(modelOrFamily: String) = "No account meets the scheduling criteria for $modelOrFamily in the pool. Retries stopped."
    override fun accountsQuotaExhaustedError(modelOrFamily: String) = "Accounts in the pool for $modelOrFamily have exhausted their quota. Retries stopped."
    override fun accountRateLimitedError(accountEmail: String, modelOrFamily: String) = "Account $accountEmail encountered an official 429 rate limit. Retries stopped."
    override fun accountsAllRateLimitedError(modelOrFamily: String) = "All accounts for $modelOrFamily in the pool are currently rate-limited (429). Retries stopped."
    override fun accountsAllBelowThresholdError(modelOrFamily: String, thresholdPercent: Int) = "All accounts for $modelOrFamily in the pool are below the threshold ($thresholdPercent%). Retries stopped."
    override fun accountsNoneAvailableError(modelOrFamily: String) = "No valid accounts available for $modelOrFamily in the pool. Retries stopped."
    override fun accountsClaudeRestrictedError() = "All accounts for Claude in the pool are restricted. Retries stopped."
    override fun accountForbiddenError(accountEmail: String, modelOrFamily: String) = "Account $accountEmail encountered a 403 forbidden error with no backups available. Retries stopped."
    override val commonFetchFailed = "Fetch failed"
    override fun claudeModelFetchFailed(error: String) = "Failed to fetch official Claude models: $error"
    override fun claudeModelSyncSuccess(count: Int) = "Synced $count official Claude model(s)"
    override val claudeModelSyncEmpty = "No Claude models returned from official account"
    override fun claudeScreeningCompleteSuccess(count: Int) = "Claude screening complete: $count account(s) available"
    override val claudeScreeningCompleteNone = "Claude screening complete: no available accounts found"
    override val claudeScreeningStopped = "Claude screening stopped"
    override val accountsWakeTitle = "Quick Wake"
    override val accountsWakeDesc = "Activate 5-hour quota windows to restore usable quota."
    override val accountsWakeMenuLabel = "Quick Wake..."
    override val accountsWakeTargetGemini = "🌟 Gemini"
    override val accountsWakeTargetClaude = "⚡ Claude"
    override val accountsWakeConcurrencyLabel = "Concurrency"
    override fun accountsWakeConcurrencyHint(recommended: Int, min: Int, max: Int) =
        "Recommended: $recommended · Range: $min~$max"
    override val accountsWakeSelectAll = "Select All"
    override val accountsWakeDeselectAll = "Deselect All"
    override val accountsWakeSelectOnlyInactive = "Inactive 5H Only"
    override val accountsWakeStartBtn = "Run"
    override val accountsWakeStopBtn = "Stop"
    override fun accountsWakeSelectedSummary(selectedCount: Int, concurrency: Int) =
        "$selectedCount selected · Concurrency $concurrency"
    override fun accountsWakeSelectedGroupSummary(groupSelected: Int, groupTotal: Int) =
        " (Group $groupSelected/$groupTotal)"
    override fun accountsWakeStatusRunning(current: Int, total: Int) = "Running ($current/$total)"
    override val accountsWakeStatusSuccess = "Available"
    override val accountsWakeStatusPartial = "Partial"
    override val accountsWakeStatusRateLimited = "Rate Limited (429)"
    override val accountsWakeStatusFailed = "Unavailable"
    override val accountsWakePromptLabel = "Prompt"
    override val accountsWakePromptReset = "Reset"
    override val accountsWakeDefaultPrompt = "hi, what model are you?"
    override val accountsWakePromptPlaceholder = "Enter prompt to send, e.g., hi, what model are you?"
    override val accountsWakeDetailsRequest = "Prompt"
    override val accountsWakeDetailsModel = "Model"
    override val accountsWakeDetailsNoResponse = "No response"
    override val accountsWakeDetailsPendingCall = "Pending call"
    override val accountsWakeDetailsCalling = "Sending request..."
    override val accountsWakeFilterEmpty = "No accounts match current filters"
    override val accountsWakeResetFilter = "Reset filter"
    override val accountsWakeStep1Title = "1. Select Accounts"
    override val accountsWakeStep2Title = "2. Models & Config"
    override val accountsWakeStep3Title = "3. Execution & Results"
    override val accountsWakeNextStep = "Next: Configure"
    override val accountsWakePrevStep = "Back"
    override val accountsWakeRunInBackground = "Run in Background"
    override val accountsWakeReconfigure = "Reconfigure"
    override val accountsWakeCompleteBtn = "Done"
    override val accountsWakeStep3RunningHint = "Executing, minimize to background anytime"
    override fun accountsWakeStep3FinishedSummary(success: Int, failed: Int, total: Int) =
        "Finished: $success succeeded, $failed failed ($total total)"
    override val accountsWakeWindowInactive = "Inactive"
    override fun accountsWakeSuccessNotice(count: Int) = "Completed wake-up for $count accounts"
    override val accountsProxyConfigTitle = "Dedicated Network Proxy"
    override val accountsProxyConfigDesc = "Configure a dedicated outbound proxy for this account"
    override val accountsProxyInheritGlobal = "Inherit Global Proxy (Default)"
    override val accountsProxyInheritGlobalDesc = "Outbound requests for this account will follow the global proxy configuration"
    override val accountsProxyCustomDedicated = "Custom Dedicated Proxy"
    override val accountsDedicatedProxyUpdated = "Dedicated proxy configuration updated"
    override val accountsProxyHost = "Proxy Host / IP"
    override val accountsProxyPort = "Proxy Port"
    override val accountsProxyUsername = "Username (Optional)"
    override val accountsProxyPassword = "Password (Optional)"
    override val accountsProxyTestBtn = "Test Proxy Connectivity"
    override val accountsProxyTesting = "Testing proxy connection..."
    override val accountsProxyTestSuccess = "Proxy connection successful"
    override fun accountsProxyTestFailed(reason: String) = "Proxy test failed: $reason"
    override val relayDialogTitle = "Account Pool Dispatch Settings"
    override val relayDialogSubtitle = "Applies to local proxy traffic. Failover keeps the primary while eligible and ranks standbys by weekly reset time; Reset First ranks the full eligible pool the same way."

    // Account Pool Relay Config Dialog Refactoring (G1 - G7)
    override val relayDialogStatusRelaying = "Relaying"
    override val relayDialogStrategyLabel = "Dispatch Strategy"
    override val relayDialogStrategyResetFirst = "Reset First"
    override val relayDialogStrategyFailover = "Failover"
    override val relayDialogStrategySticky = "Sticky Session"
    override val relayDialogStrategyRoundRobin = "Round Robin"
    override val relayDialogStrategyResetFirstTooltip = "Primary and standby accounts compete; the eligible account with the earliest weekly reset runs first"
    override val relayDialogStrategyFailoverTooltip = "Uses an eligible primary; switches when weekly quota is <= 0, 5-hour quota is <= threshold, or a 429 cooldown starts"
    override val relayDialogStrategyStickyTooltip = "Each conversation/window binds a dedicated account for stable context without cross-talk"
    override val relayDialogStrategyRoundRobinTooltip = "Distributes each request across available accounts in rotation to balance quota burn rate"
    override val relayDialogStrategyResetFirstDesc = "Top choice for quota waste prevention.\nThe primary and standbys compete together. Only accounts with weekly quota > 0, a valid weekly reset, 5-hour quota above the threshold, and no active 429 cooldown qualify. Accounts with weekly quota <= 0 or 5-hour quota <= threshold switch immediately; the threshold is never relaxed."
    override val relayDialogStrategyFailoverDesc = "Top choice for single-primary daily development.\nThe primary serves whenever it qualifies. Weekly quota <= 0, 5-hour quota <= threshold, or a 429 cooldown triggers standby selection by weekly reset time. Traffic returns to the primary when it qualifies again."
    override val relayDialogStrategyStickyDesc = "Top choice for multi-project concurrency.\nAssigns an independent account for each newly opened conversation or project window and maintains fixed binding during that session. Multiple projects run concurrently without quota contention while keeping model context cache stable."
    override val relayDialogStrategyRoundRobinDesc = "Top choice for high-frequency concurrent code completions.\nAdopts request-level round-robin dispatch, evenly distributing completions or calls across all available accounts to maximize concurrency and effectively balance single-account rate limit risks."
    override val relayDialogSelectionHelpTitle = "Selection Logic"
    override val relayDialogSelectionHelpTooltip = "Selection rules:\n• Failover always uses an eligible primary; weekly quota <= 0, 5-hour quota <= threshold, or a 429 cooldown triggers standby selection;\n• Reset First lets the primary and standbys compete together;\n• Both strategies require weekly quota > 0, 5-hour quota above threshold, a valid weekly reset, and no active 429 cooldown;\n• Eligible accounts are ordered by weekly reset time; no threshold relaxation occurs when none qualify."

    override fun strategySelectionLogicTitle(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): String =
        when (strategy) {
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> "Failover · Selection Logic"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> "Reset First · Selection Logic"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> "Sticky Session · Selection Logic"
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> "Round Robin · Selection Logic"
        }

    override fun strategySelectionLogicSummary(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): String =
        when (strategy) {
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY ->
                "Always uses an eligible primary; standby selection starts when weekly quota is <= 0, 5-hour quota is <= threshold, or a 429 cooldown begins."
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST ->
                "Ranks the primary and standbys together by weekly reset time; 5-hour quota only determines eligibility."
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION ->
                "Binds an independent healthy account per conversation window, ensuring context cache stability and multi-task isolation."
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN ->
                "Request-level round-robin dispatch across healthy accounts, evening out completion load and mitigating 429 rate limit spikes."
        }

    override fun strategySelectionLogicRules(strategy: com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy): List<Pair<String, String>> =
        when (strategy) {
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY -> listOf(
                "Primary Priority" to "The primary serves whenever it has weekly quota > 0, a valid weekly reset, 5h quota above threshold, and no active 429 cooldown.",
                "Failover Trigger" to "Weekly quota <= 0, 5h quota <= threshold, or a 429 cooldown triggers standby selection.",
                "Standby Election" to "Standbys must meet the same quota and cooldown rules; the earliest weekly reset wins.",
                "No Eligible Account" to "When no standby qualifies, the router reports that no account is available and does not relax the threshold."
            )
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> listOf(
                "Waste Prevention Priority" to "Official quotas expire without rollover; this strategy aims to fully consume quotas nearest to expiration.",
                "Shared Candidate Eligibility" to "Accounts need weekly quota > 0, a valid future reset, 5h quota above threshold, and no active 429 cooldown; weekly quota <= 0 or 5h quota <= threshold switches immediately.",
                "Weekly Reset Countdown" to "The primary and standbys compete in one pool; the earliest weekly reset wins. Equal reset times use weekly quota remaining, then account ID.",
                "No Eligible Account" to "When no account qualifies, the router reports that no account is available and does not relax the threshold."
            )
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> listOf(
                "Dedicated Session Binding" to "Each new conversation window is allocated a dedicated healthy account, retained throughout session lifespan.",
                "Context Cache Stability" to "Retaining identical account maximizes Prompt Cache hit rates and avoids multi-task quota collisions.",
                "Dynamic Failover Migration" to "Only rebinds and migrates to a new healthy account when the bound account hits rate limit or quota exhaustion."
            )
            com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> listOf(
                "Request-Level Round-Robin" to "Each API request rotates sequentially through available healthy accounts in the pool.",
                "Load & Concurrency Balance" to "Distributes high-frequency calls and completions across accounts, mitigating single-account 429 rate limits.",
                "Dynamic Health Filtering" to "Accounts in 429 cooldown or below warning threshold are skipped and rejoin rotation once recovered."
            )
        }
    override val relayDialogStrategyRulesHelp = "Rules"
    override val relayDialogCandidateThresholdLabel = "5h Quota Admission Threshold"
    override val relayDialogCandidateThresholdTooltip = "5h quota eligibility rules:\n• Switches immediately when the serving account's 5h quota is <= this threshold or weekly quota is <= 0.\n• Candidates for both strategies must have 5h quota strictly above the threshold and weekly quota > 0.\n• Accounts with zero weekly quota, no valid weekly reset, or an active 429 cooldown are excluded.\n• If none qualify, the router reports that no account is available and does not relax the threshold."
    override val accountsPoolThresholdPrefix = "Switch when 5h quota <"
    override val accountsPoolThresholdSuffix = ""
    override fun accountsPoolThresholdBadge(percent: Int): String = "Switch when 5h quota < $percent%"
    override fun accountsPoolThresholdTooltip(percent: Int): String = "Switches when 5h quota is <= $percent% or weekly quota is <= 0. Failover and Reset First only select accounts with 5h quota strictly above this threshold, weekly quota > 0, and no active 429 cooldown; the threshold is never relaxed."
    override val accountsPoolThresholdDefaultSuffix = "Default"
    override val relayDialogCandidateSectionTitle = "Account Pool"
    override fun relayDialogCandidateCount(selected: Int, total: Int) = "Selected $selected / $total accounts"
    override val relayDialogSelectAll = "Select All"
    override val relayDialogDeselectAll = "Deselect All"
    override val relayDialogFilterClaudeAvailable = "Claude Available"
    override val relayDialogFilterClaudeAvailableTooltip = "Filter accounts verified as Claude available"
    override val relayDialogSearchPlaceholder = "Search email, note or tag..."
    override val relayDialogCandidateEmptySearch = "No matching accounts found"
    override val relayDialogCandidateEmptyList = "No available accounts (host accounts isolated)"
    override val relayDialogEmptyClaudeAvailable = "No Claude-available accounts found"
    override val relayDialogEmptyTagCandidate = "No candidate accounts under selected tag"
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
    override fun trayTooltipExpiring(servingEmail: String, hostEmail: String) =
        if (servingEmail == hostEmail || hostEmail == "--") "Antigravity Studio - ⏳ Expiring First: serving via $servingEmail"
        else "Antigravity Studio - ⏳ Expiring First: serving via $servingEmail (Gateway: $hostEmail)"
    override fun trayTooltipRoundRobin(servingEmail: String, totalAccounts: Int) = "Antigravity Studio - 🔄 Round Robin: active via $servingEmail ($totalAccounts accounts in pool)"
    override fun trayTooltipSticky(servingEmail: String, hostEmail: String) =
        if (servingEmail == hostEmail || hostEmail == "--") "Antigravity Studio - 🔗 Sticky Session: active via $servingEmail"
        else "Antigravity Studio - 🔗 Sticky Session: active via $servingEmail (Primary: $hostEmail)"
    override fun trayTooltipNormal(hostEmail: String) = "Antigravity Studio - Proxy Active: $hostEmail"

    // Aggregate Capacity Pool & Relay Runway
    override val accountsAggregatePoolTitle = "Gemini Pool Dispatch"
    override val accountsAggregatePoolShortTitle = "Gemini Dispatch"
    override val accountsAggregatePoolClaudeTitle = "Claude Pool Dispatch"
    override val accountsAggregatePoolClaudeShortTitle = "Claude Dispatch"
    override val accountsRelayEnabledNotice = "Account pool dispatch enabled"
    override val accountsRelayDisabledNotice = "Account pool dispatch disabled"
    override val accountsRelayConfigureBtn = "Settings"

    // Multi-Strategy Dispatch Runway & Badges
    override val accountsPoolStrategyResetFirst = "Reset First"
    override val accountsPoolStrategyRelay = "Failover"
    override val accountsPoolStrategyRoundRobin = "Round Robin"
    override val accountsPoolStrategySticky = "Sticky Session"
    override val accountsPoolStatusRelayStandby = "Standing by"
    override val accountsPoolStatusRelaying = "Relaying"
    override val accountsPoolStatusResetStandby = "Ready to Sprint"
    override val accountsPoolStatusResetRelaying = "Reset Serving"
    override val accountsPoolNoStandby = "No Gemini candidates"
    override val accountsPoolStatusRoundRobin = "Round robin dispatch enabled"
    override val accountsPoolDisabledStatus = "Dispatch is off"
    override fun accountsPoolBindingCount(count: Int) = if (count <= 1) "$count session assigned" else "$count sessions assigned"
    override val accountsPoolBindingDetails = "Session Allocations"
    override fun accountsPoolBindingAccountCount(count: Int) = if (count <= 1) "$count session" else "$count sessions"
    override val accountsPoolNoAssignedSessions = "No sessions assigned yet"
    override val accountsPoolNoAssignedSessionsHint = "Independent accounts will be allocated automatically when starting new chats"
    override val accountsPoolAssignedSessionIdCopied = "Session ID copied"
    override fun accountsPoolAssignedToAccount(email: String) = "Assigned to $email"

    // Relay dispatch details popover
    override val accountsPoolRelayDetails = "Relay Dispatch Details"
    override val accountsPoolRelayServingSection = "Active Relay Account"
    override val accountsPoolRelayServingRelayDesc = "Primary depleted, standby account currently relaying"
    override fun accountsPoolRelayRuleTip(threshold: Int) = "Fails over when primary weekly quota is <= 0, 5-hour quota is <= $threshold%, or a 429 cooldown starts"
    override val accountsPoolRelayingBadge = "Relaying"
    override val accountsPoolRelayTagGemini = "Gemini Relay"
    override val accountsPoolRelayTagClaude = "Claude Relay"
    override val accountsPoolRelayStandbyIdleTitle = "Failover Standby"
    override val accountsPoolRelayStandbyIdleDesc = "Primary accounts are healthy; no failover is active"
    override fun accountsPoolStatusRelayingMulti(count: Int) = if (count <= 1) "Relaying · 1 Account" else "Relaying · $count Accounts"

    // Round Robin details popover
    override val accountsPoolRoundRobinDetails = "Round Robin Dispatch Pool"
    override val accountsPoolRoundRobinMembersSection = "Active Pool Members"
    override fun accountsPoolRoundRobinMemberCount(count: Int) = if (count <= 1) "1 healthy account" else "$count healthy accounts"
    override val accountsPoolRoundRobinRuleTip = "Requests are balanced across healthy accounts with auto-cooldown on rate limits"
    override val accountsPoolRoundRobinNoMembers = "No healthy accounts available"
    override val accountsPoolStatusReady = "Ready"
    override fun accountsPoolQuotaRemaining(percent: Int) = "$percent% left"

    // Pool Total Quota Runway
    override val accountsPoolQuotaFiveHourLabel = "5h"
    override val accountsPoolQuotaWeeklyLabel = "Weekly"
    override val accountsPoolQuotaFiveHourFullLabel = "5-Hour"
    override val accountsPoolQuotaWeeklyFullLabel = "Weekly"
    override val accountsPoolQuotaOverview = "Pool Quota Overview"
    override val accountsPoolQuotaTooltip = "Current dispatchable 5h quota. Accounts with exhausted weekly quota are excluded."
    override val accountsPoolQuotaKnownOnly = "Real-time sum of remaining quota across synced accounts"
    override val accountsPoolQuotaNoData = "No data yet"
    override fun accountsPoolQuotaSampleCount(count: Int) = if (count <= 1) "1 account" else "$count accounts"
    override fun accountsPoolQuotaWeeklyExhaustedCount(count: Int) = if (count <= 1) "1 weekly exhausted" else "$count weekly exhausted"
    override val accountsQuotaWeeklyExhaustedBadge = "Wait weekly"
    override fun accountsQuotaWaitWeeklyReset(countdown: String) =
        if (countdown.isBlank()) "Resets with weekly" else "After weekly reset ($countdown)"

    // Account Tags & Groups
    override val accountsTagFilter = "Tags"
    override val accountsTagSection = "Groups & Tags"
    override val accountsTagAll = "All"
    override val accountsTagUntagged = "Untagged"
    override val accountsTagAdd = "New Tag"
    override val accountsTagManage = "Manage Tags"
    override val accountsTagRename = "Rename Tag"
    override val accountsTagDelete = "Delete Tag"
    override fun accountsTagDeleteConfirm(tag: String) = "Delete tag '$tag'? It will be unassigned from all accounts. The accounts will not be deleted."
    override val accountsManageTagsDialogTitle = "Manage Account Tags & Note"
    override val accountsCurrentTagsLabel = "Assigned Tags"
    override val accountsQuickAddTagPlaceholder = "Type new tag and press Enter"
    override val accountsAvailableTagsLabel = "Select from existing tags"
    override val accountsCustomNoteLabel = "Custom Note (Optional)"
    override val accountsCustomNotePlaceholder = "Enter note to quickly identify purpose"
    override val accountsTagSaveSuccess = "Tags and note updated"

    override val overviewProxyCardTitle = "Local Proxy Server"
    override val overviewProxyRunning = "Running"
    override val overviewProxyStopped = "Stopped"
    override val overviewCopyAddress = "Copy address"
    override val overviewCopiedProxyAddress = "Proxy address copied to clipboard"
    override fun overviewGatewayRunningTooltip(port: Int) = "Local proxy gateway running (port: $port) · Click to copy"
    override val overviewGatewayStoppedTooltip = "Local proxy gateway is not running"

    // Overview Topology, Ticker & Gateway
    override val topologyTickerLatestDispatch = "Dispatch Info:"
    override val topologyTickerLatestCall = "Call Info:"
    override val topologyTickerThirdPartyService = "Third-party service"
    override fun topologyTickerProviderInProgress(provider: String) = "Calling via $provider"
    override fun topologyTickerProviderSucceeded(provider: String) = "Call via $provider succeeded"
    override fun topologyTickerProviderFailed(provider: String, statusCode: Int) = when (statusCode) {
        401, 403 -> "$provider returned $statusCode; check the API key or model access"
        404 -> "$provider returned 404; check the model name or endpoint"
        429 -> "$provider is rate limited; retry later or check your quota"
        in 500..599 -> "$provider is temporarily unavailable; try again later"
        else -> "$provider call failed ($statusCode)"
    }
    override fun topologyTickerSessionContext(client: String, model: String) = "Session from $client · using $model"
    override fun topologyTickerSubagentContext(client: String, model: String) = "Subagent from $client · using $model"
    override val topologySubagentBadge = "Subagent"
    override fun topologyTickerUpstreamModel(model: String) = "upstream $model"
    override val topologyTickerUpstreamModelTooltip = "Actual model version returned by upstream vendor"
    override fun topologyTickerConcurrentRequests(count: Int) = "$count in progress"
    override fun topologyTickerRequestIdentity(sessionId: String?, requestId: String): String {
        val req = requestId.takeLast(6)
        return if (sessionId.isNullOrBlank()) "Req #$req" else "Session #${sessionId.takeLast(6)} · Req #$req"
    }
    override fun topologyTickerStatusFailed(statusCode: Int) = "Failed ($statusCode)"
    override val topologyTickerStatusInProgress = "In Progress"
    override val topologyTickerStreamingTelemetry = "Streaming in progress..."
    override val topologyTickerStatusCompleted = "Succeeded"
    override val topologyTickerCollapse = "Collapse dispatch info"
    override val topologyTickerExpand = "Expand dispatch info"
    override val topologyTickerGatewayReady = "Service ready. Send a message in your editor to try it out"
    override val topologyTickerGatewayStopped = "Proxy service stopped. Click above to start"
    override val topologyGatewayActiveSessions = "Active Sessions"
    override val topologyGatewayActiveUnit = ""
    override val topologyGatewayPoolStrategy = "Pool Strategy"
    override val topologyGatewayRecentRequests = "Recent Sample"
    override val topologyGatewayRecentSampleTooltip = "Sampled from up to the latest 50 buffered requests and their average latency"
    override val topologyGatewayRecentUnit = ""
    override val topologyGatewayAvgLatency = "Avg Latency"
    override val topologyGatewayHubContentDesc = "Studio Gateway Hub"
    override val topologyHostUnintegratedTitle = "Unintegrated Proxy Hosts"
    override val topologyHostUnintegratedDesc = "Shown after integrating below"
    override val topologyHostUnintegratedContentDesc = "Proxy not integrated"
    override fun topologyPortLabel(port: Int) = "Port: $port"


    override val hostIdeTitle = "Antigravity IDE"
    override val hostAppTitle = "Antigravity 2.0"
    override val hostCliTitle = "Antigravity CLI"
    override val hostExtensionTitle = "VS Code Extension"

    override val hostStatusActive = "Active"
    override val hostStatusInactive = "Official Direct"
    override val hostStatusNotInstalled = "Not Detected"
    override val hostStatusInstalled = "Installed"
    override val hostStatusRunning = "Running"
    override val hostStatusNeedsUpdate = "Needs Update"

    override val hostEnable = "Enable Proxy"
    override val hostDisable = "Disconnect Proxy (Direct)"
    override val hostLaunch = "Launch"
    override val hostRestart = "Restart"
    override val hostKill = "Kill Process"
    override val hostUpdateAction = "Update Config"
    override val hostConfigurePath = "Configure Path"
    override val hostForceReset = "Reset to Official"
    override val hostProxyMode = "Proxy Mode"
    override val hostQuitTooltip = "Close"

    // Host Adaptive & Discovery
    override val hostDiscoverMoreTitle = "Connect More Clients"
    override val hostDiscoverMoreSubtitle = "Supports VS Code Extension, Desktop App & CLI"
    override val hostDiscoverMoreAction = "Explore Ecosystem"
    override val hostOnboardingTitle = "Welcome to Antigravity Studio"
    override val hostOnboardingDesc = "Antigravity Studio works alongside Antigravity IDE or Desktop. None detected locally, please download from official site:"
    override val hostDownloadOfficial = "Download from Official ↗"
    override val hostDownloadAction = "Official Download ↗"
    override val hostDiscoveryDialogTitle = "Supported Antigravity Clients"
    override val hostDiscoveryDialogSubtitle = "Unified proxy service for your favorite IDEs and development tools"
    override val hostDiscoveryDialogOfficialHint = "Antigravity Studio works alongside Antigravity clients. If not installed, please download from the official site:"
    override val hostDiscoveryDialogVisitOfficial = "Visit Official Site ↗"

    override val hostIdeRunning = "Antigravity IDE is running"
    override val hostIdeReady = "Antigravity IDE is installed"
    override val hostIdeNotDetected = "Antigravity IDE installation not detected"
    override fun hostIdePendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostIdeActiveDesc = "Proxy configured; click 'Launch' to start"
    override val hostIdeActiveRunningDesc = "Running via local proxy"
    override val hostOfficialDirectDesc = "Official direct mode, bypasses local proxy"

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
    override val hostAppActiveDesc = "Proxy configured; click 'Launch' to start"
    override val hostAppActiveRunningDesc = "Running via local proxy"
    override val hostAppOfficialDirectDesc = "Official direct mode, bypasses local proxy"

    override val hostCliInstalledDesc = "Antigravity CLI (agy) is installed"
    override val hostCliNotDetected = "agy CLI executable not detected"
    override fun hostCliPendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostCliActiveDesc = "Proxy configured; run agy-studio in terminal"
    override val hostCliOfficialDirectDesc = "Official direct mode, run original agy"
    override val hostCopyCliLaunchCommand = "Copy Launch Command"
    override val hostCliLaunchCommandCopied = "Launch command copied. Run agy-studio in terminal"
    override val hostCliLaunchCommandRequiresProxy = "Please start the local proxy before copying launch command"
    override val hostCliLaunchCommandRequiresIntegration = "Please click 'Enable Proxy' before copying launch command"
 
    override val hostExtensionRunning = "Antigravity for VS Code is running"
    override val hostExtensionReady = "Antigravity for VS Code is installed"
    override val hostExtensionNotDetected = "Antigravity for VS Code not detected"
    override fun hostExtensionPendingUpdate(port: Int) = "Proxy port changed to $port (pending update)"
    override val hostExtensionActiveDesc = "Proxy configured; click 'Launch' to start"
    override val hostExtensionActiveRunningDesc = "Running via local proxy"
    override val hostExtensionOfficialDirectDesc = "Official direct mode, bypasses local proxy"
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
    override val hostExtensionEnableConfirmTitle = "Enable Antigravity for VS Code Proxy"
    override val hostExtensionEnableConfirmMessageRunning =
        "Requests from VS Code will route through Studio proxy. Restart VS Code or reload window to apply. Continue?"
    override val hostExtensionEnableConfirmMessageStopped =
        "Proxy enabled. Launch Visual Studio Code to route requests through Studio proxy. Continue?"
    override val hostExtensionDisableConfirmTitle = "Restore Antigravity for VS Code Official Direct"
    override val hostExtensionDisableConfirmMessageRunning =
        "Proxy configuration will be removed. Restart VS Code or reload window to apply. Continue?"
    override val hostExtensionDisableConfirmMessageStopped =
        "Proxy configuration removed. Launching Visual Studio Code will connect directly to official servers. Continue?"
    override val hostExtensionEnabledPendingStart = "Antigravity for VS Code proxy ready. Launch to connect"
    override val hostExtensionEnabledRunning = "Proxy enabled. Restart VS Code or reload window to apply"
    override val hostExtensionRestored = "Official direct mode restored"
    override val hostExtensionRestoredRunning = "Configured for direct mode. Restart VS Code or reload window to apply"
    override val hostExtensionEnableFailed = "Failed to configure Antigravity for VS Code proxy"
    override val hostExtensionDisableFailed = "Failed to restore official direct mode"
    override val hostExtensionNotInstalled = "Antigravity for VS Code not detected"

    override fun hostStartProxyFirstNotice(hostName: String) =
        "Please start the local proxy server before integrating with $hostName"

    override fun hostForceResetConfirmTitle(hostName: String) = "Force Reset $hostName to Official Mode"
    override fun hostForceResetConfirmMessage(hostName: String) =
        "This will clear proxy settings and restore clean official direct mode for $hostName. Continue?"

    override fun hostForceResetSuccess(hostName: String) = "$hostName has been reset to official direct mode"
    override fun hostForceResetFailed(hostName: String) = "Reset did not complete for $hostName. Check its status."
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
    override fun hostVersionUpdateAvailable(version: String) = hostVersionUpdateAvailable(version, null)
    override fun hostVersionUpdateAvailable(version: String, rolloutPercent: Int?): String =
        if (rolloutPercent != null && rolloutPercent < 100) "Update to $version ($rolloutPercent% rollout)" else "Update to $version"
    override fun hostVersionStagedRolloutTooltip(rolloutPercent: Int) =
        "This version is currently in official $rolloutPercent% staged rollout. The official website may not provide the download package yet. Please wait for full release if your client hasn't auto-updated."
    override val hostOpenOfficialPageTooltip = "Open official page in browser"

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

    override val tourStep1Title = "Main Navigation"
    override val tourStep1Desc = "Studio's main navigation: access Overview, Accounts, Models, Sessions, Usage, and Logs from here. Click the edge handle on the top right to collapse or expand anytime. Next, let's explore how each feature works."

    override val tourStep2Title = "Local Proxy Service"
    override val tourStep2Desc = "Studio runs a local proxy on your machine. This topology dashboard displays live request flows, client connections, active accounts, upstream models, and collapsible telemetry."

    override val tourStep3Title = "Connect Developer Tools"
    override val tourStep3Desc = "Directly detects installed Antigravity IDE, 2.0 app, VS Code, and CLI on your machine. Click Connect to configure forwarding automatically, or launch and inspect clients directly."

    override val tourStep4Title = "Add Accounts & Monitor Quotas"
    override val tourStep4Desc = "Click Add Account at the top to log in via browser or paste a token. Card matrices display Gemini and Claude quota rings with tier badges. Switch accounts or refresh directly from each card."

    override val tourStep5Title = "Multi-Account Scheduling"
    override val tourStep5Desc = "Enable scheduling to choose from 4 smart strategies: Reset First (prioritize expiring quotas), Failover (auto-switch when primary runs low), Sticky Session (isolate per window), and Round Robin (distribute traffic)."

    override val tourStep6Title = "Bring Your Own Models (BYOK)"
    override val tourStep6Desc = "Have your own OpenAI, Claude, DeepSeek keys or local Ollama and Magpie gateways? Click Add Provider to configure endpoints and keys for direct editor access, with optional context compression."

    override val tourStep7Title = "Activity Logs & Diagnostics"
    override val tourStep7Desc = "Every code completion and chat request logs here in real time. Filter by status or host, and click any log to inspect stage latencies, token usage, upstream models, and error traces."

    override val tourStep8Title = "Settings & Reopen Guide"
    override val tourStep8Desc = "Customize general preferences, network proxies, subagent models, and data governance here. If you ever need a refresher, click Quick Start Guide under the About tab to view this guide again."

    override val commonSave = "Save"
    override val commonCancel = "Cancel"
    override val commonConfirm = "Confirm"
    override val commonDelete = "Delete"
    override val commonClose = "Close"
    override val commonError = "Error"
    override val commonCopied = "Copied to clipboard"
    override val commonGotIt = "Got it"
    override val commonRefresh = "Refresh"
    override val commonSearch = "Search..."
    override val commonClear = "Clear"
    override val commonNotSet = "Not Set"
    override val commonUnknown = "Unknown"
    override val commonAndMore = "etc."
    override val trayShowMainWindow = "Show Main Window"
    override val trayQuitApplication = "Quit"
}
