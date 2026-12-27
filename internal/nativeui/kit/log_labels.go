package kit

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"strings"
)

func LogHost(a *Page, source string) string {
	switch strings.ToLower(source) {
	case "app", "standalone", "antigravity app", "antigravity", "standalone_app", "antigravity_app", "antigravity 2.0", "antigravity_2.0", "antigravity2.0", "hub", "desktop", "electron", "agyhub":
		return a.T("usageSourceApp")
	case "ide", "antigravity ide", "antigravity_ide", "antigravityide", "cockpit", "plugin", "cockpit plugin", "cockpit_plugin":
		return a.T("usageSourceIde")
	case "cli", "antigravity cli", "antigravity_cli", "antigravitycli", "agy", "terminal":
		return a.T("usageSourceCli")
	case "vscode", "extension", "vs code", "vs_code", "visual studio code", "visual_studio_code", "vscodium", "antigravity for vs code":
		return a.T("usageSourceVsCode")
	}
	if a.Private || source == "" {
		return a.T("activityDetailUnknownHost")
	}
	return SafeMessage(source)
}

func LogStrategy(d *Page, value string, direct bool) string {
	if direct {
		return d.T("hostDirectLabel")
	}
	if value == "" {
		return d.T("trayDispatchStrategyUnrecorded")
	}
	strategy := strings.ToUpper(strings.TrimSpace(value))
	switch strategy {
	case "FAILOVER":
		strategy = model.StrategyFailoverRelay
	case "STICKY":
		strategy = model.StrategyStickySession
	case "SWRR":
		strategy = model.StrategyRoundRobin
	case model.StrategyFailoverRelay, model.StrategyStickySession, model.StrategyResetFirst, model.StrategyRoundRobin:
	default:
		return d.T("trayDispatchStrategyUnrecorded")
	}
	return model.SelectionStrategyLabel(strategy, d.Lang)
}

func LogReasonKey(code, raw string) string {
	switch code {
	case model.ReasonResetFirstEarliestWeekly:
		return "activitySelectionWeeklyReset"
	case model.ReasonStickyReusedBinding, model.ReasonAuxiliaryReusedOtherFamily, model.ReasonAuxiliaryReusedSameFamily:
		return "activitySelectionSticky"
	case model.ReasonStickyInheritedParent:
		return "activitySelectionParent"
	case model.ReasonStickyBoundNew:
		return "activitySelectionBind"
	case model.ReasonSelectedPrimaryHost:
		return "activitySelectionHost"
	case model.ReasonSingleAccountAdmitted, model.ReasonSingleAccountKeepAdmitted:
		return "activitySelectionDirect"
	case model.ReasonPoolDisabledUseHost, model.ReasonRelayDisabledKeepHost:
		return "activitySelectionDisabled"
	case model.ReasonPrimaryUnavailableFailover:
		return "activitySelectionFailover"
	case model.ReasonKeepCurrentRelayServing, model.ReasonKeepRelayServingAfterFailure:
		return "activitySelectionContinueBackup"
	case model.ReasonFailoverNextBackup, model.ReasonFailoverNextBackupKeepMapping:
		return "activitySelectionRetryBackup"
	case model.ReasonRestoredPrimaryAfterFailure:
		return "activitySelectionRestored"
	case model.ReasonAuxiliaryWithoutBinding:
		return "activitySelectionAuxiliary"
	case model.ReasonLastGaspHost, model.ReasonLastGaspBackup, model.ReasonCircuitBreakerSoftBypass:
		return "activitySelectionFallback"
	case model.ReasonSWRRSelected:
		return "activitySelectionRoundRobin"
	case model.ReasonSWRRSelectedAfterFailure:
		return "activitySelectionRoundRobinRetry"
	}
	switch {
	case raw == "Selected by earliest weekly reset priority":
		return "activitySelectionWeeklyReset"
	case strings.HasPrefix(raw, "Inherited parent sticky session binding"):
		return "activitySelectionParent"
	case strings.Contains(raw, "reused"), strings.HasPrefix(raw, "Reused"):
		return "activitySelectionSticky"
	case strings.HasPrefix(raw, "Selected by SWRR after failure"):
		return "activitySelectionRoundRobinRetry"
	case strings.HasPrefix(raw, "Selected by SWRR"):
		return "activitySelectionRoundRobin"
	case raw == "Selected primary host account":
		return "activitySelectionHost"
	case raw == "Relay disabled; keep host account":
		return "activitySelectionDisabled"
	case strings.HasPrefix(raw, "Last-gasp fallback"):
		return "activitySelectionFallback"
	case raw != "" || code != "":
		return "activitySelectionServing"
	}
	return ""
}

func LogFailureKey(l *model.ActivityLog) string {
	code, src := l.StatusCode, logText(l.ErrorSource)
	switch {
	case src == model.ErrorSourceRequestCancelled || code == model.StatusClientClosedRequest:
		return "activityFailureCancelled"
	case src == "ACCOUNT_POOL_PREFLIGHT":
		return "activityFailurePool"
	case code == 429:
		return "activityFailureLimited"
	case src == model.ErrorSourceUpstreamAuth || code == 401 || code == 403:
		return "activityFailureAuth"
	case src == model.ErrorSourceUpstreamTimeout || src == "TIMEOUT" || code == 408 || code == 504:
		return "activityFailureTimeout"
	case src == model.ErrorSourceUpstreamTransport || src == "TRANSPORT":
		return "activityFailureNetwork"
	case src == model.ErrorSourceDownstreamTransport:
		return "activityFailureClient"
	case src == model.ErrorSourceUpstreamProtocol || src == "PROTOCOL" || src == model.ErrorSourceStudioAdapter:
		return "activityFailureProtocol"
	case src == model.ErrorSourceStudioProxy:
		return "activityFailureGateway"
	case code >= 500:
		return "activityFailureService"
	case code >= 400:
		return "activityFailureRejected"
	default:
		return "activityFailureInterrupted"
	}
}
