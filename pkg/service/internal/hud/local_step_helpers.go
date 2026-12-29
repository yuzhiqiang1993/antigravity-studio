package hud

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func ResolveLocalCandidateHost(clientSource string, srcType model.SessionSourceType) (sourceHost, clientName string) {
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
