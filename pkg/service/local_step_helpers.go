package service

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func parseHUDCandidateIdentity(identJSON, extraJSON string) (reqModel, runModel, upModel, respModel, reasonCode, reason string) {
	if identJSON != "" {
		var idDoc struct {
			RequestedModelID string `json:"requested_model_id"`
			RuntimeModelID   string `json:"runtime_model_id"`
			UpstreamModelID  string `json:"upstream_model_id"`
			ResponseModelID  string `json:"response_model_id"`
		}
		if err := json.Unmarshal([]byte(identJSON), &idDoc); err == nil {
			reqModel = strings.TrimSpace(idDoc.RequestedModelID)
			runModel = strings.TrimSpace(idDoc.RuntimeModelID)
			upModel = strings.TrimSpace(idDoc.UpstreamModelID)
			respModel = strings.TrimSpace(idDoc.ResponseModelID)
		}
	}
	if extraJSON != "" {
		var exDoc struct {
			DecisionReasonCode string `json:"decision_reason_code"`
			DecisionReason     string `json:"decision_reason"`
		}
		if err := json.Unmarshal([]byte(extraJSON), &exDoc); err == nil {
			reasonCode = strings.TrimSpace(exDoc.DecisionReasonCode)
			reason = strings.TrimSpace(exDoc.DecisionReason)
		}
	}
	return reqModel, runModel, upModel, respModel, reasonCode, reason
}

func resolveLocalCandidateHost(clientSource string, srcType model.SessionSourceType) (sourceHost, clientName string) {
	lower := strings.ToLower(strings.TrimSpace(clientSource))
	switch {
	case strings.Contains(lower, "ide"):
		return "ide", model.HostDisplayName(model.HostTypeIDE)
	case strings.Contains(lower, "vscode") || strings.Contains(lower, "vs code") || strings.Contains(lower, "extension") || strings.Contains(lower, "cockpit"):
		return "vscode", model.HostDisplayName(model.HostTypeVSCode)
	case strings.Contains(lower, "cli") || strings.Contains(lower, "agy"):
		return "cli", model.HostDisplayName(model.HostTypeCLI)
	case strings.Contains(lower, "app"):
		return "app", model.HostDisplayName(model.HostTypeApp)
	}
	switch srcType {
	case model.SessionSourceIDE:
		return "ide", model.HostDisplayName(model.HostTypeIDE)
	case model.SessionSourceVSCode:
		return "vscode", model.HostDisplayName(model.HostTypeVSCode)
	case model.SessionSourceCLI:
		return "cli", model.HostDisplayName(model.HostTypeCLI)
	default:
		return "app", model.HostDisplayName(model.HostTypeApp)
	}
}
